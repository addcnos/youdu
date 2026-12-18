[查看所有](../README.md)

## 自定义菜单

用户在会话窗口选中消息并点击[自定义菜单](https://youdu.cn/doc#41-145)后，有度会跳转到接入方配置的 URL，附带 `token` 和 `file_id`。前者用于[验证登录身份](../sso/README.md)，后者标识本次导出的 ZIP。SDK 会自行获取下载所需的应用访问令牌。

### 下载消息数据

先校验身份，再由接入方的 `authorize` 检查该账号是否有权读取指定的导出文件。下面的示例使用 [v3 客户端](../../README.md#v3-client-in-development)，将 ZIP 保存在内存里，并把展开总量限制在 64 MiB。

```go
func readMenu(ctx context.Context, client *youdu.Client, token, fileID string,
    authorize func(account, fileID string) error,
) (*youdu.Archive, error) {
    identity, err := client.SSO.Identify(ctx, token)
    if err != nil {
        return nil, err
    }
    if err := authorize(identity.Account, fileID); err != nil {
        return nil, err
    }

    var dst bytes.Buffer
    if err := client.Menus.Download(ctx, fileID, &dst); err != nil {
        return nil, err
    }
    src := bytes.NewReader(dst.Bytes())
    return youdu.ReadArchive(src, src.Size(), 64<<20)
}
```

只需保存 ZIP 时，可以直接把已打开的 `*os.File` 传给 `Download`。调用方负责关闭文件。默认客户端最多在写入前重试一次。写入失败后不会重试，目标可能保留部分内容。

| 限额 | 作用范围 |
| --- | --- |
| `youdu.WithFileLimit(n)` | 限制解密后、展开前的 ZIP 字节数，默认 32 MiB。下载会先缓冲并检查加密帧和 ZIP 目录。 |
| `maxExpanded` | 限制 `chat.json` 和所有附件展开后的总字节数，必须大于 0。读取时校验条目，任何错误都不会返回部分归档。 |

两项限额都按文件内容计算。密文、ZIP 目录和解析出的 Go 对象还会占用额外内存。

### 读取消息和附件

`archive.Messages` 保留原始顺序。消息的 `ID` 是 `int64`，`SentAt` 把毫秒时间戳转换为 UTC。转出者和转出时间分别保存在 `archive.Forwarder` 和 `archive.ForwardedAt`，后者保留服务端的原始时间字符串。

| 消息类型 | 读取方式 |
| --- | --- |
| `youdu.ArchiveMessageText` | 按顺序读取 `msg.Parts` 中的 `Text` 和 `Emoji`。 |
| `youdu.ArchiveMessageMixed` | 同样遍历 `msg.Parts`。当 `part.Image != nil` 时，通过 `archive.Files[part.Image.ID]` 获取图片。 |
| `youdu.ArchiveMessageFile` | `msg.File` 包含文件 ID、展示名和大小。 |

SDK 在内存中读取根目录的 `chat.json` 和 `file/` 下的附件，不会自动写入磁盘。附件索引使用文件名去掉最后一个扩展名后的 ID。读取时请检查附件是否存在。

```go
for _, msg := range archive.Messages {
    if msg.File == nil {
        continue
    }
    data, ok := archive.Files[msg.File.ID]
    if !ok {
        return errors.New("导出包缺少附件")
    }
    if err := handleFile(msg.File.ID, data); err != nil {
        return err
    }
}
```

### 第三方接口处理响应

接入方负责处理跳转并返回 HTML。请用 `html/template` 等工具转义消息内容，自行选择安全的附件保存路径，避免直接把展示名当作路径。避免在日志中记录跳转 URL、令牌和消息正文。
