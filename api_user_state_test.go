package youdu_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	statePath       = "enable/state"
	setStatePath    = "enable/stateupdate"
	batchDeletePath = "batchdelete"
	stateKey        = "enableState"
)

func userAccounts(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = strconv.Itoa(10001 + i)
	}
	return ids
}

func TestUserStateDelete(t *testing.T) {
	t.Run("migrated", func(t *testing.T) {
		for _, name := range []string{"DeleteUser", "BatchDeleteUser", "GetUserEnableState", "UpdateUserEnableState"} {
			_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
			assert.False(t, found)
		}
	})
	for i, state := range []youdu.UserState{youdu.UserDisabled, youdu.UserUnactivated, youdu.UserAuthorized} {
		assert.Equal(t, i-1, int(state))
		t.Run(fmt.Sprintf("read %d", state), func(t *testing.T) {
			reply := sessionResult(t, fmt.Sprintf(`{"enableState":%d}`, state))
			var calls atomic.Int32
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				checkUserQuery(t, r, userPath+statePath, userIDField, account, fmt.Sprintf("sample-%d", n))
				if n == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				_, _ = io.WriteString(w, reply)
			}), youdu.WithTokenProvider(&messageProvider{}))
			got, err := client.Users.State(t.Context(), account)
			require.NoError(t, err)
			assert.Equal(t, state, got)
			assert.EqualValues(t, 2, calls.Load())
		})
		t.Run(fmt.Sprintf("set %d", state), func(t *testing.T) {
			ids := []string{"00001", account}
			c := userPostClient(t, setStatePath, map[string]any{"userIdList": ids, stateKey: state}, messageOK)
			require.NoError(t, c.Users.SetState(t.Context(), ids, state))
		})
	}
	t.Run("malformed state", testInvalidStateResult)
	t.Run("invalid input", func(t *testing.T) {
		users := offlineUsers(t)
		ctx := t.Context()
		_, err := users.State(ctx, "")
		assert.Error(t, err)
		assert.Error(t, users.Delete(ctx, " "))
		assert.Error(t, users.SetState(ctx, []string{account}, 2))
		for _, ids := range [][]string{nil, {}, {account, " "}} {
			assert.Error(t, users.SetState(ctx, ids, 0))
			assert.Error(t, users.BatchDelete(ctx, ids))
		}
		assert.Error(t, users.BatchDelete(ctx, userAccounts(201)))
	})
	t.Run("single delete", testSingleDelete)
	t.Run("deadline after receiving delete", func(t *testing.T) {
		var calls atomic.Int32
		c := newMessageClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			checkUserQuery(t, r, userPath+"delete", userIDField, account, "sample-1")
			// The server accepted the delete but hasn't acknowledged it.
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
				t.Error("client did not cancel the delete")
			}
		}), youdu.WithTokenProvider(&messageProvider{}))
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer cancel()
		require.ErrorIs(t, c.Users.Delete(ctx, account), context.DeadlineExceeded)
		assert.EqualValues(t, 1, calls.Load())
	})
	t.Run("batch delete", func(t *testing.T) {
		ids := userAccounts(200)
		c := userPostClient(t, batchDeletePath, map[string]any{"delList": ids}, messageOK)
		require.NoError(t, c.Users.BatchDelete(t.Context(), ids))
	})
	t.Run("writes reject expired token once", func(t *testing.T) {
		ids := []string{account}
		c := userPostClient(t, batchDeletePath, map[string]any{"delList": ids}, mediaTokenError)
		var apiErr *youdu.Error
		require.ErrorAs(t, c.Users.BatchDelete(t.Context(), ids), &apiErr)
		c = userPostClient(t, setStatePath, map[string]any{"userIdList": ids, stateKey: 0}, mediaTokenError)
		require.ErrorAs(t, c.Users.SetState(t.Context(), ids, 0), &apiErr)
	})
}

func testInvalidStateResult(t *testing.T) {
	for _, response := range []string{
		`{}`, `{"enableState":null}`, `{"enableState":2}`,
		`{"enableState":"0"}`, `{"enableState":0,"enableState":1}`,
	} {
		reply := sessionResult(t, response)
		c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, reply)
		}), youdu.WithTokenProvider(&messageProvider{}))
		_, err := c.Users.State(t.Context(), account)
		require.Error(t, err)
	}
}

func testSingleDelete(t *testing.T) {
	const (
		deleted      = "deleted"
		unavailable  = "HTTP 503"
		disconnected = "lost response"
	)
	for _, mode := range []string{deleted, unavailable, disconnected} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				checkUserQuery(t, r, userPath+"delete", userIDField, account, "sample-1")
				assert.Equal(t, "single", r.Header.Get(userHeader))
				switch mode {
				case disconnected:
					panic(http.ErrAbortHandler)
				case unavailable:
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(http.StatusServiceUnavailable)
				default:
					_, _ = io.WriteString(w, messageOK)
				}
			}), youdu.WithTokenProvider(&messageProvider{}))
			err := c.Users.Delete(t.Context(), account, youdu.WithRequestHeader(userHeader, "single"))
			if mode == deleted {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			assert.EqualValues(t, 1, calls.Load())
		})
	}
}
