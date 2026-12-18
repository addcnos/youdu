// Package protocol handles Youdu encrypted JSON envelopes.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

// Request carries a JSON value encrypted for one application.
type Request struct {
	Buin    int    `json:"buin"`
	AppID   string `json:"appId"`
	Encrypt string `json:"encrypt"`
}

func Encode(codec *crypto.Codec, buin int, appID string, in any) ([]byte, error) {
	encrypted, err := encryptJSON(codec, in)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Request{Buin: buin, AppID: appID, Encrypt: encrypted})
}

// EncodeNotice uses the two-field envelope required by badges and popups.
func EncodeNotice(codec *crypto.Codec, appID string, in any) ([]byte, error) {
	encrypted, err := encryptJSON(codec, in)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		AppID      string `json:"app_id"`
		MsgEncrypt string `json:"msg_encrypt"`
	}{AppID: appID, MsgEncrypt: encrypted})
}

func encryptJSON(codec *crypto.Codec, in any) (string, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	return codec.Encrypt(data)
}

// Response leaves the payload unparsed until the status has been checked.
type Response struct {
	Code    *int            `json:"errcode"`
	Message string          `json:"errmsg"`
	Encrypt json.RawMessage `json:"encrypt"`
}

func Decode(body io.Reader) (Response, error) {
	var resp Response
	fields := Fields{"errcode": &resp.Code, "errmsg": &resp.Message, "encrypt": &resp.Encrypt}
	dec := json.NewDecoder(body)
	if err := fields.decode(dec); err != nil {
		return resp, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return resp, errors.New("youdu: unexpected data after response")
	}
	if resp.Code == nil {
		return resp, errors.New("youdu: missing errcode")
	}
	return resp, nil
}

func (r Response) Decrypt(codec *crypto.Codec, out any) error {
	var encrypted string
	if err := json.Unmarshal(r.Encrypt, &encrypted); err != nil || encrypted == "" {
		return errors.New("youdu: missing or invalid encrypt field")
	}
	plain, err := codec.Decrypt(encrypted)
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(plain), []byte("null")) {
		return errors.New("youdu: missing response data")
	}
	return json.Unmarshal(plain, out)
}
