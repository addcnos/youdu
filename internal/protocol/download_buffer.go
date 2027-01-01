package protocol

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

// downloadBuffer stages unverified plaintext. Only complete chunks go to
// encrypted storage, leaving at most one partial chunk in memory.
type downloadBuffer struct {
	ctx  context.Context
	temp *fileTemp
	tail []byte
	size int64
	mu   sync.Mutex // ReadAt shares the temporary file's scratch buffer.
}

func (b *downloadBuffer) read(ctx context.Context, body io.Reader, limit int64, codec *crypto.Codec) error {
	b.ctx = ctx
	b.tail = make([]byte, 0, min(max(limit, 0), fileChunk))
	if err := codec.DecryptFile(contextReader{ctx, body}, limit, b.stage); err != nil {
		return err
	}
	return ctx.Err()
}

func (b *downloadBuffer) stage(data []byte) error {
	if err := b.ctx.Err(); err != nil {
		return err
	}
	for len(data) > 0 {
		n := min(len(data), fileChunk-len(b.tail))
		b.tail = append(b.tail, data[:n]...)
		data = data[n:]
		b.size += int64(n)
		if len(b.tail) < fileChunk {
			continue
		}
		if b.temp == nil {
			temp, err := newFileTemp("youdu-download-*")
			if err != nil {
				return err
			}
			b.temp = temp
		}
		if err := b.temp.writeChunk(b.tail, b.size-fileChunk); err != nil {
			return err
		}
		b.tail = b.tail[:0]
	}
	return nil
}

func (b *downloadBuffer) close() { b.temp.close() }

func (b *downloadBuffer) chunk(index int64) ([]byte, error) {
	if err := b.ctx.Err(); err != nil {
		return nil, err
	}
	if index == b.size/fileChunk {
		return b.tail, nil
	}
	return b.temp.readChunk(index)
}

// ReadAt lets zip.NewReader check the directory without loading the ZIP
// into memory or advancing the position used for the final copy.
func (b *downloadBuffer) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("youdu: negative file offset")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for n < len(p) {
		if off >= b.size {
			return n, io.EOF
		}
		data, err := b.chunk(off / fileChunk)
		if err != nil {
			return n, err
		}
		copied := copy(p[n:], data[off%fileChunk:])
		n += copied
		off += int64(copied)
	}
	return n, nil
}

func (b *downloadBuffer) write(dst io.Writer) error {
	for off := int64(0); off < b.size; off += fileChunk {
		data, err := b.chunk(off / fileChunk)
		if err != nil {
			return err
		}
		if err := writeFile(dst, data); err != nil {
			return err
		}
	}
	return nil
}
