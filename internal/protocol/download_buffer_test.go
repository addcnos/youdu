package protocol

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

func TestDownloadBuffer(t *testing.T) {
	codec, err := crypto.New(base64.StdEncoding.EncodeToString(make([]byte, 32)), "app")
	require.NoError(t, err)
	for _, size := range []int{0, fileChunk - 1, fileChunk, fileChunk + 1, 3*fileChunk + 7} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			want := bytes.Repeat([]byte("private"), size/7+1)[:size]
			encoded, err := codec.Encrypt(want)
			require.NoError(t, err)
			var b downloadBuffer
			defer b.close()
			require.NoError(t, b.read(t.Context(), strings.NewReader(encoded), crypto.MaxMessageSize("app"), codec))
			assert.EqualValues(t, size, b.size)
			assert.Len(t, b.tail, size%fileChunk)
			assert.LessOrEqual(t, cap(b.tail), fileChunk)
			got := make([]byte, size+1)
			n, err := b.ReadAt(got, 0)
			require.ErrorIs(t, err, io.EOF)
			assert.Equal(t, size, n)
			assert.True(t, bytes.Equal(want, got[:n]))
			var out bytes.Buffer
			require.NoError(t, b.write(&out))
			assert.True(t, bytes.Equal(want, out.Bytes()))
			if size < fileChunk {
				assert.Nil(t, b.temp)
				return
			}
			require.NotNil(t, b.temp)
			file := b.temp.file
			t.Cleanup(func() {
				_, err := file.Stat()
				assert.ErrorIs(t, err, os.ErrClosed)
				assert.NoFileExists(t, file.Name())
			})
			info, err := file.Stat()
			require.NoError(t, err)
			if runtime.GOOS != "windows" {
				assert.Zero(t, info.Mode().Perm()&0o077)
			}
			assert.EqualValues(t, size/fileChunk*(fileChunk+b.temp.aead.Overhead()), info.Size())
			_, err = file.ReadAt(got[:fileChunk], 0)
			require.NoError(t, err)
			assert.False(t, bytes.Contains(got[:fileChunk], want[:64]))
			got[0] ^= 1
			_, err = file.WriteAt(got[:1], 0)
			require.NoError(t, err)
			out.Reset()
			require.Error(t, b.write(&out))
			assert.Zero(t, out.Len())
		})
	}
}
