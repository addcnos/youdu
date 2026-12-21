[使用指南](README.md) · [快速开始](../README.md#quick-start)

# 客户端配置

每个有度应用创建一个 `*youdu.Client`，在多个请求之间复用。构造时只校验配置，首次调用需要凭证的接口时才会访问凭证服务。不同应用应使用各自的应用 ID 和 AES 密钥。

## 请求选项

传给 `youdu.NewClient` 的选项设置客户端默认值，传给业务方法的选项只影响这一次请求。下面的查询使用单独的请求 ID，其他调用继续使用同一个客户端。

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey,
	youdu.WithUserAgent("directory/1.0"),
)
if err != nil {
	return err
}

ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
defer cancel()
user, err := client.Users.Get(ctx, "00123", youdu.WithRequestHeader("X-Request-ID", requestID))
if err != nil {
	return err
}
return client.Messages.Send(ctx, youdu.ToUser(user.ID), youdu.Text("你好"))
```

这里的 10 秒包括获取凭证、查询、可能的重试和发送。为每次调用设置独立时限时，请分别创建上下文。

| 选项 | 作用 |
| --- | --- |
| `WithUserAgent` | 设置客户端默认值，也可以只覆盖一次请求。 |
| `WithRequestHeader` | 仅设置当前请求的一个请求头。修改 Host 后，SDK 不再自动重试本次请求。 |
| `WithHTTPClient` | 使用传入的 HTTP 客户端，保留连接池、超时和重定向设置。其超时对每次 HTTP 调用分别生效。 |
| `WithFileLimit` | 设置单个文件的明文大小上限，默认 32 MiB。详见[文件大小与所有权](media/README.md#文件大小与所有权)。 |

默认客户端共享连接池，且不跟随重定向。自定义客户端如果允许重定向，请确保不会向不可信地址转发凭证。对发生重定向的请求，SDK 不再自动重试。

## 应用凭证

客户端按需获取并缓存应用凭证。默认在有效期剩余 10% 时准备刷新，最多提前 10 分钟。到达刷新时间后，下一次需要凭证的调用触发刷新。并发请求可以等待同一次刷新，取消其中一个请求不会中断其他请求的等待。

若要跨客户端共享凭证，或从其他服务获取凭证，可实现 [`youdu.TokenProvider`](../token.go)。

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey,
	youdu.WithTokenProvider(provider),
)
if err != nil {
	return err
}
_, err = client.Users.Get(ctx, "10001")
return err
```

自定义提供方接管凭证获取、缓存、过期和刷新。两个方法都要支持并发调用。

- `Token(ctx, key)` 在每次需要凭证的请求前调用，包括重试。使用完整的 `TokenKey{BaseURL, Buin, AppID}` 隔离缓存，保留反向代理路径。
- `Invalidate(key, token)` 只清除与被拒绝值相同的缓存项，防止较晚返回的错误使新凭证失效。

## 错误与重试

可用 `errors.As` 提取 `*youdu.Error`。HTTP 请求失败时检查 `HTTPStatus`，有度返回业务错误时检查 `Code`。网络中断、超时和本地参数错误可直接沿用 Go 的错误处理方式。

**发送、删除、登录和获取凭证都不会由 SDK 自动重试。** 删除即使使用 GET 也遵守这条规则。写入后若连接中断或请求超时，请先确认实际结果，避免重复执行。

SDK 只对明确允许重试的查询再发起一次请求，且请求体必须可以重建。修改方法、地址或 Host 后不会沿用原接口的重试规则。

- 默认对可恢复的网络错误、HTTP 429 和除 501 外的 5xx 等待 100 毫秒后重试。有 `Retry-After` 时按该值等待，值无效或超过 1 秒时直接返回错误。取消上下文可中止等待。
- 有度返回 `100001` 或 `100002` 时，客户端通知凭证提供方清除被拒绝的凭证。查询可换用新凭证重试，和网络错误、HTTP 错误合计最多重试一次。写操作直接返回错误。
- `WithoutRetries()` 关闭 SDK 重试。`WithRetryPolicy` 自定义查询的重试条件。两者同时传入时，最后一个生效。自定义策略不能为写操作开启 SDK 重试。
- 自定义策略接收接口路径、已尝试次数（1）、HTTP 状态码和错误。网络错误的状态码为 0。HTTP 失败时错误参数为 nil，凭证被拒绝时为脱敏后的 `*youdu.Error`。

`WithHTTPClient` 不会自动关闭 SDK 重试。使用默认传输或 `*http.Transport` 时，SDK 会阻止复用连接中断后底层自动重发请求。自定义 `RoundTripper` 仍可能重发写操作。如果它已实现重试，可用 `WithoutRetries()` 避免两层重试，并单独核对其写入行为。
