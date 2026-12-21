# Send application messages

[All guides](../README.md) · [Create a client](../getting-started.md) · [Youdu API](https://youdu.cn/doc#41-137)

Use `client.Messages.Send` when the application should appear as the sender.
To send on behalf of a person, use [session messages](../sessions/messages.md).

## Send text

```go
to := youdu.ToUser("10001")
return client.Messages.Send(ctx, to, youdu.Text("Your expense report was approved."))
```

The SDK selects the message type from the content. Text must contain
nonblank UTF-8. Line breaks and emoji are preserved. Youdu documents a
600-character limit and may truncate longer text.

If the connection drops, verify delivery before resending. The SDK
[does not retry sends](../errors.md#know-what-the-sdk-retries).

## Choose recipients

Use any of these expressions for `to` in the examples below.

| Audience | Recipient |
| --- | --- |
| One account | `youdu.ToUser("10001")` |
| Several accounts | `youdu.ToUsers("10001", "10002")` |
| Two departments | `youdu.ToDepartments(7, 9)` |
| One account and a department | `youdu.ToUser("10001").WithDepartments(7)` |
| Everyone in the organization | `youdu.ToAll()` |

Pass up to 1,000 accounts and 100 departments. Supply each account separately.
Empty lists, blank accounts, embedded pipes and nonpositive department IDs
fail validation. `WithDepartments` returns a new recipient and appends to
previous selections. Only `ToAll()` addresses everyone and it cannot be extended.

## Send an image or file

[Upload the media](../media/files.md#upload-a-file) first. Use the returned
`ID` for an image or a regular file.

```go
return client.Messages.Send(ctx, to, youdu.Image(imageID))
```

```go
return client.Messages.Send(ctx, to, youdu.File(fileID))
```

## Send a link

```go
link := youdu.Link("View your schedule", "https://portal.example.org/schedule")
return client.Messages.Send(ctx, to, link)
```

Links open directly by default. Use `link.WithSSO()` only for a trusted
[sign-in endpoint](../sso/README.md). Youdu appends `userName` and `token`
to the URL. Keep link titles within 64 characters.

## Publish articles

Use `News` for one to five articles that readers can open in Youdu.
Each requires a title, an uploaded cover image ID and body text.

```go
news := youdu.News(youdu.Article{
	Title:        "Friday workshop",
	CoverMediaID: coverID,
	Content:      "Join us in room 3 at 2 PM.",
	Digest:       "This week in engineering",
	ShowCover:    true,
})
return client.Messages.Send(ctx, to, news)
```

`ShowCover` also places the cover inside the article. Youdu may truncate
the title, body and optional digest to 64, 600 and 120 characters respectively.

## Share external links

Use `ExternalLinks` for one to five cards that open web pages in the order
supplied. Each card needs a title, URL and cover image ID. The optional
digest can contain up to 120 characters.

```go
cards := youdu.ExternalLinks(youdu.ExternalLink{
	Title: "Events", URL: "https://portal.example.org/events",
	CoverMediaID: coverID, Digest: "See upcoming workshops",
})
return client.Messages.Send(ctx, to, cards)
```

See also [system, SMS and mail notifications](notifications.md),
[badges and popups](popup.md) and [incoming messages](../callback/README.md#应用消息).
