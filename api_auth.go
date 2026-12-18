package youdu

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
)

// AuthService configures how an account signs in through [Client.Auth].
// Use [SSOService.Identify] to verify an existing sign-in token.
// See https://youdu.cn/doc#41-148.
type AuthService interface {
	// Set changes authentication for one account. Configure a working login
	// callback before enabling third-party authentication. The SDK does not
	// replay this write. Use errors.As with [Error] to inspect a rejection.
	Set(ctx context.Context, req SetAuthRequest, opts ...RequestOption) error
}

type authService struct{ client *Client }

// AuthType selects the authority that verifies a user's credentials.
type AuthType int

const (
	AuthLocal      AuthType = 0 // Youdu verifies the credentials.
	AuthThirdParty AuthType = 2 // The application verifies them by callback.
)

func (a AuthType) valid() bool { return a == AuthLocal || a == AuthThirdParty }

// SetAuthRequest always sends AuthType, including zero for local authentication.
// PasswordHash is optional. Supply the precomputed passwd value required by
// your server. The SDK passes it through unchanged. Never pass plaintext.
type SetAuthRequest struct {
	sensitiveFields
	UserID       string   `json:"userId"`
	AuthType     AuthType `json:"authType"`
	PasswordHash string   `json:"passwd,omitempty"`
}

func (s *authService) Set(ctx context.Context, req SetAuthRequest, opts ...RequestOption) error {
	if !validUserID(req.UserID) || !req.AuthType.valid() {
		return errors.New("youdu: invalid user ID or authentication type")
	}
	if req.PasswordHash != "" && !validDirectoryKey(req.PasswordHash) {
		return errors.New("youdu: invalid password hash")
	}
	op := operation{method: http.MethodPost, path: "/cgi/user/setauth", accessToken: true}
	err := s.client.do(ctx, op, req, nil, opts...)
	if err != nil && req.PasswordHash != "" {
		return credentialError(err)
	}
	return err
}

// Keep fmt and structured logs safe while leaving JSON wire encoding intact.
type sensitiveFields struct{}

func (sensitiveFields) String() string         { return "[REDACTED]" }
func (s sensitiveFields) GoString() string     { return s.String() }
func (s sensitiveFields) LogValue() slog.Value { return slog.StringValue(s.String()) }
