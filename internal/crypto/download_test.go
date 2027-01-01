package crypto

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecryptFile(t *testing.T) {
	c, err := New(testKey, testApp)
	require.NoError(t, err)
	// At this length the app ID ends exactly at a chunk boundary. The next
	// chunk consists solely of the required full padding block.
	const aligned = (24 << 10) - headerSize - len(testApp)
	for _, size := range []int{0, 1, aligned - 1, aligned, aligned + 1, aligned + len(testApp), 3*aligned + 7} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			want := bytes.Repeat([]byte{0xff}, size)
			encoded, err := c.Encrypt(want)
			require.NoError(t, err)
			src := iotest.OneByteReader(strings.NewReader(encoded))
			var got bytes.Buffer
			err = c.DecryptFile(src, int64(size), func(data []byte) error {
				_, err := got.Write(data)
				return err
			})
			require.NoError(t, err)
			assert.True(t, bytes.Equal(want, got.Bytes()))
		})
	}

	t.Run("strict Base64", func(t *testing.T) {
		for _, input := range []string{
			knownCiphertext[:4] + "\r" + knownCiphertext[4:],
			knownCiphertext[:4] + "\n" + knownCiphertext[4:],
			knownCiphertext[:len(knownCiphertext)-3] + "h==", // Nonzero unused bits.
			knownCiphertext + knownCiphertext,
		} {
			err := c.DecryptFile(strings.NewReader(input), 1024, func([]byte) error { return nil })
			require.Error(t, err)
		}
	})

	t.Run("trailing blocks", func(t *testing.T) {
		encoded, err := c.Encrypt(make([]byte, aligned-1))
		require.NoError(t, err)
		require.Len(t, encoded, 32<<10)
		err = c.DecryptFile(strings.NewReader(encoded+knownCiphertext), int64(2*aligned), func([]byte) error { return nil })
		require.Error(t, err)
	})
	t.Run("read error with a full chunk", func(t *testing.T) {
		src := iotest.DataErrReader(io.MultiReader(strings.NewReader(strings.Repeat("!", 32<<10)),
			iotest.ErrReader(io.ErrUnexpectedEOF)))
		err := c.DecryptFile(src, int64(2*aligned), func([]byte) error { return nil })
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	})
	t.Run("staging error", func(t *testing.T) {
		failure := errors.New("staging failed")
		err := c.DecryptFile(strings.NewReader(knownCiphertext), 6, func([]byte) error { return failure })
		require.ErrorIs(t, err, failure)
	})
}
