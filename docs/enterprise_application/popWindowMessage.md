[查看所有](./README.md)

# 角标与弹窗

以下示例使用 [v3 客户端](../../README.md#v3-client-in-development) `client` 和调用方的 `ctx`。
两个方法都使用应用的 AppID 和 AES 密钥加密请求，无需获取应用 Token。每段示例可单独使用。

## 设置角标

[角标接口](https://youdu.cn/doc#41-139)每次设置一个成员的未读总数。`Count` 必须大于或等于 0，`Tip` 可省略。

```go
return client.Messages.SetBadge(ctx, youdu.BadgeRequest{
    Account: "10001",
    Count:   3,
    Tip:     "有 3 个待办事项",
})
```

将未读数设为 0 即可清除角标。SDK 会在请求中保留这个零值。

```go
return client.Messages.SetBadge(ctx, youdu.BadgeRequest{Account: "10001", Count: 0})
```

## 弹窗消息

[弹窗接口](https://youdu.cn/doc#41-140)要求至少提供 `Tip` 和 `URL` 中的一项。两项都有时，客户端优先打开 URL。

```go
return client.Messages.Popup(ctx, youdu.ToUser("10001"), youdu.PopupRequest{
    Tip: "你的报销申请已通过",
})
```

也可以指定多个成员和部门，设置窗口位置、显示时长和通知 ID。

```go
to := youdu.ToUsers("10001", "10002").WithDepartments(7)
return client.Messages.Popup(ctx, to, youdu.PopupRequest{
    URL:      "https://example.org/tasks/42",
    Title:    "待办事项",
    Duration: 10,
    Position: youdu.PopupBottomRight,
    Mode:     youdu.PopupModeWindow,
    NoticeID: "task-42-assigned",
}, youdu.WithRequestHeader("X-Request-ID", "req-42"))
```

- 接收范围可选成员、部门或两者组合，最多 1000 个账号和 100 个部门，不能用 `ToEmails`。部门 ID 必须为正数。`ToAll()` 会发送 `toDept="0"`，有度的弹窗文档未说明是否支持全员投递。
- `Duration` 按秒计，零值使用默认的 5 秒，`youdu.PopupForever` 表示不自动关闭。
- `Position` 默认居中，可选 `PopupTopLeft`、`PopupTopRight`、`PopupBottomRight` 或 `PopupBottomLeft`。`Width` 和 `Height` 可省略。
- `Mode` 默认沿用应用配置，也可选择 `youdu.PopupModeBrowser` 或 `youdu.PopupModeWindow`。
- `NoticeID` 对应 `notice_id`，用于防止同一通知重复弹窗。

## 错误处理与迁移

两个方法都只返回 `error`。有度返回非零业务码时，可用 `errors.As` 提取 `*youdu.Error`。
SDK 不会自动重试。写入后超时可能意味着服务端已收到请求，请先确认结果再决定是否重发。
使用 `WithHTTPClient` 时，请检查传入客户端的重试和重定向策略，避免重复发送弹窗。

原来的 `Client.SendPopWindowMessage` 已移除。将 `PopWindowMessageRequest` 的收件范围改用 `Recipient`，
将 `MessagePopWindow` 改用 `PopupRequest`，其中 `PopMode` 改为 `Mode`。
SDK 统一处理 `app_id` 和 `msg_encrypt` 两个外层字段，已移除 `SpecialRequest` 和 `SpecialRequestType`。
自行实现 `MessageService` 的测试替身也需要补齐 `SetBadge` 和 `Popup`。
