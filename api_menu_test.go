package youdu_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	menuID      = "menu-export"
	chatPath    = "chat.json"
	emptyChat   = `{"ChatMsgList":[]}`
	picturePath = "file/pic-3.gif"
)

func TestMenuArchive(t *testing.T) {
	t.Run("download and read", testMenuRoundTrip)
	t.Run("validation", testMenuValidation)
	t.Run("failed download", testMenuFailure)
	t.Run("writer", testMenuWriter)
	t.Run("archive entries", testArchiveEntries)
	t.Run("source boundary", testArchiveSourceBoundary)
	t.Run("expanded bytes", testArchiveLimit)
	t.Run("messages", testArchiveMessages)
	t.Run("stop at first invalid item", testArchiveFirstError)
}

type menuEntry struct {
	path string
	data string
}

func menuZIP(t *testing.T, entries ...menuEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.path, Method: zip.Deflate}
		if entry.path == "file/link" {
			header.SetMode(fs.ModeSymlink | 0o777)
		}
		w, err := zw.CreateHeader(header)
		require.NoError(t, err)
		_, err = io.WriteString(w, entry.data)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func menuContent(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func menuFixture(t *testing.T) ([]byte, int64) {
	t.Helper()
	text := menuContent(`{"msgType":0,"text":[{"txt":"消息","img":{"id":"","width":0}},{"em":"[疑问]"}]}`)
	mixed := menuContent(`{"msgType":1,"text":[{"txt":"图"},{"img":{"id":"pic-3","name":"a.gif",` +
		`"width":4,"height":5,"size":3,"isGif":1}}]}`)
	file := menuContent(`{"msgType":3,"text":null,"Name":"a.gif","Id":"pic-3","Size":3}`)
	chat := fmt.Sprintf(`{"ChatMsgList":[
        {"SessionId":"s1","Sender":"user","MsgId":9007199254740993,"SendTime":1597048336541,"Content":%q},
        {"MsgId":42,"Content":%q},{"MsgId":3,"Content":%q}],
        "CustomAttr":{"date_time":"2020-08-11 17:08:39","forwarder":"u1"}}`, text, mixed, file)
	const data = "\xff\x00a"
	return menuZIP(t, menuEntry{"file/", ""}, menuEntry{picturePath, data}, menuEntry{chatPath, chat}),
		int64(len(data) + len(chat))
}

func testMenuRoundTrip(t *testing.T) {
	raw, expanded := menuFixture(t)
	encoded := mediaCipher(t, raw)
	provider := &messageProvider{}
	var calls atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		assert.Equal(t, "/proxy/cgi/session/msg/download.zip", r.URL.Path)
		checkMediaToken(t, r, n)
		checkEncryptedPost(t, r, map[string]any{"file_id": menuID})
		assert.Equal(t, "menu-agent", r.UserAgent())
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, mediaTokenError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, encoded)
	}), youdu.WithTokenProvider(provider), youdu.WithFileLimit(int64(len(raw))))
	var dst mediaWriter
	require.NoError(t, client.Menus.Download(t.Context(), menuID, &dst, youdu.WithUserAgent("menu-agent")))
	assert.EqualValues(t, 2, calls.Load())
	assert.EqualValues(t, 1, provider.invalidations.Load())
	assert.Equal(t, 1, dst.calls)
	assert.False(t, dst.closed)
	require.True(t, bytes.Equal(raw, dst.Bytes()))
	archive, err := youdu.ReadArchive(bytes.NewReader(dst.Bytes()), int64(dst.Len()), expanded)
	require.NoError(t, err)
	require.Len(t, archive.Messages, 3)
	require.Len(t, archive.Files, 1)
	assert.True(t, archive.Forwarder == "u1" && archive.ForwardedAt == "2020-08-11 17:08:39")
	text, mixed, file := archive.Messages[0], archive.Messages[1], archive.Messages[2]
	assert.Equal(t, youdu.ArchiveMessageText, text.Type)
	assert.Equal(t, int64(9007199254740993), text.ID)
	assert.Equal(t, int64(1597048336541), text.SentAt.UnixMilli())
	assert.True(t, text.SessionID == "s1" && text.Sender == "user")
	require.Len(t, text.Parts, 2)
	assert.True(t, text.Parts[0].Text == "消息" && text.Parts[0].Image == nil && text.Parts[1].Emoji == "[疑问]")
	assert.Equal(t, youdu.ArchiveMessageMixed, mixed.Type)
	require.Len(t, mixed.Parts, 2)
	assert.True(t, mixed.Parts[0].Text == "图")
	img := mixed.Parts[1].Image
	require.NotNil(t, img)
	assert.True(t, img.IsGIF && img.Width == 4 && img.Height == 5 && img.Size == 3)
	assert.Equal(t, youdu.ArchiveMessageFile, file.Type)
	require.NotNil(t, file.File)
	assert.True(t, file.File.Name == "a.gif" && file.File.Size == 3 && img.ID == file.File.ID)
	assert.True(t, bytes.Equal(archive.Files[file.File.ID], []byte{0xff, 0, 'a'}))
}

