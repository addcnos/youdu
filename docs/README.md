# 有度 Go SDK v3 使用指南

本目录适用于 `3.x` 分支和 `github.com/addcnos/youdu/v3`，最低支持 Go 1.26.0。仍在使用 `/v2` 的项目请查阅 [2.x 分支文档](https://github.com/addcnos/youdu/tree/2.x/docs)。

- **首次接入**　从[初始化、查用户并发送消息](../README.md#v3-client-in-development)开始。仓库中的[示例测试](../example_migration_test.go)可在本机运行，不需要有度账号。
- **升级既有项目**　按[迁移指南](migrate-v3.md)替换旧方法、请求结构和回调入口。
- **核对接口**　[功能表](../feature.md)按 HTTP 路径列出服务方法、示例和测试。[验证记录](verification-v3.md)区分离线测试、CI 和待联调行为。

## 主动调用

| 任务 | 指南 |
| --- | --- |
| 配置客户端 | [选项](../README.md#client-options) · [应用凭证](../README.md#application-access-tokens) · [重试](../README.md#retry-behavior) |
| 发送企业应用通知 | [应用消息](enterprise_application/enterpriseMessage.md#应用消息) · [设置角标](enterprise_application/popWindowMessage.md#设置角标) · [弹窗](enterprise_application/popWindowMessage.md#弹窗消息) |
| 验证身份 | [单点登录](sso/README.md) · [配置第三方认证](enterprise_contacts/thirdAuth.md) |
| 管理聊天 | [会话管理](session_manage/README.md) · [发送会话消息](session_message/sendSessionMessage.md#发送消息) |
| 管理通讯录 | [部门](enterprise_contacts/departments.md) · [用户](enterprise_contacts/users.md) · [群](enterprise_contacts/groups.md) · [全量覆盖](enterprise_contacts/organization.md) |
| 传输文件 | [素材](media/README.md) · [头像](enterprise_contacts/users.md#设置用户头像) · [自定义菜单与消息归档](menu/README.md) |

## 接收回调

使用 `github.com/addcnos/youdu/v3/callback`。可以[注册 HTTP 处理器](callback/README.md#http-接入)，也可以自行读取请求、[验签和解析](callback/README.md#解析事件)并[编码应答](callback/README.md#编码应答)。

- [应用消息](callback/README.md#应用消息)与[短信发送结果](callback/README.md#短信发送结果)
- [会话审计](callback/README.md#会话审计)
- [第三方登录认证](callback/README.md#第三方认证回调)
- [全量覆盖完成通知](callback/README.md#全量覆盖完成通知)
