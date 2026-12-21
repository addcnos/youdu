package youdu_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	identifyToken = "sample+&/ token"
	identifyOK    = `{"status":{"code":0},"userInfo":{"account":"alice","chsName":"张三","gender":1,` +
		`"mobile":"123","phone":"456","email":"alice@example.com"}}`
)

func newSSOClient(t *testing.T, baseURL string, opts ...youdu.Option) *youdu.Client {
	t.Helper()
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	c, err := youdu.NewClient(baseURL, 123, "test-app", key, opts...)
	require.NoError(t, err)
	return c
}

type ssoTransport func(*http.Request) (*http.Response, error)

func (f ssoTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

type stubSSO struct{}

func (stubSSO) Identify(context.Context, string, ...youdu.RequestOption) (*youdu.Identity, error) {
	return &youdu.Identity{Account: "stub"}, nil
}

func TestIdentify(t *testing.T) {
	t.Run("external service implementation", func(t *testing.T) {
		client := &youdu.Client{SSO: stubSSO{}}
		id, err := client.SSO.Identify(t.Context(), identifyToken)
		require.NoError(t, err)
		assert.Equal(t, "stub", id.Account)
	})

	t.Run("identity and isolated headers", func(t *testing.T) {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := calls.Add(1)
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/proxy/a%2Fb/cgi/identify", r.URL.EscapedPath())
			assert.True(t, r.URL.RawQuery == "token="+url.QueryEscape(identifyToken), "unexpected query")
			assert.Empty(t, r.Header.Get("Authorization"))
			assert.Zero(t, r.ContentLength)
			if n == 1 {
				assert.Equal(t, "login.example.org:9443", r.Host)
				assert.Equal(t, "first", r.Header.Get("X-Trace"))
				assert.Equal(t, "override", r.UserAgent())
			} else {
				assert.NotEqual(t, "login.example.org:9443", r.Host)
				assert.Empty(t, r.Header.Get("X-Trace"))
				assert.Equal(t, "client-default", r.UserAgent())
			}
			_, err := io.WriteString(w, identifyOK)
			assert.NoError(t, err)
		}))
		defer server.Close()

		agent := youdu.WithUserAgent("client-default")
		c := newSSOClient(t, server.URL+"/proxy/a%2Fb/", agent)
		opts := []youdu.RequestOption{
			youdu.WithRequestHeader("Host", "first.example.org"),
			youdu.WithRequestHeader("hOsT", "login.example.org:9443"),
			youdu.WithRequestHeader("X-Trace", "first"),
			agent,
			youdu.WithUserAgent("override"),
		}
		for range 2 {
			id, err := c.SSO.Identify(t.Context(), identifyToken, opts...)
			require.NoError(t, err)
			assert.Equal(t, &youdu.Identity{
				Account: "alice", Name: "张三", Gender: 1,
				Mobile: "123", Phone: "456", Email: "alice@example.com",
			}, id)
			opts = nil
		}
		assert.EqualValues(t, 2, calls.Load())
	})

	t.Run("invalid token", func(t *testing.T) {
		c, body := ssoResponse(t, http.StatusOK,
			`{"status":{"code":10,"message":"invalid token"},"userInfo":{"account":"ignored"}}`)
		id, err := c.SSO.Identify(t.Context(), identifyToken)
		assert.Nil(t, id)
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, 10, apiErr.Code)
		assert.Equal(t, "invalid token", apiErr.Message)
		assert.Equal(t, http.StatusOK, apiErr.HTTPStatus)
		assert.True(t, body.closed)
	})

	t.Run("default client retains HTTP status", func(t *testing.T) {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, err := io.WriteString(w, identifyOK)
			assert.NoError(t, err)
		}))
		defer server.Close()
		c := newSSOClient(t, server.URL)
		id, err := c.SSO.Identify(t.Context(), identifyToken)
		assert.Nil(t, id)
		assert.EqualValues(t, 1, calls.Load())
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusServiceUnavailable, apiErr.HTTPStatus)
		assert.Contains(t, err.Error(), "503")
	})

	t.Run("redirect does not forward credentials", func(t *testing.T) {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				http.Redirect(w, r, "/unexpected", http.StatusFound)
				return
			}
			w.WriteHeader(http.StatusForbidden)
		}))
		defer server.Close()
		c := newSSOClient(t, server.URL)
		id, err := c.SSO.Identify(t.Context(), identifyToken)
		assert.Nil(t, id)
		assert.EqualValues(t, 1, calls.Load())
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusFound, apiErr.HTTPStatus)
	})

	t.Run("in flight cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			cancel()
			<-r.Context().Done()
		}))
		defer server.Close()
		c := newSSOClient(t, server.URL)
		id, err := c.SSO.Identify(ctx, identifyToken)
		assert.Nil(t, id)
		require.ErrorIs(t, err, context.Canceled)
		checkErrorChain(t, err)
	})

	t.Run("disconnect after delivery", testIdentifyDisconnect)
	t.Run("URL changed by option", testIdentifyOptionURL)
	t.Run("close response body", testIdentifyResponses)
	t.Run("request errors", testIdentifyRequestErrors)
}

