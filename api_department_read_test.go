package youdu_test

import (
	"io"
	"net/http"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	departmentListPath  = "/cgi/dept/list"
	departmentAliasPath = "/cgi/dept/getid"
	directoryHeader     = "X-Directory-Test"
	directoryAlias      = "产品 & R+D/5"
	directoryToken      = "sample-1"
	aliasParam          = "alias"
)

// directoryGet checks the actual wire request and requires exactly one call.
func directoryGet(t *testing.T, path string, query url.Values, reply string) *youdu.Client {
	t.Helper()
	var calls atomic.Int32
	t.Cleanup(func() { assert.EqualValues(t, 1, calls.Load()) })
	return newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "/proxy"+path, r.URL.Path)
		params := r.URL.Query()
		assert.True(t, params.Get("accessToken") == directoryToken && len(params["accessToken"]) == 1)
		params.Del("accessToken")
		assert.True(t, params.Encode() == query.Encode(), "incorrect query parameters")

		assert.Equal(t, http.MethodGet, r.Method)
		data, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Empty(t, data)

		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}))
}

func invalidDirectoryClient(t *testing.T) *youdu.Client {
	t.Helper()
	provider := &messageProvider{}
	t.Cleanup(func() { assert.Zero(t, provider.lookups.Load()) })
	return newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("invalid directory input reached the server")
	}), youdu.WithTokenProvider(provider))
}

func checkMigrated(t *testing.T, methods ...string) {
	t.Helper()
	for _, name := range methods {
		_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
		assert.False(t, found, "legacy Client.%s still exposed", name)
	}
}

func TestDepartmentRead(t *testing.T) {
	t.Run("migrated", func(t *testing.T) { checkMigrated(t, "GetDeptList", "GetDeptAliasList", "GetDeptIDByAlias") })
	t.Run("root and children", func(t *testing.T) {
		reply := sessionResult(t, `{"deptList":[{"id":0,"name":"根","parentId":0,"sortId":0},
   {"id":7,"name":"财务","parentId":0,"sortId":5}]}`)
		c := directoryGet(t, departmentListPath, url.Values{"id": {"0"}}, reply)
		departments, err := c.Departments.List(t.Context(), 0)
		require.NoError(t, err)
		assert.Equal(t, []*youdu.Department{{ID: 0, Name: "根"}, {ID: 7, Name: "财务", ParentID: 0, SortID: 5}}, departments)
	})
	t.Run("all aliases", func(t *testing.T) {
		reply := sessionResult(t, `{"aliasList":[{"id":7,"alias":"a"},{"id":8,"alias":"b"}]}`)
		c := directoryGet(t, departmentAliasPath, nil, reply)
		aliases, err := c.Departments.Aliases(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []*youdu.DepartmentAlias{{ID: 7, Alias: "a"}, {ID: 8, Alias: "b"}}, aliases)
	})
	t.Run("single alias", func(t *testing.T) {
		c := directoryGet(t, departmentAliasPath, url.Values{aliasParam: {directoryAlias}}, sessionResult(t, `{"id":7}`))
		id, err := c.Departments.IDByAlias(t.Context(), directoryAlias)
		require.NoError(t, err)
		assert.Equal(t, 7, id)
	})
	t.Run("empty lists", func(t *testing.T) {
		c := directoryGet(t, departmentListPath, url.Values{"id": {"7"}}, sessionResult(t, `{"deptList":[]}`))
		depts, err := c.Departments.List(t.Context(), 7)
		require.NoError(t, err)
		assert.Equal(t, []*youdu.Department{}, depts)
		c = directoryGet(t, departmentAliasPath, nil, sessionResult(t, `{"aliasList":[]}`))
		aliases, err := c.Departments.Aliases(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []*youdu.DepartmentAlias{}, aliases)
	})
	t.Run("invalid input", func(t *testing.T) {
		c := invalidDirectoryClient(t)
		_, err := c.Departments.List(t.Context(), -1)
		assert.Error(t, err)
		for _, alias := range []string{"", " ", "\xff"} {
			_, err = c.Departments.IDByAlias(t.Context(), alias)
			assert.Error(t, err)
		}
	})
	t.Run("wrong shape", testInvalidDepartmentResults)
	t.Run("retry with options", testDepartmentRetry)
}

func testInvalidDepartmentResults(t *testing.T) {
	for _, data := range []string{
		`{}`, `{"id":null}`, `{"id":-1}`, `{"aliasList":[]}`, `{"id":1,"ID":0}`, `{"id":1,"aliasList":[]}`,
	} {
		c := directoryGet(t, departmentAliasPath, url.Values{aliasParam: {directoryAlias}}, sessionResult(t, data))
		_, err := c.Departments.IDByAlias(t.Context(), directoryAlias)
		assert.Error(t, err)
	}
	for _, data := range []string{
		`{"id":2}`, `{"aliasList":null}`, `{"aliasList":[null]}`, `{"aliasList":[{"alias":"x"}]}`,
	} {
		c := directoryGet(t, departmentAliasPath, nil, sessionResult(t, data))
		list, err := c.Departments.Aliases(t.Context())
		assert.Error(t, err)
		assert.Nil(t, list)
	}
	for _, data := range []string{`{"deptList":null}`, `{"deptList":[null]}`, `{"deptList":[{"name":"x"}]}`} {
		c := directoryGet(t, departmentListPath, url.Values{"id": {"0"}}, sessionResult(t, data))
		list, err := c.Departments.List(t.Context(), 0)
		assert.Error(t, err)
		assert.Nil(t, list)
	}
}

func testDepartmentRetry(t *testing.T) {
	var calls atomic.Int32
	reply := sessionResult(t, `{"id":0}`)
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, directoryAlias, r.URL.Query().Get(aliasParam))
		assert.Equal(t, "lookup", r.Header.Get(directoryHeader))
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}))
	opt := youdu.WithRequestHeader(directoryHeader, "lookup")
	id, err := client.Departments.IDByAlias(t.Context(), directoryAlias, opt)
	require.NoError(t, err)
	assert.Zero(t, id)
	assert.EqualValues(t, 2, calls.Load())
}
