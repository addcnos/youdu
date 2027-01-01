package youdu_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

const (
	mediaDownloadPath = "/proxy/cgi/media/get"
	fileHeader        = "Encrypt"
	fileMeta          = `{"name":"a.png","size":3}`
	fileFailure       = `{"errcode":40001,"errmsg":"missing sample-1"}`
)

func TestMediaDownload(t *testing.T) {
	t.Run("bounded entry point", func(t *testing.T) {
		_, found := reflect.TypeFor[*youdu.Client]().MethodByName("GetMedia")
		assert.False(t, found, "legacy GetMedia bypasses file limits")
	})
	t.Run("round trip", testMediaRoundTrip)
	t.Run("validation", testDownloadValidation)
	t.Run("invalid response", testInvalidDownload)
	t.Run("error body", testDownloadErrorBody)
	t.Run("read bounds", testDownloadBounds)
	t.Run("writer errors", testDownloadWriter)
	t.Run("retry before write", testDownloadRetry)
	t.Run("cancel during read", testDownloadCancel)
}

func mediaCipher(t *testing.T, data []byte) string {
	t.Helper()
	codec, err := crypto.New(messageKey(), messageApp)
	require.NoError(t, err)
	encoded, err := codec.Encrypt(data)
	require.NoError(t, err)
	return encoded
}

type mediaWriter struct {
	bytes.Buffer
	closed bool
	calls  int
	err    error
	short  bool
}

func (w *mediaWriter) Close() error { w.closed = true; return nil }

func (w *mediaWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.short {
		p = p[:len(p)-1]
	}
	n, err := w.Buffer.Write(p)
	if w.err != nil {
		return n, w.err
	}
	return n, err
}

func testMediaRoundTrip(t *testing.T) {
	// The application ID is 11 bytes. A single byte triggers a full padding block.
	for _, size := range []int{0, 1, mediaLimit} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			original := bytes.Repeat([]byte{0xff, 0, 1, 3}, 8)[:size]
			meta := mediaCipher(t, fmt.Appendf(nil, `{"name":"a.png","size":%d}`, size))
			encoded := mediaCipher(t, original)
			var calls atomic.Int32
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				assert.Equal(t, mediaDownloadPath, r.URL.Path)
				checkMediaToken(t, r, 1)
				checkEncryptedPost(t, r, map[string]any{"mediaId": mediaID})
				assert.Equal(t, "download-agent", r.UserAgent())
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set(fileHeader, meta)
				_, _ = io.WriteString(w, encoded)
			}), youdu.WithTokenProvider(&messageProvider{}), youdu.WithFileLimit(mediaLimit))
			var dst mediaWriter
			info, err := client.Media.Download(t.Context(), mediaID, &dst, youdu.WithUserAgent("download-agent"))
			require.NoError(t, err)
			require.NotNil(t, info)
			assert.Equal(t, mediaID, info.ID)
			assert.True(t, info.Name == mediaName)
			assert.Equal(t, int64(size), info.Size)
			assert.True(t, bytes.Equal(dst.Bytes(), original), "downloaded bytes differ")
			assert.False(t, dst.closed)
			assert.EqualValues(t, 1, calls.Load())
		})
	}
}

func testDownloadValidation(t *testing.T) {
	provider := &messageProvider{}
	var calls atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }),
		youdu.WithTokenProvider(provider))
	for _, tc := range []struct {
		id  string
		dst io.Writer
	}{
		{" ", io.Discard}, {"\xff", io.Discard}, {mediaID, nil}, {mediaID, (*bytes.Buffer)(nil)},
	} {
		info, err := client.Media.Download(t.Context(), tc.id, tc.dst)
		require.Error(t, err)
		assert.Nil(t, info)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	info, err := client.Media.Download(ctx, mediaID, io.Discard)
	assert.Nil(t, info)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, provider.lookups.Load())
	assert.Zero(t, calls.Load())
}

type mediaBody struct {
	io.Reader
	closes int
}

func (b *mediaBody) Close() error { b.closes++; return nil }

