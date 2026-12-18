package youdu

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

// RetryPolicy decides whether to retry a failed, replayable query once.
// op is the API path without the proxy prefix or query string. attempt is
// the number of attempts completed (currently 1). HTTP failures have a status
// and nil err. Transport failures have status 0 and a redacted error.
// A policy shared by concurrent calls must be safe for concurrent use.
type RetryPolicy func(op string, attempt int, status int, err error) bool

var defaultHTTPClient, singleAttemptHTTPClient = newDefaultHTTPClients()

func newDefaultHTTPClients() (*http.Client, *http.Client) {
	// Share the pool, but let the SDK own the retry budget for each operation.
	single := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	client := NewRetryableHTTPClient(func(c *retryablehttp.Client) {
		single.Transport = c.HTTPClient.Transport
	})
	return client, single
}

func (c *Client) send(req *http.Request, op operation) (*http.Response, error) {
	if c.config.httpClient != defaultHTTPClient {
		return c.config.httpClient.Do(req)
	}

	hasBody := req.Body != nil && req.Body != http.NoBody
	getBody := req.GetBody
	// net/http can replay a bodyless GET on a reused connection after the
	// server has received it. Keep even empty bodies non-rewindable to leave
	// the retry decision to the operation, independent of the HTTP method.
	req.GetBody = nil
	if !hasBody {
		req.Body = io.NopCloser(http.NoBody)
	}
	resp, err := singleAttemptHTTPClient.Do(req)
	if !op.replayable || op.path == "" || (hasBody && getBody == nil) || !c.shouldRetry(req, op, resp, err) {
		return resp, err
	}

	wait, ok := retryDelay(resp)
	if !ok {
		return resp, err
	}
	if resp != nil {
		_ = resp.Body.Close()
	}
	ctx := req.Context()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(wait):
	}
	retry := req.Clone(ctx)
	if hasBody {
		retry.Body, err = getBody()
		if err != nil {
			return nil, err
		}
		if retry.Body == nil {
			return nil, errors.New("youdu: missing retry body")
		}
	}
	return singleAttemptHTTPClient.Do(retry)
}

// Respect Retry-After without sleeping beyond the SDK budget or retrying
// sooner than requested. Check seconds before converting to a duration.
func retryDelay(resp *http.Response) (time.Duration, bool) {
	const (
		defaultDelay = 100 * time.Millisecond
		maxDelay     = time.Second
	)
	var values []string
	if resp != nil {
		values = resp.Header.Values("Retry-After")
	}
	if len(values) == 0 {
		return defaultDelay, true
	}
	if len(values) != 1 {
		return 0, false
	}
	value := values[0]
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil {
		if seconds > uint64(maxDelay/time.Second) {
			return 0, false
		}
		return time.Duration(seconds) * time.Second, true
	}
	at, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	wait := max(time.Until(at), 0)
	return wait, wait <= maxDelay
}

func (c *Client) shouldRetry(req *http.Request, op operation, resp *http.Response, err error) bool {
	if req.Context().Err() != nil || (resp != nil && resp.StatusCode < http.StatusBadRequest) {
		return false
	}
	if policy := c.config.retryPolicy; policy != nil {
		if err != nil {
			return policy(op.path, 1, 0, requestError(req.URL.RawQuery, err))
		}
		return policy(op.path, 1, resp.StatusCode, nil)
	}
	// retryablehttp treats even nonstandard codes above 599 as server errors.
	const maxServerError = 599
	if resp != nil && resp.StatusCode > maxServerError {
		return false
	}
	retry, _ := retryablehttp.DefaultRetryPolicy(req.Context(), resp, err)
	return retry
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

// NewRetryableHTTPClient returns a standalone retrying client. If supplied
// through [WithHTTPClient], its policy can replay writes as well as queries.
func NewRetryableHTTPClient(opts ...RetryableHTTPClientOption) *http.Client {
	retryClient := retryablehttp.NewClient()
	retryClient.Logger = nil
	for _, opt := range opts {
		opt(retryClient)
	}
	return retryClient.StandardClient()
}
