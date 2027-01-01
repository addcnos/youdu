package youdu_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

// Force both the payload and the ZIP directory lookup to cross disk chunks.
func largeDownloadZIP(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	require.NoError(t, zw.SetComment(strings.Repeat("x", 40<<10)))
	w, err := zw.CreateHeader(&zip.FileHeader{Name: chatPath, Method: zip.Store})
	require.NoError(t, err)
	_, err = io.WriteString(w, emptyChat+strings.Repeat(" ", 75<<10))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

type downloadEndpoint struct {
	name, header string
	call         func(*testing.T, context.Context, *youdu.Client, io.Writer) error
}

func (e downloadEndpoint) run(t *testing.T, ctx context.Context, src io.Reader, limit int64, dst io.Writer) error {
	t.Helper()
	body := &mediaBody{Reader: src}
	provider := &messageProvider{}
	var requests int
	transport := ssoTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.Body != nil {
			require.NoError(t, r.Body.Close())
		}
		h := make(http.Header)
		if e.header != "" {
			h.Set(fileHeader, e.header)
		}
		return &http.Response{StatusCode: http.StatusOK, Request: r, Header: h, Body: body}, nil
	})
	c, err := youdu.NewClient("https://example.invalid", 123, messageApp, messageKey(),
		youdu.WithTokenProvider(provider), youdu.WithFileLimit(limit),
		youdu.WithHTTPClient(&http.Client{Transport: transport}))
	require.NoError(t, err)
	err = e.call(t, ctx, c, dst)
	assert.Equal(t, 1, requests)
	assert.Equal(t, 1, body.closes)
	assert.Zero(t, provider.invalidations.Load())
	return err
}

type interruptedWriter struct {
	mediaWriter
	afterFirst func()
}

func (w *interruptedWriter) Write(p []byte) (int, error) {
	n, err := w.mediaWriter.Write(p)
	if w.calls == 1 {
		w.afterFirst()
	}
	return n, err
}

func TestDownloadStream(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
	data := largeDownloadZIP(t)
	size := int64(len(data))
	encoded := mediaCipher(t, data)
	media := downloadEndpoint{
		"media", mediaCipher(t, fmt.Appendf(nil, `{"name":"a","size":%d}`, size)),
		func(t *testing.T, ctx context.Context, c *youdu.Client, dst io.Writer) error {
			info, err := c.Media.Download(ctx, mediaID, dst)
			if err == nil {
				require.NotNil(t, info)
				assert.Equal(t, size, info.Size)
			} else {
				assert.Nil(t, info)
			}
			return err
		},
	}
	avatar := downloadEndpoint{
		"avatar", mediaCipher(t, fmt.Appendf(nil, `{"size":%d}`, size)),
		func(_ *testing.T, ctx context.Context, c *youdu.Client, dst io.Writer) error {
			return c.Users.Avatar(ctx, account, youdu.AvatarLarge, dst)
		},
	}
	menu := downloadEndpoint{"menu", "", func(_ *testing.T, ctx context.Context, c *youdu.Client, dst io.Writer) error {
		return c.Menus.Download(ctx, menuID, dst)
	}}

	for _, endpoint := range []downloadEndpoint{media, avatar, menu} {
		t.Run(endpoint.name, func(t *testing.T) {
			var dst mediaWriter
			src := iotest.DataErrReader(strings.NewReader(encoded))
			require.NoError(t, endpoint.run(t, t.Context(), src, size, &dst))
			assert.True(t, bytes.Equal(data, dst.Bytes()))
			assert.Greater(t, dst.calls, 1)
			assert.False(t, dst.closed)
			testStreamRejection(t, endpoint, encoded, size)
			testStreamWriteFailure(t, endpoint, encoded, size)
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
	t.Run("invalid ZIP after staging", func(t *testing.T) {
		invalid := bytes.Clone(data)
		pos := bytes.LastIndex(invalid, []byte("PK\x01\x02"))
		require.Positive(t, pos)
		invalid[pos] = 0
		var dst mediaWriter
		err := menu.run(t, t.Context(), strings.NewReader(mediaCipher(t, invalid)), size, &dst)
		require.Error(t, err)
		assert.Zero(t, dst.calls)
	})
	t.Run("temporary directory unavailable", func(t *testing.T) {
		for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
			t.Setenv(key, filepath.Join(dir, "missing"))
		}
		var dst mediaWriter
		err := media.run(t, t.Context(), strings.NewReader(encoded), size, &dst)
		require.ErrorIs(t, err, os.ErrNotExist)
		assert.Zero(t, dst.calls)
	})
}

func testStreamRejection(t *testing.T, endpoint downloadEndpoint, encoded string, size int64) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	const prefix = 64 << 10
	for _, tc := range []struct {
		name  string
		src   io.Reader
		limit int64
		cause error
	}{
		{"corrupt tail", strings.NewReader(encoded[:len(encoded)-4] + "!!!!"), size, nil},
		{"one byte over file limit", strings.NewReader(encoded), size - 1, nil},
		{"read error with final bytes", iotest.DataErrReader(io.MultiReader(strings.NewReader(encoded),
			iotest.ErrReader(io.ErrUnexpectedEOF))), size, io.ErrUnexpectedEOF},
		{"canceled after staging", io.MultiReader(strings.NewReader(encoded[:prefix]),
			cancelMediaReader{strings.NewReader(encoded[prefix:]), cancel}), size, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dst mediaWriter
			err := endpoint.run(t, ctx, tc.src, tc.limit, &dst)
			require.Error(t, err)
			if tc.cause != nil {
				assert.ErrorIs(t, err, tc.cause)
			}
			assert.Zero(t, dst.calls)
			assert.False(t, dst.closed)
		})
	}
}

