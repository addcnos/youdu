[查看所有](./README.md)

## 群管理

[服务端群管理文档](https://youdu.cn/doc#41-149)中的群属于企业通讯录。群 ID 使用字符串，保留前导零，和会话 ID 分开使用。下面的片段分别在已创建 `client` 和 `ctx`、返回 `error` 的函数中执行。

### 查看群信息

```go
group, err := client.Groups.Get(ctx, "0012")
if err != nil {
    return err
}
fmt.Println(group.Name, len(group.Members))
```

### 群列表

`List` 省略 `userId`，按服务端顺序返回所有群的摘要。列表为空时返回空切片。

```go
groups, err := client.Groups.List(ctx)
if err != nil {
    return err
}
fmt.Println(len(groups))
```

### 按用户查询群

```go
groups, err := client.Groups.ListByUser(ctx, "10001")
if err != nil {
    return err
}
fmt.Println(len(groups))
```

### 查询用户是否为群成员

先检查错误。只有 `err == nil` 时，`false` 才表示该用户不在群里。

```go
belongs, err := client.Groups.IsMember(ctx, "0012", "10001")
if err != nil {
    return err
}
fmt.Println(belongs)
```

### 创建群

群名称最多 32 个字符。创建直接返回群 ID。写操作都不会由 SDK 自动重试，超时后先核对服务端状态。

```go
id, err := client.Groups.Create(ctx, "研发交流")
if err != nil {
    return err
}
fmt.Println(id)
```

### 修改群名称

```go
if err := client.Groups.Rename(ctx, "0012", "技术交流"); err != nil {
    return err
}
```

### 删除群

删除整个群。即使服务端以 GET 接收，也按写操作处理。

```go
if err := client.Groups.Delete(ctx, "0012"); err != nil {
    return err
}
```

### 添加群成员

成员列表中至少提供一个账号。

```go
if err := client.Groups.AddMembers(ctx, "0012", []string{"10001", "10002"}); err != nil {
    return err
}
```

### 删除群成员

只从指定群移除账号。

```go
if err := client.Groups.RemoveMembers(ctx, "0012", []string{"10002"}); err != nil {
    return err
}
```

### 从 v2 迁移

将 `GetGroupInfo`、`GetGroupList`、`IsGroupMember` 分别迁至 `Groups.Get`、`List` 或 `ListByUser`、`IsMember`。用 `Groups.Create`、`Rename`、`Delete`、`AddMembers` 和 `RemoveMembers` 替换 `CreateGroup`、`UpdateGroup`、`DeleteGroup`、`AddGroupMember` 和 `DelGroupMember`。移除旧请求和响应包装后，直接传入群 ID、群名或账号列表，用 `errors.As` 取得 `*youdu.Error`。
