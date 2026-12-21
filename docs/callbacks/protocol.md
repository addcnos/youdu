# Parse and reply to callbacks manually

[Callback setup](README.md) · [Youdu protocol](https://youdu.cn/doc#41-136)

Use this path when your framework reads the HTTP request and writes the
response. The [built-in handlers](README.md) already perform verification,
dispatch and encoding.

## Verify and parse the envelope

Accept POST requests and bound the full body before reading it. The built-in
handlers allow 1 MiB. Pass `r.URL.RawQuery` and the complete body to the
function below. It uses `net/url` and `encoding/json`.

```go
func processCallback(
	codec *callback.Codec,
	rawQuery string,
	body []byte,
	handle func(*callback.Event) (callback.Reply, error),
) ([]byte, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil, err
	}
	var env callback.Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	event, err := codec.Parse(query, env)
	if err != nil {
		return nil, err
	}
	reply, err := handle(event)
	if err != nil {
		return nil, err
	}
	return codec.Encode(reply)
}
```

`Parse` verifies the signature and destination before decrypting the message.
The signing fields `timestamp`, `nonce` and `msg_signature` must each occur
exactly once. Check `callback.ErrInvalidSignature` and `callback.ErrWrongTarget`
with `errors.Is`. If any step fails, stop processing and withhold a success reply.

If you need the decrypted bytes, call `codec.Verify(query, env)` first and
then `codec.Decrypt(env)` on the same unmodified envelope. Decryption alone
does not authenticate the sender.

## Decode the business event

Choose a parser by the configured endpoint. `Parse` can preserve an unknown
kind, so reject unsupported events explicitly. Each parser returns a separate
value and leaves the event unchanged.

| Endpoint | Parser | How to respond |
| --- | --- | --- |
| Application | `callback.ParseAppMessage(event)` | [Accept a message or report SMS delivery](messages.md) |
| Audit | `callback.ParseSession(event)` | [Store the event](sessions.md) |
| Authentication | `callback.ParseAuth(event)` | [Verify credentials synchronously](../auth/third-party.md) |
| Directory | `callback.ParseJob(event)` | [Record the job result](../contacts/organization.md#receive-completion-notifications) |

`PackageID` is a string, preserving leading zeros and large numeric IDs.
Signature verification imposes no timestamp window and stores no deduplication
state. Handle redelivery in your application. Keep query strings, keys and
`event.Raw` private. The raw event can contain a password.

## Encode the reply

Return a `callback.Reply` from `handle`. The function above calls
`codec.Encode` once. Write the returned bytes directly to the response.

| Result | Reply |
| --- | --- |
| Notification accepted | `callback.Success()` |
| Application failure | `callback.Failure(code, publicMessage)` with a nonzero code |
| Encrypted business data | `callback.Encrypted(payload)` with valid, non-null `json.RawMessage` |
| SMS delivery | `callback.SMSResult(sent, failed)` |
| Login decision | `result.Reply()` on a `callback.AuthResult` |
| Directory receipt | `job.Ack()` or `callback.Success()` as required by your server |

Use `application/json` for envelopes and `text/plain` for the plain package ID
from `job.Ack()`. A zero-value reply or invalid payload fails encoding.
See the [local parser example](../../callback/example_test.go).
