[查看所有](./README.md)
### 应用消息

参考[有度服务端 API · 发送应用消息](https://youdu.cn/doc#41-137)。

在 v3 中，使用 `github.com/addcnos/youdu/v3` 创建客户端。应用凭证和消息加密由 SDK 处理。
下列示例分别发送一条消息，复用同一个 `client` 和接收对象 `to`。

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

#### 从旧版迁移

统一使用 `client.Messages.Send(ctx, to, body)`。下表中的旧方法和对应的请求结构体已移除，
调用方无需设置 `msgType` 或拼接接收人。

| 旧方法 | 新的 `body` |
| --- | --- |
| `SendMessage` | 根据消息类型选择下列构造函数 |
| `SendTextMessage` | `youdu.Text(content)` |
| `SendImageMessage` | `youdu.Image(imageID)` |
| `SendFileMessage` | `youdu.File(fileID)` |
| `SendLinkMessage` | `youdu.Link(title, url)`，原 `action=1` 时追加 `.WithSSO()` |
| `SendMpNewsMessage` | `youdu.News(articles...)`，用 `Article.ShowCover` 控制正文封面 |
| `SendExLinkMessage` | `youdu.ExternalLinks(links...)` |

`Messages.Send` 只返回 `error`。业务失败时可用 `errors.As` 提取 `*youdu.Error`。网络中断时消息可能已经送达，
请先核对结果再决定是否重发。SDK 默认只发送一次，注入 HTTP 客户端时请检查其重试策略。

#### 其他消息类型（旧版示例）

以下示例沿用旧版接口。

#####  系统消息

```go
import "github.com/addcnos/youdu/message"
// 实例系统消息
sysMessage := &message.SysMessage{
    ToUser: "user1|user2|user3",
    ToDept: "deptId1|deptId2|deptId3",
    ToAll: struct {//需要toAll时，此项必填。true：仅发送给全体在线成员，离线成员即使再上线也不会接收到该消息；false：发送给全体成员，离线成员再上线时也可以收到该消息
        OnlyOnline bool "json:\"onlyOnline\""
    }{
        OnlyOnline: true,
    },
    MsgType: message.MsgTypeSys,
    SysMsg: &message.SysMsgItem{
        Title:       "title",//系统消息标题。最多允许64个字符
        PopDuration: 5,//弹窗显示时间，0及负数弹窗不消失，正数为对应显示秒数
        Msg: []*message.SysMsgItemMsg{//消息详细内容。系统消息内容支持(1)文本和(5)隐式链接
            {
                Text: &message.TextItem{
                    Content: "content",
                },
                Link: &message.LinkItem{
                    Title:  "title",
                    Url:    "url",
                    Action: 1,
                },
            },
        },
    },
}
// 发送
yd.Message().Send(sysMessage)
``` 

#####  短信消息

```go
import "github.com/addcnos/youdu/message"
// 实例短信消息
smsMessage := &message.SmsMessage{
    ToUser:  "user1|user2|user3",
    ToDept:  "deptId1|deptId2|deptId3",
    MsgType: message.MsgTypeSms,
    Sms: &struct{
        From    string `json:"from"` //发送短信的手机号码
        Content string `json:"content"` //消息内容，支持表情，最长不超过600个字符，超出部分将自动截取
    }{
        From:    "from",
        Content: "content",
    },
}
// 发送
yd.Message().Send(smsMessage)
``` 

#####  邮件消息

```go
import "github.com/addcnos/youdu/message"
// 实例邮件消息
mailMessage := &message.MailMessage{
    ToUser:  "user1|user2|user3",
    ToEmail: "email1|email2|email3",//接收成员邮件账号列表。多个接收者用竖线分隔，最多支持1000个。toUser不为空，toEmail值无效
    MsgType: message.MsgTypeMail,
    Mail: &struct {
        Action      string "json:\"action\""//邮件消息类型。new: 新邮件，unread: 未读邮件数
        Subject     string "json:\"subject\""//邮件主题。action为new时有效，可为空
        FromUser    string "json:\"fromUser\""//发送者帐号，action为new时有效
        FromEmail   string "json:\"fromEmail\""//发送者邮件帐号，action为new时有效。fromUser不为空，fromEmail值无效
        Time        int    "json:\"time\""//邮件发送时间。为空默认取服务器接收到消息的时间
        Link        string "json:\"link\""//邮件链接。action为new时有效，点此链接即可打开邮件，为空时点击邮件消息默认执行企业邮箱单点登录
        UnreadCount int    "json:\"unreadCount\""//未读邮件数。action为unread时有效
    }{
        Action:      "cc",
        Subject:     "subject",
        FromUser:    "fromUser",
        FromEmail:   "FromEmail",
        Time:        1542699050,
        Link:        "Link",
        UnreadCount: 10,
    },
}
// 发送
yd.Message().Send(mailMessage)
``` 