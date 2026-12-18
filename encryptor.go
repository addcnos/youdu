package youdu

import (
	"errors"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

// Config is used by the legacy NewReceive and NewEncryptorWithConfig APIs.
type Config struct {
	Addr   string
	Buin   int
	AppID  string
	AesKey string
}

type RawData struct {
	AppID  string
	Data   []byte
	Length int32
}

// Encryptor preserves the legacy API. Its constructors cannot return errors,
// so invalid configuration is reported by Encrypt and Decrypt.
type Encryptor struct {
	codec *crypto.Codec
	appID string
	err   error
}

func NewEncryptor(key []byte, appID string) *Encryptor {
	codec, err := crypto.NewWithKey(key, appID)
	return &Encryptor{codec: codec, appID: appID, err: err}
}

func NewEncryptorWithConfig(config *Config) *Encryptor {
	if config == nil {
		return &Encryptor{}
	}
	codec, err := crypto.New(config.AesKey, config.AppID)
	return &Encryptor{codec: codec, appID: config.AppID, err: err}
}

func (e *Encryptor) validate() error {
	if e == nil || (e.codec == nil && e.err == nil) {
		return errors.New("youdu: uninitialized encryptor")
	}
	return e.err
}

func (e *Encryptor) Encrypt(plaintext []byte) (string, error) {
	if err := e.validate(); err != nil {
		return "", err
	}
	return e.codec.Encrypt(plaintext)
}

func (e *Encryptor) Decrypt(ciphertext string) (*RawData, error) {
	if err := e.validate(); err != nil {
		return nil, err
	}
	data, err := e.codec.Decrypt(ciphertext)
	if err != nil {
		return nil, err
	}
	return &RawData{AppID: e.appID, Data: data, Length: int32(len(data))}, nil
}
