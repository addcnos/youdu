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
	if err != nil {
		t.Fatal(err)
	}

	t.Run("known ciphertext", func(t *testing.T) {
		got, err := c.Decrypt(knownCiphertext)
		if err != nil || string(got) != "你好" {
			t.Fatalf("Decrypt() = %q, %v", got, err)
		}
	})

	t.Run("uninitialized codec", func(t *testing.T) {
		for _, codec := range []*Codec{nil, {}} {
			if got, err := codec.Encrypt(nil); err == nil || got != "" {
				t.Fatal("expected empty ciphertext and an error")
			}
			if got, err := codec.Decrypt(knownCiphertext); err == nil || got != nil {
				t.Fatal("expected nil plaintext and an error")
			}
		}
	})

	t.Run("wrong key", func(t *testing.T) {
		other, err := NewWithKey(make([]byte, 32), testApp)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := other.Decrypt(knownCiphertext); err == nil || got != nil {
			t.Fatal("accepted ciphertext encrypted under a different key")
		}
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
	if got := maxMessageSize(len(testApp), math.MaxInt32); got != lastBodySize {
		t.Fatalf("32-bit message limit = %d, want %d", got, lastBodySize)
	}
	if got := maxMessageSize(len(testApp), math.MaxInt); math.MaxInt > math.MaxInt32 && got != math.MaxInt32 {
		t.Fatalf("64-bit message limit = %d, want %d", got, math.MaxInt32)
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
			if err == nil || codec != nil {
				t.Fatal("expected a nil codec and an error")
			}
			if tc.key != "" && strings.Contains(err.Error(), tc.key) {
				t.Fatal("error exposes the key")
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
			got, err := c.Decrypt(tc.ciphertext)
			if err == nil || got != nil {
				t.Fatal("expected nil plaintext and an error")
			}
			if strings.Contains(err.Error(), testKey) ||
				(tc.ciphertext != "" && strings.Contains(err.Error(), tc.ciphertext)) {
				t.Fatal("error exposes the key or ciphertext")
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
			if err != nil {
				t.Fatal(err)
			}
			second, err := c.Encrypt(tc.data)
			if err != nil || first == second {
				t.Fatal("expected distinct ciphertexts for repeated encryption")
			}
			frame, err := base64.StdEncoding.DecodeString(first)
			if err != nil || len(frame) != ((20+len(want)+len(testApp))/32+1)*32 {
				t.Fatal("incorrect frame length or padding")
			}
			got, err := c.Decrypt(first)
			if err != nil || !bytes.Equal(got, want) || !bytes.Equal(tc.data, want) {
				t.Fatal("round trip failed or input changed")
			}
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
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(frame, frame)
	return base64.StdEncoding.EncodeToString(frame)
}
