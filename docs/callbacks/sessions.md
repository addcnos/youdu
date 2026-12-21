# Receive session audit events

[Callback setup](README.md) · [Manage sessions](../sessions/manage.md) · [Youdu API](https://youdu.cn/doc#41-144)

Enable the message audit plugin on your server. Configure a dedicated URL
and create the [codec](README.md#create-a-codec) with the audit application's
credentials. Read `ev.Session` for these events, including text and file events.

## Register event kinds

This handler passes the verified event to your `accept` function. Register
only the kinds you process. Include both `KindComplex` and `KindImage` for
servers that use different representations of a single image.

```go
func auditEndpoint(
	codec *callback.Codec,
	accept func(context.Context, *callback.Event) error,
) http.Handler {
	h := callback.NewSessionHandler(codec)
	receive := func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
		if err := accept(ctx, ev); err != nil {
			return callback.Reply{}, err
		}
		return callback.Success(), nil
	}
	for _, kind := range []string{
		callback.KindSessionCreate, callback.KindSessionUpdate,
		callback.KindText, callback.KindComplex, callback.KindImage,
		callback.KindFile, callback.KindAudio, callback.KindBroadcast, callback.KindSystem,
	} {
		h.Handle(kind, receive)
	}
	return h
}
```

Mount `auditEndpoint(codec, accept)` at the configured URL. Record each
event before acknowledging it. Deduplicate within the application by a
nonempty `ev.PackageID` or a nonzero `ev.Session.MessageID`. Both may be
absent. Use a business identifier when available and never merge events
solely because their identifiers are empty.

## Read the event

`ev.Kind` retains the original message type. `ev.FromUser` identifies the
sender when available. System notices may omit it. `Receiver` identifies a
direct recipient and `SessionID` identifies a multi-user chat.

| Event | Fields on `ev.Session` |
| --- | --- |
| Creation | `SessionID`, `Version`, `Title`, `Type`, `Owner` and `Members` |
| Change | `AddMembers`, `RemoveMembers` and optional `Title`. A nil title means omitted. |
| Text, file or voice | Read `Parts[0].Content` for text, `MediaID` and `Size` for attachments, and `Name` for files. |
| Image or mixed content | Iterate `Parts` in order, including repeated items. Select fields by each part's `Kind`. |
| Broadcast or system notice | `Title` and `Parts` carry the content. `Receivers` lists actual recipients. `SelectedUsers` and `SelectedDepartments` describe the original selection. |

Department ID 0 in a broadcast selection means everyone. Both message IDs
and versions are `int64`. Treat URLs in message parts as untrusted and keep
raw audit content out of logs. See [server compatibility](../reference/compatibility.md#callbacks)
for image formats.
