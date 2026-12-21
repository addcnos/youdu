# Manage account access and departures

[All guides](../README.md) · [User profiles](users.md) · [Youdu API](https://youdu.cn/doc#41-147)

Choose the action that matches the change in employment. Use activation
state for an access change, departure for a former employee, and deletion
only when the account should be removed.

## Check activation

```go
state, err := client.Users.State(ctx, "00123")
if err != nil {
	return err
}
fmt.Println(state)
```

Check the error first. Zero is a valid state.

| State | Value |
| --- | --- |
| `youdu.UserDisabled` | -1 |
| `youdu.UserUnactivated` | 0 |
| `youdu.UserAuthorized` | 1 |

## Change activation

```go
return client.Users.SetState(ctx, []string{"00123"}, youdu.UserAuthorized)
```

Use `youdu.UserDisabled` to disable access. The SDK explicitly sends zero
when you select `youdu.UserUnactivated`.

## Mark users as departed

Youdu 2023.2.5 or later supports departure, search and restoration.
Supply 1–1,000 account IDs per departure request. The client supplies
the enterprise ID.

```go
return client.Users.Quit(ctx, []string{"00123"})
```

## Search former employees

Supply one account ID or an empty string to search all former employees.

```go
result, err := client.Users.SearchQuit(ctx, "00123")
if err != nil {
	return err
}
if !result.HasData() {
	return errors.New("server returned no departure data")
}
fmt.Println("Response size in bytes", len(result.Data))
```

Some servers return only a status. In that case the number of matches is
unknown. An explicit empty array counts as data. The SDK preserves the
decrypted JSON in `Data` for your deployment-specific decoder.

## Reinstate a user

Supply exactly one identifier. Restoring by account requires Youdu 2023.3.1
or later. To use a positive global ID, pass `youdu.RestoreUserRequest{GID: 12345}`.

```go
return client.Users.Restore(ctx, youdu.RestoreUserRequest{Account: "00123"})
```

## Delete accounts

**Confirm the account IDs before deleting them.** A single deletion uses
HTTP GET and still counts as a write. After a timeout, check the directory
before submitting another deletion.

```go
return client.Users.Delete(ctx, "00123")
```

For 1–200 accounts, use a batch. The SDK validates the whole list and
rejects oversized requests without splitting them.

```go
return client.Users.BatchDelete(ctx, []string{"00123", "00124"})
```
