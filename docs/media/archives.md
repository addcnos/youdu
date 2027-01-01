# Read a chat export from a custom menu

[All guides](../README.md) · [Single sign-on](../auth/sso.md) · [Youdu API](https://youdu.cn/doc#41-145)

When a user selects messages and opens a custom menu, Youdu redirects the
browser to your service with `token` and `file_id`. The token identifies the
user. Your service decides whether that user can read the selected export.

## Authorize and download the ZIP

Pass your access check as `authorize`. The SDK obtains its own application
token to download the ZIP. This example uses `bytes` and `context`.

```go
func readExport(
	ctx context.Context, client *youdu.Client, token, fileID string,
	authorize func(account, fileID string) error,
) (*youdu.Archive, error) {
	identity, err := client.SSO.Identify(ctx, token)
	if err != nil {
		return nil, err
	}
	if err := authorize(identity.Account, fileID); err != nil {
		return nil, err
	}

	var dst bytes.Buffer
	if err := client.Menus.Download(ctx, fileID, &dst); err != nil {
		return nil, err
	}
	src := bytes.NewReader(dst.Bytes())
	return youdu.ReadArchive(src, src.Size(), 64<<20)
}
```

| Limit | What it bounds |
| --- | --- |
| `WithFileLimit` | Decrypted ZIP before expansion, 32 MiB by default |
| Third argument to `ReadArchive` | Combined expanded size of `chat.json` and attachments, 64 MiB here. Must be positive. |

`Download` checks the ZIP directory before writing and uses
[encrypted temporary storage](files.md#limits-and-streams) for ZIPs of
32 KiB or more. Allow memory for the directory, the example's destination
buffer and the objects parsed by `ReadArchive`. To save only the ZIP, pass
an open file to `Download` and close it yourself. Discard partial output
if the copy fails.

## Read messages and attachments

`ReadArchive` parses in memory and returns an error if any entry fails
validation. `archive.Messages` preserves message order. Each message has
an `int64` ID and a UTC `SentAt`. `Forwarder` and `ForwardedAt` on the archive
identify who exported the chat and the server's original time string.

| Message type | Where to look |
| --- | --- |
| `ArchiveMessageText` | Read `Text` and `Emoji` in `msg.Parts` in order. |
| `ArchiveMessageMixed` | For each non-nil `part.Image`, look up `archive.Files[part.Image.ID]`. |
| `ArchiveMessageFile` | `msg.File` carries the ID, display name and size. |

The SDK indexes entries under `file/` by name without the last extension.
Check for missing attachments before passing data to your `handleFile` function.

```go
for _, msg := range archive.Messages {
	if msg.File == nil {
		continue
	}
	data, ok := archive.Files[msg.File.ID]
	if !ok {
		return errors.New("missing chat attachment")
	}
	if err := handleFile(msg.File.ID, data); err != nil {
		return err
	}
}
```

Your service renders the response. Escape message text with `html/template`,
choose local attachment paths yourself and keep redirect URLs, tokens and
chat content out of logs.
