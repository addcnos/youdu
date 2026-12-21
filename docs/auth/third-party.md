# Verify Youdu logins with your own service

[All guides](../README.md) · [Youdu API](https://youdu.cn/doc#41-148) · [Single sign-on](sso.md)

Use third-party authentication when Youdu should ask your service to
verify a user's credentials. Deploy and test the callback **before**
switching an account to third-party authentication.

## Handle login requests

Create a [callback codec](../callbacks/README.md#create-a-codec) for the
authentication application. Supply your own `check` function with a timeout.
It must honor cancellation and return whether the account exists and
whether the password matches.

```go
func authEndpoint(
	codec *callback.Codec,
	check func(context.Context, string, string) (exists, matched bool, err error),
) http.Handler {
	return callback.NewAuthHandler(codec, func(ctx context.Context, req *callback.AuthRequest) (callback.AuthResult, error) {
		exists, matched, err := check(ctx, req.UserID, req.Password)
		switch {
		case err != nil:
			return callback.AuthInternalError, err
		case !exists:
			return callback.AuthAccountNotFound, nil
		case !matched:
			return callback.AuthRejected, nil
		default:
			return callback.AuthAccepted, nil
		}
	})
}
```

Mount `authEndpoint(codec, check)` at the login callback URL. `req.Password`
contains the original password. Use it only in memory during this check.
Never log it, persist it or pass it to `Auth.Set`.

## Verify the decision

Exercise each path with a test account. HTTP 200 can carry a rejection.
Only `AuthAccepted` with a nil error permits sign-in.

| Decision | Youdu code |
| --- | --- |
| `AuthAccepted` | 0 |
| `AuthRejected` | 300002 |
| `AuthAccountNotFound` | 300001 |
| `AuthInternalError`, unknown decision, panic or handler error | -1 |

## Enable third-party authentication

Once the callback works, switch one account at a time.

```go
return client.Auth.Set(ctx, youdu.SetAuthRequest{
	UserID: "00123", AuthType: youdu.AuthThirdParty,
})
```

## Return to local authentication

```go
return client.Auth.Set(ctx, youdu.SetAuthRequest{
	UserID: "00123", AuthType: youdu.AuthLocal,
})
```

The SDK sends local authentication explicitly as 0. An empty `PasswordHash`
omits `passwd`. If required, supply the precomputed value expected by your
server for this endpoint. The SDK passes it through unchanged. Check the
requirements separately for [directory replacement](../contacts/organization.md).
Keep request bodies private and verify account settings after a timeout.
