package youdu

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptor(t *testing.T) {
	const appID = "app-test"
	key := bytes.Repeat([]byte{0x42}, 32)
	config := &Config{AesKey: base64.StdEncoding.EncodeToString(key), AppID: appID}
	sender := NewEncryptor(key, appID)
	receiver := NewEncryptorWithConfig(config)
	body := []byte("你好\x00")
	encrypted, err := sender.Encrypt(body)
	require.NoError(t, err)

	t.Run("raw data", func(t *testing.T) {
		got, err := receiver.Decrypt(encrypted)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, appID, got.AppID)
		assert.Equal(t, len(body), int(got.Length))
		assert.True(t, bytes.Equal(body, got.Data), "payload mismatch")
	})

	t.Run("other application", func(t *testing.T) {
		got, err := NewEncryptor(key, "app-fake").Decrypt(encrypted)
		assert.Error(t, err)
		assert.True(t, got == nil, "returned data for another application")
	})

	t.Run("empty ciphertext", func(t *testing.T) {
		got, err := receiver.Decrypt("")
		assert.Error(t, err)
		assert.True(t, got == nil, "returned data for empty ciphertext")
	})

	t.Run("invalid configuration", func(t *testing.T) {
		const invalidKey = "invalid-key!"
		for _, e := range []*Encryptor{
			NewEncryptorWithConfig(&Config{AesKey: invalidKey, AppID: appID}),
			NewEncryptorWithConfig(nil),
			NewEncryptor(nil, appID),
			new(Encryptor),
		} {
			ciphertext, err := e.Encrypt(body)
			require.Error(t, err)
			assert.Empty(t, ciphertext)
			assert.False(t, strings.Contains(err.Error(), invalidKey), "encryption error exposes the key")

			got, err := e.Decrypt(encrypted)
			require.Error(t, err)
			assert.True(t, got == nil, "returned data for invalid configuration")
			assert.False(t, strings.Contains(err.Error(), invalidKey), "decryption error exposes the key")
		}
	})
}
