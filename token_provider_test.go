package youdu

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/internal/crypto"
	"github.com/addcnos/youdu/v3/internal/protocol"
)

const testAppID = "test-app"

var tokenTestKey = base64.StdEncoding.EncodeToString(make([]byte, 32))

func tokenClient(t *testing.T, base string, opts ...Option) *Client {
	t.Helper()
	c, err := NewClient(base+"/proxy/", 123, testAppID, tokenTestKey, opts...)
	require.NoError(t, err)
	return c
}

func encryptedResult(t *testing.T, data string) string {
	t.Helper()
	codec, err := crypto.New(tokenTestKey, testAppID)
	assert.NoError(t, err)
	encrypted, err := codec.Encrypt([]byte(data))
	assert.NoError(t, err)
	return fmt.Sprintf(`{"errcode":0,"errmsg":"ok","encrypt":%q}`, encrypted)
}

func issuedToken(t *testing.T, seq int32) string {
	return encryptedResult(t, fmt.Sprintf(`{"accessToken":"sample+&/ %d","expireIn":2}`, seq))
}

type tokenTransport func(*http.Request) string

func (f tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close() //nolint:errcheck // In-memory request.
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(f(r)))}, nil
}

func mockTokenClient(t *testing.T, fn tokenTransport) *Client {
	t.Helper()
	return tokenClient(t, "https://youdu.invalid", WithHTTPClient(&http.Client{Transport: fn}))
}

func TestTokenProvider(t *testing.T) {
	t.Run("redirect", testTokenRedirect)
	t.Run("refresh during retry", testTokenRecheck)
	t.Run("write status", testTokenStatus)
	t.Run("standard operations", testTokenStandard)
	t.Run("write", testTokenWrite)
	t.Run("query", testTokenRetry)
	t.Run("late invalidation", testTokenLateResponse)
	t.Run("cancel waiters", func(t *testing.T) { synctest.Test(t, testTokenCancellation) })
	t.Run("cancel last waiter", func(t *testing.T) { synctest.Test(t, testTokenAbandoned) })
	t.Run("continuous waiters", func(t *testing.T) { synctest.Test(t, testTokenContinuousWaiters) })
	t.Run("late refresh", func(t *testing.T) { synctest.Test(t, testTokenLateRefresh) })
	t.Run("recovery", testTokenRecovery)
	t.Run("custom provider", testCustomToken)
	t.Run("concurrent fetch and short TTL", func(t *testing.T) { synctest.Test(t, testTokenConcurrency) })
}

func testTokenConcurrency(t *testing.T) {
	var fetches atomic.Int32
	codec, err := crypto.New(tokenTestKey, testAppID)
	require.NoError(t, err)
	c := mockTokenClient(t, func(r *http.Request) string {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/proxy/cgi/gettoken", r.URL.Path)
		assert.True(t, r.URL.RawQuery == "")
		var body protocol.Request
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, 123, body.Buin)
		assert.Equal(t, testAppID, body.AppID)
		plain, err := codec.Decrypt(body.Encrypt)
		assert.NoError(t, err)
		assert.True(t, string(plain) == strconv.FormatInt(time.Now().Unix(), 10))
		n := fetches.Add(1)
		time.Sleep(time.Millisecond) // Allow all callers to reach the pending request.
		return issuedToken(t, n)
	})
	for round := int32(1); round <= 2; round++ {
		const callers = 32
		start := make(chan struct{})
		results := make(chan string, callers)
		var wg sync.WaitGroup
		for range callers {
			wg.Go(func() {
				<-start
				value, err := c.accessToken(context.Background())
				assert.NoError(t, err)
				results <- value
			})
		}
		close(start)
		wg.Wait()
		close(results)
		unique := make(map[string]bool)
		for token := range results {
			unique[token] = true
		}
		assert.Equal(t, round, fetches.Load())
		assert.Equal(t, 1, len(unique))
		time.Sleep(time.Second)
		value, err := c.accessToken(t.Context())
		require.NoError(t, err)
		assert.True(t, unique[value])
		assert.Equal(t, round, fetches.Load())
		time.Sleep(time.Second)
	}
}

