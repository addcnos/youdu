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
默认客户端不会自动重试上传。通过 `WithHTTPClient` 注入的客户端自行控制重试和重定向，可能重复上传。
发生连接中断时，服务端可能已经收到文件。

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

### 下载素材文件

将下载目标作为 `io.Writer` 传入。下面的例子使用 `bytes.Buffer`。保存大文件时可传入已打开的 `*os.File`，减少调用方的内存占用。

```go
var dst bytes.Buffer
info, err := client.Media.Download(ctx, mediaID, &dst)
if err != nil {
    return err
}
fmt.Printf("收到 %s，共 %d 字节\n", info.Name, info.Size)
```

SDK 会在写入前解密并验证文件名、文件大小和正文。目标从当前位置开始写入，已有内容不会自动清空。
服务端返回业务错误时，可用 `errors.As` 匹配 `*youdu.Error` 读取错误码。请自行选择安全的保存路径，避免直接使用服务端返回的名称。

默认客户端可以在开始写入前重试一次查询或下载。写入失败后不会重试，目标可能只保存了部分内容。短写且未返回错误时，SDK 返回 `io.ErrShortWrite`。
需要完整文件时，先写入临时文件，下载成功后再替换目标。

### 文件大小与所有权

客户端默认限制单个文件的明文大小为 32 MiB。构造客户端时可用 `youdu.WithFileLimit(8 << 20)` 调整为 8 MiB。
这是 SDK 的缓冲保护值，服务端可能另有限制。加密和 Base64 编码会占用额外内存。
上传和下载都会缓冲文件。调用方负责关闭输入和输出流。已经阻塞的读写需要由流本身支持取消。

### 从旧接口迁移

| 旧接口 | v3 |
| --- | --- |
| `Client.UploadMedia` | `client.Media.Upload(ctx, req)`，将旧的 `FileType` 移入 `Type`，将 `FileName` 和 `File` 放入 `UploadFile.Name` 和 `Reader`，并填写 `Size` |
| `UploadMediaResponse.MediaID` | `MediaUploadResult.ID` |
| `Client.SearchMedia`、`SearchMediaRequest` | `client.Media.Search(ctx, mediaID)` |
| `SearchMediaResponse` | `*youdu.MediaInfo` |
| `Client.GetMedia`、`GetMediaRequest` | `client.Media.Download(ctx, mediaID, dst)` |
| `GetMediaResponse` | `*youdu.MediaInfo`，文件正文写入调用方提供的 `dst` |