func downloadClient(t *testing.T, headers []string, body *mediaBody) *youdu.Client {
	t.Helper()
	transport := ssoTransport(func(r *http.Request) (*http.Response, error) {
		assert.NoError(t, r.Body.Close())
		h := make(http.Header)
		for _, v := range headers {
			h.Add(fileHeader, v)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: h, Body: body, Request: r}, nil
	})
	c, err := youdu.NewClient("https://example.org", 123, messageApp, messageKey(), youdu.WithFileLimit(mediaLimit),
		youdu.WithTokenProvider(&messageProvider{}), youdu.WithHTTPClient(&http.Client{Transport: transport}))
	require.NoError(t, err)
	return c
}

func testInvalidDownload(t *testing.T) {
	valid := mediaCipher(t, []byte(fileMeta))
	encoded := mediaCipher(t, []byte("abc"))
	for _, tc := range []struct {
		name    string
		headers []string
		data    string
		code    int
	}{
		{"HTTP 200 with JSON error", nil, fileFailure, 40001},
		{"JSON error with empty header", []string{""}, fileFailure, 40001},
		{"success envelope without file", nil, messageOK, 0},
		{"missing header", nil, encoded, 0},
		{"invalid header", []string{"!"}, encoded, 0},
		{"line break in header", []string{valid[:4] + "\r\n" + valid[4:]}, encoded, 0},
		{"duplicate header", []string{valid, valid}, encoded, 0},
		{"missing size", []string{mediaCipher(t, []byte(`{"name":"a"}`))}, encoded, 0},
		{"empty name", []string{mediaCipher(t, []byte(`{"name":"","size":3}`))}, encoded, 0},
		{"negative header size", []string{mediaCipher(t, []byte(`{"name":"a","size":-1}`))}, encoded, 0},
		{"smaller than declared", []string{valid}, mediaCipher(t, []byte("x")), 0},
		{"larger than declared", []string{valid}, mediaCipher(t, []byte("abcd")), 0},
		{"corrupt body", []string{valid}, "!", 0},
		{"missing body", []string{valid}, "", 0},
		{"truncated body", []string{valid}, encoded[:len(encoded)-1], 0},
		{"trailing bytes", []string{valid}, encoded + "\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &mediaBody{Reader: strings.NewReader(tc.data)}
			client := downloadClient(t, tc.headers, body)
			var dst mediaWriter
			info, err := client.Media.Download(t.Context(), mediaID, &dst)
			require.Error(t, err)
			assert.Nil(t, info)
			assert.Zero(t, dst.calls)
			assert.False(t, dst.closed)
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
}

func testDownloadErrorBody(t *testing.T) {
	const maxBytes = 1 << 20
	message := fileFailure + strings.Repeat(" ", maxBytes-len(fileFailure))
	for _, tc := range []struct {
		name      string
		src       io.Reader
		cause     error
		remaining int
	}{
		{"canceled before JSON", iotest.ErrReader(context.Canceled), context.Canceled, 0},
		{"interrupted after JSON", io.MultiReader(strings.NewReader(fileFailure),
			iotest.ErrReader(io.ErrUnexpectedEOF)), io.ErrUnexpectedEOF, 0},
		{"at error limit", strings.NewReader(message), nil, 0},
		{"over error limit", strings.NewReader(message + "  "), nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &mediaBody{Reader: tc.src}
			client := downloadClient(t, nil, body)
			var dst mediaWriter
			info, err := client.Media.Download(t.Context(), mediaID, &dst)
			require.Error(t, err)
			assert.Nil(t, info)
			assert.Zero(t, dst.calls)
			assert.Equal(t, 1, body.closes)
			var apiErr *youdu.Error
			switch {
			case tc.cause != nil:
				assert.ErrorIs(t, err, tc.cause)
			case tc.remaining == 0:
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, 40001, apiErr.Code)
			default:
				assert.Equal(t, tc.remaining, tc.src.(*strings.Reader).Len())
				assert.False(t, errors.As(err, &apiErr))
			}
		})
	}
}

