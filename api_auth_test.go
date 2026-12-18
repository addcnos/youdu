package youdu_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	authPath    = "/cgi/user/setauth"
	authKey     = "authType"
	passwordKey = "passwd"
	sampleHash  = "synthetic-hash-397"
)

func checkCredentialLogs(t *testing.T, value any, secrets ...string) {
	t.Helper()
	var logs bytes.Buffer
	_, _ = fmt.Fprintf(&logs, "%v %+v %#v", value, value, value)
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("test", "value", value)
	for _, secret := range secrets {
		assert.False(t, strings.Contains(logs.String(), secret), "credential exposed in formatted output")
	}
}

func TestSetAuth(t *testing.T) {
	t.Run("local zero", func(t *testing.T) {
		want := map[string]any{userIDField: account, authKey: 0}
		c := directoryPost(t, authPath, want, messageOK)
		err := c.Auth.Set(t.Context(), youdu.SetAuthRequest{UserID: account, AuthType: youdu.AuthLocal})
		require.NoError(t, err)
	})
	req := youdu.SetAuthRequest{UserID: account, AuthType: youdu.AuthThirdParty, PasswordHash: sampleHash}
	want := map[string]any{userIDField: account, authKey: 2, passwordKey: sampleHash}
	t.Run("third party", func(t *testing.T) {
		c := directoryPost(t, authPath, want, messageOK)
		require.NoError(t, c.Auth.Set(t.Context(), req))
		checkCredentialLogs(t, req, sampleHash)
	})
	t.Run("reject before sending", func(t *testing.T) {
		c := invalidDirectoryClient(t)
		for _, bad := range []youdu.SetAuthRequest{
			{},
			{UserID: " "},
			{UserID: account, AuthType: 1},
			{UserID: account, PasswordHash: " "},
			{UserID: account, PasswordHash: "\xff"},
		} {
			require.Error(t, c.Auth.Set(t.Context(), bad))
		}
	})
	t.Run("redact rejection without replay", func(t *testing.T) {
		c := directoryPost(t, authPath, want, `{"errcode":100002,"errmsg":"denied `+sampleHash+`"}`)
		err := c.Auth.Set(t.Context(), req)
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, 100002, apiErr.Code)
		assert.Equal(t, http.StatusOK, apiErr.HTTPStatus)
		checkCredentialLogs(t, err, sampleHash)
		assert.False(t, strings.Contains(apiErr.Message, sampleHash))
	})
	t.Run("timeout", func(t *testing.T) {
		var calls atomic.Int32
		transport := ssoTransport(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			assert.Equal(t, "auth", r.Header.Get(directoryHeader))
			_ = r.Body.Close()
			return nil, fmt.Errorf("%s: %w", sampleHash, context.DeadlineExceeded)
		})
		c := newSSOClient(t, "https://example.invalid", youdu.WithTokenProvider(&messageProvider{}),
			youdu.WithHTTPClient(&http.Client{Transport: transport}))
		err := c.Auth.Set(t.Context(), req, youdu.WithRequestHeader(directoryHeader, "auth"))
		require.ErrorIs(t, err, context.DeadlineExceeded)
		checkCredentialLogs(t, err, sampleHash)
		assert.EqualValues(t, 1, calls.Load())
	})
	t.Run("option errors retain timeout and hide credentials", func(t *testing.T) {
		c := newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Error("rejected request reached server")
		}), youdu.WithTokenProvider(&messageProvider{}))
		fail := func(cause error) error {
			opt := youdu.RequestOptionFunc(func(*http.Request) error { return cause })
			err := c.Auth.Set(t.Context(), req, opt)
			require.Error(t, err)
			for current := err; current != nil; current = errors.Unwrap(current) {
				checkCredentialLogs(t, current, sampleHash)
			}
			return err
		}
		err := fail(&url.Error{Op: sampleHash, URL: "https://example.invalid/" + sampleHash, Err: context.DeadlineExceeded})
		var urlErr *url.Error
		require.ErrorAs(t, err, &urlErr)
		assert.True(t, urlErr.Timeout())
		assert.ErrorIs(t, err, context.DeadlineExceeded)
		cause := textproto.ProtocolError(sampleHash)
		assert.ErrorIs(t, fail(cause), cause)
	})
}
