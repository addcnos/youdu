package protocol

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

const uploadChunk = 32 << 10

// Upload holds a single validated snapshot. The length precedes the file
// in Youdu's encrypted frame, and even a declared length must be checked
// before token lookup. The caller defers Close before calling Prepare.
type Upload struct {
	Size int64
	src  io.Reader
	temp *uploadTemp
}

func (u *Upload) Prepare(ctx context.Context, src io.Reader, size, limit int64) error {
	if size < -1 || size > limit {
		return errors.New("youdu: invalid upload size or file limit exceeded")
	}
	if size >= 0 {
		limit = size
	}
	// Probe one extra byte for overflow. For small limits the buffer has
	// room for the probe as well, so only complete upload chunks spill.
	maxRead := limit + 1
	input := io.LimitReader(contextReader{ctx, src}, maxRead)
	r := bufio.NewReaderSize(input, int(min(maxRead+1, uploadChunk)))
	for {
		data, err := r.Peek(r.Size())
		if err != nil && err != io.EOF {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err == io.EOF {
			u.src = bytes.NewReader(data)
			if u.temp != nil {
				u.src = io.MultiReader(io.LimitReader(u.temp, u.Size), u.src)
			}
			u.Size += int64(len(data))
			break
		}
		// Even if the probe fills a chunk, let the next Peek report any
		// error returned alongside those bytes before checking the length.
		if u.Size+int64(len(data)) <= limit {
			if err := u.spill(data); err != nil {
				return err
			}
		}
		u.Size += int64(len(data))
		_, _ = r.Discard(len(data)) // Already buffered by Peek.
	}
	if size >= 0 && u.Size != size {
		return errors.New("youdu: upload size mismatch")
	}
	if u.Size > limit {
		return errors.New("youdu: file limit exceeded")
	}
	return nil
}

func (u *Upload) spill(data []byte) error {
	if u.temp == nil {
		temp, err := newUploadTemp()
		if err != nil {
			return err
		}
		u.temp = temp
	}
	return u.temp.writeChunk(data, u.Size)
}

func (u *Upload) Close() {
	if u.temp != nil {
		_ = u.temp.file.Close()
		if u.temp.removeOnClose {
			_ = os.Remove(u.temp.file.Name())
		}
	}
}

// Keep only encrypted chunks on disk. Each upload has a fresh, in-memory
// key independent of the application credentials. Authenticate the offset
// so that a chunk can only be read back at its original position.
type uploadTemp struct {
	file          *os.File
	removeOnClose bool
	aead          cipher.AEAD
	buf           []byte
	offset        [8]byte
	index         int64
	pending       []byte
}

func newUploadTemp() (*uploadTemp, error) {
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
	file, err := os.CreateTemp("", "youdu-upload-*")
	if err != nil {
		return nil, err
	}
	// Unlink immediately where supported so even a process exit cleans up.
	return &uploadTemp{
		file: file, removeOnClose: os.Remove(file.Name()) != nil,
		aead: aead, buf: make([]byte, uploadChunk+aead.Overhead()),
	}, nil
}

func (t *uploadTemp) writeChunk(data []byte, offset int64) error {
	binary.BigEndian.PutUint64(t.offset[:], uint64(offset))
	sealed := t.aead.Seal(t.buf[:0], nil, data, t.offset[:])
	_, err := t.file.Write(sealed)
	return err
}

func (t *uploadTemp) Read(p []byte) (int, error) {
	if len(t.pending) == 0 {
		if _, err := t.file.ReadAt(t.buf, t.index*int64(len(t.buf))); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return 0, err
		}
		binary.BigEndian.PutUint64(t.offset[:], uint64(t.index*uploadChunk))
		data, err := t.aead.Open(t.buf[:0], nil, t.buf, t.offset[:])
		if err != nil {
			return 0, err
		}
		t.pending = data
		t.index++
	}
	n := copy(p, t.pending)
	t.pending = t.pending[n:]
	return n, nil
}
