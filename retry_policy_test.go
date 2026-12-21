package youdu

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const retryToken = "sample+&/ token"

type testEnvelope struct {
	Code    int    `json:"errcode"`
	Message string `json:"errmsg,omitempty"`
	Encrypt string `json:"encrypt,omitempty"`
}

func retryClient(t *testing.T, baseURL string, opts ...Option) *Client {
	t.Helper()
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	opts = append(opts, WithTokenProvider(testProvider{
		token: func(context.Context, TokenKey) (string, error) { return retryToken, nil },
	}))
	c, err := NewClient(baseURL, 123, "test-app", key, opts...)
	require.NoError(t, err)
	return c
}

func TestRetryPolicy(t *testing.T) {
	t.Run("public operations", func(t *testing.T) { testRetryOperations(t, false) })
	t.Run("public operations with custom client", func(t *testing.T) { testRetryOperations(t, true) })
	t.Run("lost delete response", testDeleteDisconnect)
	t.Run("eligibility and budget", testRetryBudget)
	t.Run("cancel during backoff", testRetryCancel)
	t.Run("body replay", testRetryBody)
	t.Run("transport error", testRetryTransport)
	t.Run("changed target", testRetryTarget)
	t.Run("redirect", testRetryRedirect)
	t.Run("redirect with body", testRetryRedirectBody)
	t.Run("cookie refresh", testRetryCookies)
	t.Run("nil policy", func(t *testing.T) {
		_, err := newConfig("https://youdu.invalid", 123, "test-app", []Option{WithRetryPolicy(nil)})
		require.Error(t, err)
	})
}

func testDeleteDisconnect(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts []Option
	}{
		{"default", nil},
		{"timeout", []Option{WithHTTPClient(&http.Client{Timeout: time.Second})}},
		{"transport", []Option{WithHTTPClient(&http.Client{Transport: &http.Transport{}}), WithoutRetries()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var deletes atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Empty(t, r.TransferEncoding)
				if r.URL.Path == "/cgi/dept/delete" && deletes.Add(1) == 1 {
					// The deletion succeeded, but the connection closed before the reply.
					panic(http.ErrAbortHandler)
				}
				assert.NoError(t, json.NewEncoder(w).Encode(testEnvelope{}))
			}))
			defer server.Close()
			c := retryClient(t, server.URL, tc.opts...)
			// Warm up the connection so net/http considers replaying an empty GET.
			require.NoError(t, c.Messages.SetBadge(t.Context(), BadgeRequest{Account: "alice"}))
			err := c.Departments.Delete(t.Context(), 22)
			assert.Error(t, err)
			assert.EqualValues(t, 1, deletes.Load())
		})
	}
}

func TestWithoutRetries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		options  []Option
		attempts int32
	}{
		{"disabled", []Option{WithoutRetries()}, 1},
		{"disable previous policy", []Option{WithRetryPolicy(alwaysRetry), WithoutRetries()}, 1},
		{"replace disabled policy", []Option{WithoutRetries(), WithRetryPolicy(alwaysRetry)}, 2},
		{"custom client", []Option{WithHTTPClient(&http.Client{}), WithoutRetries()}, 1},
		{"custom client last", []Option{WithoutRetries(), WithHTTPClient(&http.Client{})}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			t.Cleanup(server.Close)
			c := retryClient(t, server.URL, tc.options...)
			user, err := c.Users.Get(t.Context(), "alice")
			require.Error(t, err)
			assert.Nil(t, user)
			assert.Equal(t, tc.attempts, calls.Load())
		})
	}
}

func retryQuery() operation {
	return operation{
		method: http.MethodGet, path: "/cgi/user/get", replayable: true,
		encode: encodeQuery,
		decode: func(*http.Response, any) error { return nil },
	}
}

