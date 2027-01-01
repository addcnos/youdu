package protocol

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
)

// Upload holds a single validated snapshot. The length precedes the file
// in Youdu's encrypted frame, and even a declared length must be checked
// before token lookup. The caller defers Close before calling Prepare.
type Upload struct {
	Size int64
	src  io.Reader
	temp *fileTemp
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
	r := bufio.NewReaderSize(input, int(min(maxRead+1, fileChunk)))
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
		temp, err := newFileTemp("youdu-upload-*")
		if err != nil {
			return err
		}
		u.temp = temp
	}
	return u.temp.writeChunk(data, u.Size)
}

func (u *Upload) Close() {
	u.temp.close()
}

func (t *fileTemp) Read(p []byte) (int, error) {
	if len(t.pending) == 0 {
		data, err := t.readChunk(t.index)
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
