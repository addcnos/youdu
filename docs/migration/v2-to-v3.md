# Migrate from v2 to v3

[All guides](../README.md) · [v2 documentation](https://github.com/addcnos/youdu/tree/2.x/docs) · [API coverage](../../feature.md)

Start with client construction, then migrate callers one service at a time.
Use the [method tables](#find-a-replacement-method) to locate each old name.

## Install v3 and create a client

Use Go 1.26.0 or later. In your application module, run the following command.

```sh
go get github.com/addcnos/youdu/v3
```

Change the import path from `github.com/addcnos/youdu/v2` to
`github.com/addcnos/youdu/v3`. Replace the old `Config` argument with the
server URL, enterprise ID, application ID and Base64 AES key. Handle the
constructor error before using the client.

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey)
if err != nil {
	return err
}
```

Include the URL scheme and any proxy prefix. Reuse one client per application.
Use `youdu.Option` for client settings and `youdu.RequestOption` at the end
of a service call. See [client setup](../client.md).

- Remove `GetToken` calls. The SDK manages tokens automatically. Use
  `WithTokenProvider` to supply an external cache or share tokens across clients.
- Remove `WithEncryptor`, `NewEncryptor`, `NewEncryptorWithConfig`, `Encryptor`
  and `RawData`. The outbound client owns encryption. For incoming requests
  use the [callback package](#migrate-callbacks).
- Replace `NewRetryableHTTPClient`, `RetryableHTTPClientOption` and
  `WithRetryableHTTPClient*` with [SDK retry options](../errors.md#customize-retries).
  If an injected HTTP client retries requests itself, check for duplicate writes.

## Find a replacement method

The tables omit the `client.` prefix. Keep the first `ctx` argument on
business calls. Complex request structs are passed by value. Update test
doubles to implement the relevant service interface, including
`MessageService.SetBadge`, `MessageService.Popup` and `SessionService.Send`.

### Directory and sign-in

| v2 | v3 |
| --- | --- |
| `GetUser` | [`Users.Get`](../contacts/users.md#get-a-user) |
| `GetDeptUserList` | `Users.List` |
| `GetDeptUserSimpleList` | `Users.ListSummaries` |
| `CreateUser` | `Users.Create` |
| `UpdateUser` | `Users.Update` |
| `UpdateUserPosition` | `Users.UpdatePosition` |
| `GetUserEnableState` | [`Users.State`](../contacts/employment.md) |
| `UpdateUserEnableState` | `Users.SetState` |
| `DeleteUser` | `Users.Delete` (GET, never retried by the SDK) |
| `BatchDeleteUser` | `Users.BatchDelete` |
| `GetDeptList` | [`Departments.List`](../contacts/departments.md), with 0 for the root |
| `GetDeptAliasList` | `Departments.Aliases` |
| `GetDeptIDByAlias` | `Departments.IDByAlias` |
| `CreateDept` | `Departments.Create` returns the new ID and an error |
| `UpdateDept` | `Departments.Update` |
| `DeleteDept` | `Departments.Delete` |
| `GetGroupInfo` | [`Groups.Get`](../contacts/groups.md) |
| `GetGroupList` | `Groups.List` or `Groups.ListByUser` |
| `IsGroupMember` | `Groups.IsMember` |
| `CreateGroup` | `Groups.Create` returns the new ID and an error |
| `UpdateGroup` | `Groups.Rename` |
| `AddGroupMember` | `Groups.AddMembers` |
| `DelGroupMember` | `Groups.RemoveMembers` |
| `DeleteGroup` | `Groups.Delete` |
| `Identify` | [`SSO.Identify`](../auth/sso.md) returns `*youdu.Identity` |

Read a single object from `*T` and iterate lists directly as `[]*T`.
For example, replace `DeptUserListResponse.UserList` with the value from
`Users.List` and read `identity.Account` directly after sign-in.

- User profiles, summaries, create and update requests, and snapshots use
  `ID`. `UpdatePositionRequest` and `SetAuthRequest` use `UserID`. Use
  `DeptIDs` for memberships and `Positions` for department roles.
- Omit a pointer field to preserve the old value. Use `new("")` or `new(0)`
  to send explicit empty or zero values. For `Users.Update`, a non-nil
  empty slice sends an empty array. See [partial updates](../contacts/users.md#update-a-profile).

### Application messages

Use [`Messages.Send(ctx, to, body)`](../messages/send.md) in place of
`SendMessage` and the specialized methods. Remove manual `MsgType` fields
and `MsgType*` constants. Build recipients separately with `ToUser`,
`ToUsers` or `ToDepartments`. Only `ToAll()` selects everyone.

| v2 | v3 body or call |
| --- | --- |
| `SendTextMessage` | `youdu.Text(content)` |
| `SendImageMessage` | `youdu.Image(imageID)` |
| `SendFileMessage` | `youdu.File(fileID)` |
| `SendLinkMessage` | `youdu.Link(title, url)`, add `.WithSSO()` for the former `action=1` |
| `SendMpNewsMessage` | `youdu.News(articles...)`, with `Article.ShowCover` for inline covers |
| `SendExLinkMessage` | `youdu.ExternalLinks(links...)` |
| `SendSysMessage` | `youdu.System` with ordered `Parts` |
| `SendPopWindowMessage` | [`Messages.Popup(ctx, to, req)`](../messages/popup.md) |

For popups, replace `MessagePopWindow` with `PopupRequest` and `PopMode`
with `Mode`. Remove `SpecialRequest` and `SpecialRequestType`. The SDK sets
`app_id` and `msg_encrypt`.

### Sessions and media

| v2 | v3 |
| --- | --- |
| `CreateSession` | [`Sessions.Create`](../sessions/manage.md) with `Members`. Omit `Type`. |
| `GetSession` | `Sessions.Get(ctx, id)` |
| `UpdateSession` | `Sessions.Update` with `ID`, `Operator`, `AddMembers` and `RemoveMembers` |
| `SendSessionMessage` | [`Sessions.Send(ctx, sender, target, body)`](../sessions/messages.md) |
| `SendTextSessionMessage` | `youdu.Text(content)` |
| `SendImageSessionMessage` | `youdu.Image(imageID)` |
| `SendFileSessionMessage` | `youdu.SessionFile(id, name, size)` or `media.SessionFile()` |
| `SendVoiceSessionMessage` | `youdu.Voice(voiceID)` |
| `SendVideoSessionMessage` | `youdu.Video(videoID)` |
| `UploadMedia` | [`Media.Upload`](../media/files.md) with a typed upload request |
| `SearchMedia` | `Media.Info(ctx, mediaID)` |
| `GetMedia` | `Media.Download(ctx, mediaID, dst)` |

Use `Direct(account)` or `InSession(sessionID)` for the target. Session
management returns `*youdu.Session` with `ID`, `Members` and an `int64`
version. Use `youdu.SessionTypeMulti` for the type. In an update, omit
`Title` to keep it. Empty membership lists are omitted.

Media calls return `*youdu.MediaInfo`. Read `ID` in place of `MediaID`.
Supply an `io.Reader` for uploads and an `io.Writer` for downloads.
Your code closes both. Review the [buffer limits](../media/files.md#limits-and-streams).

## Migrate callbacks

Replace `NewReceive` and `Receive.Decrypt` with
[`callback.New`](../callbacks/README.md#create-a-codec) and an HTTP handler
for the appropriate application. For manual HTTP integration, replace
`ReceiveRequest` with `callback.Envelope` and use
[`codec.Parse` followed by the endpoint parser](../callbacks/protocol.md).

`callback.AppMessage` replaces the separate incoming text, media and file
structures. Read attachment details via `MediaID`. Handle parse failures
directly. The old `ErrReceiveEmptyEncrypt` and `ErrReceiveEmptyData` errors
have no one-to-one replacements.

## Check the upgrade

1. Handle `error` directly for writes. For other calls, check the error
   before reading the result. [Distinguish HTTP failures from Youdu errors](../errors.md).
2. Test timeout and redelivery handling. Respond to login checks synchronously
   and track [directory job outcomes](../contacts/organization.md) separately from receipt.
3. Run `go mod tidy` and `go test ./...` in your application. Check the
   [compatibility notes](../reference/compatibility.md) for the server you deploy to.
