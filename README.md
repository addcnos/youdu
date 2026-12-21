<div align="center">
    <img src="logo.png" width="180" alt="Youdu and the Go Gopher">
    <h1>Youdu Go SDK</h1>
    <p>
        <a href="https://pkg.go.dev/github.com/addcnos/youdu/v3"><img src="https://pkg.go.dev/badge/github.com/addcnos/youdu/v3.svg" alt="Go Reference"></a>
        <a href="https://github.com/addcnos/youdu/actions/workflows/test.yml"><img src="https://github.com/addcnos/youdu/actions/workflows/test.yml/badge.svg" alt="Test"></a>
        <a href="https://github.com/addcnos/youdu/actions/workflows/lint.yml"><img src="https://github.com/addcnos/youdu/actions/workflows/lint.yml/badge.svg" alt="Lint"></a>
        <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26.0%2B-blue.svg" alt="Go 1.26.0+"></a>
        <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-brightgreen.svg" alt="MIT license"></a>
    </p>
    <p>The most elegant Go SDK for the <a href="https://youdu.cn/doc#41-135">Youdu (有度) SDK</a>.</p>
</div>

[Go reference](https://pkg.go.dev/github.com/addcnos/youdu/v3) · [Guides (中文)](docs/README.md) · [API coverage](feature.md) · [Migrate from v2](docs/migrate-v3.md)

## Features

- **Send application notifications** to users, departments, or both with a single call.
- **Send direct and group messages** with text, images, files, voice, or video.
- **Manage your company directory** with APIs for user accounts, departments, and group membership.
- **Authenticate users** with Youdu single sign-on or your own authentication service.
- **Receive callbacks** with ready-to-use [HTTP handlers](https://pkg.go.dev/github.com/addcnos/youdu/v3/callback) that verify signatures and decrypt events.
- **Write idiomatic Go** with typed requests, context deadlines, and errors you can inspect with `errors.As`.
- **Reuse one client per application** with automatic token refresh, request encryption, and response decryption.

## Installation

Requires **Go 1.26.0 or later**. Run this command in your Go module.

```sh
go get github.com/addcnos/youdu/v3
```

## Quick start

This example looks up a member in your directory and sends a greeting on behalf of your application.

Use your Youdu server URL (including `https://` or `http://`), enterprise ID (`buin`),
application ID, and the application's Base64-encoded AES key. Pass account IDs as
strings to preserve leading zeros.

```go
package example

import (
	"context"

	"github.com/addcnos/youdu/v3"
)

func sendGreeting(ctx context.Context, baseURL string, buin int, appID, aesKey, account string) error {
	client, err := youdu.NewClient(baseURL, buin, appID, aesKey)
	if err != nil {
		return err
	}
	user, err := client.Users.Get(ctx, account)
	if err != nil {
		return err
	}
	return client.Messages.Send(ctx, youdu.ToUser(user.ID), youdu.Text("你好"))
}
```

The directory lookup is optional. To notify two members and a department
directly, pass their IDs to the same send method.

```go
to := youdu.ToUsers("10001", "10002").WithDepartments(7)
return client.Messages.Send(ctx, to, youdu.Text("The team meeting starts at 3 PM."))
```

In a long-running service, reuse one client per application and set a deadline
on each request's context. The SDK retries eligible queries at most once.
It never retries a send. If a send times out, check delivery before resending.

## Guides

The [guides](docs/README.md) include Go examples and explanations in Chinese.

| Task | Examples |
| --- | --- |
| Send application notifications | [Messages](docs/enterprise_application/README.md) · [Badges and popups](docs/enterprise_application/popWindowMessage.md) |
| Send messages as a user | [Direct and multi-user messages](docs/session_message/sendSessionMessage.md) · [Manage sessions](docs/session_manage/README.md) |
| Manage the directory | [Users](docs/enterprise_contacts/users.md) · [Departments](docs/enterprise_contacts/departments.md) · [Groups](docs/enterprise_contacts/groups.md) · [Full replacement](docs/enterprise_contacts/organization.md) |
| Authenticate users | [Single sign-on](docs/sso/README.md) · [Third-party authentication](docs/enterprise_contacts/thirdAuth.md) |
| Work with files | [Upload and download media](docs/media/README.md) · [Read chat archives](docs/menu/README.md) |
| Receive callbacks | [HTTP handlers](docs/callback/README.md#http-接入) · [Application messages](docs/callback/README.md#应用消息) · [Session audits](docs/callback/README.md#会话审计) · [Sign-in](docs/callback/README.md#第三方认证回调) · [Directory jobs](docs/callback/README.md#全量覆盖完成通知) |
| Configure the client | [Request options](docs/client.md#set-request-options) · [Access tokens](docs/client.md#access-tokens) · [Errors and retries](docs/errors.md) |

## License

[MIT License](LICENSE)
