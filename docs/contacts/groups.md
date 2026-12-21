# Manage directory groups

[All guides](../README.md) · [User profiles](users.md) · [Youdu API](https://youdu.cn/doc#41-149)

Group IDs are strings. Keep leading zeros and use these IDs only with
`client.Groups`. For a group chat, use a [session ID](../sessions/manage.md).

## List groups

`List` returns summaries in server order. An empty list means the server
returned no groups.

```go
groups, err := client.Groups.List(ctx)
if err != nil {
	return err
}
for _, group := range groups {
	fmt.Println(group.ID, group.Name)
}
```

To filter by one member, pass the account ID to `ListByUser`.

```go
groups, err := client.Groups.ListByUser(ctx, "00123")
if err != nil {
	return err
}
fmt.Println(len(groups))
```

## Get group details

```go
group, err := client.Groups.Get(ctx, "0012")
if err != nil {
	return err
}
fmt.Println(group.Name, len(group.Members))
```

## Check membership

When you only need a yes or no, use `IsMember`. Read the boolean only after
checking the error.

```go
member, err := client.Groups.IsMember(ctx, "0012", "00123")
if err != nil {
	return err
}
fmt.Println(member)
```

## Create a group

Use a name of 1–32 characters. Save the returned ID for future changes.

```go
id, err := client.Groups.Create(ctx, "Engineering")
if err != nil {
	return err
}
fmt.Println(id)
```

## Rename a group

```go
return client.Groups.Rename(ctx, "0012", "Platform engineering")
```

## Change membership

Supply one or more account IDs to add members.

```go
return client.Groups.AddMembers(ctx, "0012", []string{"00123", "00124"})
```

Removing a member affects only the specified group. The account stays in
the directory.

```go
return client.Groups.RemoveMembers(ctx, "0012", []string{"00124"})
```

## Delete a group

This removes the entire group. Group writes, including this GET, are never
automatically retried. Check the server after an ambiguous failure.

```go
return client.Groups.Delete(ctx, "0012")
```