func testIdentifyDisconnect(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.TransferEncoding)
		if calls.Add(1) == 2 {
			// The server has received the token but closes the reused connection
			// before writing a response.
			panic(http.ErrAbortHandler)
		}
		_, err := io.WriteString(w, identifyOK)
		assert.NoError(t, err)
	}))
	defer server.Close()
	c := newSSOClient(t, server.URL)
	_, err := c.SSO.Identify(t.Context(), "warmup")
	require.NoError(t, err)
	id, err := c.SSO.Identify(t.Context(), identifyToken)
	assert.EqualValues(t, 2, calls.Load())
	assert.Nil(t, id)
	require.Error(t, err)
	checkErrorChain(t, err)
}

func ssoResponse(t *testing.T, status int, payload string) (*youdu.Client, *trackedBody) {
	t.Helper()
	body := &trackedBody{Reader: strings.NewReader(payload)}
	hc := &http.Client{Transport: ssoTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: body}, nil
	})}
	return newSSOClient(t, "https://youdu.invalid", youdu.WithHTTPClient(hc)), body
}

func testIdentifyOptionURL(t *testing.T) {
	c := newSSOClient(t, "https://youdu.invalid")
	_, err := c.SSO.Identify(t.Context(), identifyToken, youdu.RequestOptionFunc(func(req *http.Request) error {
		original := req.URL.String()
		req.URL.RawQuery = ""
		return fmt.Errorf("rejected %s", original)
	}))
	require.Error(t, err)
	checkErrorChain(t, err)

	parseErr := errors.New("invalid URL")
	_, err = c.SSO.Identify(t.Context(), identifyToken, youdu.RequestOptionFunc(func(req *http.Request) error {
		req.URL = nil
		return parseErr
	}))
	require.ErrorIs(t, err, parseErr)
	checkErrorChain(t, err)
}

