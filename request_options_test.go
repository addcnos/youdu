package youdu

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestOptionsBeforeUpload(t *testing.T) {
	var requests, tokens atomic.Int32
	token := issuedToken(t, 1)
	c := mockTokenClient(t, func(r *http.Request) string {
		requests.Add(1)
		if r.URL.Path == "/proxy/cgi/gettoken" {
			tokens.Add(1)
			return token
		}
		return okStatus
	})
	const size = 1 << 20
	src := bytes.NewReader(make([]byte, size))
	info, err := c.Media.Upload(t.Context(), FileUpload("report", src), WithRequestHeader("bad name", "value"))
	assert.Nil(t, info)
	assert.EqualError(t, err, "youdu: invalid request header")
	assert.Zero(t, size-src.Len(), "media bytes read")

	avatar := bytes.NewReader([]byte("avatar"))
	err = c.Users.SetAvatar(t.Context(), "123", AvatarUpload(avatar), WithUserAgent(" "))
	assert.EqualError(t, err, "youdu: empty User-Agent")
	assert.EqualValues(t, avatar.Size(), avatar.Len(), "avatar bytes remaining")
	assert.Zero(t, tokens.Load(), "token requests")
	assert.Zero(t, requests.Load(), "all HTTP requests")
}

func TestRequestOptionPreflight(t *testing.T) {
	var encoded, tokens, callbacks int
	provider := testProvider{token: func(context.Context, TokenKey) (string, error) {
		tokens++
		return retryToken, nil
	}}
	transport := &recordingTransport{}
	c := tokenClient(t, "https://youdu.invalid", WithTokenProvider(provider),
		WithHTTPClient(&http.Client{Transport: transport}))
	op := operation{
		method: http.MethodPost, path: "/test", accessToken: true,
		encode: func(*http.Request, any) error {
			encoded++
			return nil
		},
	}
	reject := RequestOptionFunc(func(*http.Request) error {
		callbacks++
		return errors.New("custom error")
	})
	host := WithRequestHeader("hOsT", "example.org/path")
	wrapped := struct{ RequestOption }{reject}
	for _, tc := range []struct {
		name string
		opts []RequestOption
		want string
	}{
		{"value", []RequestOption{WithRequestHeader("X-Test", "bad\r\nvalue")}, "invalid request header"},
		{"after custom", []RequestOption{reject, host}, "invalid Host header"},
		{"after wrapper", []RequestOption{wrapped, host}, "invalid Host header"},
		{"before custom", []RequestOption{WithUserAgent(" "), reject}, "empty User-Agent"},
		{"first invalid", []RequestOption{WithUserAgent("bad\nagent"), host}, "invalid User-Agent header"},
		{"nil option", []RequestOption{nil}, "nil request option"},
		{"nil function", []RequestOption{RequestOptionFunc(nil)}, "nil request option"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := c.do(t.Context(), op, nil, nil, tc.opts...)
			assert.EqualError(t, err, "youdu: "+tc.want)
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.ErrorIs(t, c.do(ctx, op, nil, nil, host), context.Canceled)
	_, err := c.Media.Upload(t.Context(), UploadMediaRequest{}, host)
	assert.EqualError(t, err, "youdu: invalid media type")
	assert.Zero(t, encoded)
	assert.Zero(t, tokens)
	assert.Zero(t, callbacks)
	assert.Zero(t, transport.calls)
}

func TestRequestOptionOrderOnRetry(t *testing.T) {
	var attempts, callbacks int
	reply := encryptedResult(t, `{"name":"report","size":1}`)
	transport := uploadTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		assert.Equal(t, "last", r.Header.Get("X-Test"))
		assert.Equal(t, "custom", r.UserAgent())
		if attempts == 1 {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     http.Header{"Retry-After": {"0"}},
				Body:       http.NoBody,
			}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	c := retryClient(t, "https://youdu.invalid", WithHTTPClient(&http.Client{Transport: transport}))
	edit := RequestOptionFunc(func(r *http.Request) error {
		callbacks++
		assert.Equal(t, "first", r.Header.Get("X-Test"))
		assert.Equal(t, "initial", r.UserAgent())
		assert.NotNil(t, r.Body)
		assert.Equal(t, retryToken, r.URL.Query().Get("accessToken"))
		r.Header.Set("User-Agent", "custom")
		r.Header.Set("X-Test", "middle")
		return nil
	})
	_, err := c.Media.Info(t.Context(), "report", WithUserAgent("initial"),
		WithRequestHeader("X-Test", "first"), edit, WithRequestHeader("X-Test", "last"))
	require.NoError(t, err)
	assert.Equal(t, 1, callbacks)
	assert.Equal(t, 2, attempts)
}
