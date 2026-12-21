# v3 验证记录与已知限制

**范围**　`3.x` 开发分支的[服务端 API](https://youdu.cn/doc#41-135)。本记录用于评审，不表示已发布 v3 或已验证任一有度部署。

| 验证层次 | 结论 | 证据与边界 |
| --- | --- | --- |
| 可离线复现 | 46 条主动路径、消息类型、回调与归档解析通过模拟测试 | [功能表](../feature.md)逐行列出 HTTP 方法、服务入口、示例与测试名。测试使用合成数据和本地 HTTP 服务。 |
| 远端 CI | [`c831517`](https://github.com/addcnos/youdu/commit/c831517a6308a105b1b0d8edc56a180d26509f23) 的 4 项检查通过 | [Go 1.26.0、1.26.x、1.27.x](https://github.com/addcnos/youdu/actions/runs/50283222665) 和 [Lint](https://github.com/addcnos/youdu/actions/runs/50283222623)。该提交包含 SDK 实现，早于本次迁移示例和清单测试。新检查以对应提交的 [Test](https://github.com/addcnos/youdu/actions/workflows/test.yml) 和 [Lint](https://github.com/addcnos/youdu/actions/workflows/lint.yml) 为准。 |
| 真实环境已验证 | 暂无 | 未连接真实有度服务、消息审计插件或短信网关。没有真实登录、投递、通讯录变更或回执结果。 |
| 待核实或未覆盖 | 下表中的版本差异、字段、投递和应答行为 | 会话外链与图文尚未实现。自定义菜单的授权与 HTML 响应由接入方负责。 |

## 路径归属

2026-12-18 核对[有度服务端 API](https://youdu.cn/doc#41-135)第 135 至 151 节，提取的 46 条路径与功能表一致。文档明确标注的 45 条 HTTP 方法与 SDK 一致，[弹窗](https://youdu.cn/doc#41-140)未注明方法，仍需联调确认。

原有路径以 [v2 基线 `386068a`](https://github.com/addcnos/youdu/tree/386068a892e6cf50d64da49d62fa51886bae5955) 中的请求地址为准。每条路径计一次，HTTP 方法变化单独记录。别名列表和按别名查 ID、全部群和按成员查群各自共用一条路径。

| 主动请求 | 原有路径 | 新增路径 | 新增能力 |
| --- | ---: | ---: | --- |
| [凭证、应用与单点登录](../feature.md#应用与单点登录) | 4 | 1 | 角标 |
| [会话与菜单](../feature.md#会话与菜单) | 4 | 1 | 会话消息 ZIP 下载 |
| [部门](../feature.md#部门) | 5 | 1 | 排序 |
| [用户与认证](../feature.md#用户与认证) | 10 | 7 | 头像设置与获取、扩展属性、离职、恢复、离职查询、认证设置 |
| [群](../feature.md#群) | 8 | 0 | — |
| [全量覆盖](../feature.md#全量覆盖) | 0 | 2 | 提交快照、查询任务 |
| [素材](../feature.md#素材) | 3 | 0 | — |
| **合计** | **34** | **12** | **46 条不同路径** |

- [应用消息与会话消息](../feature.md#消息类型)分别覆盖 9 种和 5 种内容。短信网关回复、邮件通知与其他应用消息共用发送路径。
- [四类回调](../feature.md#回调)覆盖应用消息、会话审计、第三方登录、全量覆盖通知。共用验签和加解密，测试检查实际响应体。回调不计入主动请求。
- [菜单归档](menu/README.md)下载后由 `ReadArchive` 读取 `chat.json` 和附件。`TestMenuArchive` 覆盖下载、读取、大小限制和异常输入。跳转时接入方须先验证身份和文件访问权限。

## 如何复现

在仓库根目录运行。依赖准备好后无需有度账号。选择已安装的目标 Go 工具链，核实 `go version`，再分别在最低版及两个支持系列运行测试。`GOTOOLCHAIN=local` 只阻止自动切换版本。

```sh
export GOTOOLCHAIN=local
go version
go list -m -f '{{.Path}} {{.GoVersion}}'
go test -count=1 -v -run '^TestMigrationExample$' .
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
make check-mod
go -C internal/tools mod tidy -diff
make lint
```

模块应为 `github.com/addcnos/youdu/v3 1.26.0`。`make lint` 会整理两个模块，运行后核对依赖文件是否有变化。

本次在 `c831517` 上增加迁移示例和清单检查后，Go 1.26.0、1.26.12 和 1.27.5 各通过 763 项（含子测试和 4 个示例，无跳过）。竞态检测、vet 和依赖检查均通过，golangci-lint v2.16.0 报告 0 项问题。另用临时 Go overlay 对照 22 组测试在 SDK 发送前使用的 HTTP 方法与路径，46 条均与清单一致。

[`TestMigrationExample`](../example_migration_test.go)运行首页示例，并将[请求清单](../testdata/v3-endpoints.txt)与功能表逐项比较。清单每行依次为方法、路径、服务入口和测试名，多个值用逗号分隔。清单检查只验证映射，具体行为由表中测试验证。新增接口时请同时补充协议测试、清单和功能表。

## 待核实的协议差异

以下“离线”列记录 SDK 实际行为和测试依据。每行的真实服务行为均待核实。只在获准的隔离环境用专用账号和应用复验，记录服务端版本、插件、脱敏字段、业务状态码和可观察结果。不要保存密码、密钥、完整请求、身份令牌或消息正文。

| 项目 | 离线结果或当前限制 | 真实环境复验条件 |
| --- | --- | --- |
| [删除用户](https://youdu.cn/doc#41-147) | v2 使用 POST。v3 按服务端说明使用 GET，传 `userId`，写入超时不重发。见 `TestUserStateDelete`。 | 用一次性测试账号确认删除结果并核对请求次数。 |
| [弹窗](https://youdu.cn/doc#41-140) | `TestBadgePopup` 核对 `app_id` 和 `msg_encrypt`。已替换旧字段 `app_Id`。章节未明确 HTTP 方法，SDK 沿用 POST。 | 先验证单账号的请求方法、字段及实际展示。`ToAll()` 的 `toDept="0"` 是否生效仍未知。 |
| [用户属性](https://youdu.cn/doc#41-147) | `TestUsersWrite` 按示例发送 `attrs`，参数表写作 `arrts`。空的 `CreateUserRequest.Attributes` 会省略，`UpdateUserRequest.Attributes` 的非 nil 空切片会发送 `[]`。 | 创建、更新后核对后台字段，确认空数组是否清空。短号和清空职务要求 2023.3.1 起。 |
| [离职与恢复](https://youdu.cn/doc#41-147) | `TestEmployment` 覆盖仅返回状态码和带数据两种响应。`SearchQuit` 有数据时保留原始 JSON，无数据时无法判断人数。 | 在 2023.2.5 及以上取得命中和未命中的脱敏响应。按账号恢复要求 2023.3.1 起。 |
| [头像](https://youdu.cn/doc#41-147) | `TestUserAvatar` 使用账号查询参数和加密 `file` 表单项。 | 验证设置后可读取同一头像，记录该版本是否要求额外的表单字段。 |
| [部门排序](https://youdu.cn/doc#41-146) | `TestDepartmentWrite` 覆盖移动至首位和指定部门后。SDK 不探测版本。 | 服务端至少 2023.3.1，移动测试部门后重新查询并确认顺序。 |
| [系统全员通知](https://youdu.cn/doc#41-137) | `SystemNotice.OnlyOnline` 仅编码为示例中的 `onliyOnline`，参数表为 `onlyOnline`。见 `TestNoticeContent`。 | 在专用测试企业分别用 true、false 观察在线成员及离线后重登成员是否收到。 |
| [会话外链与图文](https://youdu.cn/doc#41-143) | 概述提及两者，正文只给出五种结构。`TestSessionSend` 覆盖文本、图片、文件、语音和视频。 | 取得对应版本的可靠请求样例、成功响应和实际展示结果后再扩展。 |
| [应用回调包 ID](https://youdu.cn/doc#41-138) | `TestCallbackCodec` 覆盖字符串和大整数，`PackageID` 用字符串保留精度。SDK 不代做去重。 | 确认同包重投的 ID、类型和幂等处理结果。会话事件可省略包 ID。 |
| [会话审计](https://youdu.cn/doc#41-144) | `TestSessionEvents` 覆盖单图、混排和会话变更。 | 启用消息审计插件，核对单图、空标题、消息顺序和重投。 |
| [第三方登录](https://youdu.cn/doc#41-148) | `TestSetAuth` 和 `TestBusinessCallback` 分别覆盖认证设置与同步校验。仅 `AuthAccepted` 且无错误时允许登录。 | 先配置回调，再用专用账号验证正确、拒绝和超时路径。 |
| [全量覆盖通知](https://youdu.cn/doc#41-150) | 字段说明要求明文 `packageId`，应答段给出全局成功码。`TestBusinessCallback` 分别覆盖 `job.Ack()` 与 `callback.Success()`。 | 备份并核对隔离通讯录的完整快照。两次独立试验各用一种应答，记录服务版本、服务端确认及是否停止重投。 |

**全量覆盖会影响未列出的成员和部门。** `Organization.ReplaceAll` 返回任务 ID 只表示已受理。用 `Organization.Job` 和 `JobResult.Succeeded()` 判断执行结果。应答成功只表示收到通知，不能据此判定任务成功。详见[全量覆盖指南](enterprise_contacts/organization.md)。

## 公开 API 的验收依据

| 约定 | 代码或示例 | 复核方式 |
| --- | --- | --- |
| 1. 按资源分组，服务对外提供接口 | [客户端](../client.go) | `TestPublicAPI` 检查 10 个服务字段和 47 个旧方法 |
| 2. 接收人与内容独立构造 | [发送示例](../example_message_test.go) | `TestSendText`、`TestSessionSend` |
| 3. 直接返回业务结果或错误，通讯录对象用指针 | [用户查询](enterprise_contacts/users.md#获取用户信息) | `TestUsersRead`、`TestDepartmentRead`、`TestGroupsRead` |
| 4. 根包管理主动调用，回调独立 | [迁移指南](migrate-v3.md) | `go doc -all .` 和 `go doc -all ./callback` |
| 5. 四个必填参数与可选配置 | [初始化](../README.md#v3-client-in-development) | `TestClientOptions`、`TestMigrationExample` |
| 6. 请求结构按值传递，局部更新区分零值 | [更新用户](enterprise_contacts/users.md#更新用户) | `TestUsersWrite` |
| 7. 默认按业务操作决定重试 | [重试规则](../README.md#retry-behavior) | `TestRetryPolicy`、`TestUserStateDelete` |
| 8. 凭证自动刷新，可替换提供方 | [凭证接口](../token.go) | `TestTokenProvider` |
| 9. 客户端和请求选项分开，复用 `WithUserAgent` | [选项](migrate-v3.md#构造与选项) | `TestClientOptions`、`TestIdentify` |
| 10. HTTP 处理器与独立解析、应答 | [回调示例](../callback/example_test.go) | `TestCallbackCodec`、`TestApplicationHandler`、`TestSessionEvents`、`TestBusinessCallback` |
| 11. 最低 Go 1.26.0 | [模块](../go.mod)与[测试矩阵](../.github/workflows/test.yml) | 最低版及 1.26.x、1.27.x 测试 |
| 12. 固定检查工具和配置 | [工具模块](../internal/tools/go.mod)与[规则](../.golangci.yml) | `make lint` 和 [Lint 工作流](../.github/workflows/lint.yml) |
