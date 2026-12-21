# 从 v2 迁移到 v3

v3 将 `Client` 上的业务方法移入服务接口。升级时先替换初始化，再按编译错误逐组迁移，最后核对重试和回调行为。仍需维护 v2 时，使用 [2.x 分支的示例](https://github.com/addcnos/youdu/tree/2.x/docs)。

[旧方法对照](#旧方法对照) · [错误与重试](#错误与重试) · [回调](#接收回调) · [部署前核对](verification-v3.md#待核实的协议差异)

## 先跑通一个调用

准备 Go 1.26.0 或更高版本。在使用 SDK 的模块中试用 `3.x` 开发分支，业务代码的导入路径从 `github.com/addcnos/youdu/v2` 改为 `github.com/addcnos/youdu/v3`。

```sh
go get github.com/addcnos/youdu/v3@3.x
```

原来需要构造 `Config` 和 `TextMessageRequest`。以下 v3 示例保留同一业务流程，先查账号，再向查到的用户发送文本。`baseURL` 需要包含 HTTP 或 HTTPS 协议，可以带反向代理路径。`aesKey` 直接使用应用后台的 Base64 密钥。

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

在 SDK 仓库根目录运行 `go test -count=1 -v -run '^TestMigrationExample$' .`，可用[模拟服务](../example_migration_test.go)验证此流程。实际接入时，查询和发送会访问你的服务器。长驻服务宜在启动时为每个应用创建一个客户端并复用，给每次调用传递有截止时间的 `ctx`。

## 构造与选项

| v2 用法 | 迁移操作 |
| --- | --- |
| `youdu.NewClient(&youdu.Config{...})` | 按 `baseURL, buin, appID, aesKey` 传参并检查 `error`。构造时校验配置，不请求服务器。 |
| `ClientOption` 或直接修改客户端 | 使用 `youdu.Option`。需要替换测试实现时，给 `client.Users` 等字段赋一个实现对应公开服务接口的值。 |
| `WithEncryptor`、`NewEncryptor`、`NewEncryptorWithConfig`、`Encryptor`、`RawData` | 主动请求的加解密由客户端负责。独立原始加密器没有直接替代项。接收事件使用下方的 `callback` 包。 |
| `client.GetToken(ctx)` | 删除业务请求前的手动取值。需在 SDK 外取值时，使用自己注入的 `TokenProvider`。内置缓存不提供公开读取方法。 |

构造选项按顺序应用，遇到首个错误立即返回。业务方法末尾可传 `...youdu.RequestOption`。`WithUserAgent` 同时适用于两个范围，`WithRequestHeader` 只影响当前请求。

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey, youdu.WithUserAgent("directory/1"))
if err != nil {
	return err
}
user, err := client.Users.Get(ctx, "00123",
	youdu.WithUserAgent("lookup/1"),
	youdu.WithRequestHeader("X-Request-ID", requestID),
)
if err != nil {
	return err
}
return client.Messages.Send(ctx, youdu.ToUser(user.ID), youdu.Text("你好"))
```

查询使用 `lookup/1`，发送恢复 `directory/1`。账号和群 ID 按字符串传递，保留前导零。SDK 负责 URL 编码。

反向代理需要指定虚拟主机时，使用 `youdu.WithRequestHeader("Host", "directory.example.org:8443")`。它设置本次请求的 `http.Request.Host`，连接地址仍取自 `baseURL`。改变 Host 后，SDK 会关闭本次请求的自动重试。

## 旧方法对照

下表省略 `client.` 前缀。完整的方法、路径、示例和回归测试见[功能表](../feature.md)。

| 场景 | v2 | v3 |
| --- | --- | --- |
| [用户查询](enterprise_contacts/users.md#获取用户信息) | `GetUser`、`GetDeptUserList`、`GetDeptUserSimpleList` | `Users.Get`、`Users.List`、`Users.ListSummaries` |
| [用户写入](enterprise_contacts/users.md#创建用户) | `CreateUser`、`UpdateUser`、`UpdateUserPosition` | `Users.Create`、`Users.Update`、`Users.UpdatePosition` |
| [激活状态与删除](enterprise_contacts/users.md#查询用户激活状态) | `GetUserEnableState`、`UpdateUserEnableState`、`DeleteUser`、`BatchDeleteUser` | `Users.State`、`Users.SetState`、`Users.Delete`、`Users.BatchDelete` |
| [部门查询](enterprise_contacts/departments.md) | `GetDeptList`、`GetDeptAliasList`、`GetDeptIDByAlias` | `Departments.List(ctx, id)`、`Departments.Aliases`、`Departments.IDByAlias`。根部门用 `0`。 |
| [部门写入](enterprise_contacts/departments.md#创建部门) | `CreateDept`、`UpdateDept`、`DeleteDept` | `Departments.Create`、`Departments.Update`、`Departments.Delete` |
| [群查询](enterprise_contacts/groups.md) | `GetGroupInfo`、`GetGroupList`、`IsGroupMember` | `Groups.Get`、`Groups.List` 或 `Groups.ListByUser`、`Groups.IsMember` |
| [群写入](enterprise_contacts/groups.md#创建群) | `CreateGroup`、`UpdateGroup`、`DeleteGroup`、`AddGroupMember`、`DelGroupMember` | `Groups.Create`、`Groups.Rename`、`Groups.Delete`、`Groups.AddMembers`、`Groups.RemoveMembers` |
| [单点登录](sso/README.md) | `Identify` | `SSO.Identify(ctx, token)` 返回 `*youdu.Identity`。读取 `Account` 和 `Name`，无需再解包 `userInfo`。 |
| [会话](session_manage/README.md) | `CreateSession`、`GetSession`、`UpdateSession` | `Sessions.Create`、`Sessions.Get`、`Sessions.Update` |
| [素材](media/README.md#从旧接口迁移) | `UploadMedia`、`SearchMedia`、`GetMedia` | `Media.Upload`、`Media.Info`、`Media.Download`。均返回 `*youdu.MediaInfo`，下载正文写入 `io.Writer`。 |
| [弹窗](enterprise_application/popWindowMessage.md#弹窗消息) | `SendPopWindowMessage` | `Messages.Popup(ctx, to, req)`，收件人单独指定。 |

### 请求与返回值

- 用户资料、简表、创建和更新用户的请求以及组织快照均以 `ID` 表示用户账号。`UpdatePositionRequest` 和 `SetAuthRequest` 通过 `UserID` 引用用户。所属部门用 `DeptIDs`，各部门职务用 `Positions`。
- 复杂请求按值传递。局部更新的可选指针字段用 `nil` 表示省略，`new("")`、`new(0)` 显式传空字符串或零。
- 更新用户时，`UpdateUserRequest.DeptIDs` 和 `UpdateUserRequest.Attributes` 为 `nil` 时省略，非 nil 空切片会发送 `[]`。先在目标环境确认清空效果。创建用户时，空的 `CreateUserRequest.Attributes` 会省略，且至少要指定一个部门。
- 更新会话时，`UpdateSessionRequest` 的 `AddMembers` 和 `RemoveMembers` 为空时都会省略。若也没提供 `Title`，SDK 会拒绝这次没有变更的请求。
- 通讯录单条对象返回 `*T`，对象列表返回 `[]*T`。例如 `Users.Get` 返回 `*youdu.User`，`Users.ListSummaries` 返回 `[]*youdu.UserSummary`。先处理 `err` 再读结果。无业务数据的调用只返回 `error`。
- 文件输入输出流由调用方关闭。SDK 默认限制单个明文文件为 32 MiB，可通过 `WithFileLimit` 调整。上传和下载均涉及缓冲，服务端另有限制。

```go
return client.Users.Update(ctx, youdu.UpdateUserRequest{
	ID:    "00123",
	Phone: new(""), // 显式清空座机号码，未指定的字段保持不变
})
```

### 消息发送

`SendMessage`、`SendSessionMessage` 及其通用请求类型已移除。用 `Messages.Send(ctx, to, body)` 或 `Sessions.Send(ctx, sender, target, body)`，由内容类型决定 `msgType`。删除手填的 `MsgType` 和 `MsgType*` 常量。

| 旧入口 | v3 消息内容写法（按左列顺序对应） |
| --- | --- |
| `SendTextMessage`、`SendImageMessage`、`SendFileMessage` | `Text`、`Image`、`File` |
| `SendLinkMessage`、`SendMpNewsMessage`、`SendExLinkMessage`、`SendSysMessage` | `Link`、`News`、`ExternalLinks`、`System{...}` |
| `SendTextSessionMessage`、`SendImageSessionMessage`、`SendFileSessionMessage` | `Text`、`Image`、`SessionFile`。上传文件后可直接使用 `media.SessionFile()`。 |
| `SendVoiceSessionMessage`、`SendVideoSessionMessage` | `Voice`、`Video` |

[应用消息](enterprise_application/enterpriseMessage.md#从旧版迁移)使用 `ToUser`、`ToUsers` 或 `ToDepartments`，只有显式 `ToAll()` 才选择全员。空名单和部门 ID `0` 会报错。[会话消息](session_message/sendSessionMessage.md#从旧接口迁移)使用 `Direct(account)` 或 `InSession(sessionID)`，并单独传入发送人。

## 错误与重试

HTTP 200 仍可能包含业务错误。用标准库 `errors.As` 提取 `*youdu.Error` 时，纯 HTTP 失败也会匹配。此时 `HTTPStatus` 记录状态码，`Code` 为零表示没有取得业务错误码。取消和超时可用 `errors.Is` 检查。下面的片段需要导入 `errors` 和 `fmt`。

```go
err := client.Messages.Send(ctx, youdu.ToUser(account), youdu.Text("你好"))
var apiErr *youdu.Error
if errors.As(err, &apiErr) && apiErr.Code != 0 {
	return fmt.Errorf("发送失败，HTTP %d，业务码 %d: %w", apiErr.HTTPStatus, apiErr.Code, err)
}
return err
```

- SDK 最多重试一次明确可重放的查询。发送、删除、认证等操作不自动重发。写入后超时请先核对结果，避免重复投递。
- 用 `context.WithTimeout` 限制整个调用的耗时，包含获取凭证和查询重试。`WithHTTPClient` 保留传入客户端的超时、传输和重定向设置。使用默认传输或显式传入 `*http.Transport` 时，SDK 会阻止复用连接断开后透明重发 GET 删除等请求。
- SDK 的默认重试策略仍然生效。用 `WithRetryPolicy` 自定义策略，或用 `WithoutRetries()` 关闭 SDK 重试。两者同时传入时，最后一个生效。
- v3 移除了 `NewRetryableHTTPClient`、`RetryableHTTPClientOption` 和全部 `WithRetryableHTTPClient*` 选项。只需要查询重试时，直接用 `NewClient`。如果已有客户端自行重试，传入 `youdu.WithHTTPClient(httpClient)` 和 `youdu.WithoutRetries()`，并检查客户端是否会重复发送写请求。
- 内置凭证按客户端缓存，同一应用客户端的并发刷新会合并。`100001` 和 `100002` 使被拒绝的旧凭证失效。安全查询与传输故障共用一次重试预算，写请求直接返回错误。
- `WithTokenProvider` 完整替换取值与缓存。按 `TokenKey{BaseURL, Buin, AppID}` 隔离，用并发安全的 `Token` 和 `Invalidate` 实现共享。仅清除仍与被拒绝值相同的令牌。详见[凭证接口](../token.go)和[重试规则](../README.md#retry-behavior)。

## 接收回调

将 `NewReceive` 和 `Receive.Decrypt` 迁到 `github.com/addcnos/youdu/v3/callback`。调用 `callback.New(buin, appID, aesKey, callbackToken)` 并处理错误。最后一个参数取该接收地址对应的签名 Token。普通应用消息使用管理后台的回调配置，全量覆盖完成通知使用提交任务时指定的 `OrganizationCallback.Token`。应用访问令牌和单点登录身份令牌均不能用于验签。

1. [HTTP 集成](callback/README.md#http-接入)按事件选择 `NewAppMessageHandler`、`NewSessionHandler`、`NewAuthHandler` 或 `NewJobHandler`。应用消息处理器通过 `Handle` 注册消息类型。
2. [自行接收](callback/README.md#解析事件)时，将 `ReceiveRequest` 换为 `callback.Envelope`。将原始查询参数和信封交给 `codec.Parse` 验签并解密，再用 `ParseAppMessage` 等读取业务字段。应答通过 `codec.Encode` 编码。
3. 可靠接收后再应答，按应用和可用的 `PackageID` 做幂等处理。会话事件可能没有包 ID，可结合非零 `MessageID` 或业务标识去重，避免用空 ID 合并不同事件。认证需同步给出结果。全量覆盖通知的接收确认和任务成功是两件事，按[目标环境的应答规则](callback/README.md#全量覆盖完成通知)配置。

参考[两种回调示例](../callback/example_test.go)。升级完成后在业务模块运行 `go mod tidy` 和 `go test ./...`，并在隔离环境复验用到的[协议差异](verification-v3.md#待核实的协议差异)。
