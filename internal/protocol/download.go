package protocol

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"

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
	header http.Header, body io.Reader, dst io.Writer, limit int64, codec *crypto.Codec, kind FileKind,
) (FileInfo, error) {
	info, err := fileMetadata(header, limit, codec, kind)
	if err != nil {
		return FileInfo{}, err
	}
	data, err := readEncryptedFile(body, info.Size, codec)
	if err != nil {
		return FileInfo{}, err
	}
	if int64(len(data)) != info.Size {
		return FileInfo{}, errors.New("youdu: downloaded file size mismatch")
	}
	if err := writeFile(dst, data); err != nil {
		return FileInfo{}, err
	}
	return info, nil
}

// DecodeZIP checks the encrypted frame and ZIP directory before writing.
// Menu exports have no encrypted metadata header or declared plaintext size.
func DecodeZIP(body io.Reader, dst io.Writer, limit int64, codec *crypto.Codec) error {
	data, err := readEncryptedFile(body, limit, codec)
	if err != nil {
		return err
	}
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		return err
	}
	return writeFile(dst, data)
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
	if len(values) != 1 || len(values[0]) > maxHeaderSize {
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

func readEncryptedFile(body io.Reader, limit int64, codec *crypto.Codec) ([]byte, error) {
	maxEncoded, err := codec.EncodedLen(limit)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(body, maxEncoded+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxEncoded || bytes.ContainsAny(data, "\r\n") {
		return nil, errors.New("youdu: unexpected encrypted file length")
	}
	plain, err := codec.Decrypt(string(data))
	if err != nil {
		return nil, err
	}
	// Several plaintext lengths can produce the same padded frame size.
	if int64(len(plain)) > limit {
		return nil, errors.New("youdu: file limit exceeded")
	}
	return plain, nil
}
