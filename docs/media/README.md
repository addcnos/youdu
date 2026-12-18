[查看所有](../README.md)

## 素材管理

使用 [v3 客户端](../../README.md#v3-client-in-development)的 `client.Media`。[有度服务端文档](https://youdu.cn/doc#41-151)介绍了素材类型和加密格式。

### 上传素材文件

下面将 `io.Reader` 中的图片上传，再用返回的 ID 发送应用消息。

```go
uploaded, err := client.Media.Upload(ctx, youdu.UploadMediaRequest{
    Type: youdu.FileTypeImage,
    File: youdu.UploadFile{Name: "a.png", Reader: src, Size: -1},
})
if err != nil {
    return err
}
return client.Messages.Send(ctx, youdu.ToUser("10001"), youdu.Image(uploaded.ID))
```

图片、普通文件、语音和视频分别使用 `FileTypeImage`、`FileTypeFile`、`FileTypeVoice`、`FileTypeVideo`。
`Name` 是文件显示名。SDK 从 `Reader` 当前位置开始读取，长度已知时把剩余字节数填入 `Size`。
长度未知填 `-1`，零值表示空文件。长度不符、超过上限或读取失败时不会上传。
上传不会自动重试。发生连接中断时，服务端可能已经收到文件。

### 查询素材文件信息

使用已有素材 ID 查询名称和大小。查询无需读取文件内容，返回的 `Size` 是 `int64` 字节数，不受传输上限影响。

```go
info, err := client.Media.Search(ctx, mediaID)
if err != nil {
    return err
}
file := youdu.SessionFile(mediaID, info.Name, info.Size)
return client.Sessions.Send(ctx, "10001", youdu.Direct("10002"), file)
```

### 文件大小与所有权

客户端默认限制单个文件的明文大小为 32 MiB。构造客户端时可用 `youdu.WithFileLimit(8 << 20)` 调整为 8 MiB。
这是 SDK 的缓冲保护值，服务端可能另有限制。加密和 Base64 编码会占用额外内存。
调用方负责关闭输入流。取消上下文可以阻止后续读取，已经阻塞的读取需要由输入流本身支持取消。

### 从旧接口迁移

| 旧接口 | v3 |
| --- | --- |
| `Client.UploadMedia` | `client.Media.Upload(ctx, req)`，将旧的 `FileType` 移入 `Type`，将 `FileName` 和 `File` 放入 `UploadFile.Name` 和 `Reader`，并填写 `Size` |
| `UploadMediaResponse.MediaID` | `MediaUploadResult.ID` |
| `Client.SearchMedia`、`SearchMediaRequest` | `client.Media.Search(ctx, mediaID)` |
| `SearchMediaResponse` | `*youdu.MediaInfo` |
