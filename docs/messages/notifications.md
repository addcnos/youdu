# Send system, SMS and mail notifications

[All guides](../README.md) · [Recipients](send.md#choose-recipients) · [Youdu API](https://youdu.cn/doc#41-137)

Create a [separate client](../client.md#create-a-client) for each application
below. A notification uses the sending application's ID and AES key.

## Send a system notice

Use the credentials for System Messages under Management Tools in Youdu.
Choose a title of 1–64 characters and at least one text or link part.
Parts appear in the order supplied.

```go
notice := youdu.System{
	Title: "Scheduled maintenance",
	Parts: []youdu.SystemPart{
		youdu.Text("Maintenance begins at 10 PM."),
		youdu.Link("View schedule", "https://portal.example.org/maintenance"),
	},
	PopDuration: new(6),
}
return systemClient.Messages.Send(ctx, youdu.ToUser("10001"), notice)
```

`PopDuration` is in seconds. A nil value omits it. Zero or a negative value
keeps the window open until dismissed. Leave the slice, its elements and
the duration unchanged while the SDK sends the notice.

For an organization-wide notice, explicitly select `youdu.ToAll()`.
The default audience includes offline users. `OnlyOnline: true` is valid
only for this audience. [Check your server's handling of the field](../reference/compatibility.md#messaging)
before relying on it to exclude anyone.

## Forward an SMS reply

When your SMS gateway receives a reply from a phone, use the gateway
application's client. Supply the sender's phone number as `from`.

```go
reply := youdu.IncomingSMS(from, "Received, thank you.")
return smsClient.Messages.Send(ctx, youdu.ToUser("10001"), reply)
```

Youdu may truncate the reply to 600 characters. For messages going from
Youdu to phones, [handle the SMS callback](../callbacks/messages.md#report-sms-delivery).

## Announce new mail

Use the credentials under Enterprise Mail → Other Mailboxes. Address a
notification to Youdu users or to 1–1,000 mailbox addresses. Departments
and organization-wide recipients are invalid. Only mail accepts `ToEmails`.

```go
mail := youdu.Mail{
	Action:    youdu.MailNew,
	Subject:   "Weekly report",
	FromEmail: "editor@example.org",
}
return mailClient.Messages.Send(ctx, youdu.ToEmails("reader@example.org"), mail)
```

`Action` defaults to `MailNew`. The subject is optional. `FromUser` takes
precedence over `FromEmail`. `SentAt` is a `time.Time` encoded as Unix
seconds. Its zero value uses the server's receipt time. Omit `Link` to
open the enterprise mail sign-in flow.

## Set the unread count

Supply a nonnegative absolute count. Leave out subject, sender and link.
Zero clears the count.

```go
mail := youdu.Mail{Action: youdu.MailUnread, UnreadCount: 0}
return mailClient.Messages.Send(ctx, youdu.ToUser("10001"), mail)
```
