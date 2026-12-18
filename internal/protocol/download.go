package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

// DecodeFile validates the encrypted metadata and body before the first
// write. It leaves ownership of the response and destination to the caller.
func DecodeFile(header http.Header, body io.Reader, dst io.Writer, limit int64, codec *crypto.Codec) (FileInfo, error) {
	info, err := fileMetadata(header, limit, codec)
	if err != nil {
		return FileInfo{}, err
	}
	data, err := readEncryptedFile(body, info.Size, codec)
	if err != nil {
		return FileInfo{}, err
	}
	n, err := dst.Write(data)
	if err != nil {
		// A writer can itself return a Youdu error. Keep it distinct from
		// server responses so it cannot invalidate a token or trigger replay.
		return FileInfo{}, fmt.Errorf("youdu: write file: %w", err)
	}
	if n != len(data) {
		return FileInfo{}, io.ErrShortWrite
	}
	return info, nil
}

func fileMetadata(header http.Header, limit int64, codec *crypto.Codec) (FileInfo, error) {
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
	if err := json.Unmarshal(raw, &info); err != nil {
		return FileInfo{}, err
	}
	if info.Size > limit {
		return FileInfo{}, errors.New("youdu: file limit exceeded")
	}
	return info, nil
}

func readEncryptedFile(body io.Reader, size int64, codec *crypto.Codec) ([]byte, error) {
	expected, err := codec.EncodedLen(size)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(body, expected+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != expected {
		return nil, errors.New("youdu: unexpected encrypted file length")
	}
	plain, err := codec.Decrypt(string(data))
	if err != nil {
		return nil, err
	}
	if int64(len(plain)) != size {
		return nil, errors.New("youdu: downloaded file size mismatch")
	}
	return plain, nil
}
