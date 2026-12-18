<div align="center" style="padding: 30px 0;">
    <img src="logo.png" width="240">
    <p>Youdu Go SDK</p>
    <p>
        <a target="_blank" href="https://github.com/addcnos/youdu/actions/workflows/lint.yml"><img src="https://github.com/addcnos/youdu/actions/workflows/lint.yml/badge.svg" alt="Lint"></a>
        <a target="_blank" href="https://pkg.go.dev/github.com/addcnos/youdu/v2"><img src="https://pkg.go.dev/badge/github.com/addcnos/youdu/v2" alt="GoDoc"></a>
        <a target="_blank" href="https://goreportcard.com/report/github.com/addcnos/youdu"><img src="https://goreportcard.com/badge/github.com/addcnos/youdu" alt="Go Report Card"></a>
        <img src="https://img.shields.io/badge/Language-Golang-blue.svg" alt="Language">
        <a target="_blank" href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/license-MIT-brightgreen.svg" alt="MIT license"></a>
    </p>
    <p>🚀 Youdu SDK is a Go package that provides API implementation related to <a href="https://youdu.cn/doc#41" target="_blank">Youdu IM</a></p>
</div>


## v3 client (in development)

On the `3.x` branch, import `github.com/addcnos/youdu/v3`. The minimal call is
`youdu.NewClient(baseURL, buin, appID, aesKey)`. Use the HTTP or HTTPS server URL
(including any reverse proxy path), enterprise ID, application ID and Base64-encoded
AES key. The constructor validates these settings without making a network request.

The default client shares a connection pool and retries a safe query at most
once. To disable retries, supply a policy that returns false.

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey,
    youdu.WithUserAgent("my-service/1.0"),
    youdu.WithRetryPolicy(func(op string, attempt, status int, err error) bool {
        return false
    }),
)
if err != nil {
    return err
}
```

The application ID and AES key configure encryption directly. The v2
`WithEncryptor` option has been removed.

### Retry behavior

- Only explicitly marked queries with replayable bodies are eligible.
  Sending messages, deleting resources (including by GET), fetching tokens
  and signing in get a single attempt. The default client does not follow redirects.
- By default, transport failures considered recoverable, HTTP 429 and 5xx
  responses except 501 trigger a retry after 100 ms. A valid `Retry-After`
  replaces that delay. If it exceeds one second or is invalid, the SDK returns
  the failure. Cancelling the context interrupts the wait.
- `WithRetryPolicy` replaces the decision for eligible failures. The policy gets
  the API path (e.g. `/cgi/user/get`), the completed attempt number (1), and
  either an HTTP status or a transport error with status 0.
- `WithHTTPClient` delegates all retries and redirects to your client, even
  when a policy is configured. Check its behavior before using it for writes.
  A standalone `NewRetryableHTTPClient()` may replay writes.

### Single sign-on

Pass the identity token supplied by Youdu to `client.SSO.Identify`. The method
returns the verified account directly and reports a nonzero status as an error.
If you supply your own HTTP client, prevent redirects from forwarding the token.

```go
identity, err := client.SSO.Identify(ctx, identifyToken)
if err != nil {
    return err
}
fmt.Println(identity.Account, identity.Name)
```

The `client.SSO` field has type `youdu.SSOService`, an interface you can
implement in tests. Pass `youdu.WithUserAgent` to
`NewClient` to set a default or to `Identify` to override it for one call.

See the [SSO guide](docs/sso/README.md) for request headers, error handling
and migration from `client.Identify`.

## Getting Started (v2)

[Features](./feature.md)

### Installation

```bash
go get github.com/addcnos/youdu/v2
```
   
### Usage

Please refer to the [Documentation](./docs)

```go
package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/addcnos/youdu/v2"
)

func main() {
	client := youdu.NewClient(&youdu.Config{
		Addr:   "http://examaple",
		Buin:   111222333,
		AppID:  "111222333",
		AesKey: "111333445",
	}, youdu.WithHTTPClient(&http.Client{
		Timeout: 3 * time.Second,
	}))

	resp, err := client.SendTextMessage(context.Background(), youdu.TextMessageRequest{
		ToUser:  "11111",
		MsgType: youdu.MsgTypeText,
		Text: youdu.MessageText{
			Content: "hello",
		},
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(resp)
}

```

## Contributing

Very welcome to join us! Raise an [Issue](https://github.com/addcnos/youdu/issues/new) or submit a [Pull Request](https://github.com/addcnos/youdu/compare).

[![](https://contributors-img.web.app/image?repo=addcnos/youdu)](https://github.com/addcnos/youdu/graphs/contributors)

## License

[MIT License](LICENSE) © 2022-2023 addcnos
