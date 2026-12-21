# Manage user profiles

[All guides](../README.md) · [Account status](employment.md) · [Avatars](avatars.md) · [Youdu API](https://youdu.cn/doc#41-147)

Pass account IDs as strings so leading zeros survive. The SDK encodes
query parameters for you. Check the error before reading any returned user.

## Get a user

```go
user, err := client.Users.Get(ctx, "00123")
if err != nil {
	return err
}
fmt.Println(user.Name, user.DeptIDs)
```

`Get` returns a `*youdu.User`. A response with a different account ID
causes an error. See the [local example](../../example_user_test.go).

## List department members

| What you need | Method | Result |
| --- | --- | --- |
| Account, name, gender and department IDs | `ListSummaries` | `[]*youdu.UserSummary` |
| Full profiles including contact details and positions | `List` | `[]*youdu.User` |

For a member picker, request summaries.

```go
members, err := client.Users.ListSummaries(ctx, 7)
if err != nil {
	return err
}
for _, member := range members {
	fmt.Println(member.ID, member.Name)
}
```

For a department roster with job titles, match the position by department ID.
A person can hold different positions in different departments.

```go
users, err := client.Users.List(ctx, 7)
if err != nil {
	return err
}
for _, user := range users {
	for _, role := range user.Positions {
		if role.DeptID == 7 {
			fmt.Println(user.Name, role.Position)
		}
	}
}
```

Both methods preserve server order and return distinct, non-nil elements.
An empty array produces an empty slice. Missing or null lists and invalid
accounts produce an error. ID 0 selects the root department. Confirm the
scope of root membership on your server.

## Create a user

Supply an account ID of 1–64 characters and 1–20 department IDs.
Youdu uses 0 for male and 1 for female. Omit `State` to let the server
choose the initial account state.

```go
return client.Users.Create(ctx, youdu.CreateUserRequest{
	ID:      "00123",
	Name:    "Sam Lee",
	Gender:  1,
	DeptIDs: []int{7},
	Attributes: []youdu.UserAttribute{
		{Name: "Office", Value: "Taipei"},
	},
})
```

## Update a profile

Set only the fields to change. This example clears the desk phone number
and leaves the mobile number untouched.

```go
return client.Users.Update(ctx, youdu.UpdateUserRequest{
	ID:    "00123",
	Phone: new(""),
})
```

Nil pointers and slices omit fields. `new(0)` sends a numeric zero.
An empty non-nil `DeptIDs` or `Attributes` slice sends an empty array
on update. On creation empty attributes are omitted. Check [server compatibility](../reference/compatibility.md#directory)
before relying on an empty array to clear data. `ShortCode` accepts up to
32 characters on Youdu 2023.3.1 or later.

## Update a position

The user must already belong to the department. Larger weights put positions
first. Larger sort IDs put users first within the department.

```go
return client.Users.UpdatePosition(ctx, youdu.UpdatePositionRequest{
	UserID: "00123", DeptID: 7, Position: new("Engineer"),
	Weight: new(2), SortID: new(0),
})
```

To clear the position, pass `new("")` on Youdu 2023.3.1 or later.

## Require a password change

Pass `true` to require a change at next login or `false` to remove the requirement.

```go
return client.Users.SetPasswordChangeRequired(ctx, "00123", true)
```

For temporary access changes, see [disable or restore an account](employment.md).
For sign-in through an external provider, see [third-party authentication](../auth/third-party.md).
