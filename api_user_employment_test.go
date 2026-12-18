package youdu_test

import (
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	quitPath       = "quit"
	restorePath    = "restore"
	quitSearchPath = "quit/search"
	accountKey     = "account"
	buinKey        = "buin"
)

func TestEmployment(t *testing.T) {
	t.Run("quit 1000", func(t *testing.T) {
		ids := userAccounts(1000)
		c := userPostClient(t, quitPath, map[string]any{buinKey: 123, "accList": ids}, messageOK)
		require.NoError(t, c.Users.Quit(t.Context(), ids))
	})
	t.Run("restore by GID", func(t *testing.T) {
		const gid = 4294967297
		c := userPostClient(t, restorePath, map[string]any{buinKey: 123, "gid": int64(gid)}, messageOK)
		require.NoError(t, c.Users.Restore(t.Context(), youdu.RestoreUserRequest{GID: gid}))
	})
	t.Run("restore by account", func(t *testing.T) {
		c := userPostClient(t, restorePath, map[string]any{buinKey: 123, accountKey: "0001"}, messageOK)
		require.NoError(t, c.Users.Restore(t.Context(), youdu.RestoreUserRequest{Account: "0001"}))
	})
	t.Run("invalid input", func(t *testing.T) {
		users := offlineUsers(t)
		ctx := t.Context()
		for _, ids := range [][]string{nil, {account, " "}, userAccounts(1001)} {
			assert.Error(t, users.Quit(ctx, ids))
		}
		for _, req := range []youdu.RestoreUserRequest{
			{}, {GID: -1}, {GID: 1, Account: account}, {Account: " "}, {GID: -1, Account: account},
		} {
			assert.Error(t, users.Restore(ctx, req))
		}
		result, err := users.SearchQuit(ctx, " ")
		assert.Error(t, err)
		assert.Nil(t, result)
	})
	t.Run("status only for all accounts", func(t *testing.T) {
		c := userPostClient(t, quitSearchPath, map[string]any{buinKey: 123}, messageOK)
		result, err := c.Users.SearchQuit(t.Context(), "")
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.False(t, result.HasData())
		assert.Nil(t, result.Data)
	})
	t.Run("raw data", func(t *testing.T) {
		for _, data := range []string{`[]`, `{"opaque":[{"gid":9007199254740993}]}`} {
			reply := sessionResult(t, data)
			c := userPostClient(t, quitSearchPath, map[string]any{buinKey: 123, accountKey: account}, reply)
			result, err := c.Users.SearchQuit(t.Context(), account)
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.True(t, result.HasData())
			assert.True(t, string(result.Data) == data, "unexpected search data")
		}
	})
	t.Run("invalid response", func(t *testing.T) {
		for _, reply := range []string{
			fileFailure, `{"errcode":0,"encrypt":""}`, sessionResult(t, "null"), sessionResult(t, "{"),
		} {
			c := userPostClient(t, quitSearchPath, map[string]any{buinKey: 123}, reply)
			result, err := c.Users.SearchQuit(t.Context(), "")
			require.Error(t, err)
			assert.Nil(t, result)
		}
	})
	t.Run("write failures", func(t *testing.T) {
		c := userPostClient(t, quitPath, map[string]any{buinKey: 123, "accList": []string{account}}, mediaTokenError)
		var apiErr *youdu.Error
		require.ErrorAs(t, c.Users.Quit(t.Context(), []string{account}), &apiErr)
		c = userPostClient(t, restorePath, map[string]any{buinKey: 123, accountKey: account}, mediaTokenError)
		require.ErrorAs(t, c.Users.Restore(t.Context(), youdu.RestoreUserRequest{Account: account}), &apiErr)
	})
	t.Run("retry search", testQuitSearchRetry)
}

func testQuitSearchRetry(t *testing.T) {
	var calls atomic.Int32
	reply := sessionResult(t, `[]`)
	c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		assert.Equal(t, userPath+quitSearchPath, r.URL.Path)
		assert.Equal(t, "employment", r.Header.Get(userHeader))
		assert.True(t, r.URL.RawQuery == fmt.Sprintf("accessToken=sample-%d", n))
		checkEncryptedPost(t, r, map[string]any{buinKey: 123, accountKey: account})
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, mediaTokenError)
			return
		}
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}))
	result, err := c.Users.SearchQuit(t.Context(), account, youdu.WithRequestHeader(userHeader, "employment"))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.HasData())
	assert.EqualValues(t, 2, calls.Load())
}
