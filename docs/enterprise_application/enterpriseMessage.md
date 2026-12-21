[查看所有](./README.md)
### 应用消息

参考[有度服务端 API · 发送应用消息](https://youdu.cn/doc#41-137)。

在 v3 中，使用 `github.com/addcnos/youdu/v3` 创建客户端。应用凭证和消息加密由 SDK 处理。
文本、图片、文件、链接和图文示例共用 `client` 和 `to`。系统消息、短信和邮件请使用各自应用的凭证。

#### 文本消息

```go
client, err := youdu.NewClient(baseURL, buin, appID, aesKey)
if err != nil {
    return err
}

to := youdu.ToUsers("10001", "10002").WithDepartments(7, 9)
if err := client.Messages.Send(ctx, to, youdu.Text("你好"),
    youdu.WithRequestHeader("X-Request-ID", requestID),
); err != nil {
    return err
}
```

| 发送范围 | 接收对象 |
| --- | --- |
| 单个成员 | `youdu.ToUser("10001")` |
| 多个成员 | `youdu.ToUsers("10001", "10002")` |
| 部门 | `youdu.ToDepartments(7, 9)` |
| 成员及部门 | `youdu.ToUser("10001").WithDepartments(7)` |
| 全组织 | `youdu.ToAll()` |

每次最多指定 1000 个账号和 100 个部门。每个账号作为单独参数传入，SDK 负责拼接。
`WithDepartments` 返回新对象，多次调用会追加部门。空列表、空白账号、含竖线的账号、
非正部门 ID 以及给全员目标追加部门都会在取凭证前报错。

正文须为非空白的 UTF-8 文本，支持表情和换行。SDK 保留原文，按有度文档，超过 600 个字符的部分由服务端截取。

[可运行示例](../../example_message_test.go)只访问本地模拟服务。

#### 图片消息

使用[上传素材](https://youdu.cn/doc#41-151)返回的图片 ID。SDK 发送时直接引用素材。

```go
return client.Messages.Send(ctx, to, youdu.Image(imageID))
```

#### 文件消息

应用文件消息只需要已上传的文件素材 ID。

```go
return client.Messages.Send(ctx, to, youdu.File(fileID))
```

#### 隐式链接

默认直接打开链接。仅对可信的单点登录地址使用 `.WithSSO()`，有度客户端会在打开时附加
`userName` 和 `token`。隐式链接与外链的标题最多 64 个字符。

```go
link := youdu.Link("工作台", "https://portal.example.com")
return client.Messages.Send(ctx, to, link)
```

```go
login := youdu.Link("考勤", "https://portal.example.com/sso").WithSSO()
return client.Messages.Send(ctx, to, login)
```

#### 图文消息

每次传入 1–5 篇文章，顺序与传入顺序一致。每篇都要有标题、封面图片素材 ID 和正文。
`ShowCover` 控制正文中是否也显示封面。摘要可选。有度文档规定标题、正文和摘要的上限
分别是 64、600 和 120 个字符，超出部分由服务端截取。

```go
news := youdu.News(
    youdu.Article{
        Title: "本周简报", CoverMediaID: coverID, Content: "周五下午举行分享会。",
        Digest: "本周活动安排", ShowCover: true,
    },
    youdu.Article{Title: "报名方式", CoverMediaID: posterID, Content: "请在工作台报名。"},
)
return client.Messages.Send(ctx, to, news)
```

#### 外链消息

每次传入 1–5 条带封面的链接，顺序与传入顺序一致。每条都要有标题、目标 URL 和封面图片素材 ID。
摘要可选，超过 120 个字符由服务端截取。

```go
links := youdu.ExternalLinks(youdu.ExternalLink{
    Title: "活动日历", URL: "https://portal.example.com/events",
    CoverMediaID: coverID, Digest: "查看近期活动",
})
return client.Messages.Send(ctx, to, links)
```

#### 系统消息

使用有度管理后台「管理工具 → 系统消息」中的 AppID 和 EncodingAESKey 创建客户端。
标题最多 64 个字符，`Parts` 按顺序接收至少一段文本或隐式链接。

```go
systemClient, err := youdu.NewClient(baseURL, buin, systemAppID, systemAESKey)
if err != nil {
    return err
}
notice := youdu.System{
    Title: "维护通知",
    Parts: []youdu.SystemPart{
        youdu.Text("今晚 22 点开始维护。"),
        youdu.Link("查看安排", "https://portal.example.com/maintenance"),
    },
    PopDuration: new(6),
}
return systemClient.Messages.Send(ctx, youdu.ToUser("10001"), notice)
```

`System` 直接引用传入的切片和指针。发送完成前，请勿修改 `Parts`、其中的元素或 `PopDuration`。
`PopDuration` 表示弹窗显示秒数。省略时不发送该字段，`new(0)` 或负数表示不自动关闭。

**全员通知**需要显式传入 `youdu.ToAll()`。默认包含离线成员，设置
`OnlyOnline: true` 可请求仅通知在线成员。指定用户或部门时不能启用该选项。

```go
online := youdu.System{
    Title: "维护提醒", OnlyOnline: true,
    Parts: []youdu.SystemPart{youdu.Text("请保存当前工作。")},
}
return systemClient.Messages.Send(ctx, youdu.ToAll(), online)
```

官方请求示例使用 `onliyOnline`，参数表写作 `onlyOnline`。SDK 仅发送示例中的字段。
请先在隔离环境核实所用服务端的行为，再依赖该选项排除离线成员。

#### 短信消息

用短信网关应用的客户端把手机用户回复的短信转给有度成员。`from` 是回复者的手机号码。
正文支持表情，有度文档规定超过 600 个字符的部分由服务端截取。

```go
reply := youdu.IncomingSMS(from, "已收到，谢谢")
return smsClient.Messages.Send(ctx, youdu.ToUser("10001"), reply)
```

从有度向手机下发短信使用[应用消息回调](https://youdu.cn/doc#41-138)，由网关处理手机号列表及发送结果。

#### 邮件消息

使用管理后台「企业应用 → 企业邮 → 其他邮箱」中的 AppID 和 EncodingAESKey。
有度优先使用成员账号，因此接收方请选择 `ToUser`、`ToUsers` 或 `ToEmails` 中的一种。
`ToEmails` 仅用于邮件，每次传入 1–1000 个邮箱账号。邮件不接受部门或全员目标。

```go
mailClient, err := youdu.NewClient(baseURL, buin, mailAppID, mailAESKey)
if err != nil {
    return err
}
notice := youdu.Mail{
    Action: youdu.MailNew, Subject: "本周简报", FromEmail: "editor@example.org",
}
return mailClient.Messages.Send(ctx, youdu.ToEmails("reader@example.org"), notice)
```

省略 `Action` 时 SDK 按新邮件处理。`Subject` 可为空。发件人同时提供 `FromUser` 和
`FromEmail` 时只发送 `FromUser`。`SentAt` 接受 `time.Time`，转换为 Unix 秒，零值使用服务端接收时间。
省略 `Link` 时，点击通知会进入企业邮单点登录流程。

更新未读总数时使用 `MailUnread`，不传主题、发件人或链接。未读数须为非负整数，传入 0 可清零。

```go
clearUnread := youdu.Mail{Action: youdu.MailUnread, UnreadCount: 0}
return mailClient.Messages.Send(ctx, youdu.ToUser("10001"), clearUnread)
```

#### 从旧版迁移

统一使用 `client.Messages.Send(ctx, to, body)`。下表中的旧方法和对应的请求结构体已移除，
调用方无需设置 `msgType` 或拼接接收人。

| 旧方法 | 新的 `body` |
| --- | --- |
| `SendMessage` | 按消息类型传入对应的内容，例如 `youdu.Text(content)` 或 `youdu.Mail{...}` |
| `SendTextMessage` | `youdu.Text(content)` |
| `SendImageMessage` | `youdu.Image(imageID)` |
| `SendFileMessage` | `youdu.File(fileID)` |
| `SendLinkMessage` | `youdu.Link(title, url)`，原 `action=1` 时追加 `.WithSSO()` |
| `SendMpNewsMessage` | `youdu.News(articles...)`，用 `Article.ShowCover` 控制正文封面 |
| `SendExLinkMessage` | `youdu.ExternalLinks(links...)` |
| `SendSysMessage` | `youdu.System{...}`，用 `System.Parts` 按顺序传入 `Text` 和 `Link` |

`Messages.Send` 只返回 `error`。业务失败时可用 `errors.As` 提取 `*youdu.Error`。网络中断时消息可能已经送达，
请先核对结果再决定是否重发。SDK 默认只发送一次，注入 HTTP 客户端时请检查其重试策略。
