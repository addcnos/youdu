# Receive Youdu callbacks

[All guides](../README.md) · [Go reference](https://pkg.go.dev/github.com/addcnos/youdu/v3/callback) · [Youdu API](https://youdu.cn/doc#41-136)

Use the `github.com/addcnos/youdu/v3/callback` package with an existing
HTTP server. You can receive events without an outbound `youdu.Client`.
Choose a handler by the application that calls your service.

| Incoming request | Handler | What your code does |
| --- | --- | --- |
| [Application message or SMS](messages.md) | `NewAppMessageHandler` | Accept a message or return delivery results |
| [Session audit](sessions.md) | `NewSessionHandler` | Process a conversation event |
| [Login attempt](../auth/third-party.md#handle-login-requests) | `NewAuthHandler` | Verify the password and return a decision synchronously |
| [Directory replacement](../contacts/organization.md#receive-completion-notifications) | `NewJobHandler` | Record the outcome and acknowledge receipt |

## Create a codec

Use the enterprise ID, application ID, Base64 AES key and **callback signing
token** for this endpoint. The signing token comes from callback settings
or the submitted directory job. An outbound access token serves a different purpose.

```go
codec, err := callback.New(buin, appID, aesKey, signingToken)
if err != nil {
	return err
}
```

Reuse the codec across requests. Give each application a separate endpoint
and its own codec, even when two applications use the same event names.

## Register a handler

For example, connect the [text handler](messages.md#accept-text) to your
existing `*http.ServeMux`. Supply your own `acceptText` function to save
the message once per application and package ID.

```go
mux.Handle("/youdu/messages", textEndpoint(codec, acceptText))
```

Configure the matching URL in Youdu. The SDK verifies the signature and
destination, decrypts the body, parses the event and encodes the reply.
For a framework that owns these steps, see [manual processing](protocol.md).

Handlers run synchronously with the request context and can run concurrently.
For notifications, acknowledge promptly after durable acceptance. Youdu may
redeliver an event. Your application owns deduplication.

## Troubleshoot HTTP responses

| Status | Check |
| --- | --- |
| 200 | Inspect the reply. Login decisions and job outcomes have their own success criteria. |
| 400 | Query encoding, envelope, decrypted fields or event type |
| 403 | Signature, enterprise ID or destination application |
| 404 | A valid message kind has no registered handler |
| 405 | Callbacks require POST |
| 413 | The complete JSON envelope exceeds 1 MiB |
| 500 | Handler or reply failure, or missing codec configuration |
| 503 | The HTTP request was canceled or its deadline expired before dispatch or reply |

For messages, session audits and directory notifications, returning the
request's `ctx.Err()` directly or wrapped produces HTTP 503. Other errors
produce HTTP 500, including a child context timing out or being canceled
while the request is still active.

Authentication failures use [login result codes](../auth/third-party.md#verify-the-decision).
To try a signed callback locally from the SDK repository, run the
[HTTP example](../../callback/example_test.go).

```sh
go test -count=1 -v -run '^ExampleNewAppMessageHandler$' ./callback
```
