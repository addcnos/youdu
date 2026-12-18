package youdu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// RestoreUserRequest identifies a former member by positive GID or account.
// The enterprise number comes from the client.
type RestoreUserRequest struct {
	GID     int64  `json:"gid,omitempty"`
	Account string `json:"account,omitempty"`
}

// QuitSearchResult preserves the decrypted JSON without assuming a schema.
// Youdu documents a status-only response. A nil Data field means the server
// supplied no payload and the number of matching accounts is unknown.
type QuitSearchResult struct {
	Data json.RawMessage
}

// HasData reports whether Youdu returned a payload, including an empty array.
func (r *QuitSearchResult) HasData() bool { return r != nil && len(r.Data) > 0 }

func (s *userService) Quit(ctx context.Context, accounts []string, opts ...RequestOption) error {
	const maxQuitAccounts = 1000
	if len(accounts) > maxQuitAccounts {
		return errors.New("youdu: cannot mark more than 1000 accounts as departed")
	}
	if err := validateUserIDs(accounts); err != nil {
		return err
	}
	req := struct {
		Accounts []string `json:"accList"`
		Buin     int      `json:"buin"`
	}{accounts, s.client.config.buin}
	return s.write(ctx, "/cgi/user/quit", req, opts...)
}

func (s *userService) Restore(ctx context.Context, req RestoreUserRequest, opts ...RequestOption) error {
	if req.Account == "" {
		if req.GID <= 0 {
			return errors.New("youdu: restore requires a positive GID or an account")
		}
	} else if req.GID != 0 || !validUserID(req.Account) {
		return errors.New("youdu: restore requires exactly one valid identifier")
	}
	body := struct {
		RestoreUserRequest
		Buin int `json:"buin"`
	}{req, s.client.config.buin}
	return s.write(ctx, "/cgi/user/restore", body, opts...)
}

func (s *userService) SearchQuit(
	ctx context.Context, account string, opts ...RequestOption,
) (*QuitSearchResult, error) {
	if account != "" && !validUserID(account) {
		return nil, errors.New("youdu: invalid user ID")
	}
	req := struct {
		Buin    int    `json:"buin"`
		Account string `json:"account,omitempty"`
	}{s.client.config.buin, account}
	op := operation{
		method: http.MethodPost, path: "/cgi/user/quit/search", accessToken: true, replayable: true,
		decode: s.client.decodeQuitSearch,
	}
	var result QuitSearchResult
	if err := s.client.do(ctx, op, req, &result.Data, opts...); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) decodeQuitSearch(resp *http.Response, out any) error {
	result, err := decodeEnvelope(resp)
	if err != nil || result.Encrypt == nil {
		return err
	}
	return result.Decrypt(c.codec, out)
}