func testDownloadBounds(t *testing.T) {
	large := mediaCipher(t, []byte(`{"name":"a","size":33}`))
	huge := mediaCipher(t, []byte(`{"name":"`+strings.Repeat("x", 64<<10)+`","size":3}`))
	for _, meta := range []string{large, huge} {
		src := strings.NewReader(mediaCipher(t, []byte("abc")))
		before := src.Len()
		body := &mediaBody{Reader: src}
		client := downloadClient(t, []string{meta}, body)
		var dst mediaWriter
		_, err := client.Media.Download(t.Context(), mediaID, &dst)
		require.Error(t, err)
		assert.Zero(t, dst.calls)
		assert.Equal(t, 1, body.closes)
		assert.Equal(t, before, src.Len())
	}
	src := strings.NewReader(strings.Repeat("A", 4096))
	before := src.Len()
	body := &mediaBody{Reader: src}
	client := downloadClient(t, []string{mediaCipher(t, []byte(fileMeta))}, body)
	var dst mediaWriter
	_, err := client.Media.Download(t.Context(), mediaID, &dst)
	require.Error(t, err)
	assert.Zero(t, dst.calls)
	assert.LessOrEqual(t, before-src.Len(), 89) // 64 padded bytes encode to 88 bytes, plus one to detect overflow.
	assert.Equal(t, 1, body.closes)
}

func testDownloadWriter(t *testing.T) {
	meta := mediaCipher(t, []byte(fileMeta))
	encoded := mediaCipher(t, []byte("abc"))
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"short write", io.ErrShortWrite},
		{"disk error", errors.New("write failed")},
		{"writer error resembling rejected token", &youdu.Error{Code: 100002}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &messageProvider{}
			var requests atomic.Int32
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.Header().Set(fileHeader, meta)
				_, _ = io.WriteString(w, encoded)
			}), youdu.WithTokenProvider(provider))
			dst := &mediaWriter{err: tc.err}
			if tc.err == io.ErrShortWrite {
				dst.err = nil
				dst.short = true
			}
			info, err := client.Media.Download(t.Context(), mediaID, dst)
			require.ErrorIs(t, err, tc.err)
			assert.Nil(t, info)
			assert.Equal(t, 1, dst.calls)
			assert.False(t, dst.closed)
			assert.EqualValues(t, 1, requests.Load())
			assert.Zero(t, provider.invalidations.Load())
		})
	}
}

func testDownloadRetry(t *testing.T) {
	meta := mediaCipher(t, []byte(fileMeta))
	encoded := mediaCipher(t, []byte("abc"))
	provider := &messageProvider{}
	var requests atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		checkMediaToken(t, r, n)
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, mediaTokenError)
			return
		}
		w.Header().Set(fileHeader, meta)
		_, _ = io.WriteString(w, encoded)
	}), youdu.WithTokenProvider(provider))
	var dst mediaWriter
	info, err := client.Media.Download(t.Context(), mediaID, &dst)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, 1, dst.calls)
	assert.True(t, dst.String() == "abc")
	assert.EqualValues(t, 2, requests.Load())
	assert.EqualValues(t, 1, provider.invalidations.Load())
}

type cancelMediaReader struct {
	io.Reader
	cancel context.CancelFunc
}

func (r cancelMediaReader) Read(p []byte) (int, error) { r.cancel(); return r.Reader.Read(p) }

func testDownloadCancel(t *testing.T) {
	meta := mediaCipher(t, []byte(fileMeta))
	encoded := mediaCipher(t, []byte("abc"))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for _, tc := range []struct {
		name  string
		src   io.Reader
		cause error
	}{
		{"read failure", iotest.ErrReader(io.ErrUnexpectedEOF), io.ErrUnexpectedEOF},
		{"canceled", cancelMediaReader{iotest.DataErrReader(strings.NewReader(encoded)), cancel}, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &mediaBody{Reader: tc.src}
			client := downloadClient(t, []string{meta}, body)
			var dst mediaWriter
			info, err := client.Media.Download(ctx, mediaID, &dst)
			require.ErrorIs(t, err, tc.cause)
			assert.Nil(t, info)
			assert.Zero(t, dst.calls)
			assert.Equal(t, 1, body.closes)
		})
	}
}
