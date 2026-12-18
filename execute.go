package youdu

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

// operation describes one endpoint. A nil authenticate function means the
// endpoint does not need application credentials.
type operation struct {
	method       string
	path         string
	authenticate func(*Client, *http.Request) error
	encode       func(*http.Request, any) error
	decode       func(*http.Response, any) error
	replayable   bool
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
	resp, err := c.send(req, op)
	if err != nil {
		return requestError(query, err)
	}
	defer resp.Body.Close() //nolint:errcheck // Preserve the status or decoding error.

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &Error{HTTPStatus: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	}
	if err := op.decode(resp, out); err != nil {
		return requestError(query, err)
	}
	return nil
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
	if err := op.encode(req, in); err != nil {
		return nil, err
	}
	if op.authenticate != nil {
		if err := op.authenticate(c, req); err != nil {
			return nil, err
		}
	}
	return req, nil
}

func encodeQuery(req *http.Request, in any) error {
	query, ok := in.(url.Values)
	if !ok {
		return errors.New("youdu: expected query parameters")
	}
	req.URL.RawQuery = query.Encode()
	return nil
}
