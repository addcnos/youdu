package youdu_test

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	groupCreatePath = "/cgi/group/create"
	groupUpdatePath = "/cgi/group/update"
	groupAddPath    = "/cgi/group/addmember"
	groupRemovePath = "/cgi/group/delmember"
)

func TestGroupsWrite(t *testing.T) {
	t.Run("migrated", func(t *testing.T) {
		checkMigrated(t, "CreateGroup", "UpdateGroup", "DeleteGroup", "AddGroupMember", "DelGroupMember")
	})
	t.Run("create", func(t *testing.T) {
		name := strings.Repeat("群", 32)
		c := directoryPost(t, groupCreatePath, map[string]any{nameKey: name}, sessionResult(t, `{"id":"0012"}`))
		id, err := c.Groups.Create(t.Context(), name)
		require.NoError(t, err)
		assert.Equal(t, groupID, id)
	})
	t.Run("invalid created ID", func(t *testing.T) {
		for _, reply := range []string{`{}`, `{"id":12}`, `{"id":" "}`, `{"id":"a","id":"b"}`} {
			c := directoryPost(t, groupCreatePath, map[string]any{nameKey: groupName}, sessionResult(t, reply))
			id, err := c.Groups.Create(t.Context(), groupName)
			require.Error(t, err)
			assert.Empty(t, id)
		}
	})
	t.Run("rename", func(t *testing.T) {
		c := directoryPost(t, groupUpdatePath, map[string]any{"id": groupID, nameKey: groupName}, messageOK)
		require.NoError(t, c.Groups.Rename(t.Context(), groupID, groupName))
	})
	t.Run("delete does not replay", func(t *testing.T) {
		var calls atomic.Int32
		c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			checkUserQuery(t, r, "/proxy/cgi/group/delete", "id", groupID, directoryToken)
			w.WriteHeader(http.StatusServiceUnavailable)
		}), youdu.WithTokenProvider(&messageProvider{}))
		var apiErr *youdu.Error
		require.ErrorAs(t, c.Groups.Delete(t.Context(), groupID), &apiErr)
		assert.Equal(t, http.StatusServiceUnavailable, apiErr.HTTPStatus)
		assert.EqualValues(t, 1, calls.Load())
	})
	users := []string{account, groupAccount}
	members := map[string]any{"id": groupID, userListKey: users}
	t.Run("add members", func(t *testing.T) {
		c := directoryPost(t, groupAddPath, members, messageOK)
		require.NoError(t, c.Groups.AddMembers(t.Context(), groupID, users))
	})
	t.Run("remove members", func(t *testing.T) {
		c := directoryPost(t, groupRemovePath, members, messageOK)
		require.NoError(t, c.Groups.RemoveMembers(t.Context(), groupID, users))
	})
	t.Run("reject before sending", func(t *testing.T) {
		g := invalidDirectoryClient(t).Groups
		ctx := t.Context()
		for _, name := range []string{" ", "\xff", strings.Repeat("群", 33)} {
			_, err := g.Create(ctx, name)
			assert.Error(t, err)
			assert.Error(t, g.Rename(ctx, groupID, name))
		}
		assert.Error(t, g.Rename(ctx, "", groupName))
		assert.Error(t, g.Delete(ctx, " "))
		assert.Error(t, g.AddMembers(ctx, "", users))
		assert.Error(t, g.RemoveMembers(ctx, "", users))
		for _, ids := range [][]string{nil, {}, {" "}, {account, ""}} {
			assert.Error(t, g.AddMembers(ctx, groupID, ids))
			assert.Error(t, g.RemoveMembers(ctx, groupID, ids))
		}
	})
	t.Run("reject without replay", func(t *testing.T) {
		ctx := t.Context()
		var apiErr *youdu.Error
		create := directoryPost(t, groupCreatePath, map[string]any{nameKey: groupName}, mediaTokenError)
		id, err := create.Groups.Create(ctx, groupName)
		require.ErrorAs(t, err, &apiErr)
		assert.Empty(t, id)
		update := directoryPost(t, groupUpdatePath, map[string]any{"id": groupID, nameKey: groupName}, mediaTokenError)
		require.ErrorAs(t, update.Groups.Rename(ctx, groupID, groupName), &apiErr)
		add := directoryPost(t, groupAddPath, members, mediaTokenError)
		require.ErrorAs(t, add.Groups.AddMembers(ctx, groupID, users), &apiErr)
		remove := directoryPost(t, groupRemovePath, members, mediaTokenError)
		require.ErrorAs(t, remove.Groups.RemoveMembers(ctx, groupID, users), &apiErr)
	})
}
