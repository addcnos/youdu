[查看所有](./README.md)

## 用户管理

使用 [v3 客户端](../../README.md#v3-client-in-development)的 `client.Users` 查询企业通讯录。字段定义见[有度服务端用户管理文档](https://youdu.cn/doc#41-147)。

### 获取用户信息

按账号查询用户，再向这个账号发送文本消息。直接传原始字符串即可，SDK 会处理 URL 编码，并保留前导零。

```go
user, err := client.Users.Get(ctx, "10001",
    youdu.WithRequestHeader("X-Request-ID", "lookup"),
)
if err != nil {
    return err
}
return client.Messages.Send(ctx, youdu.ToUser(user.UserID), youdu.Text("你好"))
```

这里的请求头只用于查询，不会传给取令牌或发送消息的请求。见[可离线运行的示例](../../example_user_test.go)。

`Get` 返回 `*youdu.User`。如果服务端返回的账号与查询值不完全一致，SDK 会返回错误。用户不存在等业务错误可用 `errors.As` 匹配 `*youdu.Error`，读取 `Code`、`Message` 和 `HTTPStatus`。

### 获取部门用户详细信息

需要联系方式或职务时用 `List`，返回 `[]*youdu.User`。每个用户的 `Dept` 是所属部门 ID 列表，`DeptDetail` 按部门列出职务、权重和排序值。

```go
users, err := client.Users.List(ctx, 7)
if err != nil {
    return err
}
for _, user := range users {
    for _, detail := range user.DeptDetail {
        if detail.DeptID == 7 {
            fmt.Println(user.Name, detail.Position)
        }
    }
}
```

### 获取部门用户

只需账号、姓名、性别和所属部门时用 `ListSimple`，返回 `[]*youdu.UserSummary`。

```go
members, err := client.Users.ListSimple(ctx, 7)
if err != nil {
    return err
}
for _, member := range members {
    fmt.Println(member.UserID, member.Name)
}
```

两种列表都保留服务端顺序，成功时每个元素都是独立的非空指针。传入 `0` 时会显式发送 `deptId=0`，对应[根部门](https://youdu.cn/doc#41-146)。具体成员范围由服务端决定。负数部门 ID 会在本地被拒绝。

服务端返回空数组时得到空切片。缺少 `userList`、返回 `null` 或成员账号无效时，查询返回错误，结果为 `nil`。默认客户端遇到可恢复的临时错误或令牌失效时最多重试一次。

### 从旧接口迁移

| 旧入口 | v3 入口 | 成功结果 |
| --- | --- | --- |
| `Client.GetUser` | `client.Users.Get(ctx, userID)` | `*youdu.User` 替代 `UserResponse` |
| `Client.GetDeptUserList` | `client.Users.List(ctx, deptID)` | 直接遍历 `[]*youdu.User` |
| `Client.GetDeptUserSimpleList` | `client.Users.ListSimple(ctx, deptID)` | 直接遍历 `[]*youdu.UserSummary` |

原来的 `DeptUserListResponse.UserList` 和 `UserItem` 已移除。三个查询都支持尾部的 `...youdu.RequestOption`。HTTP 失败可通过 `*youdu.Error` 的 `HTTPStatus` 判断。

### 查询用户激活状态

激活状态仍通过 `client.GetUserEnableState(ctx, userID)` 单独查询。
