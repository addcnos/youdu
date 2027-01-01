package crypto

import (
	"bytes"
	"crypto/cipher"
	"encoding/base64"
	"io"
	"strings"
)

// EncryptReader streams one frame from a source already verified to have
// exactly size bytes. The returned length includes Base64 encoding.
func (c *Codec) EncryptReader(src io.Reader, size int64) (io.Reader, int64, error) {
	length, err := c.EncodedLen(size)
	if err != nil {
		return nil, 0, err
	}
	header := make([]byte, headerSize)
	mode, err := c.startFrame(header, int(size))
	if err != nil {
		return nil, 0, err
	}
	n, padding := c.frameSize(int(size))
	pad := bytes.Repeat([]byte{byte(padding)}, padding)
	frame := io.MultiReader(bytes.NewReader(header), src, strings.NewReader(c.appID), bytes.NewReader(pad))

	// Full chunks end on both AES block and Base64 triple boundaries.
	// Only the final chunk can add '=' padding to the encoded stream.
	const chunk = 24 << 10
	buf := make([]byte, min(chunk, n+padding))
	return &encryptedReader{
		frame: frame, mode: mode, remaining: n + padding,
		buf: buf, encoded: make([]byte, base64.StdEncoding.EncodedLen(len(buf))),
	}, length, nil
}

type encryptedReader struct {
	frame     io.Reader
	mode      cipher.BlockMode
	remaining int
	buf       []byte
	encoded   []byte
	pending   []byte
}

func (r *encryptedReader) Read(p []byte) (int, error) {
	if len(r.pending) == 0 {
		if r.remaining == 0 {
			return 0, io.EOF
		}
		block := r.buf[:min(len(r.buf), r.remaining)]
		if _, err := io.ReadFull(r.frame, block); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return 0, err
		}
		r.mode.CryptBlocks(block, block)
		r.remaining -= len(block)
		r.pending = r.encoded[:base64.StdEncoding.EncodedLen(len(block))]
		base64.StdEncoding.Encode(r.pending, block)
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}
