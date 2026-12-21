[查看所有](./README.md)

## 全量覆盖

> **全量覆盖可能删除未列出的部门和成员。** 先备份并核对完整快照，尤其要检查导出是否被分页或过滤。只需变更单个部门或用户时，请使用 [Departments](departments.md) 或 [Users](users.md)。

[有度全量覆盖接口](https://youdu.cn/doc#41-150)异步执行。以下示例使用调用方已核对的完整数据，`departments` 为 `[]youdu.DepartmentSnapshot`，`users` 为 `[]youdu.UserSnapshot`。

### 发起全量覆盖

```go
jobID, err := client.Organization.ReplaceAll(ctx, youdu.ReplaceAllRequest{
    Departments: departments,
    Users:       users,
})
if err != nil {
    return err
}
fmt.Println(jobID)
```

- 每次提交至少包含一个成员，成员账号和非空手机号须唯一。`DeptIDs` 列出 1 到 20 个部门，`Positions` 只填写这些部门中的职务。
- `Departments` 为 `nil` 时省略可选的 `deptList`。SDK 拒绝显式空切片，以防导出异常后误提交。提交部门时应包含完整层级，根部门用 `ParentID: 0` 引用，无需单独列出。省略部门列表时无法在本地检查引用，也不能假定服务端会保留原有部门。
- 同级部门的显式 `SortID` 必须唯一，`new(0)` 也参与检查。`AuthType: new(youdu.AuthLocal)` 发送本地认证值 0，留空则省略该字段。
- 如需[完成通知](../callback/README.md#全量覆盖完成通知)，可通过 `Callback: &youdu.OrganizationCallback{URL: callbackURL, Token: signingToken}` 传入通知设置。避免记录签名令牌、`PasswordHash` 或包含这些字段的 JSON。
- 返回任务号只表示已受理。SDK 不自动重试提交，也不自动轮询。连接中断时服务端可能已经开始同步，请先核对任务或通讯录状态。

### 获取全量覆盖结果

用已保存的 `jobID` 查询一次。查询成功后仍需检查任务状态。

```go
job, err := client.Organization.Job(ctx, jobID)
if err != nil {
    return err
}
switch job.Status {
case youdu.JobRunning:
    fmt.Println("同步中")
case youdu.JobAlreadyExists:
    fmt.Println("已有同步任务")
case youdu.JobSucceeded:
    fmt.Println("同步完成")
case youdu.JobFailed:
    fmt.Println("同步失败")
}
```

状态 1、2、3、4 分别对应上面四种结果。只有 3 会让 `job.Succeeded()` 返回 `true`。`job.Description` 来自服务端，展示或记录前请检查是否有敏感信息。
