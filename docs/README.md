# Youdu Go SDK guides

[Send your first message](../README.md#quick-start) with Go 1.26.0 or later.
If Youdu calls your service, start with [receiving callbacks](callback/README.md).
You can handle incoming events without creating an outbound client.

## Choose a task

| I want to… | Start here |
| --- | --- |
| Notify people as an application | [Text, links and attachments](enterprise_application/enterpriseMessage.md) · [System, SMS and mail](enterprise_application/enterpriseMessage.md#系统消息) · [Badges and popups](enterprise_application/popWindowMessage.md) |
| Chat as a user | [Send a direct or group message](session_message/sendSessionMessage.md) · [Manage multi-user sessions](session_manage/README.md) |
| Work with files | [Upload and download media](media/README.md) · [Read a chat export from a custom menu](menu/README.md) |
| Manage employee accounts | [Profiles and memberships](enterprise_contacts/users.md) · [Account status, departures and reinstatement](enterprise_contacts/users.md#查询用户激活状态) · [Avatars](enterprise_contacts/users.md#设置用户头像) |
| Organize the directory | [Departments](enterprise_contacts/departments.md) · [Directory groups](enterprise_contacts/groups.md) · [Replace the directory and track the job](enterprise_contacts/organization.md) |
| Sign users in | [Verify a Youdu identity token](sso/README.md) · [Use an external password verifier](enterprise_contacts/thirdAuth.md) |
| Receive events | [Application messages and SMS](callback/README.md#应用消息) · [Session audits](callback/README.md#会话审计) · [Login requests](callback/README.md#第三方认证回调) · [Directory job notifications](callback/README.md#全量覆盖完成通知) |
| Integrate with an existing server | [Register an HTTP handler](callback/README.md) · [Parse and reply to callbacks manually](callback/README.md#解析事件) |

## Configure and troubleshoot

- [Client setup](client.md) covers timeouts, custom HTTP clients, request headers and shared access tokens.
- [Errors and retries](client.md#错误与重试) explains how to inspect a failure and decide whether to repeat a call.
- [Server compatibility](verification-v3.md#待核实的协议差异) lists version requirements and behaviors to confirm on your deployment.

## Look up an API

- [Go reference](https://pkg.go.dev/github.com/addcnos/youdu/v3) · [Callback reference](https://pkg.go.dev/github.com/addcnos/youdu/v3/callback)
- [Find an SDK method by HTTP path](../feature.md) · [Test coverage and verification](verification-v3.md)
- [Migrate from v2](migrate-v3.md) · [Read the v2 guides](https://github.com/addcnos/youdu/tree/2.x/docs)

[Project home](../README.md)