func testStreamWriteFailure(t *testing.T, endpoint downloadEndpoint, encoded string, size int64) {
	t.Helper()
	for _, cause := range []error{io.ErrShortWrite, &youdu.Error{Code: 100002}, context.Canceled} {
		t.Run(cause.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			dst := &interruptedWriter{}
			dst.afterFirst = func() {
				switch cause {
				case io.ErrShortWrite:
					dst.short = true
				case context.Canceled:
					cancel()
				default:
					dst.err = cause
				}
			}
			err := endpoint.run(t, ctx, strings.NewReader(encoded), size, dst)
			require.ErrorIs(t, err, cause)
			if cause == context.Canceled {
				assert.Equal(t, 1, dst.calls)
			} else {
				assert.Equal(t, 2, dst.calls)
			}
			assert.False(t, dst.closed)
		})
	}
}

// Exclude the encrypted response fixture and any caller-owned output buffer.
func BenchmarkMediaDownload(b *testing.B) {
	for _, mib := range []int{1, 8, 32} {
		b.Run(fmt.Sprintf("%dMiB", mib), func(b *testing.B) {
			size := int64(mib << 20)
			codec, err := crypto.New(messageKey(), messageApp)
			require.NoError(b, err)
			meta, err := codec.Encrypt(fmt.Appendf(nil, `{"name":"report.pdf","size":%d}`, size))
			require.NoError(b, err)
			content, err := codec.Encrypt(make([]byte, size))
			require.NoError(b, err)
			transport := ssoTransport(func(req *http.Request) (*http.Response, error) {
				_ = req.Body.Close()
				return &http.Response{
					StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(strings.NewReader(content)),
					Header: http.Header{fileHeader: {meta}},
				}, nil
			})
			client, err := youdu.NewClient("https://example.invalid", 123, messageApp, messageKey(),
				youdu.WithTokenProvider(&messageProvider{}), youdu.WithHTTPClient(&http.Client{Transport: transport}))
			require.NoError(b, err)
			ctx := b.Context()
			b.ReportAllocs()
			b.SetBytes(size)
			for b.Loop() {
				info, err := client.Media.Download(ctx, mediaID, io.Discard)
				if err != nil || info == nil || info.Size != size {
					b.Fatalf("size or download error: %v", err)
				}
			}
		})
	}
}
