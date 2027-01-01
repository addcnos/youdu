package youdu

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// UserService manages the enterprise directory through [Client.Users].
// Use errors.As with [Error] to inspect Youdu business errors.
// Successful lists contain a distinct, non-nil pointer for each member.
// The SDK may retry a query once. It never retries writes.
// A custom HTTP client may perform additional retries of its own.
// See https://youdu.cn/doc#41-147.
type UserService interface {
	// Get looks up a single account. Pass the original ID, including
	// any leading zeros. The SDK handles URL encoding and rejects a
	// response for a different account.
	Get(ctx context.Context, id string, opts ...RequestOption) (*User, error)

	// List returns full profiles of direct members in server order.
	// A department ID of zero selects the root department.
	List(ctx context.Context, deptID int, opts ...RequestOption) ([]*User, error)

	// ListAll requests full profiles for a department and all its descendants.
	// It preserves server order and repeated accounts. Zero selects the root.
	// See https://youdu.cn/doc#41-111.
	ListAll(ctx context.Context, deptID int, opts ...RequestOption) ([]*User, error)

	// ListSummaries requests only account IDs, names, gender and department IDs.
	// Like List, it returns an empty slice for an empty userList.
	ListSummaries(ctx context.Context, deptID int, opts ...RequestOption) ([]*UserSummary, error)

	// Create adds an account. The server checks account and mobile uniqueness.
	Create(ctx context.Context, req CreateUserRequest, opts ...RequestOption) error

	// Update changes selected profile fields. Supply at least one change.
	Update(ctx context.Context, req UpdateUserRequest, opts ...RequestOption) error

	// UpdatePosition changes a user's position in an existing department.
	// Clearing a position with new("") requires Youdu 2023.3.1 or later.
	UpdatePosition(ctx context.Context, req UpdatePositionRequest, opts ...RequestOption) error

	// SetPasswordChangeRequired controls whether the user must change their
	// password at the next sign-in. Pass false to clear the requirement.
	SetPasswordChangeRequired(ctx context.Context, id string, required bool, opts ...RequestOption) error

	// State reads the activation state. Check err before using the
	// result because zero is also a valid state.
	State(ctx context.Context, id string, opts ...RequestOption) (UserState, error)

	// SetState sets one state for all listed accounts in a single call.
	SetState(ctx context.Context, ids []string, state UserState, opts ...RequestOption) error

	// Delete removes a single account. Although Youdu uses GET for this
	// operation, the SDK treats it as a write and never replays it.
	Delete(ctx context.Context, id string, opts ...RequestOption) error

	// BatchDelete removes 1 to 200 accounts. Larger lists are rejected
	// before sending any request and are never split into batches.
	BatchDelete(ctx context.Context, ids []string, opts ...RequestOption) error

	// Quit marks 1 to 1000 accounts as having left the enterprise.
	// Requires Youdu 2023.2.5 or later.
	Quit(ctx context.Context, accounts []string, opts ...RequestOption) error

	// Restore reinstates one former member by GID (Youdu 2023.2.5)
	// or account (Youdu 2023.3.1). Supply exactly one identifier.
	Restore(ctx context.Context, req RestoreUserRequest, opts ...RequestOption) error

	// SearchQuit looks up former members. Pass an empty account to query all.
	// A successful response can contain just a status. Check [QuitSearchResult.HasData]
	// before using the payload. Requires Youdu 2023.2.5 or later.
	SearchQuit(ctx context.Context, account string, opts ...RequestOption) (*QuitSearchResult, error)

	// SetAvatar encrypts and uploads file for the account. The file name
	// is ignored. Use [AvatarUpload] for an unknown length. The caller owns Reader.
	SetAvatar(ctx context.Context, id string, file UploadFile, opts ...RequestOption) error

	// Avatar downloads the selected size into dst. Both avatar operations
	// respect [WithFileLimit] and use encrypted temporary storage for files
	// of 32 KiB or more. The SDK validates the entire file before writing.
	// A write failure can leave partial output and is never retried.
	// The caller owns dst.
	Avatar(ctx context.Context, id string, size AvatarSize, dst io.Writer, opts ...RequestOption) error
}

const (
	userIDParam        = "userId"
	maxUserFieldLength = 64
)

func validUserID(id string) bool {
	return validAccount(id) && !strings.ContainsRune(id, utf8.RuneError) &&
		utf8.RuneCountInString(id) <= maxUserFieldLength
}

type userService struct{ client *Client }

// DeptPosition describes one of a user's positions in a department.
type DeptPosition struct {
	DeptID   int    `json:"deptId"`
	Position string `json:"position"`
	Weight   int    `json:"weight"` // Higher values rank this position first.
	SortID   int    `json:"sortId"` // Higher values rank this user first in the department.
}

// User is a directory profile returned by [UserService.Get], [UserService.List]
// and [UserService.ListAll].
type User struct {
	ID        string         `json:"userId"`
	Name      string         `json:"name"`
	Gender    int            `json:"gender"` // 0 for male, 1 for female.
	Mobile    string         `json:"mobile"`
	Phone     string         `json:"phone"`
	Email     string         `json:"email"`
	DeptIDs   []int          `json:"dept"`
	Positions []DeptPosition `json:"deptDetail"`
}

// UserSummary is a department member returned by [UserService.ListSummaries].
type UserSummary struct {
	ID      string `json:"userId"`
	Name    string `json:"name"`
	Gender  int    `json:"gender"` // 0 for male, 1 for female.
	DeptIDs []int  `json:"dept"`
}

func (s *userService) Get(ctx context.Context, id string, opts ...RequestOption) (*User, error) {
	if !validUserID(id) {
		return nil, errors.New("youdu: invalid user ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/user/get", accessToken: true, replayable: true}
	var data json.RawMessage
	if err := s.client.do(ctx, op, url.Values{userIDParam: {id}}, &data, opts...); err != nil {
		return nil, err
	}
	user, err := decodeUser[User](data)
	if err != nil {
		return nil, err
	}
	if user.ID != id {
		return nil, errors.New("youdu: unexpected user ID in response")
	}
	return user, nil
}

func (s *userService) List(ctx context.Context, deptID int, opts ...RequestOption) ([]*User, error) {
	return listUsers[User](ctx, s.client, "/cgi/user/list", deptID, opts...)
}

func (s *userService) ListAll(ctx context.Context, deptID int, opts ...RequestOption) ([]*User, error) {
	return listUsers[User](ctx, s.client, "/cgi/dept/user/listall", deptID, opts...)
}

func (s *userService) ListSummaries(ctx context.Context, deptID int, opts ...RequestOption) ([]*UserSummary, error) {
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
	if err := json.Unmarshal(data, &protocol.Fields{userIDParam: &id}); err != nil {
		return nil, err
	}
	if !validUserID(id) {
		return nil, errors.New("youdu: invalid user ID in response")
	}
	var user T
	if err := json.Unmarshal(data, &user); err != nil {
		return nil, err
	}
	return &user, nil
}
