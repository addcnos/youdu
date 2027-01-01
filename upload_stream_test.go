package youdu

import (
	"bytes"
	"context"
	"errors"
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

	"github.com/addcnos/youdu/v3/internal/crypto"
)

type uploadTransport func(*http.Request) (*http.Response, error)

func (f uploadTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close() //nolint:errcheck // The transport only consumes the body.
	return f(r)
}

func uploadTempDir(t *testing.T, dir string) {
	t.Helper()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
}

func TestUploadPreflight(t *testing.T) {
	const limit = 128 << 10
	src := bytes.NewReader(make([]byte, limit+20))
	failure := errors.New("input failed")
	provider := testProvider{token: func(context.Context, TokenKey) (string, error) {
		t.Fatal("invalid upload reached authorization")
		return "", failure
	}}
	c := tokenClient(t, "https://youdu.invalid", WithTokenProvider(provider), WithFileLimit(limit))
	for _, size := range []int64{-1, limit - 1} {
		remaining := src.Len()
		info, err := c.Media.Upload(t.Context(), FileUpload("report", src).WithSize(size))
		require.Error(t, err)
		assert.Nil(t, info)
		want := limit + 1
		if size >= 0 {
			want = int(size) + 1
		}
		assert.Equal(t, want, remaining-src.Len())
		_, err = src.Seek(0, io.SeekStart)
		require.NoError(t, err)
	}
	partial := make([]byte, limit/2)
	broken := io.MultiReader(bytes.NewReader(partial), iotest.ErrReader(failure))
	_, err := c.Media.Upload(t.Context(), FileUpload("report", broken))
	require.ErrorIs(t, err, failure)
	err = c.Users.SetAvatar(t.Context(), "123", AvatarUpload(bytes.NewReader(partial)).WithSize(limit))
	require.ErrorContains(t, err, "size mismatch")

	uploadTempDir(t, filepath.Join(t.TempDir(), "missing"))
	_, err = c.Media.Upload(t.Context(), FileUpload("report", bytes.NewReader(partial)))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestUploadEarlyExit(t *testing.T) {
	dir := t.TempDir()
	uploadTempDir(t, dir)
	failure := errors.New("stopped")
	for _, tc := range []struct {
		name                string
		tokenErr, optionErr error
		calls               int
		want                error
	}{
		{"token lookup", failure, nil, 0, failure},
		{"request option", nil, failure, 0, failure},
		{"early transport failure", nil, nil, 1, failure},
		{"cancellation during send", nil, nil, 1, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			provider := testProvider{token: func(context.Context, TokenKey) (string, error) {
				return "placeholder", tc.tokenErr
			}}
			var body io.ReadCloser
			opt := RequestOptionFunc(func(r *http.Request) error {
				body = r.Body
				if tc.optionErr != nil {
					r.Body = http.NoBody
				}
				return tc.optionErr
			})
			var calls int
			transport := uploadTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				_, err := io.CopyN(io.Discard, r.Body, 4096)
				require.NoError(t, err)
				if tc.want == context.Canceled {
					cancel()
					_, err = io.Copy(io.Discard, r.Body)
					assert.ErrorIs(t, err, context.Canceled)
					return nil, err
				}
				return nil, failure
			})
			c := tokenClient(t, "https://youdu.invalid", WithTokenProvider(provider),
				WithHTTPClient(&http.Client{Transport: transport}))
			req := FileUpload("report", bytes.NewReader(make([]byte, 256<<10)))
			info, err := c.Media.Upload(ctx, req, opt)
			require.Nil(t, info)
			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.calls, calls)
			if body != nil {
				_, err = io.Copy(io.Discard, body)
				assert.Error(t, err, "temporary file still readable after return")
			}
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}

// Measure the SDK, excluding the input allocation and server-side decoding.
func BenchmarkMediaUpload(b *testing.B) {
	codec, err := crypto.New(tokenTestKey, testAppID)
	if err != nil {
		b.Fatal(err)
	}
	msg, err := codec.Encrypt([]byte(`{"mediaId":"media-1"}`))
	if err != nil {
		b.Fatal(err)
	}
	response := fmt.Sprintf(`{"errcode":0,"encrypt":%q}`, msg)
	provider := testProvider{token: func(context.Context, TokenKey) (string, error) { return "placeholder", nil }}
	transport := uploadTransport(func(r *http.Request) (*http.Response, error) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	c, err := NewClient("https://youdu.invalid", 123, testAppID, tokenTestKey,
		WithTokenProvider(provider), WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		b.Fatal(err)
	}
	for _, mb := range []int{1, 8, 32} {
		b.Run(fmt.Sprintf("%dMiB", mb), func(b *testing.B) {
			data := make([]byte, mb<<20)
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				req := FileUpload("fixture.bin", bytes.NewReader(data)).WithSize(int64(len(data)))
				if _, err := c.Media.Upload(b.Context(), req); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
