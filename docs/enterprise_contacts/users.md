[查看所有](./README.md)

## 用户管理

使用 [v3 客户端](../../README.md#v3-client-in-development)的 `client.Users` 管理企业通讯录。字段定义见[有度服务端用户管理文档](https://youdu.cn/doc#41-147)。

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

### 创建用户

`UserID` 为 1 到 64 个字符，`Dept` 填 1 到 20 个部门。姓名可以为空，性别 `0` 表示男，`1` 表示女。`EnableState` 留空时由服务端决定初始状态。

```go
return client.Users.Create(ctx, youdu.CreateUserRequest{
    UserID: "10001", Name: "张三", Gender: 0, Dept: []int{7},
    Attributes: []youdu.UserAttribute{{Name: "岗位", Value: "研发"}},
})
```

### 更新用户

只传要修改的字段。下面的请求会清空姓名并设置性别，保留原手机号。

```go
return client.Users.Update(ctx, youdu.UpdateUserRequest{
    UserID: "10001", Name: new(""), Gender: new(0),
})
```

`nil` 表示不修改。`Dept` 和 `Attributes` 传非 nil 空切片时会发送空数组，具体清空行为以部署版本为准。创建和更新的自定义字段采用服务端示例的 `attrs`，参数表写作 `arrts`，待联调确认。短号 `ShortCode` 最多 32 个字符，需服务端 2023.3.1 或更高版本。

### 更新用户部门职务信息

用户须已属于该部门。权重越大，职务越靠前。`SortID` 越大，用户在该部门越靠前。服务端从 2023.3.1 起支持用 `new("")` 清空职务。

```go
return client.Users.UpdatePosition(ctx, youdu.UpdatePositionRequest{
    UserID: "10001", DeptID: 7, Position: new("工程师"), Weight: new(2), SortID: new(0),
})
```

### 更新用户拓展属性字段

`RequirePasswordChange` 控制下次登录是否必须改密，`true` 开启，`false` 关闭。SDK 将它编码为 `needchangepwd` 对应的字符串 `"1"` 或 `"0"`。

```go
return client.Users.UpdateExtension(ctx, youdu.UpdateExtensionRequest{
    UserID: "10001", RequirePasswordChange: true,
})
```

### 查询用户激活状态

`EnableState` 返回禁用（`-1`）、未激活（`0`）或已授权（`1`）。请先判断错误，避免把查询失败当成未激活。

```go
state, err := client.Users.EnableState(ctx, "10001")
if err != nil {
    return err
}
fmt.Println(state)
```

### 修改用户激活状态

```go
return client.Users.SetEnableState(ctx, []string{"10001"}, youdu.EnableAuthorizedState)
```

另可传 `youdu.EnableUnactivatedState` 或 `youdu.EnableForbidState`。状态 `0` 会明确发送。

### 删除用户

```go
return client.Users.Delete(ctx, "10001")
```

服务端要求用 GET 删除单个账号。默认客户端把删除视为写操作，请求失败后不会自动重试。如果连接中断，先核实账号是否还存在。

### 批量删除用户

一次传 1 到 200 个账号。SDK 会先校验整批账号，超限直接返回错误，不会拆批。

```go
return client.Users.BatchDelete(ctx, []string{"10001", "10002"})
```

### 用户离职

离职、恢复和查询均需服务端 2023.2.5 或更高版本。企业号取自当前客户端。一次传入 1 至 1000 个账号。

```go
return client.Users.Quit(ctx, []string{"10001"})
```

### 恢复离职用户

按正整数 `GID` 或账号恢复，二选一。按账号恢复要求服务端 2023.3.1 或更高版本。按 GID 恢复可传 `youdu.RestoreUserRequest{GID: 12345}`。

```go
return client.Users.Restore(ctx, youdu.RestoreUserRequest{Account: "10001"})
```

### 查询离职人员

传单个账号可查询该用户，传 `""` 查询全部。服务端文档仅给出状态码示例。成功但没有加密业务数据时，`HasData()` 返回 `false`，此时无法判断是否有离职人员。有数据时，`Data` 保留解密所得的原始 JSON，具体结构需在部署环境中确认。

```go
result, err := client.Users.SearchQuit(ctx, "10001")
if err != nil {
    return err
}
if !result.HasData() {
    return fmt.Errorf("未返回离职人员数据")
}
fmt.Println("收到业务数据，字节数", len(result.Data))
```

### 设置用户头像

传入 `io.Reader` 和剩余字节数。长度未知时用 `-1`，`0` 表示空文件。SDK 读取并加密内容，使用 `file` 表单项上传。账号在查询参数中，不发送 `UploadFile.Name`。

```go
return client.Users.SetAvatar(ctx, "10001", youdu.UploadFile{
    Reader: src, Size: -1,
})
```

### 获取用户头像

传入 `io.Writer`。`youdu.AvatarLarge` 显式请求大头像（`0`），`youdu.AvatarSmall` 请求小头像（`1`）。

```go
return client.Users.Avatar(ctx, "10001", youdu.AvatarLarge, dst)
```

上传和下载都会缓冲文件，默认明文上限为 32 MiB，可通过 `youdu.WithFileLimit` 设置。SDK 不关闭调用方的流。下载会先验证响应、解密和核对长度，再写入目标。业务错误不会写入文件，写入失败可能留下部分内容，不会自动重试。

### 从旧接口迁移

| 旧入口 | v3 入口 | 成功结果 |
| --- | --- | --- |
| `Client.GetUser` | `client.Users.Get(ctx, userID)` | `*youdu.User` 替代 `UserResponse` |
| `Client.GetDeptUserList` | `client.Users.List(ctx, deptID)` | 直接遍历 `[]*youdu.User` |
| `Client.GetDeptUserSimpleList` | `client.Users.ListSimple(ctx, deptID)` | 直接遍历 `[]*youdu.UserSummary` |
| `Client.CreateUser` | `client.Users.Create(ctx, req)` | 只返回 `error` |
| `Client.UpdateUser` | `client.Users.Update(ctx, req)` | 可选标量改用指针，只返回 `error` |
| `Client.UpdateUserPosition` | `client.Users.UpdatePosition(ctx, req)` | 使用 `UpdatePositionRequest`，只返回 `error` |
| `Client.GetUserEnableState` | `client.Users.EnableState(ctx, id)` | 直接返回 `EnableState` 和 `error` |
| `Client.UpdateUserEnableState` | `client.Users.SetEnableState(ctx, ids, state)` | 只返回 `error` |
| `Client.DeleteUser` | `client.Users.Delete(ctx, id)` | 单删改用 GET，只返回 `error` |
| `Client.BatchDeleteUser` | `client.Users.BatchDelete(ctx, ids)` | 直接传账号切片，只返回 `error` |

原来的 `DeptUserListResponse.UserList` 和 `UserItem` 已移除。以上方法都支持尾部的 `...youdu.RequestOption`。HTTP 失败可通过 `*youdu.Error` 的 `HTTPStatus` 判断。
