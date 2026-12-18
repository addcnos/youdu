package youdu

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// An operation uses the standard Youdu envelope unless it provides a codec.
// Authentication and replay require explicit opt-in for each endpoint.
type operation struct {
	method      string
	path        string
	accessToken bool
	encode      func(*http.Request, any) error
	decode      func(*http.Response, any) error
	replayable  bool
}

func (c *Client) do(ctx context.Context, op operation, in, out any, opts ...RequestOption) error {
	req, err := c.buildRequest(ctx, op, in)
	if err != nil {
		return err
	}
	// Options may replace the URL, even on failure. Keep the original query
	// available for redaction without depending on a mutable request.
	target, host := *req.URL, req.Host
	query := target.RawQuery
	for _, opt := range opts {
		if opt == nil {
			return errors.New("youdu: nil request option")
		}
		if err := opt.applyRequest(req); err != nil {
			return requestError(query, err)
		}
	}
	if req.URL == nil {
		return errors.New("youdu: missing request URL")
	}
	// An option that changes the endpoint cannot inherit its replay permission.
	if req.Method != op.method || req.Host != host || *req.URL != target {
		op.replayable = false
	}
	if req.URL.RawQuery != query {
		query += "&" + req.URL.RawQuery
	}
	return requestError(query, c.send(req, op, out))
}

func (c *Client) buildRequest(ctx context.Context, op operation, in any) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, op.method, c.config.baseURL+op.path, nil)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.config.userAgent)
	if op.encode == nil {
		op.encode = c.encodeStandard
	}
	if err := op.encode(req, in); err != nil {
		return nil, err
	}
	if op.accessToken {
		if err := c.authorize(req); err != nil {
			return nil, err
		}
	}
	return req, nil
}

func (c *Client) authorize(req *http.Request) error {
	token, err := c.GetToken(req.Context())
	if err != nil {
		return err
	}
	params := req.URL.Query()
	params.Set("accessToken", token)
	req.URL.RawQuery = params.Encode()
	return nil
}

func (c *Client) encodeStandard(req *http.Request, in any) error {
	if req.Method == http.MethodGet {
		return encodeQuery(req, in)
	}
	data, err := protocol.Encode(c.codec, c.config.buin, c.config.appID, in)
	if err != nil {
		return err
	}
	return setJSONBody(req, data)
}

func (c *Client) encodeUpload(req *http.Request, in any) error {
	upload, ok := in.(UploadMediaRequest)
	if !ok {
		return errors.New("youdu: expected media upload")
	}
	file := upload.File
	data, err := protocol.ReadFile(req.Context(), file.Reader, file.Size, c.config.fileLimit)
	if err != nil {
		return err
	}
	return protocol.EncodeUpload(req, c.codec, c.config.buin, c.config.appID, string(upload.Type), file.Name, data)
}

func (c *Client) encodeNotice(req *http.Request, in any) error {
	data, err := protocol.EncodeNotice(c.codec, c.config.appID, in)
	if err != nil {
		return err
	}
	return setJSONBody(req, data)
}

func setJSONBody(req *http.Request, data []byte) error {
	req.Header.Set("Content-Type", "application/json")
	req.ContentLength = int64(len(data))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	var err error
	req.Body, err = req.GetBody()
	return err
}

func decodeEnvelope(resp *http.Response) (protocol.Response, error) {
	result, err := protocol.Decode(resp.Body)
	if err != nil {
		return protocol.Response{}, err
	}
	if *result.Code != 0 {
		return result, &Error{Code: *result.Code, Message: result.Message, HTTPStatus: resp.StatusCode}
	}
	return result, nil
}

func (c *Client) decodeStandard(resp *http.Response, out any) error {
	result, err := decodeEnvelope(resp)
	if err != nil || out == nil {
		return err
	}
	return result.Decrypt(c.codec, out)
}

func encodeQuery(req *http.Request, in any) error {
	query, ok := in.(url.Values)
	if !ok {
		return errors.New("youdu: expected query parameters")
	}
	req.URL.RawQuery = query.Encode()
	return nil
}
