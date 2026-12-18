package youdu

import (
	"encoding/json"
	"net/http"
)

type Response struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Encrypt string `json:"encrypt,omitempty"`
}

type responseOptions struct {
	needDecrypt bool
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

func (c *Client) decodeResponse(res *http.Response, out any, opt *responseOptions) error {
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
