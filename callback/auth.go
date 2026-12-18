package callback

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	authKind    = "auth"
	passwordKey = "passwd"
)

// AuthRequest is a login attempt from a third-party authentication callback.
// Password contains the user's original password. Never log or persist it.
// See https://youdu.cn/doc#41-148.
type AuthRequest struct {
	redacted
	UserID     string // The requesting account (fromUser).
	Password   string `json:"-"`
	PackageID  string
	CreateTime int64 // Unix seconds.
}

// ParseAuth reads a login request from a verified [Codec.Parse] event.
// The password is passed through without trimming or hashing. Malformed
// requests return a nil result and an error without any credential details.
func ParseAuth(ev *Event) (*AuthRequest, error) {
	if ev == nil || ev.Kind != authKind || ev.CreateTime <= 0 || !validText(ev.FromUser) || !validPackageID(ev.PackageID) {
		return nil, errInvalidEvent
	}
	req := &AuthRequest{UserID: ev.FromUser, PackageID: ev.PackageID, CreateTime: ev.CreateTime}
	var kind string
	fields := messageFields(&kind)
	fields[passwordKey] = &req.Password
	if json.Unmarshal(ev.Raw, &fields) != nil || kind != authKind || req.Password == "" ||
		strings.ContainsRune(req.Password, utf8.RuneError) {
		return nil, errInvalidEvent
	}
	return req, nil
}

// AuthResult is the verifier's decision. Its zero value fails closed.
// Use [AuthResult.Reply] to convert it to a Youdu response.
type AuthResult int

const (
	AuthInternalError   AuthResult = iota // The verifier could not determine the outcome.
	AuthAccepted                          // The verifier authenticated the account.
	AuthRejected                          // The supplied password was rejected.
	AuthAccountNotFound                   // The account does not exist.
)

// Reply maps the decision to the global codes documented at
// https://youdu.cn/doc#41-127. Unknown values produce an internal error.
func (result AuthResult) Reply() Reply {
	const (
		accountNotFound = 300001
		authFailed      = 300002
		internalError   = -1
	)
	switch result {
	case AuthAccepted:
		return Success()
	case AuthRejected:
		return Failure(authFailed, "authentication failed")
	case AuthAccountNotFound:
		return Failure(accountNotFound, "account not found")
	default:
		return Failure(internalError, "internal error")
	}
}

// AuthFunc verifies a login synchronously. Return [AuthAccepted] and nil
// only after verifying the password. Use [AuthRejected] or [AuthAccountNotFound]
// with a nil error for normal denials. Honor context cancellation and set a
// deadline on external lookups. The verifier may run concurrently.
type AuthFunc func(context.Context, *AuthRequest) (AuthResult, error)

// NewAuthHandler serves one application's login callbacks. It waits for
// verify before replying. A nil verifier, error or panic becomes an internal
// error without exposing details. A canceled request cannot authorize login.
func NewAuthHandler(codec *Codec, verify AuthFunc) http.Handler {
	return endpoint{codec: codec, dispatch: func(ctx context.Context, ev *Event) (Reply, int) {
		req, err := ParseAuth(ev)
		if err != nil {
			return Reply{}, http.StatusBadRequest
		}
		return verify.check(ctx, req).Reply(), http.StatusOK
	}}
}

func (verify AuthFunc) check(ctx context.Context, req *AuthRequest) (result AuthResult) {
	if verify == nil {
		return AuthInternalError
	}
	// Prevent net/http from logging a panic containing a password.
	defer func() {
		if recover() != nil {
			result = AuthInternalError
		}
	}()
	result, err := verify(ctx, req)
	if err != nil {
		return AuthInternalError
	}
	return result
}
