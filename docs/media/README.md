[查看所有](../README.md)

## 素材管理

使用 [v3 客户端](../../README.md#v3-client-in-development)的 `client.Media`。[有度服务端文档](https://youdu.cn/doc#41-151)介绍了素材类型和加密格式。

### 上传素材文件

`Upload`、`Info` 和 `Download` 均返回 `*youdu.MediaInfo`，包含 `ID`、`Name` 和 `Size`。
上传时，`ID` 来自服务端，`Name` 为传入的文件名，`Size` 为 SDK 实际读取的明文字节数。
查询或下载时，`ID` 为请求中的素材 ID，文件名和大小来自服务端。

下面将 `io.Reader` 中的图片上传，再用返回的 ID 发送应用消息。

```go
uploaded, err := client.Media.Upload(ctx, youdu.ImageUpload("a.png", src))
if err != nil {
    return err
}
return client.Messages.Send(ctx, youdu.ToUser("10001"), youdu.Image(uploaded.ID))
```

| 素材 | 构造方法 |
| --- | --- |
| 图片 | `youdu.ImageUpload("a.png", src)` |
| 普通文件 | `youdu.FileUpload("report.pdf", src)` |
| 语音 | `youdu.VoiceUpload("voice.mp3", src)` |
| 视频 | `youdu.VideoUpload("clip.mp4", src)` |

四个构造函数都返回 `UploadMediaRequest`，默认长度未知。SDK 在上传时从当前位置读到 EOF。
如果已知剩余字节数，可以用 `.WithSize(size)` 要求 SDK 校验长度。

```go
req := youdu.FileUpload("report.pdf", src).WithSize(size)
uploaded, err := client.Media.Upload(ctx, req)
if err != nil {
    return err
}
return client.Messages.Send(ctx, youdu.ToUser("10001"), youdu.File(uploaded.ID))
```

`WithSize` 返回请求副本，原请求的长度保持不变。两者共享同一个 `Reader` 和读取位置。
也可以直接初始化 `UploadMediaRequest`。此时 `File.Size` 的零值表示空文件，长度未知需显式填 `-1`。
长度不符、超过上限或读取失败时不会上传。
SDK 不会自动重试上传。使用 `WithHTTPClient` 时，请检查传入客户端的重试和重定向策略，避免重复上传。
发生连接中断时，服务端可能已经收到文件。

### 查询素材文件信息

使用已有素材 ID 查询名称和大小。查询无需读取文件内容，返回的 `Size` 是 `int64` 字节数，不受传输上限影响。

```go
info, err := client.Media.Info(ctx, mediaID)
if err != nil {
    return err
}
return client.Sessions.Send(ctx, "10001", youdu.Direct("10002"), info.SessionFile())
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

SDK 可以在开始写入前重试一次查询或下载。写入失败后不会重试，目标可能只保存了部分内容。短写且未返回错误时，SDK 返回 `io.ErrShortWrite`。
需要完整文件时，先写入临时文件，下载成功后再替换目标。

### 文件大小与所有权

客户端默认限制单个文件的明文大小为 32 MiB。构造客户端时可用 `youdu.WithFileLimit(8 << 20)` 调整为 8 MiB。
这是 SDK 的缓冲保护值，服务端可能另有限制。加密和 Base64 编码会占用额外内存。
上传和下载都会缓冲文件。调用方负责关闭输入和输出流。已经阻塞的读写需要由流本身支持取消。

### 从旧接口迁移

| 旧接口 | v3 |
| --- | --- |
| `Client.UploadMedia` | 按旧的 `FileType` 选择上表中的构造函数，传入 `FileName` 和 `File`，再调用 `client.Media.Upload(ctx, req)` |
| `UploadMediaResponse.MediaID` | `MediaInfo.ID` |
| `Client.SearchMedia`、`SearchMediaRequest` | `client.Media.Info(ctx, mediaID)` |
| `SearchMediaResponse` | `*youdu.MediaInfo` |
| `Client.GetMedia`、`GetMediaRequest` | `client.Media.Download(ctx, mediaID, dst)` |
| `GetMediaResponse` | `*youdu.MediaInfo`，文件正文写入调用方提供的 `dst` |
