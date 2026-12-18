package youdu

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

func (s *userService) EnableState(ctx context.Context, id string, opts ...RequestOption) (EnableState, error) {
	if !validUserID(id) {
		return 0, errors.New("youdu: invalid user ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/user/enable/state", accessToken: true, replayable: true}
	var state *EnableState
	result := protocol.Fields{"enableState": &state}
	if err := s.client.do(ctx, op, url.Values{userIDParam: {id}}, &result, opts...); err != nil {
		return 0, err
	}
	if state == nil || !state.valid() {
		return 0, errors.New("youdu: missing or invalid enable state")
	}
	return *state, nil
}

func (s *userService) SetEnableState(
	ctx context.Context, ids []string, state EnableState, opts ...RequestOption,
) error {
	if !state.valid() {
		return errors.New("youdu: invalid enable state")
	}
	if err := validateUserIDs(ids); err != nil {
		return err
	}
	req := struct {
		IDs   []string    `json:"userIdList"`
		State EnableState `json:"enableState"`
	}{ids, state}
	return s.write(ctx, "/cgi/user/enable/stateupdate", req, opts...)
}

func (s *userService) Delete(ctx context.Context, id string, opts ...RequestOption) error {
	if !validUserID(id) {
		return errors.New("youdu: invalid user ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/user/delete", accessToken: true}
	return s.client.do(ctx, op, url.Values{userIDParam: {id}}, nil, opts...)
}

func (s *userService) BatchDelete(ctx context.Context, ids []string, opts ...RequestOption) error {
	const maxBatchDelete = 200
	if len(ids) > maxBatchDelete {
		return errors.New("youdu: cannot delete more than 200 users at once")
	}
	if err := validateUserIDs(ids); err != nil {
		return err
	}
	return s.write(ctx, "/cgi/user/batchdelete", map[string][]string{"delList": ids}, opts...)
}

func validateUserIDs(ids []string) error {
	if len(ids) == 0 {
		return errors.New("youdu: missing user IDs")
	}
	for _, id := range ids {
		if !validUserID(id) {
			return errors.New("youdu: invalid user ID")
		}
	}
	return nil
}
