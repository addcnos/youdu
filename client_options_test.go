package youdu

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/internal/crypto"
	"github.com/addcnos/youdu/v3/internal/protocol"
)

type recordingTransport struct {
	calls int
	req   *http.Request
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.calls++
	rt.req = req
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"status":{"code":0},"userInfo":{"account":"alice"}}`)),
	}, nil
}

func TestClientOptions(t *testing.T) {
	const (
		baseURL = "https://youdu.example.com"
		appID   = "test-app"
		buin    = 123
	)
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))

	t.Run("defaults", func(t *testing.T) {
		client, err := NewClient(baseURL, buin, appID, key)
		require.NoError(t, err)
		require.NotNil(t, client)
		require.NotNil(t, client.config.httpClient)
		assert.Same(t, defaultHTTPClient, client.config.httpClient)
		assert.Nil(t, client.config.httpClient.Transport)
		other, err := NewClient(baseURL, buin, "other-app", key)
		require.NoError(t, err)
		assert.Same(t, client.config.httpClient, other.config.httpClient)

		req, err := client.buildRequest(t.Context(), operation{method: http.MethodGet, path: "/cgi/identify"}, url.Values{})
		require.NoError(t, err)
		assert.Equal(t, "go-youdu/3", req.UserAgent())
		assert.Equal(t, "/cgi/identify", req.URL.Path)
	})

	t.Run("options apply in order", func(t *testing.T) {
		hc := &http.Client{}
		opts := []Option{WithHTTPClient(hc), WithUserAgent("first"), WithUserAgent("last")}
		cfg, err := newConfig(baseURL+"/", buin, appID, opts)
		require.NoError(t, err)
		assert.Same(t, hc, cfg.httpClient)
		assert.Equal(t, "last", cfg.userAgent)
		assert.Equal(t, baseURL, cfg.baseURL)

		client, err := NewClient(baseURL, buin, appID, key, opts...)
		require.NoError(t, err)
		require.NoError(t, WithUserAgent("changed").apply(&cfg))
		assert.Equal(t, "changed", cfg.userAgent)
		assert.Equal(t, "last", client.config.userAgent)
	})

	t.Run("injected client and proxy path", func(t *testing.T) {
		transport := &recordingTransport{}
		const timeout = 5 * time.Second
		hc := &http.Client{Transport: transport, Timeout: timeout}
		client, err := NewClient(baseURL+":7080/proxy/a%2Fb/", buin, appID, key,
			WithHTTPClient(hc), WithUserAgent("test-sdk/1"))
		require.NoError(t, err)
		require.NotNil(t, client)
		assert.Same(t, hc, client.config.httpClient)
		assert.NotSame(t, defaultHTTPClient, client.config.httpClient)
		require.Zero(t, transport.calls)

		_, err = client.SSO.Identify(t.Context(), "test-token")
		require.NoError(t, err)
		require.Equal(t, 1, transport.calls)
		req := transport.req
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "youdu.example.com:7080", req.URL.Host)
		assert.Equal(t, "/proxy/a%2Fb/cgi/identify", req.URL.EscapedPath())
		assert.Equal(t, "test-sdk/1", req.UserAgent())
		assert.Same(t, transport, hc.Transport)
		assert.Equal(t, timeout, hc.Timeout)
		assert.Nil(t, hc.CheckRedirect)
		assert.Nil(t, hc.Jar)
	})

	t.Run("mixed proxy path escaping", func(t *testing.T) {
		client, err := NewClient(baseURL+"/代理/a%2Fb/%252F/", buin, appID, key)
		require.NoError(t, err)
		req, err := client.buildRequest(t.Context(), operation{method: http.MethodGet, path: "/cgi/identify"}, url.Values{})
		require.NoError(t, err)
		assert.Equal(t, "/%E4%BB%A3%E7%90%86/a%2Fb/%252F/cgi/identify", req.URL.EscapedPath())
	})

	t.Run("invalid configuration", func(t *testing.T) {
		const (
			urlField   = "base URL"
			agentField = "User-Agent"
		)
		for _, tc := range []struct {
			name    string
			url     string
			buin    int
			appID   string
			key     string
			options []Option
			field   string
		}{
			{"relative", "/proxy", buin, appID, key, nil, urlField},
			{"missing host", "https://:7080", buin, appID, key, nil, urlField},
			{"scheme", "ftp://example.com", buin, appID, key, nil, urlField},
			{"credentials", "https://user:secret@example.com", buin, appID, key, nil, urlField},
			{"malformed", baseURL + "/secret/%zz", buin, appID, key, nil, urlField},
			{"query", baseURL + "?token=secret", buin, appID, key, nil, urlField},
			{"fragment", baseURL + "#secret", buin, appID, key, nil, urlField},
			{"port", baseURL + ":65536", buin, appID, key, nil, urlField},
			{"buin", baseURL, 0, appID, key, nil, "buin"},
			{"empty app", baseURL, buin, "", key, nil, "app ID"},
			{"blank app", baseURL, buin, " ", key, nil, "app ID"},
			{"key", baseURL, buin, appID, "secret", nil, "AES key"},
			{"nil option", baseURL, buin, appID, key, []Option{nil}, "option"},
			{"nil client", baseURL, buin, appID, key, []Option{WithHTTPClient(nil)}, "HTTP client"},
			{
				"typed nil provider", baseURL, buin, appID, key,
				[]Option{WithTokenProvider((*testProvider)(nil))},
				"token provider",
			},
			{"blank agent", baseURL, buin, appID, key, []Option{WithUserAgent(" ")}, agentField},
			{"bad agent", baseURL, buin, appID, key, []Option{WithUserAgent("a\r\nsecret")}, agentField},
			{
				"overridden nil client", baseURL, buin, appID, key,
				[]Option{WithHTTPClient(nil), WithHTTPClient(&http.Client{})},
				"HTTP client",
			},
			{
				"overridden bad agent", baseURL, buin, appID, key,
				[]Option{WithUserAgent("a\r\nsecret"), WithUserAgent("valid")},
				agentField,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				client, err := NewClient(tc.url, tc.buin, tc.appID, tc.key, tc.options...)
				require.Error(t, err)
				assert.True(t, client == nil, "invalid configuration returned a client")
				assert.True(t, strings.Contains(err.Error(), tc.field), "error should identify %s", tc.field)
				assert.False(t, strings.Contains(err.Error(), tc.key), "error exposes the key")
				assert.False(t, strings.Contains(err.Error(), "secret"), "error exposes configuration")
			})
		}
	})

	for _, app := range []string{"first", "second"} {
		t.Run(app, func(t *testing.T) {
			t.Parallel()
			client, err := NewClient("http://[::1]:7080/"+app, buin, app, key, WithUserAgent(app))
			require.NoError(t, err)
			req, err := client.buildRequest(t.Context(), operation{method: http.MethodPost, path: "/cgi/msg/send"}, app)
			require.NoError(t, err)
			defer func() { assert.NoError(t, req.Body.Close()) }()
			assert.Equal(t, "/"+app+"/cgi/msg/send", req.URL.Path)
			assert.Equal(t, app, req.UserAgent())

			var body protocol.Request
			require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
			assert.Equal(t, buin, body.Buin)
			assert.Equal(t, app, body.AppID)
			codec, err := crypto.New(key, app)
			require.NoError(t, err)
			data, err := codec.Decrypt(body.Encrypt)
			require.NoError(t, err)
			assert.True(t, string(data) == `"`+app+`"`, "unexpected payload")
		})
	}
}
