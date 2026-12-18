package youdu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// GroupService manages directory groups through [Client.Groups]. Group IDs
// are strings and are distinct from session IDs. The default client retries
// failed queries at most once and never replays writes.
// See https://youdu.cn/doc#41-149.
type GroupService interface {
	// Get returns a group and its members or nil on error. Pass the original
	// group ID, including any leading zeros.
	Get(ctx context.Context, id string, opts ...RequestOption) (*Group, error)

	// List returns all groups in server order, including an empty slice
	// when the server returns no groups.
	List(ctx context.Context, opts ...RequestOption) ([]*GroupSummary, error)

	// ListByUser filters the group list by one non-empty account.
	ListByUser(ctx context.Context, userID string, opts ...RequestOption) ([]*GroupSummary, error)

	// IsMember reports whether the account belongs to the group. A false
	// result is conclusive only when err is nil.
	IsMember(ctx context.Context, id, userID string, opts ...RequestOption) (bool, error)

	// Create returns the new group ID. The name may contain up to 32 characters.
	Create(ctx context.Context, name string, opts ...RequestOption) (string, error)

	// Rename changes the group's name without changing its ID or membership.
	Rename(ctx context.Context, id, name string, opts ...RequestOption) error

	// Delete removes the group. Even though Youdu uses GET for this write,
	// the SDK does not retry it. Check the group after an ambiguous failure.
	Delete(ctx context.Context, id string, opts ...RequestOption) error

	// AddMembers adds one or more account IDs in a single request.
	AddMembers(ctx context.Context, id string, users []string, opts ...RequestOption) error

	// RemoveMembers removes one or more accounts from this group only.
	RemoveMembers(ctx context.Context, id string, users []string, opts ...RequestOption) error
}

type groupService struct{ client *Client }

// Group describes a directory group and its current members.
type Group struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Members []*GroupMember `json:"members"`
}

// GroupMember is a directory account returned by [GroupService.Get].
type GroupMember struct {
	Account string `json:"account"`
	Name    string `json:"name"`
	Mobile  string `json:"mobile"`
}

// GroupSummary identifies a group without loading its members.
type GroupSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *groupService) Get(ctx context.Context, id string, opts ...RequestOption) (*Group, error) {
	if !validDirectoryKey(id) {
		return nil, errors.New("youdu: invalid group ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/group/info", accessToken: true, replayable: true}
	var g Group
	var rows []json.RawMessage
	result := protocol.Fields{"id": &g.ID, directoryNameField: &g.Name, "members": &rows}
	if err := s.client.do(ctx, op, url.Values{"id": {id}}, &result, opts...); err != nil {
		return nil, err
	}
	if g.ID != id {
		return nil, errors.New("youdu: unexpected group ID in response")
	}
	members, err := directoryRows(rows, decodeGroupMember)
	if err != nil {
		return nil, err
	}
	g.Members = members
	return &g, nil
}

func decodeGroupMember(data json.RawMessage) (*GroupMember, error) {
	var m GroupMember
	fields := protocol.Fields{"account": &m.Account, directoryNameField: &m.Name, "mobile": &m.Mobile}
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	if !validUserID(m.Account) {
		return nil, errors.New("youdu: invalid group member account")
	}
	return &m, nil
}

func (s *groupService) List(ctx context.Context, opts ...RequestOption) ([]*GroupSummary, error) {
	return s.list(ctx, url.Values{}, opts...)
}

func (s *groupService) ListByUser(ctx context.Context, userID string, opts ...RequestOption) ([]*GroupSummary, error) {
	if !validUserID(userID) {
		return nil, errors.New("youdu: invalid user ID")
	}
	return s.list(ctx, url.Values{userIDParam: {userID}}, opts...)
}

func (s *groupService) list(ctx context.Context, query url.Values, opts ...RequestOption) ([]*GroupSummary, error) {
	op := operation{method: http.MethodGet, path: "/cgi/group/list", accessToken: true, replayable: true}
	var rows []json.RawMessage
	result := protocol.Fields{"groupList": &rows}
	if err := s.client.do(ctx, op, query, &result, opts...); err != nil {
		return nil, err
	}
	return directoryRows(rows, decodeGroupSummary)
}

func decodeGroupSummary(data json.RawMessage) (*GroupSummary, error) {
	var g GroupSummary
	if err := json.Unmarshal(data, &protocol.Fields{"id": &g.ID, directoryNameField: &g.Name}); err != nil {
		return nil, err
	}
	if !validDirectoryKey(g.ID) {
		return nil, errors.New("youdu: invalid group ID in response")
	}
	return &g, nil
}

func (s *groupService) IsMember(ctx context.Context, id, userID string, opts ...RequestOption) (bool, error) {
	if !validDirectoryKey(id) || !validUserID(userID) {
		return false, errors.New("youdu: invalid group or user ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/group/ismember", accessToken: true, replayable: true}
	var belongs *bool
	result := protocol.Fields{"belong": &belongs}
	query := url.Values{"id": {id}, userIDParam: {userID}}
	if err := s.client.do(ctx, op, query, &result, opts...); err != nil {
		return false, err
	}
	if belongs == nil {
		return false, errors.New("youdu: missing group membership result")
	}
	return *belongs, nil
}
