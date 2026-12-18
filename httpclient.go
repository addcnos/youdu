package youdu

import (
	"io"
	"net/http"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

var defaultHTTPClient, singleAttemptHTTPClient = newDefaultHTTPClients()

func newDefaultHTTPClients() (*http.Client, *http.Client) {
	// Share the same connection pool without sending one-shot credentials
	// through retryablehttp's retry loop or its URL-bearing error wrappers.
	single := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	client := NewRetryableHTTPClient(func(c *retryablehttp.Client) {
		single.Transport = c.HTTPClient.Transport
	})
	return client, single
}

func (c *Client) send(req *http.Request, op operation) (*http.Response, error) {
	if c.config.httpClient != defaultHTTPClient || op.replayable {
		return c.config.httpClient.Do(req)
	}
	// net/http can replay a bodyless GET on a reused connection after the
	// server has received it. A non-rewindable empty body prevents that while
	// keeping the GET body empty on the wire.
	req.GetBody = nil
	if req.Body == nil || req.Body == http.NoBody {
		req.Body = io.NopCloser(http.NoBody)
	}
	return singleAttemptHTTPClient.Do(req)
}

type RetryableHTTPClientOption func(client *retryablehttp.Client)

func WithRetryableHTTPClientLogger(logger retryablehttp.Logger) RetryableHTTPClientOption {
	return func(client *retryablehttp.Client) {
		client.Logger = logger
	}
}

func WithRetryableHTTPClientRetryWaitMin(min time.Duration) RetryableHTTPClientOption {
	return func(client *retryablehttp.Client) {
		client.RetryWaitMin = min
	}
}

func WithRetryableHTTPClientRetryWaitMax(max time.Duration) RetryableHTTPClientOption {
	return func(client *retryablehttp.Client) {
		client.RetryWaitMax = max
	}
}

func WithRetryableHTTPClientRetryMax(max int) RetryableHTTPClientOption {
	return func(client *retryablehttp.Client) {
		client.RetryMax = max
	}
}

func WithRetryableHTTPClientCheckRetry(checkRetry retryablehttp.CheckRetry) RetryableHTTPClientOption {
	return func(client *retryablehttp.Client) {
		client.CheckRetry = checkRetry
	}
}

func WithRetryableHTTPClientBackoff(backoff retryablehttp.Backoff) RetryableHTTPClientOption {
	return func(client *retryablehttp.Client) {
		client.Backoff = backoff
	}
}

func NewRetryableHTTPClient(opts ...RetryableHTTPClientOption) *http.Client {
	retryClient := retryablehttp.NewClient()
	retryClient.Logger = nil
	for _, opt := range opts {
		opt(retryClient)
	}
	return retryClient.StandardClient()
}
