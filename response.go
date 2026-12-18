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

func (c *Client) decodeResponse(res *http.Response, out any, opt *responseOptions) error {
	if opt.bodyDecrypt {
		return c.decodeResponseWithBodyDecrypt(res, out)
	}
	if opt.needDecrypt {
		return c.decodeStandard(res, out)
	}

	// Legacy write methods also expose the status in their return value.
	result, err := decodeEnvelope(res)
	if r, ok := out.(*Response); ok && result.Code != nil {
		r.ErrCode, r.ErrMsg = *result.Code, result.Message
		if res.Request != nil && res.Request.URL != nil {
			r.ErrMsg = redactTokens(res.Request.URL.RawQuery, r.ErrMsg)
		}
		if err == nil && len(result.Encrypt) > 0 {
			return json.Unmarshal(result.Encrypt, &r.Encrypt)
		}
	}
	return err
}

func (c *Client) decodeResponseWithBodyDecrypt(res *http.Response, resp any) error {
	encryptHeader := res.Header.Get("Encrypt")
	if encryptHeader == "" {
		// File downloads can fail with a standard JSON error instead of a file.
		if _, err := decodeEnvelope(res); err != nil {
			return err
		}
		return newProtocolError("missing 'Encrypt' header")
	}

	headerData, err := c.codec.Decrypt(encryptHeader)
	if err != nil {
		return newProtocolError("header decrypt failed")
	}

	if err := json.Unmarshal(headerData, resp); err != nil {
		return newProtocolError("headerData unmarshal failed")
	}

	bodyBytes, err := io.ReadAll(res.Body)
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
