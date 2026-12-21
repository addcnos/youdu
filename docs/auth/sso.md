# Verify a Youdu sign-in token

[All guides](../README.md) · [Third-party authentication](third-party.md) · [Youdu API](https://youdu.cn/doc#41-141)

Use single sign-on when a user opens your application from Youdu. Youdu
replaces `$TOKEN$` in the configured application URL with an identity
token. Pass that token to your backend. `SSO.Identify` uses the identity
token directly and skips application access token lookup.

## Verify the identity

```go
identity, err := client.SSO.Identify(ctx, identifyToken)
if err != nil {
	var apiErr *youdu.Error
	if errors.As(err, &apiErr) && apiErr.Code == 10 {
		return errors.New("open the application from Youdu to sign in again")
	}
	return err
}
fmt.Println(identity.Account)
```

Only use the returned identity after success. Use `Account` as the user
identifier and apply your own authorization rules for the requested resource.
The profile also contains `Name`, `Gender`, `Mobile`, `Phone` and `Email`.
Treat query parameters and personal details as sensitive.

## Handle sign-in failures

| Code | Meaning |
| --- | --- |
| 1 | Youdu is busy |
| 2 | Invalid request |
| 10 | Invalid identity token |

The SDK rejects oversized responses (over 1 MiB), missing or conflicting
identity fields and unusable account IDs. A failed call returns a nil identity.
There is no automatic sign-in retry. When using a [custom HTTP client](../client.md#use-your-own-http-client),
ensure redirects cannot forward identity tokens to other destinations.

For the opposite flow, where Youdu asks your service to verify a password,
[set up third-party authentication](third-party.md).
