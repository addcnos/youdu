package youdu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// UserService queries the enterprise directory through [Client.Users].
// Queries return a nil result on error. Use errors.As with [Error] to
// inspect a Youdu business error, including an unknown account.
// Successful lists contain a distinct, non-nil pointer for each member.
// The default client may retry a failed query once.
// See https://youdu.cn/doc#41-147.
type UserService interface {
	// Get looks up a single account. Pass the original ID, including
	// any leading zeros. The SDK handles URL encoding and rejects a
	// response for a different account.
	Get(ctx context.Context, id string, opts ...RequestOption) (*User, error)

	// List returns full profiles in server order, including contact details
	// and positions. A department ID of zero selects the root department.
	List(ctx context.Context, deptID int, opts ...RequestOption) ([]*User, error)

	// ListSimple requests only account IDs, names, gender and department IDs.
	// Like List, it returns an empty slice for an empty userList.
	ListSimple(ctx context.Context, deptID int, opts ...RequestOption) ([]*UserSummary, error)
}

type userService struct{ client *Client }

// DeptDetail describes one of a user's positions in a department.
type DeptDetail struct {
	DeptID   int    `json:"deptId"`
	Position string `json:"position"`
	Weight   int    `json:"weight"` // Higher values rank this position first.
	SortID   int    `json:"sortId"` // Higher values rank this user first in the department.
}

// User is a directory profile returned by [UserService.Get] and [UserService.List].
type User struct {
	UserID     string       `json:"userId"`
	Name       string       `json:"name"`
	Gender     int          `json:"gender"` // 0 for male, 1 for female.
	Mobile     string       `json:"mobile"`
	Phone      string       `json:"phone"`
	Email      string       `json:"email"`
	Dept       []int        `json:"dept"` // Department IDs.
	DeptDetail []DeptDetail `json:"deptDetail"`
}

// UserSummary is a department member returned by [UserService.ListSimple].
type UserSummary struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Gender int    `json:"gender"` // 0 for male, 1 for female.
	Dept   []int  `json:"dept"`   // Department IDs.
}

func (s *userService) Get(ctx context.Context, id string, opts ...RequestOption) (*User, error) {
	if !validAccount(id) {
		return nil, errors.New("youdu: invalid user ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/user/get", accessToken: true, replayable: true}
	var data json.RawMessage
	if err := s.client.do(ctx, op, url.Values{"userId": {id}}, &data, opts...); err != nil {
		return nil, err
	}
	user, err := decodeUser[User](data)
	if err != nil {
		return nil, err
	}
	if user.UserID != id {
		return nil, errors.New("youdu: unexpected user ID in response")
	}
	return user, nil
}

func (s *userService) List(ctx context.Context, deptID int, opts ...RequestOption) ([]*User, error) {
	return listUsers[User](ctx, s.client, "/cgi/user/list", deptID, opts...)
}

func (s *userService) ListSimple(ctx context.Context, deptID int, opts ...RequestOption) ([]*UserSummary, error) {
	return listUsers[UserSummary](ctx, s.client, "/cgi/user/simplelist", deptID, opts...)
}

func listUsers[T User | UserSummary](
	ctx context.Context, c *Client, path string, deptID int, opts ...RequestOption,
) ([]*T, error) {
	if deptID < 0 {
		return nil, errors.New("youdu: negative department ID")
	}
	op := operation{method: http.MethodGet, path: path, accessToken: true, replayable: true}
	query := url.Values{"deptId": {strconv.Itoa(deptID)}}
	var rows []json.RawMessage
	result := protocol.Fields{"userList": &rows}
	if err := c.do(ctx, op, query, &result, opts...); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, errors.New("youdu: missing userList")
	}
	users := make([]*T, len(rows))
	for i, row := range rows {
		user, err := decodeUser[T](row)
		if err != nil {
			return nil, err
		}
		users[i] = user
	}
	return users, nil
}

func decodeUser[T User | UserSummary](data json.RawMessage) (*T, error) {
	// Callers may pass the ID straight to ToUser. Reject duplicate or
	// case-variant keys and lossy Unicode decoding before using it.
	var id string
	if err := json.Unmarshal(data, &protocol.Fields{"userId": &id}); err != nil {
		return nil, err
	}
	if !validAccount(id) || strings.ContainsRune(id, utf8.RuneError) {
		return nil, errors.New("youdu: invalid user ID in response")
	}
	var user T
	if err := json.Unmarshal(data, &user); err != nil {
		return nil, err
	}
	return &user, nil
}
