package youdu

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// SendContent is an [AppMessage] or a [MediaSource] marked with
// [MediaSource.AsImage] or [MediaSource.AsFile]. Only [Send] accepts
// content that still needs uploading.
type SendContent interface {
	sendContent()
}

func (TextContent) sendContent()          {}
func (ImageContent) sendContent()         {}
func (FileContent) sendContent()          {}
func (LinkContent) sendContent()          {}
func (NewsContent) sendContent()          {}
func (ExternalLinksContent) sendContent() {}
func (System) sendContent()               {}
func (SMSContent) sendContent()           {}
func (Mail) sendContent()                 {}

// SendResult identifies the image or file used by [Send], including when
// the caller supplied its ID. Both fields are empty for other messages
// and when an upload fails. A media ID does not confirm delivery.
type SendResult struct {
	MediaType FileType
	MediaID   string
}

// Send sends an application message through client.Messages. For a new
// image or file, it first calls client.Media.Upload. Both operations share
// ctx and opts. Use the services separately for different request options.
//
// If the upload succeeds, Send returns the media ID and type even when
// sending fails. A transport error can leave delivery uncertain. The SDK
// does not retry either operation. Check delivery before sending again.
func Send(
	ctx context.Context, client *Client, to Recipient, content SendContent, opts ...RequestOption,
) (SendResult, error) {
	if client == nil || client.Messages == nil {
		return SendResult{}, errors.New("youdu: missing message service")
	}
	if ctx == nil {
		return SendResult{}, errors.New("youdu: missing context")
	}
	if err := to.validate(); err != nil {
		return SendResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return SendResult{}, err
	}
	if err := validateRequestOptions(opts); err != nil {
		return SendResult{}, err
	}

	var body AppMessage
	switch c := content.(type) {
	case AppMessage:
		body = c
	case uploadContent:
		if err := to.validateMessageType(false); err != nil {
			return SendResult{}, err
		}
		var err error
		body, err = c.upload(ctx, client.Media, opts...)
		if err != nil {
			return SendResult{}, err
		}
	default:
		return SendResult{}, errors.New("youdu: missing or unsupported send content")
	}
	result := messageMedia(body)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, client.Messages.Send(ctx, to, body, opts...)
}

func messageMedia(body AppMessage) SendResult {
	var result SendResult
	switch c := body.(type) {
	case ImageContent:
		result = SendResult{MediaType: FileTypeImage, MediaID: c.MediaID}
	case *ImageContent:
		if c != nil {
			return messageMedia(*c)
		}
	case FileContent:
		result = SendResult{MediaType: FileTypeFile, MediaID: c.MediaID}
	case *FileContent:
		if c != nil {
			return messageMedia(*c)
		}
	}
	if !validMessageField(result.MediaID) {
		return SendResult{}
	}
	return result
}

// MediaSource supplies data for an application image or file. Construct
// one with [FromFile], [FromBytes] or [FromReader], then choose how the
// recipient should see it. The SDK does not infer the type from the data.
type MediaSource struct {
	open func() (UploadFile, io.Closer, error)
}

// FromFile opens path only when [Send] needs to upload it. The SDK uses
// the base name as the attachment name and closes the file after upload.
func FromFile(path string) MediaSource {
	return MediaSource{open: func() (UploadFile, io.Closer, error) {
		info, err := os.Stat(path)
		if err != nil {
			return UploadFile{}, nil, err
		}
		if !info.Mode().IsRegular() {
			return UploadFile{}, nil, errors.New("youdu: expected a regular file")
		}
		f, err := os.Open(path)
		if err != nil {
			return UploadFile{}, nil, err
		}
		return UploadFile{Name: filepath.Base(path), Reader: f, Size: info.Size()}, f, nil
	}}
}

// FromBytes reads data from the beginning on each [Send]. It shares the
// slice with the caller. Do not modify data during a send.
func FromBytes(name string, data []byte) MediaSource {
	return MediaSource{open: func() (UploadFile, io.Closer, error) {
		return UploadFile{Name: name, Reader: bytes.NewReader(data), Size: int64(len(data))}, nil, nil
	}}
}

// FromReader reads src from its current position through EOF. [Send]
// neither rewinds nor closes src. Copies share the same reader.
func FromReader(name string, src io.Reader) MediaSource {
	return MediaSource{open: func() (UploadFile, io.Closer, error) {
		return UploadFile{Name: name, Reader: src, Size: -1}, nil, nil
	}}
}

// AsImage tells [Send] to upload the source as an image and send [Image].
func (s MediaSource) AsImage() SendContent {
	return uploadContent{source: s, kind: FileTypeImage}
}

// AsFile tells [Send] to upload the source as an attachment and send [File].
func (s MediaSource) AsFile() SendContent {
	return uploadContent{source: s, kind: FileTypeFile}
}

type uploadContent struct {
	source MediaSource
	kind   FileType
}

func (uploadContent) sendContent() {}

func (m uploadContent) upload(ctx context.Context, media MediaService, opts ...RequestOption) (AppMessage, error) {
	if media == nil || m.source.open == nil {
		return nil, errors.New("youdu: missing media service or source")
	}
	file, closer, err := m.source.open()
	if err != nil {
		return nil, err
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	info, err := media.Upload(ctx, UploadMediaRequest{Type: m.kind, File: file}, opts...)
	if err != nil {
		return nil, err
	}
	if info == nil || !validMessageField(info.ID) {
		return nil, errors.New("youdu: invalid uploaded media ID")
	}
	if m.kind == FileTypeImage {
		return Image(info.ID), nil
	}
	return File(info.ID), nil
}