func testTokenCancellation(t *testing.T) {
	release := make(chan struct{})
	var fetches atomic.Int32
	c := mockTokenClient(t, func(r *http.Request) string {
		n := fetches.Add(1)
		select {
		case <-release:
		case <-r.Context().Done():
			return "{}"
		}
		return issuedToken(t, n)
	})
	call := func(ctx context.Context) <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := c.accessToken(ctx)
			done <- err
		}()
		synctest.Wait()
		return done
	}
	first, cancelFirst := context.WithCancel(t.Context())
	second, cancelSecond := context.WithCancel(t.Context())
	a := call(first)
	b := call(second)
	last := call(t.Context())
	cancelSecond()
	assert.ErrorIs(t, <-b, context.Canceled)
	cancelFirst()
	assert.ErrorIs(t, <-a, context.Canceled)
	close(release)
	require.NoError(t, <-last)
	assert.EqualValues(t, 1, fetches.Load())
	_, err := c.accessToken(first)
	assert.ErrorIs(t, err, context.Canceled)
}

func testTokenAbandoned(t *testing.T) {
	var fetches atomic.Int32
	stopped := make(chan struct{})
	c := mockTokenClient(t, func(r *http.Request) string {
		n := fetches.Add(1)
		if n == 1 {
			<-r.Context().Done()
			close(stopped)
		}
		return issuedToken(t, n)
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := c.accessToken(ctx)
		done <- err
	}()
	synctest.Wait()
	cancel()
	assert.ErrorIs(t, <-done, context.Canceled)
	synctest.Wait()
	select {
	case <-stopped:
	default:
		t.Fatal("unused refresh still running")
	}
	_, err := c.accessToken(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 2, fetches.Load())
}

func testTokenContinuousWaiters(t *testing.T) {
	var fetches, requests atomic.Int32
	token := encryptedResult(t, `{"accessToken":"current","expireIn":60}`)
	user := encryptedResult(t, `{"userId":"alice"}`)
	c := mockTokenClient(t, func(r *http.Request) string {
		if strings.HasSuffix(r.URL.Path, "/gettoken") {
			if fetches.Add(1) == 1 {
				<-r.Context().Done()
				return "{}"
			}
			return token
		}
		requests.Add(1)
		return user
	})

	// A new waiter joins before the previous one leaves. The refresh must
	// still expire at five seconds, even without a gap in traffic.
	var results [20]error
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			_, results[i] = c.Users.Get(ctx, "alice")
		})
		synctest.Wait()
		time.Sleep(500 * time.Millisecond)
	}
	wg.Wait()
	for _, err := range results[:10] {
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	}
	for _, err := range results[10:] {
		require.NoError(t, err)
	}
	assert.EqualValues(t, 2, fetches.Load())
	assert.EqualValues(t, 10, requests.Load())
}

func testTokenLateRefresh(t *testing.T) {
	var fetches, writes atomic.Int32
	c := mockTokenClient(t, func(r *http.Request) string {
		if !strings.HasSuffix(r.URL.Path, "/gettoken") {
			writes.Add(1)
			return okStatus
		}
		if fetches.Add(1) == 1 {
			// A custom transport can ignore cancellation and return a valid token late.
			time.Sleep(6 * time.Second)
			assert.ErrorIs(t, r.Context().Err(), context.DeadlineExceeded)
			return encryptedResult(t, `{"accessToken":"old","expireIn":60}`)
		}
		return encryptedResult(t, `{"accessToken":"replacement","expireIn":60}`)
	})

	start := time.Now()
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- c.Messages.Send(t.Context(), ToUser("alice"), Text("hello")) }()
		synctest.Wait()
	}
	for range 2 {
		assert.ErrorIs(t, <-done, context.DeadlineExceeded)
	}
	assert.Equal(t, 5*time.Second, time.Since(start))
	assert.EqualValues(t, 1, fetches.Load())

	replacement, err := c.accessToken(t.Context())
	require.NoError(t, err)
	assert.True(t, replacement == "replacement")
	time.Sleep(time.Second)
	synctest.Wait()
	cached, err := c.accessToken(t.Context())
	require.NoError(t, err)
	assert.True(t, cached == replacement)
	assert.EqualValues(t, 2, fetches.Load())
	assert.Zero(t, writes.Load())
}

