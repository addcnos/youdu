package youdu

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

func (s *groupService) Create(ctx context.Context, name string, opts ...RequestOption) (string, error) {
	if !validDirectoryName(name) {
		return "", errors.New("youdu: invalid group name")
	}
	op := operation{method: http.MethodPost, path: "/cgi/group/create", accessToken: true}
	var id string
	result := protocol.Fields{"id": &id}
	if err := s.client.do(ctx, op, map[string]string{directoryNameField: name}, &result, opts...); err != nil {
		return "", err
	}
	if !validDirectoryKey(id) {
		return "", errors.New("youdu: invalid group ID in response")
	}
	return id, nil
}

func (s *groupService) Rename(ctx context.Context, id, name string, opts ...RequestOption) error {
	if !validDirectoryKey(id) || !validDirectoryName(name) {
		return errors.New("youdu: invalid group ID or name")
	}
	op := operation{method: http.MethodPost, path: "/cgi/group/update", accessToken: true}
	return s.client.do(ctx, op, map[string]string{"id": id, directoryNameField: name}, nil, opts...)
}

func (s *groupService) Delete(ctx context.Context, id string, opts ...RequestOption) error {
	if !validDirectoryKey(id) {
		return errors.New("youdu: invalid group ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/group/delete", accessToken: true}
	return s.client.do(ctx, op, url.Values{"id": {id}}, nil, opts...)
}

func (s *groupService) AddMembers(ctx context.Context, id string, users []string, opts ...RequestOption) error {
	return s.changeMembers(ctx, "/cgi/group/addmember", id, users, opts...)
}

func (s *groupService) RemoveMembers(ctx context.Context, id string, users []string, opts ...RequestOption) error {
	return s.changeMembers(ctx, "/cgi/group/delmember", id, users, opts...)
}

func (s *groupService) changeMembers(
	ctx context.Context, path, id string, users []string, opts ...RequestOption,
) error {
	if !validDirectoryKey(id) {
		return errors.New("youdu: invalid group ID")
	}
	if err := validateUserIDs(users); err != nil {
		return err
	}
	op := operation{method: http.MethodPost, path: path, accessToken: true}
	return s.client.do(ctx, op, map[string]any{"id": id, "userList": users}, nil, opts...)
}
