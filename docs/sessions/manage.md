# Manage multi-user sessions

[All guides](../README.md) · [Send a session message](messages.md) · [Youdu API](https://youdu.cn/doc#41-142)

Create a session when several people need to chat. For a one-to-one message,
[use a direct recipient](messages.md#send-a-direct-message) without creating a session.
A [directory group](../enterprise_contacts/groups.md) has a separate ID.

## Create a session

Include the creator and at least two other distinct accounts. The title
and creator account must each contain 1–64 characters.

```go
session, err := client.Sessions.Create(ctx, youdu.CreateSessionRequest{
	Title:   "Release planning",
	Creator: "10001",
	Members: []string{"10001", "10002", "10003"},
})
if err != nil {
	return err
}
fmt.Println(session.ID)
```

Save `session.ID` as `sessionID` for subsequent calls. The SDK sets the
session type to `youdu.SessionTypeMulti`.

## Get a session

```go
current, err := client.Sessions.Get(ctx, sessionID)
if err != nil {
	return err
}
fmt.Println(current.Title, current.Owner, current.Version, len(current.Members))
```

Pass the original ID. The SDK handles URL encoding. The three session
management calls return a `*youdu.Session` snapshot, including its `int64`
version. Check the error before accessing it.

## Update a session

Specify the operator, the session ID and at least one change. This example
changes membership while keeping the title.

```go
updated, err := client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
	ID:            sessionID,
	Operator:      "10001",
	AddMembers:    []string{"10004"},
	RemoveMembers: []string{"10003"},
})
if err != nil {
	return err
}
fmt.Println(updated.Version)
```

- Set `Title: new("Release review")` to rename the session. A nil title
  preserves the current value. Youdu does not specify whether an empty title is accepted.
- Empty membership lists are omitted. Each account can appear only once across both lists.
- The SDK checks the returned session ID against the one requested for reads
  and updates. If an update returns an unexpected response or times out,
  read the session before repeating the change. Only queries can be retried automatically.
