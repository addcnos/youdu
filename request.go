package youdu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

var ErrUnexpectedResponseCode = errors.New("youdu sdk: unexpected response code")

type requestType string

type NormalRequest protocol.Request

const NormalRequestType requestType = "normal"

type requestOptions struct {
	params          url.Values
	body            any
	needEncrypt     bool
	needAccessToken bool
	contentType     string
}

func newRequestOptions(opts ...requestOption) *requestOptions {
	args := &requestOptions{
		body:   nil,
		params: url.Values{},
	}

	for _, opt := range opts {
		opt(args)
	}

	return args
}

func (r *requestOptions) bodyReader(body any) (io.Reader, error) {
	if body == nil {
		return nil, nil
	}

	if v, ok := body.(io.Reader); ok {
		return v, nil
	}

	reqBytes, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	return bytes.NewBuffer(reqBytes), nil
}

type requestOption func(*requestOptions)

func withRequestBody(body any) requestOption {
	return func(args *requestOptions) {
		args.body = body
	}
}

func withRequestEncrypt() requestOption {
	return func(args *requestOptions) {
		args.needEncrypt = true
	}
}

func withRequestParams(params url.Values) requestOption { //nolint:unused
	return func(args *requestOptions) {
		args.params = params
	}
}

func withRequestParamsKV(key, value string) requestOption {
	return func(args *requestOptions) {
		args.params.Add(key, value)
	}
}

func withRequestAccessToken() requestOption {
	return func(args *requestOptions) {
		args.needAccessToken = true
	}
}

// Keep each legacy operation's retry semantics next to its method and path
// until the endpoint moves to Client.do. Unmarked requests are single-use.
type legacyRequest struct {
	*http.Request
	op operation
}

func (c *Client) newQuery(
	ctx context.Context, method string, path string, opts ...requestOption,
) (*legacyRequest, error) {
	req, err := c.newRequest(ctx, method, path, opts...)
	if err != nil {
		return nil, err
	}
	req.op.replayable = true
	return req, nil
}

func (c *Client) newRequest(
	ctx context.Context, method string, path string, opts ...requestOption,
) (*legacyRequest, error) {
	var (
		opt     = newRequestOptions(opts...)
		urlPath = c.config.baseURL + path
	)

	// body
	bodyReader, err := c.encodeRequestBody(opt)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, urlPath, bodyReader)
	if err != nil {
		return nil, err
	}

	req.URL.RawQuery = opt.params.Encode()
	if opt.needAccessToken {
		if err := c.authorize(req); err != nil {
			return nil, err
		}
	}
	req.Header.Set("User-Agent", c.config.userAgent)
	if opt.contentType != "" {
		req.Header.Set("Content-Type", opt.contentType)
	}

	return &legacyRequest{Request: req, op: operation{method: method, path: path, accessToken: opt.needAccessToken}}, nil
}

func (c *Client) encodeRequestBody(opt *requestOptions) (io.Reader, error) {
	if opt.body == nil {
		return nil, nil
	}

	if !opt.needEncrypt {
		return opt.bodyReader(opt.body)
	}

	data, err := protocol.Encode(c.codec, c.config.buin, c.config.appID, opt.body)
	if err != nil {
		return nil, err
	}
	opt.contentType = "application/json"
	return bytes.NewReader(data), nil
}

func (c *Client) sendRequest(req *legacyRequest, resp any, opts ...responseOption) error {
	opt := newResponseOptions(opts...)
	req.op.decode = func(res *http.Response, out any) error {
		if res.StatusCode != http.StatusOK {
			return ErrUnexpectedResponseCode
		}
		return c.decodeResponse(res, out, opt)
	}
	err := requestError(req.URL.RawQuery, c.send(req.Request, req.op, resp))
	if e, ok := err.(*Error); ok && e.Code == 0 {
		return ErrUnexpectedResponseCode
	}
	if r, ok := resp.(*Response); ok {
		r.ErrMsg = redactTokens(req.URL.RawQuery, r.ErrMsg)
	}
	return err
}
