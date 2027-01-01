package crypto

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptReader(t *testing.T) {
	codec, err := New(testKey, testApp)
	require.NoError(t, err)
	const aligned = (24 << 10) - headerSize - len(testApp)
	for _, n := range []int{0, 1, 3, 4, 5, aligned - 1, aligned, aligned + 1, 3*aligned + 7} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			data := bytes.Repeat([]byte{0xff}, n)
			input := bytes.NewReader(data)
			src, length, err := codec.EncryptReader(input, int64(n))
			require.NoError(t, err)
			assert.Equal(t, n, input.Len())
			encoded, err := io.ReadAll(iotest.OneByteReader(src))
			require.NoError(t, err)
			assert.Equal(t, length, int64(len(encoded)))
			got, err := codec.Decrypt(string(encoded))
			require.NoError(t, err)
			assert.True(t, bytes.Equal(data, got))
		})
	}
	for _, size := range []int64{-1, MaxMessageSize(testApp) + 1} {
		_, _, err := codec.EncryptReader(bytes.NewReader(nil), size)
		require.Error(t, err)
	}
	failure := errors.New("source failed")
	for _, cause := range []error{io.EOF, failure} {
		src, _, err := codec.EncryptReader(iotest.ErrReader(cause), 1)
		require.NoError(t, err)
		_, err = io.Copy(io.Discard, src)
		if cause == io.EOF {
			require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		} else {
			require.ErrorIs(t, err, cause)
		}
	}
}
