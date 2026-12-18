package youdu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// SSOService verifies identities supplied by the Youdu client.
type SSOService interface {
	// Identify verifies an SSO token without requesting an application access token.
	// See https://youdu.cn/doc#41-141.
	Identify(ctx context.Context, token string, opts ...RequestOption) (*Identity, error)
}

type ssoService struct {
	client *Client
}

// Identity contains the account information returned by Youdu after sign-in.
type Identity struct {
	Account string `json:"account"`
	Name    string `json:"chsName"` // Chinese name.
	Gender  int    `json:"gender"`
	Mobile  string `json:"mobile"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
}

func (s *ssoService) Identify(ctx context.Context, token string, opts ...RequestOption) (*Identity, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("youdu: missing identity token")
	}
	op := operation{
		method: http.MethodGet,
		path:   "/cgi/identify",
		encode: encodeQuery,
		decode: decodeIdentity,
	}
	var identity Identity
	if err := s.client.do(ctx, op, url.Values{"token": {token}}, &identity, opts...); err != nil {
		return nil, err
	}
	return &identity, nil
}

func decodeIdentity(resp *http.Response, out any) error {
	const maxIdentitySize = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxIdentitySize+1))
	if err != nil {
		return err
	}
	if len(data) > maxIdentitySize {
		return errors.New("youdu: identity response too large")
	}
	var code *int
	var message string
	var userInfo json.RawMessage
	status := ssoFields{"code": &code, "message": &message}
	result := ssoFields{"status": &status, "userInfo": &userInfo}
	if err := json.Unmarshal(data, &result); err != nil {
		return err
	}
	if code == nil {
		return errors.New("youdu: missing identity status code")
	}
	if *code != 0 {
		return &Error{Code: *code, Message: message, HTTPStatus: resp.StatusCode}
	}
	var account string
	if err := json.Unmarshal(userInfo, &ssoFields{"account": &account}); err != nil {
		return err
	}
	// encoding/json maps malformed UTF-8 and unpaired surrogates to U+FFFD.
	// Never use a potentially lossy account value as an identity.
	if strings.TrimSpace(account) == "" || strings.ContainsRune(account, utf8.RuneError) {
		return errors.New("youdu: invalid identity account")
	}
	return json.Unmarshal(userInfo, out)
}

// encoding/json normally merges duplicate fields and matches names without
// regard to case. Neither may override an authentication result or account.
type ssoFields map[string]any

func (fields ssoFields) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return errors.New("youdu: expected identity object")
	}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		key := token.(string)
		var skip json.RawMessage
		var dst any = &skip
		for name, target := range fields {
			if !strings.EqualFold(key, name) {
				continue
			}
			if key != name || target == nil {
				return errors.New("youdu: ambiguous identity field")
			}
			dst, fields[name] = target, nil
			break
		}
		if err := dec.Decode(dst); err != nil {
			return err
		}
	}
	return nil
}
