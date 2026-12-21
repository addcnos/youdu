# Manage user avatars

[All guides](../README.md) · [User profiles](users.md) · [Youdu API](https://youdu.cn/doc#41-147)

Avatar methods take a user account ID. Use [media uploads](../media/files.md)
for images you plan to attach to a message.

## Set an avatar

Pass an `io.Reader` as `src`. The SDK reads from its current position to EOF
and sends the encrypted image for the selected account.

```go
return client.Users.SetAvatar(ctx, "00123", youdu.AvatarUpload(src))
```

Use `youdu.AvatarUpload(src).WithSize(size)` to validate the exact remaining
byte count. Zero means an empty file. The upload omits the file name.

## Download an avatar

Choose `youdu.AvatarLarge` (0) or `youdu.AvatarSmall` (1). The SDK sends
the size explicitly and writes the decrypted image to your `io.Writer`.

```go
return client.Users.Avatar(ctx, "00123", youdu.AvatarSmall, dst)
```

Both calls follow the client's [file limits and stream ownership rules](../media/files.md#limits-and-streams).
A business failure leaves the destination untouched. A writer error can leave
partial output. The SDK does not retry a failed write.
