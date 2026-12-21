# Send messages as a user

[All guides](../README.md) · [Manage sessions](manage.md) · [Youdu API](https://youdu.cn/doc#41-143)

`client.Sessions.Send` takes a sender account, one target and the message
content. For notifications from an application, use [application messages](../messages/send.md).

## Send a direct message

```go
return client.Sessions.Send(ctx, "10001", youdu.Direct("10002"), youdu.Text("Ready?"))
```

## Send to an existing session

Use the ID returned by [Sessions.Create](manage.md#create-a-session).
Pass it to `InSession` to address the conversation.

```go
target := youdu.InSession(sessionID)
return client.Sessions.Send(ctx, "10001", target, youdu.Text("We start at 3 PM."))
```

## Send a file

A session file needs an ID, display name and nonnegative byte count.
Upload a regular file from `src` (an `io.Reader`) and reuse the result
to avoid a separate metadata query.

```go
media, err := client.Media.Upload(ctx, youdu.FileUpload("minutes.pdf", src))
if err != nil {
	return err
}
return client.Sessions.Send(ctx, "10001", youdu.InSession(sessionID), media.SessionFile())
```

If you already know all three values, use `youdu.SessionFile(fileID, "minutes.pdf", size)`.
Zero is valid for an empty file. With only the ID, [look up the metadata](../media/files.md#look-up-file-information).

## Choose another message type

Both targets accept all five content types. [Upload attachments](../media/files.md)
with the matching media type first.

| Content | Pass as the final message argument |
| --- | --- |
| Text | `youdu.Text("Ready?")` |
| Image | `youdu.Image(imageID)` |
| File | `media.SessionFile()` |
| Voice | `youdu.Voice(voiceID)` |
| Video | `youdu.Video(videoID)` |

The SDK checks the sender, target and content before token lookup.
It never retries sends. If a connection fails, confirm delivery before
resending. See [message compatibility](../reference/compatibility.md#messaging)
for links and articles.
