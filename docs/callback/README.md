[查看所有](../README.md)

# 回调协议

[有度回调通用规范](https://youdu.cn/doc#41-136)定义了请求签名、加密消息和应答格式。已有 HTTP 框架时，可以直接使用 `github.com/addcnos/youdu/v3/callback`，无需创建出站客户端。

### HTTP 接入

每个消息型应用分别用它的企业号、应用 ID、AES 密钥和回调签名 Token 创建 `codec`。将 `callback.NewAppMessageHandler(codec)` 挂到该应用对应的回调地址。下面的 `acceptText` 是业务方的接收函数，应先按应用和包 ID 去重，可靠接收后尽快返回。

```go
func textEndpoint(
    codec *callback.Codec,
    acceptText func(context.Context, string, string, string) error,
) http.Handler {
    h := callback.NewAppMessageHandler(codec)
    h.Handle(callback.KindText, func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
        err := acceptText(ctx, ev.PackageID, ev.FromUser, ev.AppMessage.Content)
        if err != nil {
            return callback.Reply{}, err
        }
        return callback.Success(), nil
    })
    return h
}
```

使用 `context` 和 `net/http`，例如 `mux.Handle("/youdu", textEndpoint(codec, acceptText))`。接收函数在请求上下文中同步运行，可被并发调用。重复注册同一类型会替换处理函数，传 `nil` 取消注册。已经开始的处理不受影响。

- 仅接受 POST，包含加密信封的完整请求体上限为 1 MiB。其他方法返回 405，超限返回 413。
- 验签失败或外层 `toBuin`、`toApp` 不匹配时返回 403。格式错误、解密失败、密文内 AppID 不匹配、事件与接收端类型不符或类型未知时返回 400。已支持却未注册的类型返回 404。
- 应用消息、会话审计和任务通知的处理函数返回错误或无效应答时，服务返回 500 并隐藏错误详情。登录验证函数返回错误时，服务用 HTTP 200 和 `errcode=-1` 表示认证服务异常。分发前或写回应答前发现请求已取消时返回 503。
- 有效应答使用 HTTP 200。JSON 应答的结果见 `errcode`。任务通知也可选择只回复明文包 ID。

### 应用消息

[应用消息](https://youdu.cn/doc#41-138)的发送人、包 ID 和创建时间在 `event` 上。HTTP 处理函数从 `event.AppMessage` 读取消息内容。自行处理请求时，先调用 `codec.Parse`，再调用 `callback.ParseAppMessage(event)`。解析成功后直接使用返回的 `*callback.AppMessage`，解析函数不会回填事件字段。

`callback.AppMessage` 是接收回调时的消息结构体。主动发送消息时，`client.Messages.Send` 接受的是 `youdu.AppMessage` 接口，详见[发送应用消息](../enterprise_application/enterpriseMessage.md)。

| 注册类型 | 消息字段 | 用途 |
| --- | --- | --- |
| `callback.KindText` | `Content` | 文本与表情 |
| `callback.KindImage` | `MediaID` | 用 [Media.Download](../media/README.md#下载素材文件) 下载图片 |
| `callback.KindFile` | `MediaID` | 下载文件 |
| `callback.KindSMS` | `Content`、`Mobiles` | 按收到的号码顺序交给短信网关 |

[会话审计](https://youdu.cn/doc#41-144)也有文本与文件消息。请为它单独配置应用和接收地址。应用消息必须包含包 ID、来源账号及创建时间。混入会话专属字段（如 `sessionId`、`receivers` 或 `broadcast`）的消息会被拒绝。其他扩展字段保留在 `event.Raw` 中。

文本和短信正文不能全为空白。为避免将损坏的字符交给业务，正文中出现 Unicode 替换字符 U+FFFD 时也会报错。文件回调兼容官方示例中的 `" media_id"` 与字段表中的 `"media_id"`，同时出现两者会报错。

### 短信发送结果

短信回调应等待网关结果。下例的 `sendSMS` 由业务方提供，返回成功号码、失败号码和调用错误。用 `ev.PackageID` 关联重投，避免重复发送。号码列表会加密写回应答，`nil` 列表会编码为空数组。

```go
handler.Handle(callback.KindSMS, func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
    msg := ev.AppMessage
    successful, failed, err := sendSMS(ctx, ev.PackageID, msg.Mobiles, msg.Content)
    if err != nil {
        return callback.Reply{}, err
    }
    return callback.SMSResult(successful, failed), nil
})
```

如果不需要逐个号码回报结果，业务处理完成后可返回 `callback.Success(), nil`。不要在日志中记录手机号、短信内容或原始事件。

### 会话审计

先确认有度服务端已启用消息审计插件，并在后台为消息审计应用配置独立的回调 URL。使用该应用的凭据创建 `codec`，将下例的处理器挂到这个地址。即使是同名的文本或文件事件，普通应用读取 `ev.AppMessage`，审计应用读取 `ev.Session`。

```go
func auditEndpoint(
    codec *callback.Codec,
    accept func(context.Context, *callback.Event) error,
) http.Handler {
    h := callback.NewSessionHandler(codec)
    receive := func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
        if err := accept(ctx, ev); err != nil {
            return callback.Reply{}, err
        }
        return callback.Success(), nil
    }
    for _, kind := range []string{
        callback.KindSessionCreate, callback.KindSessionUpdate,
        callback.KindText, callback.KindComplex, callback.KindImage,
        callback.KindFile, callback.KindAudio, callback.KindBroadcast, callback.KindSystem,
    } {
        h.Handle(kind, receive)
    }
    return h
}
```

`accept` 由业务方提供，可靠接收后尽快返回，避免有度重投。可用 `ev.Session.MessageID` 或 `ev.PackageID` 结合应用标识做幂等处理。两者都可能缺失，不能用零值统一去重。自行接入 HTTP 时，先用 `codec.Parse` 验签解密，再调用 `callback.ParseSession(ev)` 获取相同的会话数据，最后用 `codec.Encode(callback.Success())` 确认接收。

### 会话事件字段

[会话消息回调](https://youdu.cn/doc#41-144)保留原始 `ev.Kind`、`ev.FromUser`、`ev.CreateTime` 和 `ev.Raw`。下表列出 `ev.Session` 上的常用字段。

| 回调 | 注册类型 | 读取方式 |
| --- | --- | --- |
| 创建、修改会话 | `KindSessionCreate`、`KindSessionUpdate` | `SessionID`、`Version`、`Owner` 和 `Title`。创建时读取 `Type`、`Members`，修改时读取 `AddMembers`、`RemoveMembers`。`Title` 为 `*string`，`nil` 表示未提供标题，非空指针可以指向空字符串。 |
| 文本、文件、语音 | `KindText`、`KindFile`、`KindAudio` | `Parts[0]` 包含正文 `Content` 或附件的 `MediaID`、`Size`。文件另有 `Name`。 |
| 单图、混排 | `KindComplex`、`KindImage` | 顺序遍历 `Parts`。按每段的 `Kind` 读取文本、链接的 `Title` 和 `URL`，或图片的 `MediaID`、`Name` 和 `Size`。 |
| 广播、系统通知 | `KindBroadcast`、`KindSystem` | `Title` 和 `Parts` 为通知内容。`Receivers` 为实际接收人，`SelectedUsers` 和 `SelectedDepartments` 为手选范围。部门 ID 为 0 表示全选。系统通知可无发送人。 |

单聊的接收人见 `Receiver`，多人会话标识及版本见 `SessionID` 和 `Version`。消息 ID 和版本均为 `int64`。单图示例使用 `complex.image_id`，字段表使用 `image.media_id`，两者均解析为一段 `KindImage`。混排中的文本、链接、图片按原顺序保留，包括重复项。业务方应自行校验外部链接，避免记录原始审计数据。

### 第三方认证回调

启用[第三方认证](../enterprise_contacts/thirdAuth.md)前，先将登录回调地址挂到 `callback.NewAuthHandler`。它完成验签和解密，再同步调用业务方提供的验证函数。下例的 `check` 接收账号和用户输入的原始密码，返回账号是否存在、密码是否匹配以及调用错误。

```go
func authEndpoint(
    codec *callback.Codec,
    check func(context.Context, string, string) (exists, matched bool, err error),
) http.Handler {
    return callback.NewAuthHandler(codec, func(ctx context.Context, req *callback.AuthRequest) (callback.AuthResult, error) {
        exists, matched, err := check(ctx, req.UserID, req.Password)
        switch {
        case err != nil:
            return callback.AuthInternalError, err
        case !exists:
            return callback.AuthAccountNotFound, nil
        case !matched:
            return callback.AuthRejected, nil
        default:
            return callback.AuthAccepted, nil
        }
    })
}
```

按[认证回调](https://youdu.cn/doc#41-148)和[全局状态码](https://youdu.cn/doc#41-127)映射认证结果。HTTP 200 表示已返回登录决策，只有 `errcode=0` 允许登录。

| 验证结果 | SDK 返回值 | `errcode` |
| --- | --- | --- |
| 密码匹配 | `AuthAccepted, nil` | `0` |
| 密码错误 | `AuthRejected, nil` | `300002` |
| 账号不存在 | `AuthAccountNotFound, nil` | `300001` |
| 校验服务异常或超时 | `AuthInternalError` 或非空错误 | `-1` |

给外部校验调用设置超时并响应 `ctx` 取消。未提供验证函数、返回零值或未知结果、验证函数 panic 时，处理器都返回固定的内部错误。请求上下文已取消时返回 HTTP 503。仅在内存中校验 `req.Password`，不要记录、持久化或把它传给 `Auth.Set`。手动接入时对 `codec.Parse` 的结果调用 `callback.ParseAuth(ev)`，检查业务错误后再用 `codec.Encode(result.Reply())` 编码。发生错误时明确选择 `AuthInternalError`。

### 全量覆盖完成通知

[发起全量覆盖](../enterprise_contacts/organization.md#发起全量覆盖)时配置通知地址和签名 Token。用该 Token 与对应应用凭据创建 `codec`，在通知地址挂载以下处理器。仅接收 `sysOrgAssistant` 发来的 `event` 中类型为 `org_replace_all` 的结果。

```go
func jobEndpoint(
    codec *callback.Codec,
    record func(context.Context, *callback.JobEvent) error,
) http.Handler {
    return callback.NewJobHandler(codec, func(ctx context.Context, job *callback.JobEvent) (callback.Reply, error) {
        if err := record(ctx, job); err != nil {
            return callback.Reply{}, err
        }
        return job.Ack(), nil
    })
}
```

`record` 按 `JobID` 关联原任务，用 `PackageID` 识别同一通知的重投。`job.Succeeded()`、`Code` 和 `Message` 描述任务结果。即使任务失败，可靠记录后也要确认收到通知。记录失败时返回错误，处理器返回 HTTP 500。

[有度通知文档](https://youdu.cn/doc#41-150)给出了两种应答说明。每个接收端按实际服务版本选择一种，SDK 不会自动切换或拼接。

| 依据 | 业务返回值 | 实际响应体 |
| --- | --- | --- |
| `packageId` 字段说明 | `job.Ack(), nil` | 仅明文包 ID，保留前导零和大整数精度，无引号和换行 |
| 回调响应段 | `callback.Success(), nil` | `{"errcode":0,"errmsg":"ok"}` |

手动接入使用 `callback.ParseJob(ev)`，再用 `codec.Encode(job.Ack())` 或 `codec.Encode(callback.Success())`。明文应答使用 `text/plain; charset=utf-8`，JSON 应答使用 `application/json`。上线前应在隔离环境分别记录服务端版本、接收确认和重复投递情况。

### 从 v2 迁移

原 `NewReceive`、`Receive.Decrypt`、`ReceiveRequest` 和 `ReceiveMessage` 已移除。将请求体解码到 `callback.Envelope`，结合查询参数使用下方的 `codec.Parse`，再调用 `callback.ParseAppMessage`。`MessageText`、`MessageMedia` 和 `MessageFile` 由 `AppMessage` 统一承载。文件回调通用字段为 `MediaID`，业务若需要额外元数据，可检查 `event.Raw` 或查询素材信息。旧的 `ErrReceiveEmptyEncrypt`、`ErrReceiveEmptyData` 没有一一对应的替代值，解析失败请直接处理返回的错误。

### 解析事件

应用启动时调用 `callback.New(buin, appID, aesKey, callbackToken)`，检查错误后复用返回的 `*callback.Codec`。最后一个参数使用管理后台为该应用配置的回调签名 Token。SDK 自动管理的应用访问令牌只用于主动请求，不能用于回调验签。

下面的函数接收原始查询串和已限制大小的完整请求体。`handle` 收到验签、目标校验及解密均通过的事件。任一步失败都要向调用方返回错误，避免误发成功应答。

```go
func processCallback(
    codec *callback.Codec,
    rawQuery string,
    body []byte,
    handle func(*callback.Event) (callback.Reply, error),
) ([]byte, error) {
    query, err := url.ParseQuery(rawQuery)
    if err != nil {
        return nil, err
    }
    var env callback.Envelope
    if err := json.Unmarshal(body, &env); err != nil {
        return nil, err
    }
    event, err := codec.Parse(query, env)
    if err != nil {
        return nil, err
    }
    reply, err := handle(event)
    if err != nil {
        return nil, err
    }
    return codec.Encode(reply)
}
```

使用 `net/url` 和 `encoding/json`。从 HTTP 请求取得 `r.URL.RawQuery`，不要把查询串、密钥或解密正文写入日志。按所选应答格式设置 Content-Type，直接写出返回的字节，避免二次编码。

- `Kind` 对应 `msgType`。`FromUser`、`CreateTime` 表示来源账号和创建时间。`Raw` 保留完整的解密 JSON，其中可能含有登录密码。处理前应根据配置的应用和事件类型检查业务字段。
- [应用消息](https://youdu.cn/doc#41-138)的 `packageId` 有字符串和数字两种形式。`PackageID` 统一用字符串表示，保留前导零和大整数精度。没有包 ID 的[会话事件](https://youdu.cn/doc#41-144)返回空字符串。
- 有度可能重复投递。验签不限制时间窗口，也不维护去重状态。请按应用与可用的包 ID 或消息 ID 做幂等处理，不要用空 ID 去重。

### 验签与解密

如果需要自己解析业务正文，可用下面的步骤替代 `Parse`。`query` 为 `url.Values`，`env` 为 `callback.Envelope`。先做验签，再对同一个未修改的信封解密。

```go
if err := codec.Verify(query, env); err != nil {
    return nil, err
}
return codec.Decrypt(env)
```

`Verify` 用 `timestamp`、`nonce`、签名 Token 及密文核对 `msg_signature`，再检查 `toBuin` 与 `toApp`。三个查询参数都必须唯一。可用 `errors.Is` 区分 `callback.ErrInvalidSignature` 和 `callback.ErrWrongTarget`。`Decrypt` 检查外层目标和密文内的 AppID，单独调用无法验证发送者。

### 编码应答

根据业务结果选择一个应答。认证场景要等到身份验证成功才能返回成功状态。

| 场景 | 调用 |
| --- | --- |
| 确认成功 | `codec.Encode(callback.Success())` |
| 业务失败 | `codec.Encode(callback.Failure(code, publicMessage))`，错误码必须非零，说明只含可公开信息 |
| 成功并返回加密数据 | `codec.Encode(callback.Encrypted(payload))`，传入非空、非 `null` 的 `json.RawMessage` 明文 |
| 登录验证 | `codec.Encode(result.Reply())`，由 `callback.AuthResult` 映射全局状态码 |
| 明文确认全量覆盖通知 | `codec.Encode(job.Ack())`，只返回当前通知的包 ID |

JSON 应答成功时全局状态为 `errcode=0` 和 `errmsg="ok"`。只有携带业务结果时才写入 `encrypt`。零值 `callback.Reply{}`、非法 JSON 和无效失败状态会返回错误且不生成响应体。