func testIdentifyResponses(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		payload string
	}{
		{"success", http.StatusOK, identifyOK},
		{"http failure", http.StatusServiceUnavailable, identifyToken},
		{"invalid JSON", http.StatusOK, `{"status":`},
		{"trailing data", http.StatusOK, identifyOK + " {}"},
		{"oversized", http.StatusOK, identifyOK + strings.Repeat(" ", 1<<20)},
		{"missing status", http.StatusOK, `{"userInfo":{"account":"alice"}}`},
		{"missing code", http.StatusOK, `{"status":{},"userInfo":{"account":"alice"}}`},
		{"missing identity", http.StatusOK, `{"status":{"code":0}}`},
		{"missing account", http.StatusOK, `{"status":{"code":0},"userInfo":{}}`},
		{"duplicate status", http.StatusOK, `{"status":{"code":0},"status":null,"userInfo":{"account":"a"}}`},
		{"conflicting codes", http.StatusOK, `{"status":{"code":10,"Code":0},"userInfo":{"account":"a"}}`},
		{"duplicate code", http.StatusOK, `{"status":{"code":10,"code":0},"userInfo":{"account":"a"}}`},
		{"noncanonical code", http.StatusOK, `{"status":{"Code":0},"userInfo":{"account":"a"}}`},
		{"duplicate user", http.StatusOK, `{"status":{"code":0},"userInfo":null,"userInfo":{"account":"a"}}`},
		{"duplicate account", http.StatusOK, `{"status":{"code":0},"userInfo":{"account":"a","account":null}}`},
		{"unpaired surrogate", http.StatusOK, `{"status":{"code":0},"userInfo":{"account":"\ud834"}}`},
		{"invalid UTF-8", http.StatusOK, `{"status":{"code":0},"userInfo":{"account":"` + "\xff" + `"}}`},
		{"echoed token", http.StatusOK, `{"status":{"code":10,"message":"` + identifyToken + `"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, body := ssoResponse(t, tc.status, tc.payload)
			id, err := c.SSO.Identify(t.Context(), identifyToken)
			assert.True(t, body.closed)
			if tc.name == "success" {
				require.NoError(t, err)
				assert.NotNil(t, id)
				return
			}
			require.Error(t, err)
			assert.Nil(t, id)
			checkRedacted(t, err.Error())
			if apiErr, ok := errors.AsType[*youdu.Error](err); ok {
				checkRedacted(t, apiErr.Message)
				assert.Equal(t, tc.status, apiErr.HTTPStatus)
			}
		})
	}
}

func checkRedacted(t *testing.T, message string) {
	t.Helper()
	for _, value := range []string{identifyToken, url.QueryEscape(identifyToken)} {
		assert.False(t, strings.Contains(message, value), "error exposes identity token")
	}
}

func checkErrorChain(t *testing.T, err error) {
	t.Helper()
	for ; err != nil; err = errors.Unwrap(err) {
		checkRedacted(t, err.Error())
		if e, ok := err.(*url.Error); ok {
			checkRedacted(t, e.URL)
		}
	}
}

func testIdentifyRequestErrors(t *testing.T) {
	const baseURL = "https://youdu.invalid"
	sentinel := errors.New("transport failed")
	var calls int
	hc := &http.Client{Transport: ssoTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		return nil, fmt.Errorf("request to %s failed: %w", req.URL, sentinel)
	})}
	c := newSSOClient(t, baseURL, youdu.WithHTTPClient(hc))
	_, err := c.SSO.Identify(t.Context(), " ")
	require.Error(t, err)
	_, err = c.SSO.Identify(t.Context(), identifyToken, nil)
	require.Error(t, err)
	_, err = c.SSO.Identify(t.Context(), identifyToken, youdu.WithRequestHeader("X-Trace", "bad\r\nvalue"))
	require.Error(t, err)
	_, err = c.SSO.Identify(t.Context(), identifyToken, youdu.WithRequestHeader("bad header", "value"))
	require.Error(t, err)
	for _, host := range []string{"", "bad host", "user@example.org", "example.org/path", "example.org:65536"} {
		_, err = c.SSO.Identify(t.Context(), identifyToken, youdu.WithRequestHeader("Host", host))
		require.Error(t, err)
	}
	for _, opt := range []youdu.RequestOption{
		youdu.RequestOptionFunc(nil),
		youdu.WithUserAgent(" "),
		youdu.WithUserAgent("bad\r\nvalue"),
	} {
		_, err = c.SSO.Identify(t.Context(), identifyToken, opt, youdu.WithUserAgent("valid"))
		require.Error(t, err)
	}
	reject := youdu.RequestOptionFunc(func(*http.Request) error { return sentinel })
	_, err = c.SSO.Identify(t.Context(), identifyToken, reject)
	require.ErrorIs(t, err, sentinel)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = c.SSO.Identify(ctx, identifyToken)
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, calls)

	id, err := c.SSO.Identify(t.Context(), identifyToken)
	require.ErrorIs(t, err, sentinel)
	assert.Nil(t, id)
	assert.Equal(t, 1, calls)
	checkErrorChain(t, err)
	var requestErr *url.Error
	require.ErrorAs(t, err, &requestErr)
	checkRedacted(t, requestErr.Error())
	checkRedacted(t, requestErr.URL)
}
