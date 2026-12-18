package youdu

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// MediaService manages uploaded files through [Client.Media]. Methods return
// a nil result on error. See https://youdu.cn/doc#41-151.
type MediaService interface {
	// Upload encrypts the file and its metadata separately. It checks the
	// length before contacting Youdu. The default client does not retry
	// uploads. A client set via [WithHTTPClient] controls its own retries.
	// Use the returned ID in a message or pass it to Search.
	Upload(ctx context.Context, req UploadMediaRequest, opts ...RequestOption) (*MediaUploadResult, error)

	// Search retrieves the name and byte count without fetching the file.
	// The default client may retry once. [WithFileLimit] does not restrict
	// the size reported by a metadata query.
	Search(ctx context.Context, id string, opts ...RequestOption) (*MediaInfo, error)

	// Download validates the metadata and the entire file before writing to
	// dst. The default client may retry once before writing starts. A writer
	// failure can leave partial output and is never retried. The caller owns
	// dst. Like Upload, Download buffers the file up to [WithFileLimit].
	Download(ctx context.Context, id string, dst io.Writer, opts ...RequestOption) (*MediaInfo, error)
}

type mediaService struct{ client *Client }

// FileType selects the kind of media to upload.
type FileType string

const (
	FileTypeImage FileType = "image"
	FileTypeFile  FileType = "file"
	FileTypeVoice FileType = "voice"
	FileTypeVideo FileType = "video"
)

// UploadFile describes a file read from the current position through EOF.
// The SDK buffers the file for encryption and never closes Reader. Cancellation
// is checked between reads and cannot interrupt a blocked Reader.
type UploadFile struct {
	Name   string
	Reader io.Reader
	Size   int64 // Exact byte count, including zero for an empty file. Use -1 if unknown.
}

// UploadMediaRequest pairs an uploaded file with its intended use.
type UploadMediaRequest struct {
	Type FileType
	File UploadFile
}

// MediaUploadResult identifies a newly uploaded file.
type MediaUploadResult struct {
	ID string `json:"mediaId"`
}

// MediaInfo contains the file name reported by Youdu and its plaintext size in bytes.
type MediaInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type mediaRequest struct {
	ID string `json:"mediaId"`
}

func (s *mediaService) Upload(
	ctx context.Context, req UploadMediaRequest, opts ...RequestOption,
) (*MediaUploadResult, error) {
	switch req.Type {
	case FileTypeImage, FileTypeFile, FileTypeVoice, FileTypeVideo:
	default:
		return nil, errors.New("youdu: invalid media type")
	}
	if !validMessageField(req.File.Name) || missingStream(req.File.Reader) {
		return nil, errors.New("youdu: upload requires a file name and reader")
	}
	c := s.client
	op := operation{method: http.MethodPost, path: "/cgi/media/upload", accessToken: true, encode: c.encodeUpload}
	var result MediaUploadResult
	fields := protocol.Fields{"mediaId": &result.ID}
	if err := c.do(ctx, op, req, &fields, opts...); err != nil {
		return nil, err
	}
	if !validMessageField(result.ID) {
		return nil, errors.New("youdu: invalid uploaded media ID")
	}
	return &result, nil
}

func missingStream(stream any) bool {
	v := reflect.ValueOf(stream)
	return stream == nil || (v.Kind() == reflect.Pointer && v.IsNil())
}

func (s *mediaService) Search(ctx context.Context, id string, opts ...RequestOption) (*MediaInfo, error) {
	if !validMessageField(id) {
		return nil, errors.New("youdu: invalid media ID")
	}
	op := operation{method: http.MethodPost, path: "/cgi/media/search", accessToken: true, replayable: true}
	var info protocol.FileInfo
	if err := s.client.do(ctx, op, mediaRequest{ID: id}, &info, opts...); err != nil {
		return nil, err
	}
	return &MediaInfo{Name: info.Name, Size: info.Size}, nil
}

func (s *mediaService) Download(
	ctx context.Context, id string, dst io.Writer, opts ...RequestOption,
) (*MediaInfo, error) {
	if !validMessageField(id) || missingStream(dst) {
		return nil, errors.New("youdu: download requires a media ID and writer")
	}
	op := operation{
		method: http.MethodPost, path: "/cgi/media/get", accessToken: true,
		decode: s.client.decodeDownload, replayable: true,
	}
	file := download{ctx: ctx, dst: dst}
	if err := s.client.do(ctx, op, mediaRequest{ID: id}, &file, opts...); err != nil {
		return nil, err
	}
	return &MediaInfo{Name: file.info.Name, Size: file.info.Size}, nil
}
