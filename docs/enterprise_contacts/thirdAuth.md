[查看所有](./README.md)

## 第三方认证

### 设置认证信息

[设置认证信息](https://youdu.cn/doc#41-148)每次修改一个账号。启用第三方认证前，先确认应用已配置[登录验证回调](../callback/README.md#第三方认证回调)并能正常响应。此接口只设置认证方式，单点登录身份查询仍用 `client.SSO.Identify`。

```go
return client.Auth.Set(ctx, youdu.SetAuthRequest{
    UserID:   "10001",
    AuthType: youdu.AuthThirdParty,
})
```

改回本地认证时传 `youdu.AuthLocal`。零值会明确发送 `authType: 0`。`PasswordHash` 留空时省略 `passwd`，如需设置，请提供已按目标服务端要求生成的协议值。单用户认证和[全量覆盖](https://youdu.cn/doc#41-150)对编码的描述不同，SDK 原样传递，不计算或转换。切勿传入明文密码、记录请求 JSON 或在超时后直接重发。

携带凭证时，错误会保留业务码和 HTTP 状态，隐藏可能包含凭证的服务端消息。
