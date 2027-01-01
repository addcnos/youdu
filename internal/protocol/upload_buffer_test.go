package protocol

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type uploadReader func([]byte) (int, error)

func (f uploadReader) Read(p []byte) (int, error) { return f(p) }

func TestUploadBuffer(t *testing.T) {
	t.Run("small file", func(t *testing.T) {
		var u Upload
		defer u.Close()
		data := make([]byte, uploadChunk-1)
		require.NoError(t, u.Prepare(t.Context(), bytes.NewReader(data), -1, uploadChunk))
		assert.Nil(t, u.temp)
	})
	t.Run("encrypted temporary file", func(t *testing.T) {
		var u Upload
		data := bytes.Repeat([]byte("private data"), uploadChunk/4)
		require.NoError(t, u.Prepare(t.Context(), bytes.NewReader(data), -1, int64(len(data))))
		require.NotNil(t, u.temp)
		file := u.temp.file
		defer func() {
			u.Close()
			_, err := file.Stat()
			assert.ErrorIs(t, err, os.ErrClosed)
			assert.NoFileExists(t, file.Name())
		}()
		buf := make([]byte, len(u.temp.buf))
		_, err := file.ReadAt(buf, 0)
		require.NoError(t, err)
		assert.False(t, bytes.Contains(buf, data[:64]))
		// A damaged spool must stop the request body before the closing boundary.
		_, err = file.WriteAt(buf, int64(len(buf)))
		require.NoError(t, err)
		n, err := io.Copy(io.Discard, u.src)
		require.Error(t, err)
		assert.EqualValues(t, uploadChunk, n)
	})
	t.Run("final read error", func(t *testing.T) {
		failure := errors.New("read failed with data")
		src := uploadReader(func(p []byte) (int, error) { return len(p), failure })
		var u Upload
		defer u.Close()
		err := u.Prepare(t.Context(), src, -1, uploadChunk-1)
		require.ErrorIs(t, err, failure)
	})
	t.Run("cancel between reads", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var calls int
		src := uploadReader(func(p []byte) (int, error) {
			calls++
			require.LessOrEqual(t, len(p), uploadChunk)
			if calls == 2 {
				cancel()
			}
			return len(p), nil
		})
		var u Upload
		defer u.Close()
		require.ErrorIs(t, u.Prepare(ctx, src, -1, 4*uploadChunk), context.Canceled)
		assert.Equal(t, 2, calls)
	})
}
