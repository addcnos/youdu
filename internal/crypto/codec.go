// Package crypto encodes and validates Youdu's encrypted message format.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
)

const (
	keySize     = 32
	paddingSize = 32 // Youdu pads to a multiple of 32 bytes.
	lengthSize  = 4
	headerSize  = aes.BlockSize + lengthSize
)

var (
	errInvalidKey        = errors.New("youdu: invalid AES key")
	errInvalidCiphertext = errors.New("youdu: invalid ciphertext")
	errUninitialized     = errors.New("youdu: uninitialized codec")
)

// Codec binds encrypted messages to one application.
type Codec struct {
	block cipher.Block
	appID string
}

// New accepts the Base64-encoded AES-256 key from the application settings.
func New(aesKey, appID string) (*Codec, error) {
	if len(aesKey) != base64.StdEncoding.EncodedLen(keySize) {
		return nil, errInvalidKey
	}
	key, err := base64.StdEncoding.Strict().DecodeString(aesKey)
	if err != nil || len(key) != keySize {
		return nil, errInvalidKey
	}
	if appID == "" {
		return nil, errors.New("youdu: missing app ID")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errInvalidKey
	}
	return &Codec{block: block, appID: appID}, nil
}

func maxMessageSize(appIDLen, maxInt int) int {
	// The Base64 output must fit in an int. Round down to a complete frame
	// and reserve at least one padding byte, even at a block boundary.
	limit := base64.StdEncoding.DecodedLen(maxInt)
	maxFrame := limit - limit%paddingSize
	// Keep the length within the same signed 32-bit limit as Decrypt.
	return min(math.MaxInt32, maxFrame-headerSize-appIDLen-1)
}

// MaxMessageSize returns the largest encodable plaintext for appID.
func MaxMessageSize(appID string) int64 {
	return int64(maxMessageSize(len(appID), math.MaxInt))
}

// EncodedLen includes the random prefix, byte count, application ID,
// mandatory padding block at aligned lengths and Base64 expansion.
func (c *Codec) EncodedLen(size int64) (int64, error) {
	if c == nil || c.block == nil {
		return 0, errUninitialized
	}
	if size < 0 || size > MaxMessageSize(c.appID) {
		return 0, errors.New("youdu: invalid message size")
	}
	n, padding := c.frameSize(int(size))
	return int64(base64.StdEncoding.EncodedLen(n + padding)), nil
}

func (c *Codec) frameSize(size int) (int, int) {
	n := headerSize + size + len(c.appID)
	return n, paddingSize - n%paddingSize
}

func (c *Codec) startFrame(header []byte, size int) (cipher.BlockMode, error) {
	if _, err := rand.Read(header[:aes.BlockSize]); err != nil {
		return nil, err
	}
	binary.BigEndian.PutUint32(header[aes.BlockSize:headerSize], uint32(size))
	var iv [aes.BlockSize]byte
	if _, err := rand.Read(iv[:]); err != nil {
		return nil, err
	}
	return cipher.NewCBCEncrypter(c.block, iv[:]), nil
}

// Encrypt frames a message as random prefix, byte length, body and app ID.
func (c *Codec) Encrypt(plain []byte) (string, error) {
	if c == nil || c.block == nil {
		return "", errUninitialized
	}
	if int64(len(plain)) > MaxMessageSize(c.appID) {
		return "", errors.New("youdu: message too large")
	}
	size, padding := c.frameSize(len(plain))
	frame := make([]byte, size+padding)
	mode, err := c.startFrame(frame, len(plain))
	if err != nil {
		return "", err
	}
	copy(frame[headerSize:], plain)
	copy(frame[headerSize+len(plain):], c.appID)
	for i := size; i < len(frame); i++ {
		frame[i] = byte(padding)
	}

	mode.CryptBlocks(frame, frame)
	return base64.StdEncoding.EncodeToString(frame), nil
}

// Decrypt returns the body only after validating the entire frame.
func (c *Codec) Decrypt(ciphertext string) ([]byte, error) {
	if c == nil || c.block == nil {
		return nil, errUninitialized
	}
	frame, err := base64.StdEncoding.Strict().DecodeString(ciphertext)
	if err != nil || len(frame) == 0 || len(frame)%paddingSize != 0 {
		return nil, errInvalidCiphertext
	}

	// The first block encrypts a disposable random prefix. Its ciphertext
	// is the CBC IV for the length, body and app ID that follow.
	data := frame[aes.BlockSize:]
	cipher.NewCBCDecrypter(c.block, frame[:aes.BlockSize]).CryptBlocks(data, data)
	padding := int(data[len(data)-1])
	if padding == 0 || padding > paddingSize || padding > len(data) {
		return nil, errInvalidCiphertext
	}
	end := len(data) - padding
	for _, b := range data[end:] {
		if b != byte(padding) {
			return nil, errInvalidCiphertext
		}
	}

	if end < lengthSize || end-lengthSize < len(c.appID) {
		return nil, errInvalidCiphertext
	}
	bodyEnd := end - len(c.appID)
	size := binary.BigEndian.Uint32(data[:lengthSize])
	if size > math.MaxInt32 || int(size) != bodyEnd-lengthSize || string(data[bodyEnd:end]) != c.appID {
		return nil, errInvalidCiphertext
	}
	return data[lengthSize:bodyEnd:bodyEnd], nil
}
