# Youdu Go SDK guides

[Send your first message](getting-started.md) with Go 1.26.0 or later.
If Youdu calls your service, start with [receiving callbacks](callbacks/README.md).
You can handle incoming events without creating an outbound client.

## Choose a task

| I want to… | Start here |
| --- | --- |
| Notify people as an application | [Text, links and attachments](messages/send.md) · [System, SMS and mail](messages/notifications.md) · [Badges and popups](messages/popup.md) |
| Chat as a user | [Send a direct or group message](sessions/messages.md) · [Manage multi-user sessions](sessions/manage.md) |
| Work with files | [Upload and download media](media/files.md) · [Read a chat export from a custom menu](media/archives.md) |
| Manage employee accounts | [Profiles and memberships](contacts/users.md) · [Account status, departures and reinstatement](contacts/employment.md) · [Avatars](contacts/avatars.md) |
| Organize the directory | [Departments](contacts/departments.md) · [Directory groups](contacts/groups.md) · [Replace the directory and track the job](contacts/organization.md) |
| Sign users in | [Verify a Youdu identity token](auth/sso.md) · [Use an external password verifier](auth/third-party.md) |
| Receive events | [Application messages and SMS](callbacks/messages.md) · [Session audits](callbacks/sessions.md) · [Login requests](auth/third-party.md#handle-login-requests) · [Directory job notifications](contacts/organization.md#receive-completion-notifications) |
| Integrate with an existing server | [Register an HTTP handler](callbacks/README.md) · [Parse and reply to callbacks manually](callbacks/protocol.md) |

## Configure and troubleshoot

- [Client setup](client.md) covers timeouts, custom HTTP clients, request headers and shared access tokens.
- [Errors and retries](errors.md) explains how to inspect a failure and decide whether to repeat a call.
- [Server compatibility](reference/compatibility.md) lists version requirements and behaviors to confirm on your deployment.

## Look up an API

- [Go reference](https://pkg.go.dev/github.com/addcnos/youdu/v3) · [Callback reference](https://pkg.go.dev/github.com/addcnos/youdu/v3/callback)
- [Find an SDK method by HTTP path](../feature.md) · [Test coverage and verification](reference/verification.md)
- [Migrate from v2](migration/v2-to-v3.md) · [Read the v2 guides](https://github.com/addcnos/youdu/tree/2.x/docs)

[Project home](../README.md)
