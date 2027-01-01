package youdu_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

const (
	avatarBytes        = "abc"
	avatarUser         = "头像+ /&?001"
	avatarUploadPath   = "/proxy/cgi/avatar/set"
	avatarDownloadPath = "/proxy/cgi/avatar/get"
	avatarSizeHeader   = `{"size":3}`
)

func TestUserAvatar(t *testing.T) {
	t.Run("set avatar", testSetAvatar)
	t.Run("download sizes", testAvatarDownload)
	t.Run("invalid input", testInvalidAvatar)
	t.Run("reject before write", testAvatarFailures)
	t.Run("upload not replayed", func(t *testing.T) {
		var calls atomic.Int32
		c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, mediaTokenError)
		}), youdu.WithTokenProvider(&messageProvider{}))
		file := youdu.AvatarUpload(strings.NewReader("img"))
		var apiErr *youdu.Error
		require.ErrorAs(t, c.Users.SetAvatar(t.Context(), account, file), &apiErr)
		assert.EqualValues(t, 1, calls.Load())
	})
	t.Run("retry only before writing", testAvatarRetry)
}

func testSetAvatar(t *testing.T) {
	data := bytes.Repeat([]byte{0, 255, 1, 2}, (16<<10)+1)
	limit := int64(len(data))
	codec, err := crypto.New(messageKey(), messageApp)
	require.NoError(t, err)
	for _, size := range []int64{-1, limit} {
		var calls atomic.Int32
		client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, avatarUploadPath, r.URL.Path)
			assert.True(t, r.URL.RawQuery == "accessToken=sample-1&userId="+url.QueryEscape(avatarUser))
			assert.Equal(t, "upload", r.Header.Get(userHeader))
			if !assert.NoError(t, r.ParseMultipartForm(4096)) {
				return
			}
			form := r.MultipartForm
			assert.Empty(t, form.Value)
			assert.Len(t, form.File, 1)
			if !assert.Len(t, form.File[mediaFileField], 1) {
				return
			}
			part := form.File[mediaFileField][0]
			assert.Equal(t, mediaFileField, part.Filename)
			file, err := part.Open()
			if !assert.NoError(t, err) {
				return
			}
			raw, err := io.ReadAll(file)
			assert.NoError(t, err)
			assert.NoError(t, file.Close())
			plain, err := codec.Decrypt(string(raw))
			assert.NoError(t, err)
			assert.True(t, bytes.Equal(data, plain))
			_, _ = io.WriteString(w, messageOK)
		}), youdu.WithTokenProvider(&messageProvider{}), youdu.WithFileLimit(limit))
		src := &mediaReader{Reader: bytes.NewReader(data)}
		file := youdu.AvatarUpload(src)
		assert.Equal(t, int64(-1), file.Size)
		if size >= 0 {
			original := file
			file = file.WithSize(size)
			assert.Equal(t, int64(-1), original.Size)
			assert.Equal(t, size, file.Size)
			file.Name = "private.png" // Even an explicit name must stay private.
		}
		opt := youdu.WithRequestHeader(userHeader, "upload")
		require.NoError(t, client.Users.SetAvatar(t.Context(), avatarUser, file, opt))
		assert.False(t, src.closed)
		assert.EqualValues(t, 1, calls.Load())
	}
}

func testAvatarDownload(t *testing.T) {
	data := []byte{1, 0, 255}
	cipher := mediaCipher(t, data)
	for i, size := range []youdu.AvatarSize{youdu.AvatarLarge, youdu.AvatarSmall} {
		meta := mediaCipher(t, []byte(avatarSizeHeader))
		var calls atomic.Int32
		c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			assert.Equal(t, avatarDownloadPath, r.URL.Path)
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "avatar", r.Header.Get(userHeader))
			want := "accessToken=sample-1&size=" + strconv.Itoa(i) + "&userId=" + url.QueryEscape(avatarUser)
			assert.True(t, r.URL.RawQuery == want, "missing or incorrect avatar size or account")
			w.Header().Set(fileHeader, meta)
			w.Header().Set("Content-Type", "image/png")
			_, _ = io.WriteString(w, cipher)
		}), youdu.WithTokenProvider(&messageProvider{}), youdu.WithFileLimit(3))
		var dst mediaWriter
		require.NoError(t, c.Users.Avatar(t.Context(), avatarUser, size, &dst, youdu.WithRequestHeader(userHeader, "avatar")))
		assert.True(t, bytes.Equal(data, dst.Bytes()))
		assert.Equal(t, 1, dst.calls)
		assert.False(t, dst.closed)
		assert.EqualValues(t, 1, calls.Load())
	}
}

func testInvalidAvatar(t *testing.T) {
	provider := &messageProvider{}
	c := newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("invalid avatar request reached server")
	}), youdu.WithTokenProvider(provider), youdu.WithFileLimit(3))
	users, ctx := c.Users, t.Context()
	var src *strings.Reader
	var dst *bytes.Buffer
	assert.Error(t, users.SetAvatar(ctx, "", youdu.AvatarUpload(strings.NewReader("img"))))
	assert.Error(t, users.SetAvatar(ctx, account, youdu.AvatarUpload(src)))
	for _, size := range []int64{-2, -1, 0, 2, 4} {
		assert.Error(t, users.SetAvatar(ctx, account, youdu.AvatarUpload(strings.NewReader("abcd")).WithSize(size)))
	}
	assert.Error(t, users.Avatar(ctx, "", youdu.AvatarLarge, io.Discard))
	assert.Error(t, users.Avatar(ctx, account, 2, io.Discard))
	assert.Error(t, users.Avatar(ctx, account, youdu.AvatarSmall, dst))
	assert.Zero(t, provider.lookups.Load())
}

func testAvatarFailures(t *testing.T) {
	for _, tc := range []struct{ name, meta, body string }{
		{"HTTP 200 with JSON error", "", fileFailure},
		{"no size", `{"name":"a.png"}`, avatarBytes},
		{"duplicate size", `{"size":3,"size":3}`, avatarBytes},
		{"wrong length", avatarSizeHeader, "ab"},
		{"over limit", `{"size":4}`, "abcd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var header string
			body := tc.body
			if tc.meta != "" {
				header = mediaCipher(t, []byte(tc.meta))
				body = mediaCipher(t, []byte(body))
			}
			c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if header != "" {
					w.Header().Set(fileHeader, header)
				}
				_, _ = io.WriteString(w, body)
			}), youdu.WithTokenProvider(&messageProvider{}), youdu.WithFileLimit(3))
			var dst mediaWriter
			err := c.Users.Avatar(t.Context(), account, youdu.AvatarLarge, &dst)
			require.Error(t, err)
			if tc.meta == "" {
				var apiErr *youdu.Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, 40001, apiErr.Code)
			}
			assert.Zero(t, dst.calls)
			assert.False(t, dst.closed)
		})
	}
}

func testAvatarRetry(t *testing.T) {
	header := mediaCipher(t, []byte(fileMeta))
	body := mediaCipher(t, []byte(avatarBytes))
	var calls atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		assert.True(t, r.URL.Query().Get("accessToken") == fmt.Sprintf("sample-%d", n))
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, mediaTokenError)
			return
		}
		w.Header().Set(fileHeader, header)
		_, _ = io.WriteString(w, body)
	}), youdu.WithTokenProvider(&messageProvider{}))
	dst := &mediaWriter{short: true}
	err := client.Users.Avatar(t.Context(), account, youdu.AvatarSmall, dst)
	require.ErrorIs(t, err, io.ErrShortWrite)
	assert.Equal(t, 1, dst.calls)
	assert.EqualValues(t, 2, calls.Load())
}
