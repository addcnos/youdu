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
	// Upload encrypts the file and its metadata separately. Build req with
	// [ImageUpload], [FileUpload], [VoiceUpload] or [VideoUpload].
	// Upload checks the length before contacting Youdu. The SDK does not
	// retry uploads. A custom HTTP client may still replay the request.
	// The result combines the server's ID with the submitted name and the
	// actual byte count, even if the length was unknown before upload.
	Upload(ctx context.Context, req UploadMediaRequest, opts ...RequestOption) (*MediaInfo, error)

	// Info retrieves the name and byte count without fetching the file.
	// The SDK may retry once. [WithFileLimit] does not restrict
	// the size reported by a metadata query.
	Info(ctx context.Context, id string, opts ...RequestOption) (*MediaInfo, error)

	// Download validates the metadata and the entire file before writing to
	// dst. The SDK may retry once before writing starts. A writer
	// failure can leave partial output and is never retried. The caller owns
	// dst. [WithFileLimit] bounds the plaintext size. Files of 32 KiB or
	// more require encrypted temporary storage.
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
// The SDK checks the entire input before sending and uses encrypted temporary
// storage for large files. It never closes Reader. Cancellation is checked
// between reads and cannot interrupt a blocked Reader.
type UploadFile struct {
	Name   string
	Reader io.Reader
	Size   int64 // Exact byte count, including zero for an empty file. Use -1 if unknown.
}

// WithSize returns a copy with the exact number of bytes remaining in Reader.
// Both copies share the reader. Use zero for an empty file or -1 for an unknown size.
func (f UploadFile) WithSize(size int64) UploadFile {
	f.Size = size
	return f
}

// UploadMediaRequest pairs a file with its intended use. The constructors
// default to an unknown length. Use [UploadMediaRequest.WithSize] when known.
type UploadMediaRequest struct {
	Type FileType
	File UploadFile
}

// ImageUpload prepares an image for [MediaService.Upload].
func ImageUpload(name string, reader io.Reader) UploadMediaRequest {
	return newUpload(FileTypeImage, name, reader)
}

// FileUpload prepares a regular file for [MediaService.Upload].
func FileUpload(name string, reader io.Reader) UploadMediaRequest {
	return newUpload(FileTypeFile, name, reader)
}

// VoiceUpload prepares a voice recording for [MediaService.Upload].
func VoiceUpload(name string, reader io.Reader) UploadMediaRequest {
	return newUpload(FileTypeVoice, name, reader)
}

// VideoUpload prepares a video for [MediaService.Upload].
func VideoUpload(name string, reader io.Reader) UploadMediaRequest {
	return newUpload(FileTypeVideo, name, reader)
}

func newUpload(kind FileType, name string, reader io.Reader) UploadMediaRequest {
	return UploadMediaRequest{
		Type: kind,
		File: UploadFile{Name: name, Reader: reader, Size: -1},
	}
}

// WithSize returns a copy declaring the exact number of bytes remaining in
// the reader. Zero means an empty file and -1 restores the unknown length.
// Both requests share the same reader and its current position.
func (r UploadMediaRequest) WithSize(size int64) UploadMediaRequest {
	r.File = r.File.WithSize(size)
	return r
}

// MediaInfo identifies a file and gives its name and plaintext size in bytes.
// Upload uses the submitted name. Info and Download use the name reported by Youdu.
type MediaInfo struct {
	ID   string `json:"mediaId"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// SessionFile builds a file message for [SessionService.Send] without
// querying Youdu. Use [File] with m.ID for an application message.
func (m MediaInfo) SessionFile() SessionFileContent {
	return SessionFile(m.ID, m.Name, m.Size)
}

type mediaRequest struct {
	ID string `json:"mediaId"`
}

func (s *mediaService) Upload(
	ctx context.Context, req UploadMediaRequest, opts ...RequestOption,
) (*MediaInfo, error) {
	switch req.Type {
	case FileTypeImage, FileTypeFile, FileTypeVoice, FileTypeVideo:
	default:
		return nil, errors.New("youdu: invalid media type")
	}
	if !validMessageField(req.File.Name) || missingStream(req.File.Reader) {
		return nil, errors.New("youdu: upload requires a file name and reader")
	}
	c := s.client
	var upload protocol.Upload
	defer upload.Close()
	result := MediaInfo{Name: req.File.Name}
	op := operation{
		method: http.MethodPost, path: "/cgi/media/upload", accessToken: true,
		encode: func(r *http.Request, _ any) error {
			if err := upload.Prepare(r.Context(), req.File.Reader, req.File.Size, c.config.fileLimit); err != nil {
				return err
			}
			result.Size = upload.Size
			return upload.EncodeMedia(r, c.codec, c.config.buin, c.config.appID, string(req.Type), result.Name)
		},
	}
	fields := protocol.Fields{"mediaId": &result.ID}
	if err := c.do(ctx, op, nil, &fields, opts...); err != nil {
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

func (s *mediaService) Info(ctx context.Context, id string, opts ...RequestOption) (*MediaInfo, error) {
	if !validMessageField(id) {
		return nil, errors.New("youdu: invalid media ID")
	}
	op := operation{method: http.MethodPost, path: "/cgi/media/search", accessToken: true, replayable: true}
	var info protocol.FileInfo
	if err := s.client.do(ctx, op, mediaRequest{ID: id}, &info, opts...); err != nil {
		return nil, err
	}
	return &MediaInfo{ID: id, Name: info.Name, Size: info.Size}, nil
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
	file := download{ctx: ctx, dst: dst, kind: protocol.MediaFile}
	if err := s.client.do(ctx, op, mediaRequest{ID: id}, &file, opts...); err != nil {
		return nil, err
	}
	return &MediaInfo{ID: id, Name: file.info.Name, Size: file.info.Size}, nil
}
