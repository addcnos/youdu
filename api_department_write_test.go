package youdu_test

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	deptCreatePath = "/cgi/dept/create"
	deptUpdatePath = "/cgi/dept/update"
	deptSortPath   = "/cgi/dept/sort"
	deptParentKey  = "parentId"
	deptSortKey    = "sortId"
	behindKey      = "behindDeptId"
	deptName       = "研发部"
)

func directoryPost(t *testing.T, path string, want map[string]any, reply string) *youdu.Client {
	t.Helper()
	var calls atomic.Int32
	t.Cleanup(func() { assert.EqualValues(t, 1, calls.Load()) })
	return newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "/proxy"+path, r.URL.Path)
		assert.True(t, r.URL.RawQuery == "accessToken="+directoryToken)
		checkEncryptedPost(t, r, want)
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}))
}

func TestDepartmentWrite(t *testing.T) {
	t.Run("migrated", func(t *testing.T) { checkMigrated(t, "CreateDept", "UpdateDept", "DeleteDept") })
	t.Run("create under root", func(t *testing.T) {
		want := map[string]any{nameKey: deptName, deptParentKey: 0}
		c := directoryPost(t, deptCreatePath, want, sessionResult(t, `{"id":1000}`))
		id, err := c.Departments.Create(t.Context(), youdu.CreateDepartmentRequest{Name: deptName})
		require.NoError(t, err)
		assert.Equal(t, 1000, id)
	})
	t.Run("create with alias", func(t *testing.T) {
		name := strings.Repeat("研", 32)
		want := map[string]any{"id": 8, nameKey: name, deptParentKey: 7, deptSortKey: 0, aliasParam: directoryAlias}
		c := directoryPost(t, deptCreatePath, want, sessionResult(t, `{"id":8}`))
		id, err := c.Departments.Create(t.Context(), youdu.CreateDepartmentRequest{
			ID: 8, Name: name, ParentID: 7, SortID: new(0), Alias: directoryAlias,
		})
		require.NoError(t, err)
		assert.Equal(t, 8, id)
	})
	t.Run("invalid created ID", func(t *testing.T) {
		for _, data := range []string{`{}`, `{"id":0}`, `{"id":5,"id":4}`} {
			want := map[string]any{nameKey: deptName, deptParentKey: 0}
			c := directoryPost(t, deptCreatePath, want, sessionResult(t, data))
			_, err := c.Departments.Create(t.Context(), youdu.CreateDepartmentRequest{Name: deptName})
			require.Error(t, err)
		}
	})
	t.Run("move to root", func(t *testing.T) {
		c := directoryPost(t, deptUpdatePath, map[string]any{"id": 7, deptParentKey: 0, deptSortKey: 0}, messageOK)
		err := c.Departments.Update(t.Context(), youdu.UpdateDepartmentRequest{ID: 7, ParentID: new(0), SortID: new(0)})
		require.NoError(t, err)
	})
	t.Run("rename and alias", func(t *testing.T) {
		want := map[string]any{"id": 7, nameKey: deptName, aliasParam: directoryAlias}
		c := directoryPost(t, deptUpdatePath, want, messageOK)
		req := youdu.UpdateDepartmentRequest{ID: 7, Name: new(deptName), Alias: new(directoryAlias)}
		require.NoError(t, c.Departments.Update(t.Context(), req))
	})
	t.Run("sort behind or first", func(t *testing.T) {
		for _, behind := range []int{1001, 0} {
			c := directoryPost(t, deptSortPath, map[string]any{"id": 1000, behindKey: behind}, messageOK)
			require.NoError(t, c.Departments.MoveAfter(t.Context(), 1000, behind))
		}
	})
	t.Run("delete lost reply", func(t *testing.T) {
		var calls atomic.Int32
		c := newMessageClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			checkUserQuery(t, r, "/proxy/cgi/dept/delete", "id", "7", directoryToken)
			panic(http.ErrAbortHandler)
		}), youdu.WithTokenProvider(&messageProvider{}))
		require.Error(t, c.Departments.Delete(t.Context(), 7))
		assert.EqualValues(t, 1, calls.Load())
	})
	t.Run("reject before sending", testInvalidDepartmentWrites)
	t.Run("no replay on token error", func(t *testing.T) {
		c := directoryPost(t, deptSortPath, map[string]any{"id": 1, behindKey: 0}, mediaTokenError)
		var apiErr *youdu.Error
		require.ErrorAs(t, c.Departments.MoveAfter(t.Context(), 1, 0), &apiErr)
	})
}

func testInvalidDepartmentWrites(t *testing.T) {
	d := invalidDirectoryClient(t).Departments
	ctx := t.Context()
	for _, req := range []youdu.CreateDepartmentRequest{
		{},
		{Name: strings.Repeat("研", 33)},
		{Name: deptName, Alias: " "},
		{Name: deptName, ParentID: -1},
		{Name: deptName, ID: -1},
		{Name: deptName, ID: 7, ParentID: 7},
	} {
		_, err := d.Create(ctx, req)
		assert.Error(t, err)
	}
	for _, req := range []youdu.UpdateDepartmentRequest{
		{Name: new(deptName)},
		{ID: 7},
		{ID: 7, ParentID: new(-1)},
		{ID: 7, ParentID: new(7)},
		{ID: 7, Name: new("")},
		{ID: 7, Alias: new("")},
	} {
		assert.Error(t, d.Update(ctx, req))
	}
	assert.Error(t, d.Delete(ctx, 0))
	assert.Error(t, d.MoveAfter(ctx, 0, 1))
	assert.Error(t, d.MoveAfter(ctx, 1, -1))
	assert.Error(t, d.MoveAfter(ctx, 7, 7))
}