func testMenuValidation(t *testing.T) {
	provider := &messageProvider{}
	var calls atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }),
		youdu.WithTokenProvider(provider))
	for _, tc := range []struct {
		id  string
		dst io.Writer
	}{
		{" ", io.Discard}, {"\xff", io.Discard}, {menuID, nil}, {menuID, (*bytes.Buffer)(nil)},
	} {
		require.Error(t, client.Menus.Download(t.Context(), tc.id, tc.dst))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, client.Menus.Download(ctx, menuID, io.Discard), context.Canceled)
	assert.Zero(t, calls.Load())
	assert.Zero(t, provider.lookups.Load())
	raw, _ := menuFixture(t)
	for _, tc := range []struct {
		src         io.ReaderAt
		size, limit int64
	}{
		{nil, 1, 1},
		{(*bytes.Reader)(nil), 1, 1},
		{bytes.NewReader(raw), -1, 1},
		{bytes.NewReader(raw), int64(len(raw)), 0},
		{bytes.NewReader(raw), int64(len(raw)), -1},
	} {
		archive, err := youdu.ReadArchive(tc.src, tc.size, tc.limit)
		require.Error(t, err)
		assert.Nil(t, archive)
	}
}

func testMenuFailure(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		code       int
	}{
		{"JSON error after whitespace", " \n" + fileFailure, 40001},
		{"empty body", "", 0},
		{"missing ZIP", messageOK, 0},
		{"invalid ciphertext", "###", 0},
		{"wrong payload", mediaCipher(t, []byte("not ZIP")), 0},
		{"truncated ZIP", mediaCipher(t, []byte("PK\x03\x04")), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &mediaBody{Reader: strings.NewReader(tc.data)}
			client := downloadClient(t, nil, body)
			var dst mediaWriter
			err := client.Menus.Download(t.Context(), menuID, &dst)
			require.Error(t, err)
			assert.Zero(t, dst.calls)
			assert.Equal(t, 1, body.closes)
			if tc.code != 0 {
				var apiErr *youdu.Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, tc.code, apiErr.Code)
				assert.Equal(t, http.StatusOK, apiErr.HTTPStatus)
				assert.False(t, strings.Contains(err.Error(), "sample-1"))
			}
		})
	}
	src := strings.NewReader(strings.Repeat("A", 4096))
	client := downloadClient(t, nil, &mediaBody{Reader: src})
	var dst mediaWriter
	require.Error(t, client.Menus.Download(t.Context(), menuID, &dst))
	assert.LessOrEqual(t, 4096-src.Len(), 89)
	client = downloadClient(t, nil, &mediaBody{Reader: iotest.ErrReader(io.ErrUnexpectedEOF)})
	require.ErrorIs(t, client.Menus.Download(t.Context(), menuID, &dst), io.ErrUnexpectedEOF)
	raw, _ := menuFixture(t)
	encoded := mediaCipher(t, raw)
	client = newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, encoded)
	}), youdu.WithFileLimit(int64(len(raw)-1)), youdu.WithTokenProvider(&messageProvider{}))
	require.Error(t, client.Menus.Download(t.Context(), menuID, &dst))
	assert.Zero(t, dst.calls)
}

func testMenuWriter(t *testing.T) {
	raw, _ := menuFixture(t)
	encoded := mediaCipher(t, raw)
	provider := &messageProvider{}
	var calls atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, encoded)
	}), youdu.WithTokenProvider(provider))
	for _, cause := range []error{io.ErrShortWrite, &youdu.Error{Code: 100002}} {
		dst := &mediaWriter{err: cause}
		if cause == io.ErrShortWrite {
			dst.short = true
			dst.err = nil
		}
		require.ErrorIs(t, client.Menus.Download(t.Context(), menuID, dst), cause)
		assert.Equal(t, 1, dst.calls)
		assert.False(t, dst.closed)
	}
	assert.EqualValues(t, 2, calls.Load())
	assert.Zero(t, provider.invalidations.Load())
}

func requireBadArchive(t *testing.T, data []byte, limit int64) {
	t.Helper()
	archive, err := youdu.ReadArchive(bytes.NewReader(data), int64(len(data)), limit)
	require.Error(t, err)
	assert.Nil(t, archive)
}

