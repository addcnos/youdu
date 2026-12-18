package youdu

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
)

type Response struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Encrypt string `json:"encrypt,omitempty"`
}

type responseOptions struct {
	needDecrypt bool
	bodyDecrypt bool
}

type responseOption func(*responseOptions)

func newResponseOptions(opts ...responseOption) *responseOptions {
	args := &responseOptions{}

	for _, opt := range opts {
		opt(args)
	}
	return args
}

func withResponseDecrypt() responseOption {
	return func(args *responseOptions) {
		args.needDecrypt = true
	}
}

func withResponseBodyDecrypt() responseOption {
	return func(args *responseOptions) {
		args.bodyDecrypt = true
	}
}

func (c *Client) decodeResponse(header http.Header, body io.Reader, resp any, opts ...responseOption) error {
	opt := newResponseOptions(opts...)

	if opt.bodyDecrypt {
		return c.decodeResponseWithBodyDecrypt(header, body, resp, opts...)
	}

	if !opt.needDecrypt {
		return json.NewDecoder(body).Decode(resp)
	}

	return c.decodeResponseWithDecrypt(body, resp, opts...)
}

func (c *Client) decodeResponseWithDecrypt(body io.Reader, resp any, _ ...responseOption) error {
	var r Response
	if err := json.NewDecoder(body).Decode(&r); err != nil {
		return err
	}

	if r.ErrCode != 0 {
		return newError(r.ErrCode, r.ErrMsg)
	}
	if r.Encrypt == "" {
		return newError(-1, "encrypt is empty")
	}

	data, err := c.codec.Decrypt(r.Encrypt)
	if err != nil {
		return err
	}

	return json.Unmarshal(data, resp)
}

func (c *Client) decodeResponseWithBodyDecrypt(
	header http.Header,
	body io.Reader,
	resp any, _ ...responseOption,
) error {
	encryptHeader := header.Get("Encrypt")
	if encryptHeader == "" {
		return newError(-1, "missing 'Encrypt' header")
	}

	headerData, err := c.codec.Decrypt(encryptHeader)
	if err != nil {
		return newError(-1, "header decrypt failed")
	}

	if err := json.Unmarshal(headerData, resp); err != nil {
		return newError(-1, "headerData unmarshal failed")
	}

	bodyBytes, err := io.ReadAll(body)
	if err != nil {
		return err
	}

	data, err := c.codec.Decrypt(string(bodyBytes))
	if err != nil {
		return err
	}

	if r, ok := resp.(*GetMediaResponse); ok {
		r.File = bytes.NewReader(data)
	}

	return nil
}
