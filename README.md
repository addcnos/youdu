<div align="center" style="padding: 30px 0;">
    <img src="logo.png" width="240">
    <p>Youdu Go SDK</p>
    <p>
        <a target="_blank" href="https://github.com/addcnos/youdu/actions/workflows/lint.yml"><img src="https://github.com/addcnos/youdu/actions/workflows/lint.yml/badge.svg?branch=3.x" alt="Lint"></a>
        <a target="_blank" href="https://goreportcard.com/report/github.com/addcnos/youdu"><img src="https://goreportcard.com/badge/github.com/addcnos/youdu" alt="Go Report Card"></a>
        <img src="https://img.shields.io/badge/Go-1.26.0%2B-blue.svg" alt="Go 1.26.0+">
        <a target="_blank" href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/license-MIT-brightgreen.svg" alt="MIT license"></a>
    </p>
    <p>Go SDK for the <a href="https://youdu.cn/doc#41-135">Youdu server API</a></p>
</div>

## v3 client (in development)

**Go 1.26.0 or later** · [Guides](docs/README.md) · [API coverage](feature.md) · [Migrate from v2](docs/migrate-v3.md) · [Verification and limitations](docs/verification-v3.md)

To try the development branch in a Go module, run

```sh
go get github.com/addcnos/youdu/v3@3.x
```

