package protocol

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"io"
	"os"
)

const fileChunk = 32 << 10

// Keep only encrypted chunks on disk. Each transfer has a fresh, in-memory
// key independent of the application credentials. Authenticate the offset
// so that a chunk can only be read back at its original position.
type fileTemp struct {
	file          *os.File
	removeOnClose bool
	aead          cipher.AEAD
	buf           []byte
	offset        [8]byte
	index         int64
	pending       []byte
}

func newFileTemp(pattern string) (*fileTemp, error) {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return nil, err
	}
	// Unlink immediately where supported so even a process exit cleans up.
	return &fileTemp{
		file: file, removeOnClose: os.Remove(file.Name()) != nil,
		aead: aead, buf: make([]byte, fileChunk+aead.Overhead()),
	}, nil
}

func (t *fileTemp) writeChunk(data []byte, offset int64) error {
	binary.BigEndian.PutUint64(t.offset[:], uint64(offset))
	sealed := t.aead.Seal(t.buf[:0], nil, data, t.offset[:])
	_, err := t.file.Write(sealed)
	return err
}

// readChunk reuses the scratch buffer. The result is valid until the next I/O.
func (t *fileTemp) readChunk(index int64) ([]byte, error) {
	if _, err := t.file.ReadAt(t.buf, index*int64(len(t.buf))); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	binary.BigEndian.PutUint64(t.offset[:], uint64(index*fileChunk))
	return t.aead.Open(t.buf[:0], nil, t.buf, t.offset[:])
}

func (t *fileTemp) close() {
	if t != nil {
		_ = t.file.Close()
		if t.removeOnClose {
			_ = os.Remove(t.file.Name())
		}
	}
}
