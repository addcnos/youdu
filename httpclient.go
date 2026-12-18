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
// A rejected access token has both the HTTP status and a redacted *Error.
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

// Transport, HTTP and application failures share one retry budget.
func (c *Client) send(req *http.Request, op operation, out any) error {
	client := c.config.httpClient
	hasBody := req.Body != nil && req.Body != http.NoBody
	getBody := req.GetBody
	op.replayable = op.replayable && op.path != "" && (!hasBody || getBody != nil)
	if client == defaultHTTPClient {
		client = singleAttemptHTTPClient
		// Prevent net/http from replaying even an empty GET on a reused
		// connection. Only this layer can decide whether a replay is safe.
		req.GetBody = nil
		if !hasBody {
			req.Body = io.NopCloser(http.NoBody)
		}
	} else {
		op.replayable = false
	}
	if op.decode == nil {
		op.decode = c.decodeStandard
	}
	delay, err := c.attempt(client, req, op, out)
	if delay == nil {
		return err
	}
	ctx := req.Context()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(*delay):
	}
	next := req.Clone(ctx)
	// Another call may have replaced the token even during an HTTP backoff.
	if op.accessToken {
		if err := c.authorize(next); err != nil {
			return err
		}
	}
	if hasBody {
		next.Body, err = getBody()
		if err != nil {
			return requestError(next.URL.RawQuery, err)
		}
		if next.Body == nil {
			return errors.New("youdu: missing retry body")
		}
	}
	op.replayable = false
	_, err = c.attempt(client, next, op, out)
	return requestError(next.URL.RawQuery, err)
}

func (c *Client) attempt(client *http.Client, req *http.Request, op operation, out any) (*time.Duration, error) {
	resp, err := client.Do(req)
	if err != nil {
		return c.planRetry(req, op, nil, err), err
	}
	defer resp.Body.Close() //nolint:errcheck // Preserve the status or decoding error.
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return c.planRetry(req, op, resp, nil), &Error{HTTPStatus: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	}
	err = op.decode(resp, out)
	// An injected HTTP client may follow a redirect and change credentials.
	// Redact both URLs, but only invalidate a token that reached the final URL.
	if final := resp.Request; final != nil && final.URL != nil && final.URL.RawQuery != req.URL.RawQuery {
		err = requestError(final.URL.RawQuery, err)
		if final.URL.Query().Get("accessToken") != req.URL.Query().Get("accessToken") {
			return nil, err
		}
	}
	const (
		tokenNotFound = 100001
		tokenExpired  = 100002
	)
	if apiErr, ok := err.(*Error); ok && op.accessToken && (apiErr.Code == tokenNotFound || apiErr.Code == tokenExpired) {
		if used := req.URL.Query().Get("accessToken"); used != "" {
			c.config.tokenProvider.Invalidate(c.tokenKey(), used)
			return c.planRetry(req, op, resp, apiErr), err
		}
	}
	return nil, err
}

func (c *Client) planRetry(req *http.Request, op operation, resp *http.Response, err error) *time.Duration {
	if !op.replayable || req.Context().Err() != nil || !c.shouldRetry(req, op, resp, err) {
		return nil
	}
	wait, ok := retryDelay(resp)
	if !ok {
		return nil
	}
	return &wait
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
	var status int
	if resp != nil {
		status = resp.StatusCode
		if err == nil && status < http.StatusBadRequest {
			return false
		}
	}
	if policy := c.config.retryPolicy; policy != nil {
		return policy(op.path, 1, status, requestError(req.URL.RawQuery, err))
	}
	if resp != nil && err != nil {
		return true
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
