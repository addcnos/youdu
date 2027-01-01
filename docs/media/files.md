# Upload and download media

[All guides](../README.md) · [File limits](#limits-and-streams) · [Youdu API](https://youdu.cn/doc#41-151)

Use `client.Media` to manage uploads separately. To upload and send an
application message in one call, see [Send an image or file](../messages/send.md#send-an-image-or-file).
For a ZIP selected through a custom menu, see [chat exports](archives.md).
User profile pictures have a
[separate avatar API](../contacts/avatars.md).

## Upload a file

Pass an `io.Reader` positioned at the start of the data. Save the returned
media ID to use the file in a message.

```go
uploaded, err := client.Media.Upload(ctx, youdu.FileUpload("report.pdf", src))
if err != nil {
	return err
}
fmt.Println(uploaded.ID, uploaded.Name, uploaded.Size)
```

| Content | Upload request |
| --- | --- |
| Image | `youdu.ImageUpload("chart.png", src)` |
| File | `youdu.FileUpload("report.pdf", src)` |
| Voice | `youdu.VoiceUpload("note.mp3", src)` |
| Video | `youdu.VideoUpload("demo.mp4", src)` |

The constructors default to an unknown size and read to EOF. To verify a
known byte count, use `youdu.FileUpload("report.pdf", src).WithSize(size)`.
The copy shares the original reader and its position. When setting `UploadFile.Size`
directly, use -1 for unknown length and 0 for an empty file.

An invalid length, a read failure or a file over the limit stops the upload.
A network failure can leave the upload outcome uncertain. The SDK never
automatically resends an upload.

## Attach the uploaded file

Use the example that matches your sender. Each example makes one send request.

**Application to a member**

```go
return client.Messages.Send(ctx, youdu.ToUser("10001"), youdu.File(uploaded.ID))
```

**One member to another**

```go
return client.Sessions.Send(ctx, "10001", youdu.Direct("10002"), uploaded.SessionFile())
```

An upload result combines the assigned ID with the submitted name and actual
byte count. `SessionFile()` uses those values without another HTTP call.

## Look up file information

```go
info, err := client.Media.Info(ctx, mediaID)
if err != nil {
	return err
}
fmt.Println(info.Name, info.Size)
```

`Info` fetches the server's name and `int64` byte count without downloading
the body. The file limit does not restrict the reported size.

## Download a file

Supply an `io.Writer` such as an open temporary file. Writing starts at the
current position. The SDK validates the encrypted metadata, size and contents
before it writes.

```go
info, err := client.Media.Download(ctx, mediaID, dst)
if err != nil {
	return err
}
fmt.Println(info.Size)
```

Choose your own destination path. Treat the server's file name as display
text. A writer failure can leave partial output, including `io.ErrShortWrite`.
The SDK may retry before writing begins. It never repeats a failed write.
For a complete replacement, close the temporary file successfully before
renaming it over the destination.

## Limits and streams

The default plaintext limit is 32 MiB per file. Set `youdu.WithFileLimit(n)`
in [NewClient](../client.md) to change it. The server may impose a separate
limit.

Media and avatar uploads read and validate the entire input before token
lookup, even with `WithSize`. Youdu requires the byte count at the start of
the encrypted file. The SDK encrypts and Base64-encodes the request in
chunks as the HTTP client reads it.

Media, avatar and [menu ZIP](archives.md) downloads decode and decrypt the
response in chunks. The SDK checks the complete frame and application ID,
then verifies the declared size for media and avatars or the directory for
a ZIP. A failed check leaves the destination untouched. After validation,
the SDK writes in chunks. Discard partial output if a later read, write or
cancellation interrupts the copy.

For uploads and downloads, files under 32 KiB stay in memory. Larger files
need a writable system temporary directory and about one file's worth of
free space per concurrent transfer. The SDK encrypts each full 32 KiB
chunk with a per-transfer key kept in memory. A 32 MiB file uses 32 MiB
plus 28 KiB of temporary storage. Allow time for the extra disk I/O.
The SDK cleans up on return, including on failure or cancellation.

The caller closes the reader or writer. Cancellation cannot interrupt a
blocked read or write unless the underlying stream supports it.
