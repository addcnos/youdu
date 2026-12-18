package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

// FileInfo is the metadata shared by media queries and download headers.
type FileInfo struct {
	Name string
	Size int64
}

func (f *FileInfo) UnmarshalJSON(data []byte) error {
	return f.decode(data, MediaFile)
}

func (f *FileInfo) decode(data []byte, kind FileKind) error {
	var name string
	var size *int64
	fields := Fields{"name": &name, "size": &size}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if (kind != AvatarFile && strings.TrimSpace(name) == "") || size == nil || *size < 0 {
		return errors.New("youdu: invalid file metadata")
	}
	*f = FileInfo{Name: name, Size: *size}
	return nil
}

type contextReader struct {
	ctx context.Context
	src io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

// ReadFile verifies the declared length before encryption. Read one extra
// byte to distinguish an exact match from a truncated prefix.
func ReadFile(ctx context.Context, src io.Reader, size, limit int64) ([]byte, error) {
	if size < -1 || size > limit {
		return nil, errors.New("youdu: invalid upload size or file limit exceeded")
	}
	if size >= 0 {
		limit = size
	}
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx, src}, limit+1))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if size >= 0 && int64(len(data)) != size {
		return nil, errors.New("youdu: upload size mismatch")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("youdu: file limit exceeded")
	}
	return data, nil
}

// EncodeUpload builds a single-use multipart body. Only the encrypted
// metadata contains the real file name.
func EncodeUpload(req *http.Request, codec *crypto.Codec, buin int, appID, kind, name string, data []byte) error {
	meta, err := encryptJSON(codec, struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}{kind, name})
	if err != nil {
		return err
	}
	return encodeFile(req, codec, data, map[string]string{
		"buin": strconv.Itoa(buin), "appId": appID, "encrypt": meta,
	})
}

// EncodeAvatar sends only the encrypted file. The account is in the URL.
func EncodeAvatar(req *http.Request, codec *crypto.Codec, data []byte) error {
	return encodeFile(req, codec, data, nil)
}

func encodeFile(req *http.Request, codec *crypto.Codec, data []byte, fields map[string]string) error {
	file, err := codec.Encrypt(data)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := form.WriteField(key, value); err != nil {
			return err
		}
	}
	if _, err := form.CreateFormFile("file", "file"); err != nil {
		return err
	}
	// Insert the already encrypted file between the headers and closing
	// boundary without copying it into another full-size buffer.
	offset := buf.Len()
	if err := form.Close(); err != nil {
		return err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.ContentLength = int64(buf.Len()) + int64(len(file))
	req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buf.Bytes()[:offset]),
		strings.NewReader(file), bytes.NewReader(buf.Bytes()[offset:])))
	return nil
}