For existing v2 applications, use the [2.x documentation](https://github.com/addcnos/youdu/tree/2.x/docs).
The v3 API includes breaking changes.

### Look up an account and send a greeting

Pass the HTTP or HTTPS server URL (including any reverse proxy path), enterprise ID,
application ID and Base64 AES key. Keep account IDs as strings to preserve leading zeros.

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

Run the [same example](example_migration_test.go) against a local test server from the repository root.

```sh
go test -count=1 -run '^TestMigrationExample$' .
```

For a long-running service, create one client per application at startup and reuse
it across requests. Construction validates settings locally. Supply a context with
a deadline for each call.

### Client options

Clients share a standard HTTP client and connection pool by default. Use
`context.WithTimeout` to limit the entire call, including token lookup and
any [query retry](#retry-behavior).

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey,
    youdu.WithUserAgent("my-service/1.0"),
)
if err != nil {
    return err
}

callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
defer cancel()
_, err = client.Users.Get(callCtx, "10001")
return err
```

Use `WithHTTPClient` to supply your own HTTP client. Its timeout applies
to each HTTP call. Use `WithoutRetries()` to disable SDK retries.

The client handles request encryption and response decryption internally.
For incoming events, use [`callback.New`](docs/callback/README.md).

### Look up users

Use `client.Users.Get` with the original account ID, including any leading
zeros. Request headers apply only to the lookup.

```go
user, err := client.Users.Get(ctx, "10001", youdu.WithRequestHeader("X-Request-ID", "lookup"))
if err != nil {
    return err
}
return client.Messages.Send(ctx, youdu.ToUser(user.ID), youdu.Text("你好"))
```

Use `client.Users.List(ctx, deptID)` for full profiles (`[]*youdu.User`) or
`client.Users.ListSummaries(ctx, deptID)` for summaries (`[]*youdu.UserSummary`).
Both preserve server order. See the [directory guide](docs/enterprise_contacts/users.md)
and [runnable example](example_user_test.go).

Use `client.Users.Create` to add an account. With `client.Users.Update`,
nil fields stay unchanged. For example, `youdu.UpdateUserRequest{ID: "10001", Name: new("")}`
clears just the name. Use `UpdatePosition` for department roles and
`SetPasswordChangeRequired(ctx, id, true)` to require a password change at the next sign-in.

Read activation status with `client.Users.State(ctx, id)` and change it with
`SetState`. `Delete` removes one account. `BatchDelete` accepts up to 200 accounts
in one request. The default client never retries these writes.

Use `Quit`, `Restore` and `SearchQuit` for departures and reinstatements.
Check `result.HasData()` before reading `result.Data`. A successful status alone
does not tell you how many people left.

Use `client.Users.SetAvatar(ctx, id, youdu.AvatarUpload(src))` to upload an avatar
and `Avatar` to download into an `io.Writer`. Choose `youdu.AvatarLarge` or
`youdu.AvatarSmall`. Both operations respect `WithFileLimit` and leave streams open.

### Manage the enterprise directory

Use `client.Departments.List(ctx, 0)` for the root and its immediate children.
`Aliases(ctx)` lists all mappings and `IDByAlias(ctx, alias)` resolves one unescaped alias.
See the [department guide](docs/enterprise_contacts/departments.md).

`client.Departments.Create` returns the department ID. Use `Update` for partial
changes, `MoveAfter` to place a department after a sibling and `Delete` to remove an
empty department. The SDK does not replay these writes.

Use `client.Groups.List(ctx)` for all directory groups or `ListByUser` to filter
by account. `Get` returns members and `IsMember` checks one account. Keep group
IDs as strings. See the [group guide](docs/enterprise_contacts/groups.md).

`client.Groups.Create` returns the new ID. Use `Rename`, `AddMembers`,
`RemoveMembers` and `Delete` for changes. Group writes are never retried by the
SDK, including the GET used for deletion.

`client.Auth.Set` changes one account's authentication method. Configure the
login callback before enabling third-party authentication. See the
[authentication guide](docs/enterprise_contacts/thirdAuth.md).

**Full replacement can remove users and departments.** Submit a verified
snapshot with `client.Organization.ReplaceAll`. Save the job ID and query
`client.Organization.Job` separately. Only `job.Succeeded()` confirms
successful completion. See the [replacement guide](docs/enterprise_contacts/organization.md).

### Send an application message

Build the recipient and content separately. The client obtains an access
token, encrypts the message and checks the Youdu status.

```go
if err := client.Messages.Send(ctx, youdu.ToUser("10001"), youdu.Text("你好")); err != nil {
    return err
}
```

Use `youdu.ToUsers("10001", "10002").WithDepartments(7, 9)` for a mixed
audience or `youdu.ToDepartments(7, 9)` for departments alone. Empty
selections and department ID 0 fail locally. Only `youdu.ToAll()` selects
the entire organization.

Use the same method with `youdu.Image(mediaID)`, `youdu.File(mediaID)`,
`youdu.Link(title, url)`, `youdu.News(articles...)` or `youdu.ExternalLinks(links...)`.
Images and files require an existing media ID. News and external link messages
each accept one to five items.

For notifications, use `youdu.System{...}`, `youdu.IncomingSMS(from, content)`
or `youdu.Mail{...}`. Create separate clients with the credentials for
system messages and enterprise mail. SMS forwards replies received by a
gateway. Mail accepts Youdu users or up to 1,000 mailbox accounts via
`youdu.ToEmails(addresses...)`.

`Messages.Send` returns only an error. Check for `*youdu.Error` with
`errors.As` to inspect a business failure. If the connection drops, check
delivery before resending. See the [application message guide](docs/enterprise_application/enterpriseMessage.md#应用消息)
and [runnable example](example_message_test.go).

### Badges and popups

Use `client.Messages.SetBadge(ctx, youdu.BadgeRequest{Account: "10001", Count: 0})`
to clear a badge. Use `client.Messages.Popup(ctx, to, youdu.PopupRequest{Tip: "你好"})`
to notify users or departments. Both methods encrypt the request without
fetching an access token. The SDK makes one attempt per call.
See the [badge and popup examples](docs/enterprise_application/popWindowMessage.md).

### Manage multi-user sessions

Include the creator and at least two other accounts. The SDK sets the session
type to `multi`. One-to-one conversations need no creation step.

```go
session, err := client.Sessions.Create(ctx, youdu.CreateSessionRequest{
    Title:   "Release planning",
    Creator: "10001",
    Members: []string{"10001", "10002", "10003"},
})
if err != nil {
    return err
}
```

Use `client.Sessions.Get(ctx, session.ID)` to fetch the current state.
`client.Sessions.Update` accepts a title change, member additions and removals
in one call. Only queries are eligible for automatic retries.
See the [session guide](docs/session_manage/README.md) for examples and migration notes.

### Send a session message

Pass the sender's account and choose one target. Use `youdu.Direct(account)`
for a single recipient or `youdu.InSession(session.ID)` for an existing session.

```go
return client.Sessions.Send(ctx, "10001", youdu.Direct("10002"), youdu.Text("你好"))
```

Text and images work with both messaging services. For conversations, use
`youdu.SessionFile(mediaID, name, size)`, `youdu.Voice(mediaID)` or
`youdu.Video(mediaID)` to send other uploaded media.
See the [session message examples](docs/session_message/sendSessionMessage.md).

### Upload and download media

Choose `youdu.ImageUpload`, `youdu.FileUpload`, `youdu.VoiceUpload` or
`youdu.VideoUpload` and pass a name and an `io.Reader`.

```go
uploaded, err := client.Media.Upload(ctx, youdu.FileUpload("report.pdf", src))
if err != nil {
    return err
}
return client.Messages.Send(ctx, youdu.ToUser("10001"), youdu.File(uploaded.ID))
```

By default, uploads read to EOF. If you know the remaining byte count, use
`youdu.FileUpload("report.pdf", src).WithSize(size)` to have the SDK verify it.
The caller retains ownership of the reader. Upload returns a `*youdu.MediaInfo`
with the assigned ID, the submitted name and the actual byte count. For
a session file, pass `uploaded.SessionFile()` to `client.Sessions.Send`
without making a second request for metadata.

Use `client.Media.Info(ctx, mediaID)` to get a file's name and size, or
`client.Media.Download(ctx, mediaID, dst)` to write the verified contents
to an `io.Writer` and return the same metadata. The caller closes the writer.
The default plaintext limit is 32 MiB per file. See the
[media guide](docs/media/README.md) for limits and migration examples.

### Read a custom menu export

Verify the redirect's `token` with `client.SSO.Identify(ctx, token)` and
authorize the account for the requested `file_id`. Then call
`client.Menus.Download(ctx, fileID, dst)` to write the decrypted ZIP.
Use `youdu.ReadArchive(src, size, maxExpanded)` to read messages in order
and look up attachments by ID. The [custom menu guide](docs/menu/README.md)
shows how to set separate limits for the ZIP and its expanded contents.

### Application access tokens

Reuse one client per application. Authenticated methods fetch a token on
first use and share a refresh across concurrent callers. The client renews
the token 10% before its `expireIn` lifetime ends, up to ten minutes early.
Cancelling a call stops its wait. The refresh continues while others need it.
Remove explicit `client.GetToken(ctx)` calls when migrating from v2.
The SDK selects the token for each authenticated request.

To share tokens across clients or with code outside the SDK, implement
[`youdu.TokenProvider`](token.go) and pass it to the constructor. This
replaces both fetching and caching. External code can call `provider.Token`
with the same application key. The built-in cache is private.

```go
shared, err := youdu.NewClient(baseURL, buin, appID, aesKey,
    youdu.WithTokenProvider(provider),
)
if err != nil {
    return err
}
if _, err := shared.Users.Get(ctx, "10001"); err != nil {
    return err
}
```

Both provider methods must be safe for concurrent use. Each authenticated
attempt, including a retry after backoff, calls `Token`. Key entries by
`TokenKey{BaseURL, Buin, AppID}`, including any proxy path. In
`Invalidate(key, token)`, remove the entry only if the cached token still
matches. This protects a fresh token from a late response.

### Retry behavior

- The SDK retries an eligible query at most once, including when you supply
  an HTTP client. The request body must be replayable. The SDK never retries
  message sends, deletions (including by GET), token requests or sign-ins.
- By default, transport failures considered recoverable, HTTP 429 and 5xx
  responses except 501 trigger a retry after 100 ms. A valid `Retry-After`
  replaces that delay. If it exceeds one second or is invalid, the SDK returns
  the failure. Cancelling the context interrupts the wait.
- Youdu errors `100001` and `100002` invalidate the rejected application token.
  A safe query can fetch a replacement and retry within the same one-retry
  limit as HTTP and transport failures. Writes return the error immediately.
  The next authenticated call obtains a new token.
- `WithoutRetries()` disables SDK retries. When combined with `WithRetryPolicy`,
  the last option wins.
- `WithRetryPolicy` replaces the decision for eligible failures. The policy gets
  the API path (e.g. `/cgi/user/get`), the completed attempt number (1),
  the HTTP status (0 for transport errors), and an error. The error is nil
  for HTTP failures and a redacted `*youdu.Error` for rejected tokens.
- `WithHTTPClient` preserves the supplied client's transport and redirect policy.
  With the default transport or an explicit `*http.Transport`, the SDK blocks
  transparent replays on reused connections, including for GET deletions.
  A custom `RoundTripper` may still replay writes. If it already retries,
  add `WithoutRetries()` to avoid stacking retries.
- The default HTTP client does not follow redirects. If a custom client
  follows a redirect, the SDK does not retry the redirected operation.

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

### Verify and decode callbacks

Import `github.com/addcnos/youdu/v3/callback` and create one codec per
application with its callback signing token. Reuse the codec across requests.

For a message application, mount a handler on your existing HTTP server.
Here `acceptText` durably accepts the message using its package ID for
deduplication. Return success only after acceptance.

```go
handler := callback.NewAppMessageHandler(codec)
handler.Handle(callback.KindText, func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
    if err := acceptText(ctx, ev.PackageID, ev.FromUser, ev.AppMessage.Content); err != nil {
        return callback.Reply{}, err
    }
    return callback.Success(), nil
})
mux.Handle("/youdu", handler)
```

For [session audit callbacks](docs/callback/README.md#会话审计), use a
separate endpoint with `callback.NewSessionHandler(auditCodec)`. Register
the original message kinds and read `ev.Session.Parts` in order. A single
image and a mixed message can both arrive as `callback.KindComplex`.

For [third-party sign-in](docs/callback/README.md#第三方认证回调), mount
`callback.NewAuthHandler(authCodec, verify)`. Only `callback.AuthAccepted`
with a nil error authorizes a login. For [directory replacement notifications](docs/callback/README.md#全量覆盖完成通知),
use `callback.NewJobHandler(jobCodec, receive)` and acknowledge each receipt
separately from the reported job outcome.

For manual dispatch, first verify the signed envelope and then parse the
application-specific fields.

```go
codec, err := callback.New(buin, appID, aesKey, callbackToken)
if err != nil {
    return err
}
event, err := codec.Parse(query, envelope)
if err != nil {
    return err
}
msg, err := callback.ParseAppMessage(event)
if err != nil {
    return err
}
fmt.Println(event.Kind, event.PackageID, msg.MediaID)
```

`Parse` verifies the signature and destination before decryption. Keep
`event.Raw` private. Use `codec.Encode` after handling the event to return
the appropriate status or encrypted result. See the
[callback guide](docs/callback/README.md) for limits, SMS reports and
migration from `NewReceive`.

## Contributing

Run `go test -race ./...` and `make lint` before opening a pull request against
`3.x`. Tests use synthetic data and local servers.

[![](https://contributors-img.web.app/image?repo=addcnos/youdu)](https://github.com/addcnos/youdu/graphs/contributors)

## License

[MIT License](LICENSE) © 2022-2023 addcnos
