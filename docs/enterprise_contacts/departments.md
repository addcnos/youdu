[查看所有](./README.md)

## 部门管理

通过 [v3 客户端](../../README.md#v3-client-in-development)的 `client.Departments` 访问[有度部门管理接口](https://youdu.cn/doc#41-146)。

### 获取部门列表

传入 `0` 查询根部门及其直属子部门。结果为 `[]*youdu.Department`，保留服务端顺序。若要继续向下查询，用子部门的 ID 调用 `List`。

```go
departments, err := client.Departments.List(ctx, 0)
if err != nil {
    return err
}
for _, department := range departments {
    fmt.Println(department.ID, department.Name)
}
```

### 获取部门别名列表

```go
aliases, err := client.Departments.Aliases(ctx)
if err != nil {
    return err
}
for _, entry := range aliases {
    fmt.Println(entry.Alias, entry.ID)
}
```

### 按别名查询部门 ID

别名直接传原始字符串，SDK 负责 URL 编码。空白别名会被拒绝。请先处理错误，避免把查询失败当成根部门。

```go
id, err := client.Departments.IDByAlias(ctx, "产品 & R+D")
if err != nil {
    return err
}
fmt.Println(id)
```

旧的 `GetDeptList`、`GetDeptAliasList` 和 `GetDeptIDByAlias` 分别迁移至 `List`、`Aliases` 和 `IDByAlias`。列表直接返回指针切片，不再使用响应包装。

### 创建部门

名称最多 32 个字符，父部门 `0` 对应根部门。不指定 `ID` 时由服务端分配，成功后直接返回新 ID。别名应唯一，复用可能覆盖已有映射。

```go
id, err := client.Departments.Create(ctx, youdu.CreateDepartmentRequest{
    Name: "研发部", ParentID: 0, Alias: "research",
})
if err != nil {
    return err
}
fmt.Println(id)
```

### 更新部门

只填写要修改的字段。下面的请求把部门移到根部门下，同时请求服务端自动排序，保留名称和别名。

```go
return client.Departments.Update(ctx, youdu.UpdateDepartmentRequest{
    ID: 1000, ParentID: new(0), SortID: new(0),
})
```

### 删除部门

只能删除没有直属子部门和成员的非根部门。服务端要求用 GET 删除，默认客户端不会自动重试。连接中断后应先确认删除结果。

```go
return client.Departments.Delete(ctx, 1000)
```

### 调整部门排序

服务端 2023.3.1 起支持把部门移到指定部门之后。第二个 ID 为 `0` 时移到首位。下例将部门 1000 放到 1001 之后。

```go
return client.Departments.MoveAfter(ctx, 1000, 1001)
```

旧方法 `CreateDept`、`UpdateDept` 和 `DeleteDept` 迁移至 `client.Departments`。创建直接返回部门 ID 和错误，更新、删除及排序只返回错误。
