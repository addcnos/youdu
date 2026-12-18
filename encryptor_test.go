package youdu

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestEncryptor(t *testing.T) {
	const appID = "app-test"
	key := bytes.Repeat([]byte{0x42}, 32)
	config := &Config{AesKey: base64.StdEncoding.EncodeToString(key), AppID: appID}
	sender := NewEncryptor(key, appID)
	receiver := NewEncryptorWithConfig(config)
	body := []byte("你好\x00")
	encrypted, err := sender.Encrypt(body)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("raw data", func(t *testing.T) {
		got, err := receiver.Decrypt(encrypted)
		if err != nil {
			t.Fatal(err)
		}
		if got.AppID != appID || int(got.Length) != len(body) || !bytes.Equal(got.Data, body) {
			t.Fatal("incorrect application, length or payload")
		}
	})

	t.Run("other application", func(t *testing.T) {
		got, err := NewEncryptor(key, "app-fake").Decrypt(encrypted)
		if err == nil || got != nil {
			t.Fatal("accepted a message for another application")
		}
	})

	t.Run("empty ciphertext", func(t *testing.T) {
		if got, err := receiver.Decrypt(""); err == nil || got != nil {
			t.Fatal("accepted empty ciphertext")
		}
	})

	t.Run("invalid configuration", func(t *testing.T) {
		const invalidKey = "invalid-key!"
		for _, e := range []*Encryptor{
			NewEncryptorWithConfig(&Config{AesKey: invalidKey, AppID: appID}),
			NewEncryptorWithConfig(nil),
			NewEncryptor(nil, appID),
			new(Encryptor),
		} {
			if got, err := e.Encrypt(body); got != "" || err == nil || strings.Contains(err.Error(), invalidKey) {
				t.Fatal("expected empty ciphertext and a redacted error")
			}
			if got, err := e.Decrypt(encrypted); got != nil || err == nil || strings.Contains(err.Error(), invalidKey) {
				t.Fatal("expected nil data and a redacted error")
			}
		}
	})
}
