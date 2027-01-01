# Handle errors and retries

[All guides](README.md) · [Client setup](client.md)

Always check `err` before using a result. For a write that timed out, check
the destination before repeating the operation. The server may have already
sent the message or applied the change.

## Inspect an error

Use `errors.As` for Youdu and HTTP failures. A local validation failure or
network error may have neither a business code nor an HTTP status.

Use `errors.Is` for context cancellation and deadlines, even after HTTP 200.
The SDK preserves read errors while parsing the JSON response and waiting
for the end of the body. Malformed JSON and extra data after the response
are protocol errors.

```go
func describeFailure(err error) string {
	var apiErr *youdu.Error
	switch {
	case err == nil:
		return "success"
	case errors.Is(err, context.Canceled):
		return "request canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline exceeded"
	case errors.As(err, &apiErr):
		if apiErr.Code != 0 {
			return fmt.Sprintf("Youdu error %d", apiErr.Code)
		}
		return fmt.Sprintf("HTTP status %d", apiErr.HTTPStatus)
	default:
		return "check request parameters and connectivity"
	}
}
```

An HTTP failure can have `Code == 0`. A successful HTTP response can carry
a nonzero Youdu code. `Message` may contain server-provided text, so review
it before exposing it to a user or logging it.

## Know what the SDK retries

| Operation | SDK behavior |
| --- | --- |
| Eligible query with a replayable body | At most one additional attempt across all failure types |
| Download | May retry before writing begins. A failed write can leave partial output. |
| Send, upload, create, update or delete | One attempt, including deletions that use HTTP GET |
| Token acquisition or sign-in | One attempt |

By default a recoverable transport error, HTTP 429 or HTTP 5xx except 501
triggers a retry after 100 ms. A valid `Retry-After` replaces that delay.
The SDK skips the retry for malformed or multiple values or a delay over one
second. Cancelling the context stops the wait.

Youdu codes `100001` and `100002` invalidate the rejected access token,
even on a write. An eligible query can obtain a new token within its remaining
retry allowance. A write returns the error immediately.

## Customize retries

Pass `youdu.WithoutRetries()` to `NewClient` to disable SDK retries.
To narrow retries to HTTP 429, use a policy like this one.

```go
policy := youdu.WithRetryPolicy(func(path string, attempt, status int, err error) bool {
	return err == nil && status == http.StatusTooManyRequests
})
```

Pass `policy` as a client option. The last retry option wins. The callback
receives the API path without the proxy prefix, completed attempt count (1),
HTTP status (0 for transport errors) and a redacted error. An HTTP failure
passes a nil error. Token rejection passes a `*youdu.Error`. A custom policy
can only retry eligible queries.

[Supplying an HTTP client](client.md#use-your-own-http-client) preserves SDK
retries. The SDK guards against transparent replays on reused connections
with the default transport or a standard `*http.Transport`. A custom
`RoundTripper` may independently repeat writes. Check its behavior even when
you disable SDK retries. The SDK skips retries after a redirect.
