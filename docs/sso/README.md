[查看所有文档](../README.md)

# 单点登录

有度客户端打开主页型应用时，会用身份令牌替换应用地址中的 `$TOKEN$`。服务端收到令牌后，调用 `client.SSO.Identify` 验证用户身份。该接口只传身份令牌，无需调用 `GetToken` 获取应用凭证。

## 验证身份

以下示例使用 [v3 客户端](../../README.md#v3-client-in-development)。`client.SSO` 的类型是 `youdu.SSOService` 接口，测试时可以替换为自己的实现。调用方通过 `ctx` 控制超时和取消。

```go
identity, err := client.SSO.Identify(ctx, identifyToken,
    youdu.WithUserAgent("login-service/1.0"),
    youdu.WithRequestHeader("X-Request-ID", requestID),
)
if err != nil {
    var apiErr *youdu.Error
    if errors.As(err, &apiErr) && apiErr.Code == 10 {
        return errors.New("身份令牌无效，请重新从有度打开应用")
    }
    return err
}

fmt.Println(identity.Account, identity.Name)
```

不需要覆盖默认值时，直接调用 `client.SSO.Identify(ctx, identifyToken)`。

- `WithUserAgent` 传给 `NewClient` 时设置默认值，传给 `Identify` 时只覆盖本次请求。
- `WithRequestHeader` 只设置本次请求的请求头。自定义函数可用 `youdu.RequestOptionFunc(fn)` 转成请求选项，`fn` 的签名为 `func(*http.Request) error`。
- 选项按传入顺序生效。任一选项返回错误时，SDK 立即停止，不发送请求。

## 返回结果

验证成功时返回 `*youdu.Identity`，失败时身份信息为 `nil`。字段对应[有度服务端单点登录文档](https://youdu.cn/doc#41-141)中的 `userInfo`。

| 字段 | 含义 |
| --- | --- |
| `Account` | 账号 |
| `Name` | 中文名，对应 `chsName` |
| `Gender` | 性别，0 为男，1 为女 |
| `Mobile` | 手机号 |
| `Phone` | 电话号码 |
| `Email` | 邮箱 |

- `*youdu.Error` 提供 `HTTPStatus`、`Code` 和 `Message`。HTTP 请求成功时也要检查返回的错误。业务码 1 表示系统繁忙，2 表示请求有误，10 表示令牌无效。
- 取消和超时可分别用 `errors.Is(err, context.Canceled)` 和 `errors.Is(err, context.DeadlineExceeded)` 判断。
- SDK 拒绝超过 1 MiB 的响应、缺失或冲突的身份字段，以及空白或含 Unicode 替换字符（U+FFFD）的账号，避免将解码异常的账号用于登录。
- 默认客户端对该接口不自动重试或跟随重定向。注入自己的 HTTP 客户端时，请检查其重试和跳转策略，避免重复提交或转发身份令牌。

## 从 v2 迁移

将 `client.Identify(ctx, token)` 改为 `client.SSO.Identify(ctx, token)`。旧的 `IdentifyResponse`、`IdentifyStatus`、`IdentifyUserInfo` 已移除。通过 `err` 处理错误，成功后从 `identity.Account` 等字段直接读取用户信息。
