package youdu

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// SessionService manages multi-user sessions and sends direct and session
// messages through [Client.Sessions]. Create, Get and Update return the
// session reported by Youdu or a nil result on error. Session IDs in requests
// and responses must not contain U+FFFD, even when supplied explicitly.
// Get and Update also reject IDs that differ from the requested ID.
// Use errors.As to inspect a nonzero Youdu status as an [Error].
// See https://youdu.cn/doc#41-142.
type SessionService interface {
	// Create starts a multi-user session with at least three distinct accounts,
	// including the creator. One-to-one conversations need no creation step.
	// The SDK does not retry this write if delivery is uncertain.
	Create(ctx context.Context, req CreateSessionRequest, opts ...RequestOption) (*Session, error)

	// Get looks up a session by its ID. The SDK may retry a
	// transient failure or a rejected access token once.
	Get(ctx context.Context, id string, opts ...RequestOption) (*Session, error)

	// Update changes the title, membership, or both on behalf of the operator.
	// Only the supplied changes are sent. The SDK does not retry this write.
	Update(ctx context.Context, req UpdateSessionRequest, opts ...RequestOption) (*Session, error)

	// Send delivers a message on behalf of the sender account. Use [Direct]
	// for one recipient or [InSession] for an existing multi-user session.
	// Invalid accounts, targets and content fail before token lookup.
	// The SDK does not retry sends. A client supplied via [WithHTTPClient]
	// controls its own retries. Check delivery before resending on failure.
	// See https://youdu.cn/doc#41-143.
	Send(ctx context.Context, sender string, to SessionTarget, body SessionMessage, opts ...RequestOption) error
}

type sessionService struct {
	client *Client
}

// SessionType identifies the kind of conversation returned by Youdu.
type SessionType string

// SessionTypeMulti is the only session type that can be created.
const SessionTypeMulti SessionType = "multi"

// Session is a snapshot of a conversation, including its current members.
type Session struct {
	ID      string      `json:"sessionId"`
	Title   string      `json:"title"`
	Owner   string      `json:"owner"` // Account that created the session.
	Version int64       `json:"version"`
	Type    SessionType `json:"type"`
	Members []string    `json:"member"`
}

// CreateSessionRequest starts a multi-user conversation. Title and Creator
// are required and may each contain up to 64 characters. List each account
// once in Members, including Creator and at least two other accounts.
type CreateSessionRequest struct {
	Title   string   `json:"title"`
	Creator string   `json:"creator"`
	Members []string `json:"member"`
}

// UpdateSessionRequest requires a session ID, an operator account and at
// least one change. A nil Title leaves the title unchanged. A non-nil Title
// is sent verbatim, including an empty string. Empty member lists are omitted.
// Each account may appear only once across both lists.
type UpdateSessionRequest struct {
	ID            string   `json:"sessionId"`
	Operator      string   `json:"opUser"`
	Title         *string  `json:"title,omitempty"`
	AddMembers    []string `json:"addMember,omitempty"`
	RemoveMembers []string `json:"delMember,omitempty"`
}

func (s *sessionService) Create(
	ctx context.Context, req CreateSessionRequest, opts ...RequestOption,
) (*Session, error) {
	const (
		maxCreatorLength = 64
		minMembers       = 3
	)
	if !validMessageTitle(req.Title) {
		return nil, errors.New("youdu: expected a session title of 1 to 64 characters")
	}
	if !validAccount(req.Creator) || utf8.RuneCountInString(req.Creator) > maxCreatorLength {
		return nil, errors.New("youdu: expected a creator account of 1 to 64 characters")
	}
	members, err := sessionMembers(req.Members)
	if err != nil {
		return nil, err
	}
	if len(members) < minMembers || !members[req.Creator] {
		return nil, errors.New("youdu: session requires the creator and at least two other members")
	}
	body := struct {
		CreateSessionRequest
		Type SessionType `json:"type"`
	}{CreateSessionRequest: req, Type: SessionTypeMulti}
	op := operation{method: http.MethodPost, path: "/cgi/session/create", accessToken: true}
	return s.do(ctx, op, "", body, opts...)
}

func (s *sessionService) Get(ctx context.Context, id string, opts ...RequestOption) (*Session, error) {
	if !validSessionID(id) {
		return nil, errors.New("youdu: invalid session ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/session/get", accessToken: true, replayable: true}
	return s.do(ctx, op, id, url.Values{"sessionId": {id}}, opts...)
}

func (s *sessionService) Update(
	ctx context.Context, req UpdateSessionRequest, opts ...RequestOption,
) (*Session, error) {
	if !validSessionID(req.ID) {
		return nil, errors.New("youdu: invalid session ID")
	}
	if !validAccount(req.Operator) {
		return nil, errors.New("youdu: invalid session operator")
	}
	if req.Title == nil && len(req.AddMembers) == 0 && len(req.RemoveMembers) == 0 {
		return nil, errors.New("youdu: missing session changes")
	}
	if req.Title != nil && !utf8.ValidString(*req.Title) {
		return nil, errors.New("youdu: invalid session title")
	}
	if _, err := sessionMembers(req.AddMembers, req.RemoveMembers); err != nil {
		return nil, err
	}
	op := operation{method: http.MethodPost, path: "/cgi/session/update", accessToken: true}
	return s.do(ctx, op, req.ID, req, opts...)
}

// JSON decoding can replace an unpaired surrogate with U+FFFD.
func validSessionID(id string) bool {
	return validMessageField(id) && !strings.ContainsRune(id, utf8.RuneError)
}

// Check additions and removals together so an account cannot be in both.
func sessionMembers(lists ...[]string) (map[string]bool, error) {
	seen := make(map[string]bool)
	for _, accounts := range lists {
		for _, account := range accounts {
			if !validAccount(account) {
				return nil, errors.New("youdu: invalid session member")
			}
			if seen[account] {
				return nil, errors.New("youdu: duplicate session member")
			}
			seen[account] = true
		}
	}
	return seen, nil
}

func (s *sessionService) do(
	ctx context.Context, op operation, expectedID string, in any, opts ...RequestOption,
) (*Session, error) {
	var result Session
	fields := protocol.Fields{
		"sessionId": &result.ID, "title": &result.Title, "owner": &result.Owner,
		"version": &result.Version, "type": &result.Type, "member": &result.Members,
	}
	if err := s.client.do(ctx, op, in, &fields, opts...); err != nil {
		return nil, err
	}
	if !validSessionID(result.ID) {
		return nil, errors.New("youdu: missing session ID in response")
	}
	if expectedID != "" && result.ID != expectedID {
		return nil, errors.New("youdu: unexpected session ID in response")
	}
	return &result, nil
}
