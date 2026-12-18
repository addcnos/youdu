# 功能清单

## 客户端

- [x] [应用凭证](README.md#application-access-tokens) 按有效期缓存、合并并发刷新，支持 `WithTokenProvider` 接入共享缓存
- [x] [按操作控制重试](README.md#retry-behavior) `WithRetryPolicy`，默认仅对明确可重放的查询重试一次

## 企业应用

### 发送应用消息

- [x] [文本消息](docs/enterprise_application/enterpriseMessage.md#文本消息) `client.Messages.Send(ctx, to, youdu.Text("你好"))`
- [x] [图片消息](docs/enterprise_application/enterpriseMessage.md#图片消息) `client.Messages.Send(ctx, to, youdu.Image(mediaID))`
- [x] [文件消息](docs/enterprise_application/enterpriseMessage.md#文件消息) `client.Messages.Send(ctx, to, youdu.File(mediaID))`
- [x] [图文消息](docs/enterprise_application/enterpriseMessage.md#图文消息) `client.Messages.Send(ctx, to, youdu.News(articles...))`
- [x] [隐式链接](docs/enterprise_application/enterpriseMessage.md#隐式链接) `client.Messages.Send(ctx, to, youdu.Link(title, url))`
- [x] [外链消息](docs/enterprise_application/enterpriseMessage.md#外链消息) `client.Messages.Send(ctx, to, youdu.ExternalLinks(links...))`
- [x] [系统消息](docs/enterprise_application/enterpriseMessage.md#系统消息) `client.Messages.Send(ctx, to, youdu.System(notice))`
- [x] [短信消息](docs/enterprise_application/enterpriseMessage.md#短信消息) `client.Messages.Send(ctx, to, youdu.SMS(from, content))`
- [x] [邮件消息](docs/enterprise_application/enterpriseMessage.md#邮件消息) `client.Messages.Send(ctx, youdu.ToEmails(address), youdu.Mail(notice))`

### 设置角标

- [x] [设置角标](docs/enterprise_application/popWindowMessage.md#设置角标) `client.Messages.SetBadge(ctx, req)`

### 发送弹窗消息

- [x] [发送弹窗消息](docs/enterprise_application/popWindowMessage.md#弹窗消息) `client.Messages.Popup(ctx, to, req)`

## 单点登录

- [x] [验证身份](docs/sso/README.md) `client.SSO.Identify(ctx, token, opts...)`

## 会话管理

- [x] [创建会话](docs/session_manage/README.md#创建会话) `client.Sessions.Create(ctx, req)`
- [x] [获取会话](docs/session_manage/README.md#获取会话) `client.Sessions.Get(ctx, id)`
- [x] [修改会话](docs/session_manage/README.md#修改会话) `client.Sessions.Update(ctx, req)`

## 会话消息

- [x] [文本消息](docs/session_message/sendSessionMessage.md#文本消息) `client.Sessions.Send(ctx, sender, to, youdu.Text("你好"))`
- [x] [图片消息](docs/session_message/sendSessionMessage.md#图片消息) `client.Sessions.Send(ctx, sender, to, youdu.Image(mediaID))`
- [x] [文件消息](docs/session_message/sendSessionMessage.md#文件消息) `client.Sessions.Send(ctx, sender, to, youdu.SessionFile(mediaID, name, size))`
- [x] [语音消息](docs/session_message/sendSessionMessage.md#语音消息) `client.Sessions.Send(ctx, sender, to, youdu.Voice(mediaID))`
- [x] [视频消息](docs/session_message/sendSessionMessage.md#视频消息) `client.Sessions.Send(ctx, sender, to, youdu.Video(mediaID))`

## 自定义菜单

- [x] [下载消息数据](docs/menu/README.md#下载消息数据) `client.Menus.Download(ctx, fileID, dst)`
- [x] [读取消息和附件](docs/menu/README.md#读取消息和附件) `youdu.ReadArchive(src, size, maxExpanded)`
- [第三方接口处理响应](docs/menu/README.md#第三方接口处理响应)由接入方负责

## 企业通讯录

### 部门管理

- [x] [创建部门](docs/enterprise_contacts/departments.md#创建部门) `client.Departments.Create(ctx, req)`
- [x] [更新部门](docs/enterprise_contacts/departments.md#更新部门) `client.Departments.Update(ctx, req)`
- [x] [删除部门](docs/enterprise_contacts/departments.md#删除部门) `client.Departments.Delete(ctx, id)`
- [x] [获取部门列表](docs/enterprise_contacts/departments.md#获取部门列表) `client.Departments.List(ctx, id)`
- [x] [获取部门别名列表](docs/enterprise_contacts/departments.md#获取部门别名列表) `client.Departments.Aliases(ctx)`
- [x] [按别名查询部门 ID](docs/enterprise_contacts/departments.md#按别名查询部门-id) `client.Departments.IDByAlias(ctx, alias)`
- [x] [调整部门排序](docs/enterprise_contacts/departments.md#调整部门排序) `client.Departments.Sort(ctx, id, behindDeptID)`

### 用户管理

- [x] [创建用户](docs/enterprise_contacts/users.md#创建用户) `client.Users.Create(ctx, req)`
- [x] [更新用户](docs/enterprise_contacts/users.md#更新用户) `client.Users.Update(ctx, req)`
- [x] [更新用户部门职务信息](docs/enterprise_contacts/users.md#更新用户部门职务信息) `client.Users.UpdatePosition(ctx, req)`
- [x] [删除用户](docs/enterprise_contacts/users.md#删除用户) `client.Users.Delete(ctx, userID)`
- [x] [批量删除用户](docs/enterprise_contacts/users.md#批量删除用户) `client.Users.BatchDelete(ctx, ids)`
- [x] [获取用户信息](docs/enterprise_contacts/users.md#获取用户信息) `client.Users.Get(ctx, userID)`
- [x] [获取部门用户详细信息](docs/enterprise_contacts/users.md#获取部门用户详细信息) `client.Users.List(ctx, deptID)`
- [x] [获取部门用户](docs/enterprise_contacts/users.md#获取部门用户) `client.Users.ListSimple(ctx, deptID)`
- [x] [设置用户头像](docs/enterprise_contacts/users.md#设置用户头像) `client.Users.SetAvatar(ctx, id, file)`
- [x] [获取用户头像](docs/enterprise_contacts/users.md#获取用户头像) `client.Users.Avatar(ctx, id, size, dst)`
- [x] [更新用户拓展属性字段](docs/enterprise_contacts/users.md#更新用户拓展属性字段) `client.Users.UpdateExtension(ctx, req)`
- [x] [查询用户激活状态](docs/enterprise_contacts/users.md#查询用户激活状态) `client.Users.EnableState(ctx, userID)`
- [x] [修改用户激活状态](docs/enterprise_contacts/users.md#修改用户激活状态) `client.Users.SetEnableState(ctx, ids, state)`
- [x] [用户离职](docs/enterprise_contacts/users.md#用户离职) `client.Users.Quit(ctx, accounts)`
- [x] [恢复离职用户](docs/enterprise_contacts/users.md#恢复离职用户) `client.Users.Restore(ctx, req)`
- [x] [查询离职人员](docs/enterprise_contacts/users.md#查询离职人员) `client.Users.SearchQuit(ctx, account)`

### 第三方认证

- [x] [设置认证信息](docs/enterprise_contacts/thirdAuth.md#设置认证信息) `client.Auth.Set(ctx, req)`

### 群管理

- [x] [创建群](docs/enterprise_contacts/groups.md#创建群) `client.Groups.Create(ctx, name)`
- [x] [删除群](docs/enterprise_contacts/groups.md#删除群) `client.Groups.Delete(ctx, id)`
- [x] [修改群名称](docs/enterprise_contacts/groups.md#修改群名称) `client.Groups.Rename(ctx, id, name)`
- [x] [查看群信息](docs/enterprise_contacts/groups.md#查看群信息) `client.Groups.Get(ctx, id)`
- [x] [群列表](docs/enterprise_contacts/groups.md#群列表) `client.Groups.List(ctx)`
- [x] [添加群成员](docs/enterprise_contacts/groups.md#添加群成员) `client.Groups.AddMembers(ctx, id, users)`
- [x] [删除群成员](docs/enterprise_contacts/groups.md#删除群成员) `client.Groups.RemoveMembers(ctx, id, users)`
- [x] [查询用户是否为群成员](docs/enterprise_contacts/groups.md#查询用户是否为群成员) `client.Groups.IsMember(ctx, id, userID)`
- [x] [按用户查询群](docs/enterprise_contacts/groups.md#按用户查询群) `client.Groups.ListByUser(ctx, userID)`

### 全量覆盖

- [x] [发起全量覆盖](docs/enterprise_contacts/organization.md#发起全量覆盖) `client.Organization.ReplaceAll(ctx, req)`
- [x] [获取全量覆盖结果](docs/enterprise_contacts/organization.md#获取全量覆盖结果) `client.Organization.Job(ctx, jobID)`
- [ ] 全量覆盖完成通知

## 素材管理

- [x] [上传素材文件](docs/media/README.md#上传素材文件) `client.Media.Upload(ctx, youdu.ImageUpload("a.png", src))`
- [x] [下载素材文件](docs/media/README.md#下载素材文件) `client.Media.Download(ctx, mediaID, dst)`
- [x] [查询素材文件信息](docs/media/README.md#查询素材文件信息) `client.Media.Search(ctx, mediaID)`

## 回调协议

- [x] [验签与解密](docs/callback/README.md#验签与解密) `codec.Verify`、`codec.Decrypt`
- [x] [解析事件](docs/callback/README.md#解析事件) `codec.Parse(query, envelope)`
- [x] [编码应答](docs/callback/README.md#编码应答) `codec.Encode(reply)`

## 应用消息回调

- [x] [HTTP 接入](docs/callback/README.md#http-接入) `callback.NewHandler(codec)`
- [x] [文本、图片、文件与短信](docs/callback/README.md#应用消息) `callback.ParseApplication(event)`
- [x] [短信发送结果](docs/callback/README.md#短信发送结果) `callback.SMSResult(successful, failed)`

## 会话消息回调

- [x] [会话审计接入](docs/callback/README.md#会话审计) `callback.NewSessionHandler(codec)`
- [x] [会话变更、单聊、多人消息、广播和系统通知](docs/callback/README.md#会话事件字段) `callback.ParseSession(event)`

## 通讯录回调

- [x] [第三方登录验证](docs/callback/README.md#第三方认证回调) `callback.NewAuthHandler(codec, verify)`、`callback.ParseAuth(event)`
- [x] [全量覆盖完成通知](docs/callback/README.md#全量覆盖完成通知) `callback.NewJobHandler(codec, receive)`、`callback.ParseJob(event)`
