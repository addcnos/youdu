[查看所有](./README.md)

## 发送消息

使用 [v3 客户端](../../README.md#v3-client-in-development)的 `client.Sessions.Send(ctx, sender, to, body, opts...)`。
`sender` 是发送者的有度账号。每次选择一个目标，五类消息都适用于单聊和多人会话。

| 发送目标 | 写法 | 请求中的目标字段 |
| --- | --- | --- |
| 单个成员 | `youdu.Direct("10002")` | `receiver` |
| 已有的多人会话 | `youdu.InSession(session.ID)` | `sessionId` |

单聊直接发送。多人会话的 `session.ID` 来自[创建或查询会话](../session_manage/README.md)的结果。
下面每段示例可单独使用，`imageID`、`fileID`、`voiceID` 和 `videoID` 都是已上传素材的 ID。

### 文本消息

```go
return client.Sessions.Send(ctx, "10001", youdu.Direct("10002"), youdu.Text("你好 👋"))
```

### 图片消息

```go
return client.Sessions.Send(ctx, "10001", youdu.InSession(session.ID), youdu.Image(imageID))
```

### 文件消息

会话文件需要传入素材 ID、文件名和实际字节数。大小使用 `int64`，不能为负数，0 会原样发送。
刚上传普通文件时，可以从上传结果直接构造会话消息，无需再向服务端查询文件名和大小。

```go
media, err := client.Media.Upload(ctx, youdu.FileUpload("会议记录.pdf", src))
if err != nil {
    return err
}
return client.Sessions.Send(ctx, "10001", youdu.InSession(session.ID), media.SessionFile())
```

已有文件信息时仍可使用 `youdu.SessionFile`。应用消息使用 `youdu.File(fileID)`。

```go
file := youdu.SessionFile(fileID, "会议记录.pdf", 123456)
return client.Sessions.Send(ctx, "10001", youdu.InSession(session.ID), file)
```

### 语音消息

```go
return client.Sessions.Send(ctx, "10001", youdu.Direct("10002"), youdu.Voice(voiceID))
```

### 视频消息

可以在末尾传入仅对这次发送生效的请求选项。

```go
return client.Sessions.Send(ctx, "10001", youdu.InSession(session.ID), youdu.Video(videoID),
    youdu.WithRequestHeader("X-Request-ID", "session-video-1"),
)
```

### 校验与错误处理

- 发送者和单聊接收者各填一个账号。空目标、空白文本、无效素材 ID 等会在获取应用 Token 前被拒绝。
- 方法只返回 `error`。遇到 HTTP 状态错误或有度业务错误，可用 `errors.As` 匹配 `*youdu.Error`。接收者不存在时，服务端会返回失败。
- SDK 不会自动重发。连接中断时，服务端可能已经收到消息，请先核实投递结果。使用 `WithHTTPClient` 时，请检查传入客户端的重试和重定向策略，避免重复投递。
- [服务端文档](https://youdu.cn/doc#41-143)的概述还提到外链和图文，但未给出会话发送结构。当前仅支持上面的五类内容。

### 从旧接口迁移

将 `Client.SendSessionMessage` 和各类专用发送方法改为 `client.Sessions.Send`。
旧的 `InterfaceSessionMessageRequest`、`SessionMessageResponse` 和下表中的请求类型已移除。
将 `Sender` 作为单独参数传入，用 `Direct` 或 `InSession` 选择目标。SDK 根据内容设置 `msgType`。

| 旧方法及请求类型 | 新的消息内容 |
| --- | --- |
| `SendTextSessionMessage`、`TextSessionMessageRequest` | `youdu.Text(content)` |
| `SendImageSessionMessage`、`ImageSessionMessageRequest` | `youdu.Image(imageID)` |
| `SendFileSessionMessage`、`FileSessionMessageRequest` | `youdu.SessionFile(fileID, name, size)` |
| `SendVoiceSessionMessage`、`VoiceSessionMessageRequest` | `youdu.Voice(voiceID)` |
| `SendVideoSessionMessage`、`VideoSessionMessageRequest` | `youdu.Video(videoID)` |

自定义 `SessionService` 的实现和测试替身需要补齐 `Send`。原有 `Create`、`Get` 和 `Update` 的签名保持不变。