func testRetryBudget(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		policy       RetryPolicy
		customClient bool
		unsafe       bool
		retryAfter   []string
		want         int
	}{
		{name: "continuous failure", status: http.StatusServiceUnavailable, want: 2},
		{name: "rate limited", status: http.StatusTooManyRequests, want: 2},
		{name: "long delay", status: http.StatusServiceUnavailable, retryAfter: []string{"120"}, want: 1},
		{name: "overflow", status: http.StatusTooManyRequests, retryAfter: []string{"36028797018963968"}, want: 1},
		{name: "server delay", status: http.StatusBadGateway, retryAfter: []string{"2"}, want: 1},
		{
			name: "future date", status: http.StatusServiceUnavailable, want: 1,
			retryAfter: []string{"Fri, 31 Dec 9999 23:59:59 GMT"},
		},
		{name: "empty delay", status: http.StatusTooManyRequests, retryAfter: []string{""}, want: 1},
		{name: "conflicting delays", status: http.StatusTooManyRequests, retryAfter: []string{"0", "120"}, want: 1},
		{name: "unknown status", status: 600, want: 1},
		{name: "not implemented", status: http.StatusNotImplemented, want: 1},
		{name: "bad request", status: http.StatusBadRequest, want: 1},
		{name: "custom policy", status: http.StatusRequestTimeout, policy: alwaysRetry, want: 2},
		{name: "disabled", status: http.StatusServiceUnavailable, policy: neverRetry, want: 1},
		{name: "unknown GET", status: http.StatusServiceUnavailable, unsafe: true, policy: alwaysRetry, want: 1},
		{name: "injected", status: http.StatusServiceUnavailable, customClient: true, want: 2},
		{name: "injected opt in", status: http.StatusRequestTimeout, customClient: true, policy: alwaysRetry, want: 2},
		{name: "injected opt out", status: http.StatusServiceUnavailable, customClient: true, policy: neverRetry, want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				if tc.retryAfter == nil {
					w.Header().Set("Retry-After", "0")
				}
				for _, value := range tc.retryAfter {
					w.Header().Add("Retry-After", value)
				}
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			op := retryQuery()
			if tc.unsafe {
				op.path, op.replayable = "/cgi/unknown", false
			}
			var opts []Option
			var decisions int
			if tc.policy != nil {
				opts = append(opts, WithRetryPolicy(func(path string, attempt, status int, err error) bool {
					decisions++
					assert.Equal(t, op.path, path)
					assert.Equal(t, 1, attempt)
					assert.Equal(t, tc.status, status)
					assert.NoError(t, err)
					return tc.policy(path, attempt, status, err)
				}))
			}
			if tc.customClient {
				opts = append(opts, WithHTTPClient(server.Client()))
			}
			c := retryClient(t, server.URL+"/proxy", opts...)
			err := c.do(t.Context(), op, url.Values{"accessToken": {retryToken}}, nil)
			var apiErr *Error
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tc.status, apiErr.HTTPStatus)
			assert.EqualValues(t, tc.want, calls.Load())
			if tc.unsafe || tc.policy == nil {
				assert.Zero(t, decisions)
			} else {
				assert.Equal(t, 1, decisions)
			}
		})
	}
}

func alwaysRetry(string, int, int, error) bool { return true }
func neverRetry(string, int, int, error) bool  { return false }

func testRetryCookies(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			assert.Equal(t, "session=old", r.Header.Get("Cookie"))
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "new", Path: "/"})
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		assert.Equal(t, "session=new", r.Header.Get("Cookie"))
	}))
	defer server.Close()
	hc := server.Client()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	jar.SetCookies(u, []*http.Cookie{{Name: "session", Value: "old", Path: "/"}})
	hc.Jar = jar
	c := retryClient(t, server.URL, WithHTTPClient(hc))
	require.NoError(t, c.do(t.Context(), retryQuery(), url.Values{}, nil))
	assert.EqualValues(t, 2, calls.Load())
}

func testRetryRedirect(t *testing.T) {
	const reject = "reject"
	for _, mode := range []string{"follow", reject, "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			var queries, redirected atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == retryQuery().path {
					queries.Add(1)
					http.Redirect(w, r, "/other", http.StatusFound)
					return
				}
				redirected.Add(1)
				if mode == "disconnect" {
					panic(http.ErrAbortHandler)
				}
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			defer server.Close()
			hc := server.Client()
			if mode == reject {
				hc.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("redirect rejected") }
			}
			c := retryClient(t, server.URL, WithHTTPClient(hc), WithRetryPolicy(alwaysRetry))
			_, err := c.Users.Get(t.Context(), "alice")
			require.Error(t, err)
			assert.EqualValues(t, 1, queries.Load())
			if mode == reject {
				assert.Zero(t, redirected.Load())
			} else {
				assert.EqualValues(t, 1, redirected.Load())
			}
		})
	}
}

func testRetryRedirectBody(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		n, err := io.Copy(io.Discard, r.Body)
		assert.NoError(t, err)
		assert.Positive(t, n)
		if calls.Add(1) == 1 {
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
			return
		}
		assert.Equal(t, "/other", r.URL.Path)
		assert.NoError(t, json.NewEncoder(w).Encode(testEnvelope{}))
	}))
	defer server.Close()
	hc := server.Client()
	transport := hc.Transport
	c := retryClient(t, server.URL, WithHTTPClient(hc))
	require.NoError(t, c.Messages.SetBadge(t.Context(), BadgeRequest{Account: "alice"}))
	assert.EqualValues(t, 2, calls.Load())
	assert.Same(t, transport, hc.Transport)
}

