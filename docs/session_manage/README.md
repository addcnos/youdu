[查看所有](../README.md)

## 会话管理

使用 [v3 客户端](../../README.md#v3-client-in-development)的 `client.Sessions` 管理多人会话。
以下示例按顺序执行，共用 `client` 和 `ctx`。单聊无需创建会话。

### 创建会话

标题和创建者账号各限 1 到 64 个字符。`Members` 至少提供三个不同的账号，其中必须包含 `Creator`。
请将每个账号作为单独的元素传入，SDK 会自动填写会话类型 `multi`。

```go
session, err := client.Sessions.Create(ctx, youdu.CreateSessionRequest{
    Title:   "上线讨论",
    Creator: "10001",
    Members: []string{"10001", "10002", "10003"},
})
if err != nil {
    return err
}
```

### 获取会话

保存创建结果中的 `session.ID`，后续可直接按 ID 查询。传入原始值即可，SDK 会对查询参数进行 URL 编码。
下面的请求头只对这次查询生效。

```go
current, err := client.Sessions.Get(ctx, session.ID,
    youdu.WithRequestHeader("X-Request-ID", "session-lookup"),
)
if err != nil {
    return err
}
```

### 修改会话

提供会话 ID、操作者账号和至少一项变更。只增删成员时省略 `Title`，原来的标题会保留。

```go
updated, err := client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
    ID:            current.ID,
    Operator:      "10001",
    AddMembers:    []string{"10004"},
    RemoveMembers: []string{"10003"},
})
if err != nil {
    return err
}
```

也可以只改标题，或把标题和成员变更放在同一次请求里。

```go
_, err = client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
    ID:       updated.ID,
    Operator: "10001",
    Title:    new("上线复盘"),
})
return err
```

- `Title` 为 `nil` 时不发送该字段。`new("")` 会发送空字符串，[有度服务端文档](https://youdu.cn/doc#41-142)未说明是否允许清空标题。
- 空的成员列表会省略。同一账号不能重复出现，也不能同时加入和移除。SDK 会在获取 Token 前拒绝无效输入。
- 三个方法都返回 `(*youdu.Session, error)`。成功结果包含 `ID`、`Title`、`Owner`、`Members`、`Type` 和 `int64` 类型的 `Version`。
- 响应中的 `sessionId` 必须非空、拼写准确且只出现一次。查询和修改时还须与请求 ID 完全一致，否则 SDK 返回错误。修改请求可能已经生效，请先核对原会话。
- 失败时会话为 `nil`。对于 HTTP 状态错误和有度业务错误，可用 `errors.As` 提取 `*youdu.Error`，匹配成功后再读取错误码。参数校验失败、网络错误和请求取消可能返回其他类型的错误。
- SDK 默认只对查询中的可恢复错误或失效 Token 重试一次。创建和修改不会自动重试。写入后超时可能意味着服务端已经处理请求，请先核实结果。使用 `WithHTTPClient` 时，SDK 的重试策略仍然生效。如果传入的客户端自行重试，可用 `WithoutRetries()` 关闭 SDK 重试。

### 从旧接口迁移

| 旧接口或字段 | v3 用法 |
| --- | --- |
| `Client.CreateSession` | `client.Sessions.Create`，将 `Member` 改成 `Members`，移除请求中的 `Type` |
| `Client.GetSession` | `client.Sessions.Get(ctx, id)` |
| `Client.UpdateSession` | `client.Sessions.Update`，将 `SessionID`、`OpUser` 改成 `ID`、`Operator` |
| `AddMember`、`DelMember` | `AddMembers`、`RemoveMembers` |
| 更新时的 `Title` 字符串 | 传 `new(title)`，无需修改时省略 |
| `SessionResponse` | `*youdu.Session`，将 `SessionID`、`Member` 改成 `ID`、`Members`，版本号使用 `int64` |
| `SessionMultiType` 变量 | 使用常量 `youdu.SessionTypeMulti` 判断返回的会话类型 |
