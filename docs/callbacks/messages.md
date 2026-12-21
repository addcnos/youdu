# Receive application messages and SMS

[Callback setup](README.md) · [Send an application message](../messages/send.md) · [Youdu API](https://youdu.cn/doc#41-138)

Register the message types your application accepts. The handler fills
`ev.AppMessage` before calling your function. The enclosing event carries
`FromUser`, `CreateTime` (Unix seconds) and `PackageID`.

## Accept text

Supply an `acceptText` function that saves a message once per application
and package ID. Return an error if acceptance fails. Mount the returned
handler as shown in [callback setup](README.md#register-a-handler).

```go
func textEndpoint(
	codec *callback.Codec,
	acceptText func(ctx context.Context, packageID, sender, text string) error,
) http.Handler {
	h := callback.NewAppMessageHandler(codec)
	h.Handle(callback.KindText, func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
		err := acceptText(ctx, ev.PackageID, ev.FromUser, ev.AppMessage.Content)
		if err != nil {
			return callback.Reply{}, err
		}
		return callback.Success(), nil
	})
	return h
}
```

## Choose a message kind

| Register with `Handle` | Read from `ev.AppMessage` |
| --- | --- |
| `callback.KindText` | `Content`, including line breaks and emoji |
| `callback.KindImage` | `MediaID` for [image download](../media/files.md#download-a-file) |
| `callback.KindFile` | `MediaID` for [file download](../media/files.md#download-a-file) |
| `callback.KindSMS` | `Content` and ordered `Mobiles` |

Registering a kind again replaces its handler. Passing nil removes it.
Text and SMS bodies must be nonblank and cannot contain the Unicode
replacement character. For file callbacks, the SDK accepts either
`"media_id"` or `" media_id"` and rejects a payload containing both.

Incoming `callback.AppMessage` holds decoded fields. For outbound content,
use `youdu.AppMessage`. Session events require the [audit handler](sessions.md).

## Report SMS delivery

When Youdu sends a message to phones, register this handler on the gateway
application. Your `sendSMS` function should deduplicate by application and
package ID and wait for the gateway result.

```go
handler.Handle(callback.KindSMS, func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
	msg := ev.AppMessage
	sent, failed, err := sendSMS(ctx, ev.PackageID, msg.Mobiles, msg.Content)
	if err != nil {
		return callback.Reply{}, err
	}
	return callback.SMSResult(sent, failed), nil
})
```

The SDK encrypts the number lists and encodes nil lists as empty arrays.
If the gateway omits individual results, return `callback.Success(), nil`
after processing. Keep phone numbers, message bodies and raw events out of logs.

For the reverse direction, [forward an SMS reply to Youdu](../messages/notifications.md#forward-an-sms-reply).
