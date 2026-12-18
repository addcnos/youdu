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

By default, the SDK uses `NewRetryableHTTPClient()`. It can retry writes after
a connection failure or HTTP 503, so a message could be sent twice. To avoid
these retries and set a timeout, supply your own HTTP client.

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey,
    youdu.WithHTTPClient(&http.Client{Timeout: 5 * time.Second}),
    youdu.WithUserAgent("my-service/1.0"),
)
if err != nil {
    return err
}
```

The SDK reuses the supplied HTTP client without changing its settings.
The application ID and AES key configure encryption directly. The v2
`WithEncryptor` option has been removed.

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