func testTokenRecovery(t *testing.T) {
	for _, tc := range []struct{ name, response string }{
		{"provider failure", `{"errcode":100002,"encrypt":false}`},
		{"missing code", `{}`},
		{"missing data", `{"errcode":0}`},
		{"bad ciphertext", `{"errcode":0,"encrypt":"invalid"}`},
		{"conflicting tokens", encryptedResult(t, `{"accessToken":"first","AccessToken":"second","expireIn":20}`)},
		{"conflicting TTL", encryptedResult(t, `{"accessToken":"x","expireIn":0,"expireIn":20}`)},
		{"missing token", encryptedResult(t, `{"expireIn":7200}`)},
		{"empty token", encryptedResult(t, `{"accessToken":" ","expireIn":7200}`)},
		{"zero lifetime", encryptedResult(t, `{"accessToken":"x","expireIn":0}`)},
		{"overflow", encryptedResult(t, `{"accessToken":"x","expireIn":9223372037}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fetches atomic.Int32
			c := mockTokenClient(t, func(*http.Request) string {
				n := fetches.Add(1)
				if n == 1 {
					return tc.response
				}
				return issuedToken(t, n)
			})
			value, err := c.accessToken(t.Context())
			require.Error(t, err)
			assert.True(t, value == "")
			if tc.name == "provider failure" {
				var apiErr *Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, 100002, apiErr.Code)
			}
			_, err = c.accessToken(t.Context())
			require.NoError(t, err)
			assert.EqualValues(t, 2, fetches.Load())
		})
	}
}

type testProvider struct {
	token      func(context.Context, TokenKey) (string, error)
	invalidate func(TokenKey, string)
}

func (p testProvider) Token(ctx context.Context, k TokenKey) (string, error) { return p.token(ctx, k) }
func (p testProvider) Invalidate(k TokenKey, v string)                       { p.invalidate(k, v) }

func testCustomToken(t *testing.T) {
	_, err := newConfig("https://example.invalid", 123, testAppID, []Option{WithTokenProvider(nil)})
	require.Error(t, err)
	var got []TokenKey
	p := testProvider{token: func(_ context.Context, k TokenKey) (string, error) {
		got = append(got, k)
		return "provided", nil
	}}
	const proxyURL = "https://example.invalid/proxy"
	keys := []TokenKey{
		{proxyURL, 123, testAppID},
		{"https://other.invalid/proxy", 123, testAppID},
		{proxyURL, 456, testAppID},
		{proxyURL, 123, "second"},
	}
	for _, key := range keys {
		c, err := NewClient(key.BaseURL+"/", key.Buin, key.AppID, tokenTestKey, WithTokenProvider(p))
		require.NoError(t, err)
		for range 2 {
			value, err := c.accessToken(t.Context())
			require.NoError(t, err)
			assert.True(t, value == "provided")
		}
	}
	require.Len(t, got, len(keys)*2)
	for i, k := range got {
		assert.Equal(t, keys[i/2], k)
	}
}

const (
	tokenError   = `{"errcode":100002,"errmsg":"expired","encrypt":false}`
	tokenMissing = `{"errcode":100001,"errmsg":"invalid"}`
	okStatus     = `{"errcode":0,"errmsg":"ok"}`
)

func testTokenWrite(t *testing.T) {
	var fetches, writes atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /proxy/cgi/gettoken", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		_, _ = io.WriteString(w, issuedToken(t, fetches.Add(1)))
	})
	mux.HandleFunc("POST /proxy/cgi/msg/send", func(w http.ResponseWriter, r *http.Request) {
		n := writes.Add(1)
		value := r.URL.Query().Get("accessToken")
		assert.True(t, value == fmt.Sprintf("sample+&/ %d", n))
		if n == 1 {
			_ = json.NewEncoder(w).Encode(testEnvelope{Code: 100001, Message: value})
			return
		}
		_, _ = io.WriteString(w, okStatus)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := tokenClient(t, server.URL, WithRetryPolicy(func(string, int, int, error) bool { return true }))
	to, msg := ToUser("alice"), Text("hello")
	err := c.Messages.Send(t.Context(), to, msg)
	requireTokenCode(t, err, 100001)
	assert.EqualValues(t, 1, fetches.Load())
	assert.EqualValues(t, 1, writes.Load())
	err = c.Messages.Send(t.Context(), to, msg)
	require.NoError(t, err)
	assert.EqualValues(t, 2, fetches.Load())
	assert.EqualValues(t, 2, writes.Load())
}

func requireTokenCode(t *testing.T, err error, code int) {
	t.Helper()
	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, code, apiErr.Code)
	assert.Equal(t, http.StatusOK, apiErr.HTTPStatus)
	assert.False(t, strings.Contains(err.Error(), "sample"))
}

func testTokenRetry(t *testing.T) {
	const (
		unavailable = "503"
		disabled    = "disabled"
		customHTTP  = "custom HTTP"
		failure     = "refresh failed"
	)
	for _, tc := range []struct {
		name, first, second          string
		tokens, calls, invalidations int
	}{
		{"expired", tokenError, "", 2, 2, 1},
		{"invalid", tokenMissing, "", 2, 2, 1},
		{"twice", tokenMissing, tokenError, 2, 2, 2},
		{"HTTP then expired", unavailable, tokenError, 2, 2, 1},
		{"expired then HTTP", tokenError, unavailable, 2, 2, 1},
		{disabled, tokenError, "", 1, 1, 1},
		{customHTTP, tokenError, "", 2, 2, 1},
		{"unrelated", `{"errcode":100000}`, "", 1, 1, 0},
		{failure, tokenError, "", 2, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/proxy/cgi/user/get", r.URL.Path)
				assert.Equal(t, "alice", r.URL.Query().Get("userId"))
				assert.True(t, r.URL.Query().Get("accessToken") == fmt.Sprintf("sample+&/ %d", n))
				body := tc.first
				if n > 1 {
					body = tc.second
				}
				w.Header().Set("Retry-After", "0")
				switch body {
				case unavailable:
					w.WriteHeader(http.StatusServiceUnavailable)
				case "":
					_, _ = io.WriteString(w, encryptedResult(t, `{"userId":"alice"}`))
				default:
					_, _ = io.WriteString(w, body)
				}
			}))
			defer server.Close()
			var tokens, invalidations, decisions int
			fail := errors.New(failure)
			p := testProvider{
				token: func(_ context.Context, key TokenKey) (string, error) {
					tokens++
					assert.Equal(t, TokenKey{server.URL + "/proxy", 123, testAppID}, key)
					if tc.name == failure && tokens == 2 {
						return "", fail
					}
					return fmt.Sprintf("sample+&/ %d", tokens), nil
				},
				invalidate: func(key TokenKey, token string) {
					invalidations++
					assert.Equal(t, TokenKey{server.URL + "/proxy", 123, testAppID}, key)
					assert.True(t, token == fmt.Sprintf("sample+&/ %d", tokens))
				},
			}
			opts := []Option{WithTokenProvider(p)}
			switch tc.name {
			case customHTTP:
				opts = append(opts, WithHTTPClient(server.Client()))
			case disabled:
				opts = append(opts, WithRetryPolicy(func(path string, attempt, status int, err error) bool {
					decisions++
					assert.Equal(t, "/cgi/user/get", path)
					assert.Equal(t, 1, attempt)
					assert.Equal(t, http.StatusOK, status)
					requireTokenCode(t, err, 100002)
					return false
				}))
			}
			c := tokenClient(t, server.URL, opts...)
			user, err := c.Users.Get(t.Context(), "alice")
			switch tc.name {
			case "expired", "invalid", customHTTP:
				require.NoError(t, err)
				assert.Equal(t, "alice", user.ID)
			case "expired then HTTP":
				var apiErr *Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, http.StatusServiceUnavailable, apiErr.HTTPStatus)
				assert.Zero(t, apiErr.Code)
				assert.Nil(t, user)
			case failure:
				assert.ErrorIs(t, err, fail)
			case "unrelated":
				requireTokenCode(t, err, 100000)
			default:
				requireTokenCode(t, err, 100002)
			}
			if tc.name == disabled {
				assert.Equal(t, 1, decisions)
			}
			assert.Equal(t, tc.tokens, tokens)
			assert.Equal(t, tc.invalidations, invalidations)
			assert.EqualValues(t, tc.calls, calls.Load())
		})
	}
}

func testTokenLateResponse(t *testing.T) {
	var fetches atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /proxy/cgi/gettoken", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, issuedToken(t, fetches.Add(1)))
	})
	mux.HandleFunc("GET /proxy/cgi/dept/delete", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, tokenMissing)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := tokenClient(t, server.URL)
	// Construct two requests before the first invalidation. Deliver the second
	// failure after a new access token has already been installed.
	op := operation{method: http.MethodGet, path: "/cgi/dept/delete", accessToken: true}
	late, err := c.buildRequest(t.Context(), op, url.Values{"id": {"12"}})
	require.NoError(t, err)
	err = c.Departments.Delete(t.Context(), 12)
	requireTokenCode(t, err, 100001)
	current, err := c.accessToken(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 2, fetches.Load())
	err = c.send(late, op, nil)
	requireTokenCode(t, err, 100001)
	got, err := c.accessToken(t.Context())
	require.NoError(t, err)
	assert.True(t, current == got)
	assert.EqualValues(t, 2, fetches.Load())
}

func testTokenStandard(t *testing.T) {
	var fetches, requests atomic.Int32
	codec, err := crypto.New(tokenTestKey, testAppID)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /proxy/cgi/gettoken", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, issuedToken(t, fetches.Add(1)))
	})
	var previous atomic.Value
	mux.HandleFunc("POST /proxy/cgi/media/search", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "one-shot", r.UserAgent())
		n := requests.Add(1)
		assert.True(t, r.URL.Query().Get("accessToken") == fmt.Sprintf("sample+&/ %d", n))
		var body protocol.Request
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		plain, err := codec.Decrypt(body.Encrypt)
		assert.NoError(t, err)
		assert.True(t, string(plain) == `{"mediaId":"example"}`)
		if n == 1 {
			previous.Store(body.Encrypt)
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, tokenError)
			return
		}
		assert.True(t, previous.Load() == body.Encrypt)
		_, _ = io.WriteString(w, encryptedResult(t, `{"name":"example","size":0}`))
	})
	mux.HandleFunc("GET /proxy/cgi/user/get", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "a & b", r.URL.Query().Get("userId"))
		assert.True(t, r.URL.Query().Get("accessToken") == "sample+&/ 2")
		_, _ = io.WriteString(w, okStatus)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := tokenClient(t, server.URL)
	opts := 0
	out, err := c.Media.Info(t.Context(), "example",
		WithUserAgent("one-shot"), RequestOptionFunc(func(*http.Request) error { opts++; return nil }))
	require.NoError(t, err)
	require.NotNil(t, out)
	assert.Equal(t, "example", out.Name)
	assert.Equal(t, 1, opts)
	assert.EqualValues(t, 2, requests.Load())
	get := operation{method: http.MethodGet, path: "/cgi/user/get", accessToken: true, replayable: true}
	params := url.Values{"userId": {"a & b"}}
	require.NoError(t, c.do(t.Context(), get, params, nil))
	require.Error(t, c.do(t.Context(), get, params, &User{}))
	assert.EqualValues(t, 2, fetches.Load())
}

func testTokenStatus(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		code       int
	}{
		{"duplicate status", `{"errcode":100002,"errcode":0}`, 0},
		{"case variant status", `{"errcode":100002,"ERRCODE":0}`, 0},
		{"missing status", `{}`, 0},
		{"trailing value", okStatus + `{}`, 0},
		{"error before payload", tokenError, 100002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			var invalidated bool
			c := tokenClient(t, server.URL, WithTokenProvider(testProvider{
				token:      func(context.Context, TokenKey) (string, error) { return "test", nil },
				invalidate: func(TokenKey, string) { invalidated = true },
			}))
			err := c.Departments.Delete(t.Context(), 1)
			require.Error(t, err)
			if tc.code != 0 {
				requireTokenCode(t, err, tc.code)
			}
			assert.Equal(t, tc.code != 0, invalidated)
		})
	}
}

func testTokenRedirect(t *testing.T) {
	const original = "original+token"
	const alternate = "redirect+token"
	for _, tc := range []struct {
		name, value string
		invalidate  bool
	}{
		{"removed", "", false},
		{"replaced", alternate, false},
		{"preserved", original, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("GET /proxy/cgi/dept/delete", func(w http.ResponseWriter, r *http.Request) {
				assert.True(t, r.URL.Query().Get("accessToken") == original)
				target := "/final"
				if tc.value != "" {
					target += "?accessToken=" + url.QueryEscape(tc.value)
				}
				http.Redirect(w, r, target, http.StatusFound)
			})
			mux.HandleFunc("GET /final", func(w http.ResponseWriter, r *http.Request) {
				assert.True(t, r.URL.Query().Get("accessToken") == tc.value)
				message := original + " " + tc.value + " " + url.QueryEscape(tc.value)
				_ = json.NewEncoder(w).Encode(testEnvelope{Code: 100001, Message: message})
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			var invalidations int
			provider := testProvider{
				token:      func(context.Context, TokenKey) (string, error) { return original, nil },
				invalidate: func(_ TokenKey, token string) { assert.True(t, token == original); invalidations++ },
			}
			c := tokenClient(t, server.URL, WithHTTPClient(server.Client()), WithTokenProvider(provider))
			err := c.Departments.Delete(t.Context(), 1)
			requireTokenCode(t, err, 100001)
			assert.Equal(t, tc.invalidate, invalidations > 0)
			var apiErr *Error
			require.ErrorAs(t, err, &apiErr)
			for _, s := range []string{err.Error(), apiErr.Message} {
				for _, v := range []string{original, alternate, url.QueryEscape(alternate)} {
					assert.False(t, strings.Contains(s, v), "redirect exposed a token")
				}
			}
		})
	}
}

func testTokenRecheck(t *testing.T) {
	var fetches, attempts atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /proxy/cgi/gettoken", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, issuedToken(t, fetches.Add(1)))
	})
	mux.HandleFunc("GET /proxy/cgi/dept/delete", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, tokenMissing)
	})
	mux.HandleFunc("GET /proxy/cgi/user/get", func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Query().Get("accessToken") != "sample+&/ 2" {
			_, _ = io.WriteString(w, tokenError)
			return
		}
		_, _ = io.WriteString(w, encryptedResult(t, `{"userId":"alice"}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	var c *Client
	// Refresh on a separate operation before letting the failed query retry.
	c = tokenClient(t, server.URL, WithRetryPolicy(func(string, int, int, error) bool {
		err := c.Departments.Delete(t.Context(), 1)
		requireTokenCode(t, err, 100001)
		_, err = c.accessToken(t.Context())
		require.NoError(t, err)
		return true
	}))
	user, err := c.Users.Get(t.Context(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "alice", user.ID)
	assert.EqualValues(t, 2, attempts.Load())
	assert.EqualValues(t, 2, fetches.Load())
}
