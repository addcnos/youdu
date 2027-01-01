package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testKey = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	testApp = "app-test"
	// OpenSSL AES-256-CBC, key 00..1f, IV 00..0f, prefix "0123456789abcdef",
	// big-endian length 6, UTF-8 "你好", "app-test" and 30 bytes of 0x1e.
	knownCiphertext = "4j/AuRx71kQlxVlzbpsMWI5wwYAiDk+RvOlR/4h69CscgJavTmdJeZ3JzpZ29JnAdsXSAoRO1RjY8TqQIZZsJg=="
)

func TestCodec(t *testing.T) {
	c, err := New(testKey, testApp)
	require.NoError(t, err)
	require.NotNil(t, c)

	t.Run("known ciphertext", func(t *testing.T) {
		got, err := c.Decrypt(knownCiphertext)
		require.NoError(t, err)
		assert.True(t, bytes.Equal(got, []byte("你好")), "known plaintext mismatch")
	})

	t.Run("uninitialized codec", func(t *testing.T) {
		for _, codec := range []*Codec{nil, {}} {
			ciphertext, err := codec.Encrypt(nil)
			assert.Error(t, err)
			assert.Empty(t, ciphertext)

			plain, err := codec.Decrypt(knownCiphertext)
			assert.Error(t, err)
			assert.True(t, plain == nil, "unexpected plaintext")
		}
	})

	t.Run("wrong key", func(t *testing.T) {
		other, err := New(base64.StdEncoding.EncodeToString(make([]byte, 32)), testApp)
		require.NoError(t, err)
		require.NotNil(t, other)
		got, err := other.Decrypt(knownCiphertext)
		assert.Error(t, err)
		assert.True(t, got == nil, "returned plaintext for the wrong key")
	})

	t.Run("invalid configuration", testInvalidConfiguration)
	t.Run("message size", testMessageSize)
	t.Run("invalid ciphertext", func(t *testing.T) { testInvalidCiphertext(t, c) })
	t.Run("round trip", func(t *testing.T) { testRoundTrip(t, c) })
}

func testMessageSize(t *testing.T) {
	// On 32-bit platforms the last encodable 32-byte block ends at
	// 1,610,612,704. A full block of plaintext needs another padding block.
	const lastBodySize = 1_610_612_704 - 20 - len(testApp) - 1
	assert.Equal(t, lastBodySize, maxMessageSize(len(testApp), math.MaxInt32))
	if math.MaxInt > math.MaxInt32 {
		assert.Equal(t, math.MaxInt32, maxMessageSize(len(testApp), math.MaxInt))
	}
}

func testInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct{ name, key, app string }{
		{"empty key", "", testApp},
		{"malformed base64", strings.Repeat("!", len(testKey)), testApp},
		{"AES-128", base64.StdEncoding.EncodeToString(make([]byte, 16)), testApp},
		{"AES-192", base64.StdEncoding.EncodeToString(make([]byte, 24)), testApp},
		{"short key", base64.StdEncoding.EncodeToString(make([]byte, 31)), testApp},
		{"long key", base64.StdEncoding.EncodeToString(make([]byte, 33)), testApp},
		{"empty app", testKey, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			codec, err := New(tc.key, tc.app)
			require.Error(t, err)
			// Boolean checks keep key material out of assertion failure messages.
			assert.True(t, codec == nil, "expected no codec for invalid configuration")
			if tc.key != "" {
				assert.False(t, strings.Contains(err.Error(), tc.key), "error exposes the key")
			}
		})
	}
}

func testInvalidCiphertext(t *testing.T, c *Codec) {
	for _, tc := range []struct{ name, ciphertext string }{
		{"empty", ""},
		{"malformed base64", "not-base64!"},
		{"truncated block", base64.StdEncoding.EncodeToString(make([]byte, 31))},
		{"wrong padding boundary", seal(t, message(1, "x"+testApp, 19))},
		{"zero padding", seal(t, make([]byte, 32))},
		{"excessive padding", seal(t, message(3, "abc"+testApp, 33))},
		{"uneven padding", seal(t, append(message(1, "x"+testApp, 0), 3, 2, 3))},
		{"padding only", seal(t, bytes.Repeat([]byte{32}, 32))},
		{"short header", seal(t, append(make([]byte, 19), bytes.Repeat([]byte{13}, 13)...))},
		{"length past end", seal(t, message(100, "x"+testApp, 3))},
		{"length overflow", seal(t, message(math.MaxUint32, "x"+testApp, 3))},
		{"length too short", seal(t, message(0, "x"+testApp, 3))},
		{"missing app", seal(t, message(1, "x", 11))},
		{"wrong app", seal(t, message(1, "xapp-fake", 3))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := c.DecryptFile(strings.NewReader(tc.ciphertext), 1024, func([]byte) error { return nil })
			require.Error(t, err)
			got, err := c.Decrypt(tc.ciphertext)
			require.Error(t, err)
			assert.True(t, got == nil, "unexpected plaintext")
			assert.False(t, strings.Contains(err.Error(), testKey), "error exposes the key")
			if tc.ciphertext != "" {
				assert.False(t, strings.Contains(err.Error(), tc.ciphertext), "error exposes the ciphertext")
			}
		})
	}
}

func testRoundTrip(t *testing.T, c *Codec) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"binary", []byte{0, 0xff, 0}},
		{"full padding block", []byte("1234")},
		{"multiple blocks", bytes.Repeat([]byte("你好"), 60)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			want := bytes.Clone(tc.data)
			first, err := c.Encrypt(tc.data)
			require.NoError(t, err)
			second, err := c.Encrypt(tc.data)
			require.NoError(t, err)
			assert.NotEqual(t, first, second, "repeated encryption produced identical ciphertexts")

			frame, err := base64.StdEncoding.DecodeString(first)
			require.NoError(t, err)
			assert.Len(t, frame, ((20+len(want)+len(testApp))/32+1)*32)

			got, err := c.Decrypt(first)
			require.NoError(t, err)
			assert.True(t, bytes.Equal(got, want), "round trip failed")
			assert.True(t, bytes.Equal(tc.data, want), "encryption changed the input")
		})
	}
}

// Build frames independently of Codec so that malformed lengths and padding
// survive encryption exactly as specified by the test.
func message(size uint32, bodyAndApp string, padding byte) []byte {
	buf := binary.BigEndian.AppendUint32([]byte("0123456789abcdef"), size)
	buf = append(buf, bodyAndApp...)
	return append(buf, bytes.Repeat([]byte{padding}, int(padding))...)
}

func seal(t *testing.T, frame []byte) string {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(testKey)
	require.NoError(t, err)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(frame, frame)
	return base64.StdEncoding.EncodeToString(frame)
}
