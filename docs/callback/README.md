[查看所有](../README.md)

# 回调协议

[有度回调通用规范](https://youdu.cn/doc#41-136)定义了请求签名、加密消息和应答格式。已有 HTTP 框架时，可以直接使用 `github.com/addcnos/youdu/v3/callback`，无需创建出站客户端。

### 解析事件

应用启动时调用 `callback.New(buin, appID, aesKey, callbackToken)`，检查错误后复用返回的 `*callback.Codec`。最后一个参数使用管理后台为该应用配置的回调签名 Token。`client.GetToken` 返回的访问令牌只用于主动请求。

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

使用 `net/url` 和 `encoding/json`。从 HTTP 请求取得 `r.URL.RawQuery`，不要把查询串、密钥或解密正文写入日志。成功编码后，将返回的字节直接作为 JSON 响应体写出。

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

`Verify` 用 `timestamp`、`nonce`、签名 Token 及密文核对 `msg_signature`，再检查 `toBuin` 与 `toApp`。三个查询参数都必须唯一。可用 `errors.Is` 区分 `callback.ErrInvalidSignature` 和 `callback.ErrWrongTarget`。`Decrypt` 检查外层目标和密文内的 AppID，单独调用无法验证发送者。旧版 `NewReceive(...).Decrypt` 的调用方可迁移到 `Parse`，并传入原始请求的查询参数。

### 编码应答

根据业务结果选择一个应答。认证场景要等到身份验证成功才能返回成功状态。

| 场景 | 调用 |
| --- | --- |
| 确认成功 | `codec.Encode(callback.Success())` |
| 业务失败 | `codec.Encode(callback.Failure(code, publicMessage))`，错误码必须非零，说明只含可公开信息 |
| 成功并返回加密数据 | `codec.Encode(callback.Encrypted(payload))`，传入非空、非 `null` 的 `json.RawMessage` 明文 |

成功时全局状态为 `errcode=0` 和 `errmsg="ok"`。只有携带业务结果时才写入 `encrypt`。零值 `callback.Reply{}`、非法 JSON 和无效失败状态会返回错误且不生成响应体。
