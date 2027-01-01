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

// EncodeMedia builds a single-use multipart body. Only the encrypted
// metadata contains the real file name.
func (u *Upload) EncodeMedia(req *http.Request, codec *crypto.Codec, buin int, appID, kind, name string) error {
	meta, err := encryptJSON(codec, struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}{kind, name})
	if err != nil {
		return err
	}
	return u.encodeFile(req, codec, map[string]string{
		"buin": strconv.Itoa(buin), "appId": appID, "encrypt": meta,
	})
}

// EncodeAvatar sends only the encrypted file. The account is in the URL.
func (u *Upload) EncodeAvatar(req *http.Request, codec *crypto.Codec) error {
	return u.encodeFile(req, codec, nil)
}

func (u *Upload) encodeFile(req *http.Request, codec *crypto.Codec, fields map[string]string) error {
	file, length, err := codec.EncryptReader(u.src, u.Size)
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
	// Only the multipart headers and closing boundary are buffered here.
	offset := buf.Len()
	if err := form.Close(); err != nil {
		return err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.ContentLength = int64(buf.Len()) + length
	body := io.MultiReader(bytes.NewReader(buf.Bytes()[:offset]), file, bytes.NewReader(buf.Bytes()[offset:]))
	req.Body = io.NopCloser(contextReader{req.Context(), body})
	return nil
}