func testArchiveEntries(t *testing.T) {
	chat := menuEntry{chatPath, emptyChat}
	for _, path := range []string{
		"../outside", "file/../x", "/file/x", `file\x`, "file/C:x", "file/./x", "file/x\x00",
		"file/link", chatPath,
	} {
		t.Run(path, func(t *testing.T) {
			requireBadArchive(t, menuZIP(t, chat, menuEntry{path, "x"}), math.MaxInt64)
		})
	}
	picture := menuEntry{picturePath, "gif"}
	requireBadArchive(t, menuZIP(t, picture), math.MaxInt64)
	requireBadArchive(t, menuZIP(t, chat, picture, menuEntry{"file/pic-3.png", "png"}), math.MaxInt64)
	requireBadArchive(t, []byte("invalid"), math.MaxInt64)
	raw := menuZIP(t, chat, picture)
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	require.NoError(t, err)
	offset, err := zr.File[1].DataOffset()
	require.NoError(t, err)
	raw[offset] ^= 0xff
	requireBadArchive(t, raw, math.MaxInt64)
}

func testArchiveSourceBoundary(t *testing.T) {
	raw := menuZIP(t, menuEntry{chatPath, emptyChat})
	size := len(raw)
	offset := bytes.LastIndex(raw, []byte("PK\x01\x02"))
	require.Positive(t, offset)
	// Point the entry at a valid local header in the next ZIP on the same reader.
	raw = append(raw, raw...)
	binary.LittleEndian.PutUint32(raw[offset+42:], uint32(size))
	archive, err := youdu.ReadArchive(bytes.NewReader(raw), int64(size), math.MaxInt64)
	require.Error(t, err)
	assert.Nil(t, archive)
}

func testArchiveLimit(t *testing.T) {
	const size = 128 << 10
	raw := menuZIP(t, menuEntry{chatPath, emptyChat},
		menuEntry{"file/a", strings.Repeat("x", size)}, menuEntry{"file/b", "b"})
	limit := int64(len(emptyChat) + size + 1)
	requireBadArchive(t, raw, limit-1)
	a, err := youdu.ReadArchive(bytes.NewReader(raw), int64(len(raw)), limit)
	require.NoError(t, err)
	assert.Len(t, a.Files["a"], size)
	assert.Len(t, a.Files["b"], 1)
	// Understate the last file's expanded size in the central directory.
	// Reading the entry must still detect the extra byte, even at the limit.
	offset := bytes.LastIndex(raw, []byte("PK\x01\x02"))
	require.Positive(t, offset)
	binary.LittleEndian.PutUint32(raw[offset+24:], 0)
	requireBadArchive(t, raw, limit-1)
}

func testArchiveFirstError(t *testing.T) {
	// The second entry has the wrong JSON type. Decoding a whole slice
	// before checking its contents would mask the first entry's error.
	parts := menuContent(`{"msgType":0,"text":[{},false]}`)
	for _, tc := range []struct{ chat, field string }{
		{`{"ChatMsgList":[{},false]}`, "ChatMsgList[0]"},
		{fmt.Sprintf(`{"ChatMsgList":[{"Content":%q}]}`, parts), "text[0]"},
	} {
		raw := menuZIP(t, menuEntry{chatPath, tc.chat})
		archive, err := youdu.ReadArchive(bytes.NewReader(raw), int64(len(raw)), math.MaxInt64)
		require.ErrorContains(t, err, tc.field)
		assert.Nil(t, archive)
	}
}

func testArchiveMessages(t *testing.T) {
	for _, tc := range []struct{ name, chat string }{
		{"invalid JSON", "{"},
		{"missing list", "{}"},
		{"null list", `{"ChatMsgList":null}`},
		{"bad base64", `{"ChatMsgList":[{"Content":"!"}]}`},
		{"missing content", `{"ChatMsgList":[{}]}`},
		{"bad content JSON", `{"ChatMsgList":[{"Content":"ew=="}]}`},
		{"missing type", `{"ChatMsgList":[{"Content":"e30="}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireBadArchive(t, menuZIP(t, menuEntry{chatPath, tc.chat}), math.MaxInt64)
		})
	}
	for _, tc := range []struct{ name, content string }{
		{"unknown type", `{"msgType":2}`},
		{"missing parts", `{"msgType":0}`},
		{"null part", `{"msgType":0,"text":[null]}`},
		{"missing image ID", `{"msgType":1,"text":[{"img":{"name":"a.gif"}}]}`},
		{"negative image size", `{"msgType":1,"text":[{"img":{"id":"pic-3","size":-1}}]}`},
		{"missing file ID", `{"msgType":3,"name":"a.gif"}`},
		{"negative file size", `{"msgType":3,"id":"pic-3","size":-1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat := fmt.Sprintf(`{"ChatMsgList":[{"Content":%q}]}`, menuContent(tc.content))
			requireBadArchive(t, menuZIP(t, menuEntry{chatPath, chat}), math.MaxInt64)
		})
	}
	raw := menuZIP(t, menuEntry{chatPath, `{"chatMsgList":[],"customAttr":{"dateTime":"2020-08-11 17:08:39"}}`})
	archive, err := youdu.ReadArchive(bytes.NewReader(raw), int64(len(raw)), math.MaxInt64)
	require.NoError(t, err)
	assert.Empty(t, archive.Messages)
	assert.True(t, archive.ForwardedAt == "2020-08-11 17:08:39")
}