func testRetryTarget(t *testing.T) {
	for _, mutate := range []RequestOption{
		RequestOptionFunc(func(r *http.Request) error { r.URL.Path = "/cgi/group/delete"; return nil }),
		WithRequestHeader("Host", "other.invalid"),
		RequestOptionFunc(func(r *http.Request) error { r.Method = http.MethodPost; return nil }),
	} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		c := retryClient(t, server.URL, WithRetryPolicy(alwaysRetry))
		err := c.do(t.Context(), retryQuery(), url.Values{}, nil, mutate)
		server.Close()
		require.Error(t, err)
		assert.EqualValues(t, 1, calls.Load())
	}
}

func testRetryCancel(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := retryClient(t, server.URL, WithRetryPolicy(func(string, int, int, error) bool {
		time.AfterFunc(10*time.Millisecond, cancel)
		return true
	}))
	err := c.do(ctx, retryQuery(), url.Values{}, nil)
	require.ErrorIs(t, err, context.Canceled)
	assert.EqualValues(t, 1, calls.Load())
}

func testRetryBody(t *testing.T) {
	body := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("sample")), nil }
	rewindErr := errors.New("cannot rewind")
	for _, tc := range []struct {
		name    string
		getBody func() (io.ReadCloser, error)
		want    int
	}{
		{"rewindable", body, 2},
		{"stream", nil, 1},
		{"rewind error", func() (io.ReadCloser, error) { return nil, rewindErr }, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				assert.True(t, string(data) == "sample")
				if calls.Add(1) == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			}))
			defer server.Close()
			c := retryClient(t, server.URL)
			op := retryQuery()
			op.method, op.path = http.MethodPost, "/cgi/media/search"
			op.encode = func(req *http.Request, _ any) error {
				req.Body, _ = body()
				req.GetBody = tc.getBody
				return nil
			}
			err := c.do(t.Context(), op, nil, nil)
			assert.EqualValues(t, tc.want, calls.Load())
			switch {
			case tc.want == 2:
				require.NoError(t, err)
			case tc.getBody == nil:
				var apiErr *Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, http.StatusServiceUnavailable, apiErr.HTTPStatus)
			default:
				require.ErrorIs(t, err, rewindErr)
			}
		})
	}
}

func testRetryTransport(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			panic(http.ErrAbortHandler)
		}
	}))
	defer server.Close()
	var decisions int
	c := retryClient(t, server.URL, WithRetryPolicy(func(_ string, _, status int, err error) bool {
		decisions++
		assert.Zero(t, status)
		require.Error(t, err)
		assert.False(t, strings.Contains(err.Error(), "accessToken"))
		return true
	}))
	err := c.do(t.Context(), retryQuery(), url.Values{"accessToken": {retryToken}}, nil)
	require.NoError(t, err)
	assert.EqualValues(t, 2, calls.Load())
	assert.Equal(t, 1, decisions)
}

func TestDefaultTransportRetry(t *testing.T) {
	for _, tc := range []struct {
		cause error
		retry bool
	}{
		{io.ErrUnexpectedEOF, true},
		{&tls.CertificateVerificationError{Err: errors.New("untrusted certificate")}, false},
		{errors.New("certificate is not trusted"), false},
		{errors.New("net/http: invalid header field value"), false},
		{errors.New("unsupported protocol scheme"), false},
	} {
		err := &url.Error{Op: "Get", URL: "https://example.org/users", Err: tc.cause}
		assert.Equal(t, tc.retry, retryTransportError(err), tc.cause.Error())
	}
}

func testRetryOperations(t *testing.T, customClient bool) {
	var queries, deletes, sends atomic.Int32
	ciphertext, err := retryClient(t, "https://youdu.invalid").codec.Encrypt([]byte(`{"userId":"alice"}`))
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /proxy/cgi/user/get", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "alice", r.URL.Query().Get("userId"))
		if queries.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(testEnvelope{Encrypt: ciphertext}))
	})
	mux.HandleFunc("GET /proxy/cgi/dept/delete", func(w http.ResponseWriter, _ *http.Request) {
		if deletes.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(testEnvelope{}))
	})
	mux.HandleFunc("POST /proxy/cgi/msg/send", func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		assert.NoError(t, err)
		assert.Positive(t, n)
		if sends.Add(1) == 1 {
			panic(http.ErrAbortHandler) // Delivery succeeded but the response was lost.
		}
		assert.NoError(t, json.NewEncoder(w).Encode(testEnvelope{}))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	var opts []Option
	if customClient {
		opts = []Option{WithHTTPClient(server.Client()), WithRetryPolicy(alwaysRetry)}
	}
	c := retryClient(t, server.URL+"/proxy/", opts...)

	user, err := c.Users.Get(t.Context(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "alice", user.ID)
	err = c.Departments.Delete(t.Context(), 12)
	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.HTTPStatus)
	err = c.Messages.Send(t.Context(), ToUser("alice"), Text("hello"))
	assert.Error(t, err)
	assert.EqualValues(t, 2, queries.Load())
	assert.EqualValues(t, 1, deletes.Load())
	assert.EqualValues(t, 1, sends.Load())
}
