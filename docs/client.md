# Configure the client

[All guides](README.md) · [First message](getting-started.md) · [Errors and retries](errors.md)

Create one client per Youdu application and reuse it across requests. Each
client holds its own application credentials and token cache. By default,
clients share an HTTP connection pool.

## Create a client

Pass the [server and application settings](getting-started.md#configure-one-application)
first, then any client options. Construction validates settings locally.
The first invalid option stops construction.

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey,
	youdu.WithUserAgent("directory/1.0"),
	youdu.WithFileLimit(8<<20),
)
if err != nil {
	return err
}
```

Include the scheme and any reverse proxy path in `baseURL`. Leave out URL
credentials, query parameters and fragments. `WithFileLimit` sets the maximum
plaintext bytes per file, here 8 MiB. The [default limit](media/files.md#limits-and-streams)
is 32 MiB.

## Set request options

Use a context deadline to bound the entire operation, including token lookup
and any retry. A request option applies only to that service call.

```go
lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()

user, err := client.Users.Get(lookupCtx, "00123",
	youdu.WithRequestHeader("X-Request-ID", requestID),
	youdu.WithUserAgent("lookup/1.0"),
)
if err != nil {
	return err
}
fmt.Println(user.Name)
```

The next call uses the client's original user agent. `WithUserAgent` works
at both scopes. `WithRequestHeader` applies to a single request and replaces
a previous value. Setting `Host` changes the HTTP authority while retaining
the connection address. Changing the host, URL or method disables SDK retries
for that operation. Use `youdu.RequestOptionFunc` for custom request edits.

The SDK checks built-in request options in order before reading an upload,
encoding the body or looking up an access token. The first invalid built-in
option stops the call, even if a custom callback comes first. Otherwise,
the SDK applies options in order to the prepared request and stops at the
first error. Retries reuse the edits without running callbacks again.

## Use your own HTTP client

```go
hc := &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}
client, err := youdu.NewClient(baseURL, buin, appID, aesKey,
	youdu.WithHTTPClient(hc),
)
if err != nil {
	return err
}
```

The HTTP timeout applies separately to each HTTP call. The SDK preserves
your transport, cookie jar and redirect policy. The default client stops at
redirects. If you follow redirects, prevent credentials from reaching another
destination. Check your transport's [retry behavior](errors.md#customize-retries).

## Access tokens

The first authenticated operation obtains an access token. The SDK reuses it
until the last 10% of its lifetime, capped at ten minutes before expiry.
The next authenticated call triggers a refresh. Concurrent requests share
one refresh with a five-second deadline measured from its start. A shorter
HTTP client timeout still applies. Each caller can cancel or time out
independently. When the last caller leaves, the SDK cancels the refresh.

At the five-second deadline, callers still waiting receive `context.DeadlineExceeded`.
The SDK discards late results. The next authenticated call starts a new refresh
without waiting for the previous one to return. The SDK never replays a write.

To share credentials across clients, implement [`youdu.TokenProvider`](../token.go)
and pass `youdu.WithTokenProvider(provider)` to `NewClient`. This replaces
the built-in cache and refresh logic.

- `Token(ctx, key)` runs before each authenticated attempt, including retries.
  Key entries by the complete `TokenKey{BaseURL, Buin, AppID}`, including the proxy path.
  Honor cancellation and avoid calling an authenticated method on the same client from the provider.
- `Invalidate(key, token)` runs when Youdu rejects a token. Remove the entry only
  if the cached value still matches, so a late response cannot evict a newer token.

Both methods must support concurrent callers. Keep tokens out of errors and logs.
[SSO identity tokens](auth/sso.md) and [callback signing tokens](callbacks/README.md)
serve different purposes.
