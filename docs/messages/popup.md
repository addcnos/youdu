# Set badges and show popups

[All guides](../README.md) · [Application messages](send.md)

Both calls encrypt the request with the application's credentials and skip
access token lookup. They return an error on failure. Check the result of
a timed-out write before trying again.

## Set a badge

Set the [unread count](https://youdu.cn/doc#41-139) for one account.
The count must be nonnegative. The tip is optional.

```go
return client.Messages.SetBadge(ctx, youdu.BadgeRequest{
	Account: "10001",
	Count:   3,
	Tip:     "Three requests need your approval",
})
```

To clear the badge, pass `Count: 0`. The SDK sends the zero explicitly.

## Show a popup

Supply a `Tip`, a `URL` or both. The [Youdu client](https://youdu.cn/doc#41-140)
gives the URL priority. Use a [user or department recipient](send.md#choose-recipients).

```go
return client.Messages.Popup(ctx, youdu.ToUser("10001"), youdu.PopupRequest{
	Tip: "Your request was approved.",
})
```

To open a page in a window, specify the URL and display options.

```go
to := youdu.ToUsers("10001", "10002").WithDepartments(7)
return client.Messages.Popup(ctx, to, youdu.PopupRequest{
	URL:      "https://portal.example.org/tasks/42",
	Title:    "New task",
	Position: youdu.PopupBottomRight,
	Duration: 10,
	Mode:     youdu.PopupModeWindow,
	NoticeID: "task-42-assigned",
})
```

| Field | Behavior |
| --- | --- |
| `Duration` | Seconds. Zero uses five seconds. `youdu.PopupForever` keeps the window open. |
| `Position` | Center by default. Choose `PopupTopLeft`, `PopupTopRight`, `PopupBottomLeft` or `PopupBottomRight` for a corner. |
| `Width`, `Height` | Optional nonnegative dimensions. |
| `Mode` | Uses application settings unless you select `PopupModeBrowser` or `PopupModeWindow`. |
| `NoticeID` | Identifies a notification so Youdu can suppress duplicates. |

Mailbox addresses are invalid. [Check server support](../reference/compatibility.md#messaging)
before using `ToAll()` for popups.
