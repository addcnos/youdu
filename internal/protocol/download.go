package protocol

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

// FileKind determines whether the encrypted header must include a file name.
type FileKind int

const (
	MediaFile FileKind = iota
	AvatarFile
)

// DecodeFile validates the encrypted metadata and body before the first
// write. It leaves ownership of the response and destination to the caller.
func DecodeFile(
	ctx context.Context, header http.Header, body io.Reader, dst io.Writer, limit int64,
	codec *crypto.Codec, kind FileKind,
) (FileInfo, error) {
	info, err := fileMetadata(header, limit, codec, kind)
	if err != nil {
		return FileInfo{}, err
	}
	var data downloadBuffer
	defer data.close()
	if err := data.read(ctx, body, info.Size, codec); err != nil {
		return FileInfo{}, err
	}
	if data.size != info.Size {
		return FileInfo{}, errors.New("youdu: downloaded file size mismatch")
	}
	if err := data.write(dst); err != nil {
		return FileInfo{}, err
	}
	return info, nil
}

// DecodeZIP checks the encrypted frame and ZIP directory before writing.
// Menu exports have no encrypted metadata header or declared plaintext size.
func DecodeZIP(ctx context.Context, body io.Reader, dst io.Writer, limit int64, codec *crypto.Codec) error {
	var data downloadBuffer
	defer data.close()
	if err := data.read(ctx, body, limit, codec); err != nil {
		return err
	}
	if _, err := zip.NewReader(&data, data.size); err != nil {
		return err
	}
	return data.write(dst)
}

func writeFile(dst io.Writer, data []byte) error {
	n, err := dst.Write(data)
	if err != nil {
		// A writer can itself return a Youdu error. Keep it distinct from
		// server responses so it cannot invalidate a token or trigger replay.
		return fmt.Errorf("youdu: write file: %w", err)
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

func fileMetadata(header http.Header, limit int64, codec *crypto.Codec, kind FileKind) (FileInfo, error) {
	const maxHeaderSize = 64 << 10
	values := header.Values("Encrypt")
	if len(values) != 1 || len(values[0]) > maxHeaderSize || strings.ContainsAny(values[0], "\r\n") {
		return FileInfo{}, errors.New("youdu: invalid file metadata header")
	}
	raw, err := codec.Decrypt(values[0])
	if err != nil {
		return FileInfo{}, err
	}
	var info FileInfo
	if err := info.decode(raw, kind); err != nil {
		return FileInfo{}, err
	}
	if info.Size > limit {
		return FileInfo{}, errors.New("youdu: file limit exceeded")
	}
	return info, nil
}
