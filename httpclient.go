package youdu

import (
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// RetryPolicy decides whether to retry a failed, replayable query once.
// op is the API path without the proxy prefix or query string. attempt is
// the number of attempts completed (currently 1). HTTP failures have a status
// and nil err. Transport failures have status 0 and a redacted error.
// A rejected access token has both the HTTP status and a redacted *Error.
// A policy shared by concurrent calls must be safe for concurrent use.
type RetryPolicy func(op string, attempt int, status int, err error) bool

var defaultHTTPClient = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Guard each transport attempt, including redirect hops. Keep the original
// request intact for the client's redirect policy and SDK query retries.
type singleAttemptTransport struct{ http.RoundTripper }

func (t singleAttemptTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.WithContext(req.Context())
	r.GetBody = nil
	if r.Body == nil || r.Body == http.NoBody {
		// A non-rewindable empty body prevents net/http from replaying GET
		// writes on a reused connection when the response is lost.
		r.Body = io.NopCloser(http.NoBody)
	}
	return t.RoundTripper.RoundTrip(r)
}

func (c *Client) doHTTP(req *http.Request) (*http.Response, error) {
	// Share the connection pool without modifying a caller-owned client.
	client := *c.config.httpClient
	switch transport := client.Transport.(type) {
	case nil:
		client.Transport = singleAttemptTransport{http.DefaultTransport}
	case *http.Transport:
		client.Transport = singleAttemptTransport{transport}
	}
	return client.Do(req)
}

// Transport, HTTP and application failures share one retry budget.
func (c *Client) send(req *http.Request, op operation, out any) error {
	hasBody := req.Body != nil && req.Body != http.NoBody
	getBody := req.GetBody
	op.replayable = op.replayable && op.path != "" && (!hasBody || getBody != nil)
	if op.decode == nil {
		op.decode = c.decodeStandard
	}
	delay, err := c.attempt(req, op, out)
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
	_, err = c.attempt(next, op, out)
	return requestError(next.URL.RawQuery, err)
}

func (c *Client) attempt(req *http.Request, op operation, out any) (*time.Duration, error) {
	// Client.Do appends jar cookies to the request. Keep the original headers
	// clean so a retry uses the latest cookies from the jar.
	if op.replayable && c.config.httpClient.Jar != nil {
		req = req.Clone(req.Context())
	}
	resp, err := c.doHTTP(req)
	if err != nil {
		// A redirect can lead to a different operation. Do not replay a
		// rejected redirect or a transport failure at the new endpoint.
		if e, ok := err.(*url.Error); resp != nil || (ok && e.URL != req.URL.String()) {
			return nil, err
		}
		return c.planRetry(req, op, nil, err), err
	}
	defer resp.Body.Close() //nolint:errcheck // Preserve the status or decoding error.
	if resp.Request != nil && resp.Request.Response != nil {
		op.replayable = false
	}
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
	if resp == nil {
		return retryTransportError(err)
	}
	if err != nil {
		return true // The application rejected the token.
	}
	const maxServerError = 599
	return status == http.StatusTooManyRequests ||
		(status >= http.StatusInternalServerError && status <= maxServerError && status != http.StatusNotImplemented)
}

func retryTransportError(err error) bool {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return false
	}
	// net/http has no sentinel errors for malformed headers or URL schemes.
	// Inspect only the cause so a query value cannot affect the decision.
	if e, ok := err.(*url.Error); ok {
		err = e.Err
	}
	message := err.Error()
	return !strings.Contains(message, "invalid header") &&
		!strings.Contains(message, "unsupported protocol scheme") &&
		!strings.Contains(message, "certificate is not trusted")
}
