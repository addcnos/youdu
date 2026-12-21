# 有度服务端 API 覆盖表

[快速开始](README.md#quick-start) · [迁移指南](docs/migrate-v3.md) · [验证记录与已知限制](docs/verification-v3.md)

有度 Go SDK v3 覆盖 **46 条主动请求路径**。以 [v2 基线](https://github.com/addcnos/youdu/tree/386068a892e6cf50d64da49d62fa51886bae5955) 的 34 条为起点，表中标有**新增**的 12 条为 v3 补齐的路径。点击操作名查看用法。测试使用模拟服务，真实部署的兼容性见验证记录。

服务入口省略 `client.` 前缀。内置凭证由 SDK 按需获取，`TokenProvider.Token` 是自定义凭证实现的入口。默认[重试策略](docs/errors.md)只允许明确可重放的查询重试一次，删除等写操作即使用 GET 也不会自动重发。

[应用与单点登录](#应用与单点登录) · [会话与菜单](#会话与菜单) · [部门](#部门) · [用户与认证](#用户与认证) · [群](#群) · [全量覆盖](#全量覆盖) · [素材](#素材) · [消息类型](#消息类型) · [回调](#回调)

## 应用与单点登录

| 方法 | 路径 | 操作与示例 | SDK 入口 | 回归测试 |
| --- | --- | --- | --- | --- |
| POST | `/cgi/gettoken` | [自动获取应用凭证](docs/client.md#access-tokens) | `TokenProvider.Token` | `TestTokenProvider` |
| POST | `/cgi/msg/send` | [发送应用消息](docs/messages/send.md) | `Messages.Send` | `TestSendText`、`TestAppContent`、`TestNoticeContent` |
| POST | `/cgi/set.ent.notice` | [设置角标](docs/messages/popup.md) **新增** | `Messages.SetBadge` | `TestBadgePopup` |
| POST | `/cgi/popwindow` | [发送弹窗消息](docs/messages/popup.md) | `Messages.Popup` | `TestBadgePopup` |
| GET | `/cgi/identify` | [验证身份](docs/sso/README.md) | `SSO.Identify` | `TestIdentify` |

## 会话与菜单

| 方法 | 路径 | 操作与示例 | SDK 入口 | 回归测试 |
| --- | --- | --- | --- | --- |
| POST | `/cgi/session/create` | [创建会话](docs/sessions/manage.md) | `Sessions.Create` | `TestSessionLifecycle` |
| GET | `/cgi/session/get` | [获取会话](docs/sessions/manage.md) | `Sessions.Get` | `TestSessionLifecycle` |
| POST | `/cgi/session/update` | [修改会话](docs/sessions/manage.md) | `Sessions.Update` | `TestSessionLifecycle` |
| POST | `/cgi/session/send` | [发送会话消息](docs/sessions/messages.md) | `Sessions.Send` | `TestSessionSend` |
| POST | `/cgi/session/msg/download.zip` | [下载消息数据](docs/media/archives.md) **新增** | `Menus.Download` | `TestMenuArchive` |

## 部门

| 方法 | 路径 | 操作与示例 | SDK 入口 | 回归测试 |
| --- | --- | --- | --- | --- |
| POST | `/cgi/dept/create` | [创建部门](docs/enterprise_contacts/departments.md#创建部门) | `Departments.Create` | `TestDepartmentWrite` |
| POST | `/cgi/dept/update` | [更新部门](docs/enterprise_contacts/departments.md#更新部门) | `Departments.Update` | `TestDepartmentWrite` |
| GET | `/cgi/dept/delete` | [删除部门](docs/enterprise_contacts/departments.md#删除部门) | `Departments.Delete` | `TestDepartmentWrite` |
| GET | `/cgi/dept/list` | [获取部门列表](docs/enterprise_contacts/departments.md#获取部门列表) | `Departments.List` | `TestDepartmentRead` |
| GET | `/cgi/dept/getid` | [获取部门别名列表](docs/enterprise_contacts/departments.md#获取部门别名列表)、[按别名查询部门 ID](docs/enterprise_contacts/departments.md#按别名查询部门-id) | `Departments.Aliases`、`Departments.IDByAlias` | `TestDepartmentRead` |
| POST | `/cgi/dept/sort` | [调整部门排序](docs/enterprise_contacts/departments.md#调整部门排序) **新增** | `Departments.MoveAfter` | `TestDepartmentWrite` |

## 用户与认证

| 方法 | 路径 | 操作与示例 | SDK 入口 | 回归测试 |
| --- | --- | --- | --- | --- |
| POST | `/cgi/user/create` | [创建用户](docs/enterprise_contacts/users.md#创建用户) | `Users.Create` | `TestUsersWrite` |
| POST | `/cgi/user/update` | [更新用户](docs/enterprise_contacts/users.md#更新用户) | `Users.Update` | `TestUsersWrite` |
| POST | `/cgi/user/positionupdate` | [更新用户部门职务信息](docs/enterprise_contacts/users.md#更新用户部门职务信息) | `Users.UpdatePosition` | `TestUsersWrite` |
| GET | `/cgi/user/delete` | [删除用户](docs/enterprise_contacts/users.md#删除用户) | `Users.Delete` | `TestUserStateDelete` |
| POST | `/cgi/user/batchdelete` | [批量删除用户](docs/enterprise_contacts/users.md#批量删除用户) | `Users.BatchDelete` | `TestUserStateDelete` |
| GET | `/cgi/user/get` | [获取用户信息](docs/enterprise_contacts/users.md#获取用户信息) | `Users.Get` | `TestUsersRead` |
| GET | `/cgi/user/list` | [获取部门用户详细信息](docs/enterprise_contacts/users.md#获取部门用户详细信息) | `Users.List` | `TestUsersRead` |
| GET | `/cgi/user/simplelist` | [获取部门用户](docs/enterprise_contacts/users.md#获取部门用户) | `Users.ListSummaries` | `TestUsersRead` |
| POST | `/cgi/avatar/set` | [设置用户头像](docs/enterprise_contacts/users.md#设置用户头像) **新增** | `Users.SetAvatar` | `TestUserAvatar` |
| GET | `/cgi/avatar/get` | [获取用户头像](docs/enterprise_contacts/users.md#获取用户头像) **新增** | `Users.Avatar` | `TestUserAvatar` |
| POST | `/cgi/user/extend/update` | [更新扩展属性](docs/enterprise_contacts/users.md#更新用户拓展属性字段) **新增** | `Users.SetPasswordChangeRequired` | `TestUsersWrite` |
| GET | `/cgi/user/enable/state` | [查询用户激活状态](docs/enterprise_contacts/users.md#查询用户激活状态) | `Users.State` | `TestUserStateDelete` |
| POST | `/cgi/user/enable/stateupdate` | [修改用户激活状态](docs/enterprise_contacts/users.md#修改用户激活状态) | `Users.SetState` | `TestUserStateDelete` |
| POST | `/cgi/user/quit` | [用户离职](docs/enterprise_contacts/users.md#用户离职) **新增** | `Users.Quit` | `TestEmployment` |
| POST | `/cgi/user/restore` | [恢复离职用户](docs/enterprise_contacts/users.md#恢复离职用户) **新增** | `Users.Restore` | `TestEmployment` |
| POST | `/cgi/user/quit/search` | [查询离职人员](docs/enterprise_contacts/users.md#查询离职人员) **新增** | `Users.SearchQuit` | `TestEmployment` |
| POST | `/cgi/user/setauth` | [设置认证信息](docs/enterprise_contacts/thirdAuth.md#设置认证信息) **新增** | `Auth.Set` | `TestSetAuth` |

## 群

| 方法 | 路径 | 操作与示例 | SDK 入口 | 回归测试 |
| --- | --- | --- | --- | --- |
| POST | `/cgi/group/create` | [创建群](docs/enterprise_contacts/groups.md#创建群) | `Groups.Create` | `TestGroupsWrite` |
| GET | `/cgi/group/delete` | [删除群](docs/enterprise_contacts/groups.md#删除群) | `Groups.Delete` | `TestGroupsWrite` |
| POST | `/cgi/group/update` | [修改群名称](docs/enterprise_contacts/groups.md#修改群名称) | `Groups.Rename` | `TestGroupsWrite` |
| GET | `/cgi/group/info` | [查看群信息](docs/enterprise_contacts/groups.md#查看群信息) | `Groups.Get` | `TestGroupsRead` |
| GET | `/cgi/group/list` | [群列表](docs/enterprise_contacts/groups.md#群列表)、[按用户查询群](docs/enterprise_contacts/groups.md#按用户查询群) | `Groups.List`、`Groups.ListByUser` | `TestGroupsRead` |
| POST | `/cgi/group/addmember` | [添加群成员](docs/enterprise_contacts/groups.md#添加群成员) | `Groups.AddMembers` | `TestGroupsWrite` |
| POST | `/cgi/group/delmember` | [删除群成员](docs/enterprise_contacts/groups.md#删除群成员) | `Groups.RemoveMembers` | `TestGroupsWrite` |
| GET | `/cgi/group/ismember` | [查询用户是否为群成员](docs/enterprise_contacts/groups.md#查询用户是否为群成员) | `Groups.IsMember` | `TestGroupsRead` |

## 全量覆盖

| 方法 | 路径 | 操作与示例 | SDK 入口 | 回归测试 |
| --- | --- | --- | --- | --- |
| POST | `/cgi/org/replaceall` | [发起全量覆盖](docs/enterprise_contacts/organization.md#发起全量覆盖) **新增** | `Organization.ReplaceAll` | `TestReplaceAll` |
| GET | `/cgi/getjobresult` | [获取全量覆盖结果](docs/enterprise_contacts/organization.md#获取全量覆盖结果) **新增** | `Organization.Job` | `TestReplaceAll` |

## 素材

| 方法 | 路径 | 操作与示例 | SDK 入口 | 回归测试 |
| --- | --- | --- | --- | --- |
| POST | `/cgi/media/upload` | [上传素材文件](docs/media/files.md) | `Media.Upload` | `TestMediaUpload` |
| POST | `/cgi/media/get` | [下载素材文件](docs/media/files.md) | `Media.Download` | `TestMediaDownload` |
| POST | `/cgi/media/search` | [查询素材文件信息](docs/media/files.md) | `Media.Info` | `TestMediaUpload` |

## 消息类型

应用消息共用 `Messages.Send`，会话消息共用 `Sessions.Send`。系统通知和邮件通知直接传入结构体。图文、外链等应用消息不能直接用于会话。

| 发送入口 | 内容与示例 | 回归测试 |
| --- | --- | --- |
| 应用 | [`Text`](docs/messages/send.md) | `TestSendText` |
| 应用 | [`Image`](docs/messages/send.md)、[`File`](docs/messages/send.md)、[`News`](docs/messages/send.md)、[`Link`](docs/messages/send.md)、[`ExternalLinks`](docs/messages/send.md) | `TestAppContent` |
| 应用 | [`System{...}`](docs/messages/notifications.md)、[`IncomingSMS`](docs/messages/notifications.md)、[`Mail{...}`](docs/messages/notifications.md) | `TestNoticeContent` |
| 会话 | [`Text`](docs/sessions/messages.md)、[`Image`](docs/sessions/messages.md)、[`SessionFile`](docs/sessions/messages.md)、[`Voice`](docs/sessions/messages.md)、[`Video`](docs/sessions/messages.md) | `TestSessionSend` |

[菜单归档解析](docs/media/archives.md)用 `youdu.ReadArchive` 读取下载后的 ZIP、消息与附件，由 `TestMenuArchive` 覆盖。解析在本地完成，不增加请求路径。[响应页面](docs/media/archives.md)由接入方实现。

## 回调

四类回调使用独立的接收地址。共用的[验签、解析和应答](docs/callback/README.md#验签与解密)由 `TestCallbackCodec` 覆盖。接收回调不计入主动请求。

| 事件与示例 | HTTP 处理器 | 手动解析 | 回归测试 |
| --- | --- | --- | --- |
| [应用消息](docs/callback/README.md#应用消息)与[短信发送结果](docs/callback/README.md#短信发送结果) | `callback.NewAppMessageHandler` | `callback.ParseAppMessage` | `TestAppMessageHandler` |
| [会话审计](docs/callback/README.md#会话审计) | `callback.NewSessionHandler` | `callback.ParseSession` | `TestSessionEvents` |
| [第三方登录认证](docs/callback/README.md#第三方认证回调) | `callback.NewAuthHandler` | `callback.ParseAuth` | `TestBusinessCallback` |
| [全量覆盖完成通知](docs/callback/README.md#全量覆盖完成通知) | `callback.NewJobHandler` | `callback.ParseJob` | `TestBusinessCallback` |
