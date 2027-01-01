package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
)

// DecryptFile checks one Base64 frame. stage must keep the chunks private
// until this method returns nil, and must not retain the supplied slice.
func (c *Codec) DecryptFile(src io.Reader, limit int64, stage func([]byte) error) error {
	maxEncoded, err := c.EncodedLen(limit)
	if err != nil {
		return err
	}
	// A full 32 KiB chunk decodes to 24 KiB, a multiple of the frame
	// alignment. Padding ('=') in such a chunk would break that alignment.
	const chunk = 32 << 10
	input := &io.LimitedReader{R: src, N: maxEncoded + 1}
	raw := make([]byte, min(input.N, chunk))
	strict := base64.StdEncoding.Strict()
	buf := make([]byte, strict.DecodedLen(len(raw)))
	var frame fileFrame
	for {
		encoded, readErr := readFileChunk(input, raw)
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		if len(encoded) == 0 {
			break
		}
		// Even the strict decoder skips CR and LF. Neither is legal here.
		if input.N == 0 || bytes.IndexByte(encoded, '\r') >= 0 || bytes.IndexByte(encoded, '\n') >= 0 {
			return errors.New("youdu: unexpected encrypted file length")
		}
		n, err := strict.Decode(buf, encoded)
		if err != nil || n == 0 || n%paddingSize != 0 {
			return errInvalidCiphertext
		}
		data, err := frame.decrypt(c, buf[:n], limit)
		if err != nil {
			return err
		}
		if len(data) > 0 {
			if err := stage(data); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			break
		}
	}
	if frame.mode == nil || frame.left != 0 {
		return errInvalidCiphertext
	}
	return nil
}

// io.ReadFull discards errors returned alongside a full chunk. In a
// download such an error must prevent even an otherwise valid final write.
func readFileChunk(src io.Reader, buf []byte) ([]byte, error) {
	const maxEmptyReads = 100
	n, empty := 0, 0
	for n < len(buf) {
		m, err := src.Read(buf[n:])
		n += m
		if err != nil {
			return buf[:n], err
		}
		if m > 0 {
			empty = 0
			continue
		}
		empty++
		if empty == maxEmptyReads {
			return nil, io.ErrNoProgress
		}
	}
	return buf, nil
}

type fileFrame struct {
	mode    cipher.BlockMode
	left    int // Body, application ID and padding still to consume.
	body    int
	appID   string
	padding int
}

// decrypt consumes complete blocks, including any part of the trailer that
// falls in this chunk. The declared length determines the exact padding.
func (f *fileFrame) decrypt(c *Codec, data []byte, limit int64) ([]byte, error) {
	first := f.mode == nil
	if first {
		f.mode = cipher.NewCBCDecrypter(c.block, data[:aes.BlockSize])
		data = data[aes.BlockSize:]
	}
	f.mode.CryptBlocks(data, data)
	if first {
		size := binary.BigEndian.Uint32(data)
		if int64(size) > limit {
			return nil, errors.New("youdu: file limit exceeded")
		}
		f.body, f.appID = int(size), c.appID
		n, padding := c.frameSize(f.body)
		f.left, f.padding = n+padding-headerSize, padding
		data = data[lengthSize:]
	}
	if len(data) > f.left {
		return nil, errInvalidCiphertext
	}
	f.left -= len(data)
	n := min(len(data), f.body)
	f.body -= n
	trailer := data[n:]
	app := min(len(trailer), len(f.appID))
	if string(trailer[:app]) != f.appID[:app] {
		return nil, errInvalidCiphertext
	}
	f.appID = f.appID[app:]
	for _, b := range trailer[app:] {
		if b != byte(f.padding) {
			return nil, errInvalidCiphertext
		}
	}
	return data[:n:n], nil
}
