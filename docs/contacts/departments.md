# Manage departments

[All guides](../README.md) · [List department members](users.md#list-department-members) · [Youdu API](https://youdu.cn/doc#41-146)

Departments form a tree. The root ID is 0. Use positive department IDs
when addressing [application messages](../messages/send.md#choose-recipients).

## List departments

Start at the root. Each call returns the requested node and its immediate
children in server order. To descend, query each child ID, skipping the
node you just requested.

```go
departments, err := client.Departments.List(ctx, 0)
if err != nil {
	return err
}
for _, d := range departments {
	fmt.Println(d.ID, d.ParentID, d.Name)
}
```

## Resolve an alias

Pass the original alias without URL encoding. Check the error before
interpreting a zero result as the root.

```go
id, err := client.Departments.IDByAlias(ctx, "Product & R+D")
if err != nil {
	return err
}
fmt.Println(id)
```

To inspect every alias mapping in one request, use `Aliases`.

```go
aliases, err := client.Departments.Aliases(ctx)
if err != nil {
	return err
}
for _, entry := range aliases {
	fmt.Println(entry.Alias, entry.ID)
}
```

## Create a department

Use a 1–32 character name. Leave `ID` at zero for server assignment.
Choose a unique alias because reusing one may reassign an existing mapping.

```go
id, err := client.Departments.Create(ctx, youdu.CreateDepartmentRequest{
	Name: "Research", ParentID: 0, Alias: "research",
})
if err != nil {
	return err
}
fmt.Println(id)
```

## Move or rename a department

An omitted field stays unchanged. Move a department under the root and
request automatic ordering with explicit zero values. To rename it, set
`Name: new("Product research")`.

```go
return client.Departments.Update(ctx, youdu.UpdateDepartmentRequest{
	ID: 1000, ParentID: new(0), SortID: new(0),
})
```

## Change sibling order

On Youdu 2023.3.1 or later, place department 1000 immediately after 1001.
Use 0 as the last argument to move it to the first position.

```go
return client.Departments.MoveAfter(ctx, 1000, 1001)
```

## Delete an empty department

Move its users and child departments first. The root cannot be deleted.
The SDK treats this GET as a write. If the call times out, check the tree
before trying again.

```go
return client.Departments.Delete(ctx, 1000)
```
