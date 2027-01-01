package youdu_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	userGetPath     = "/proxy/cgi/user/get"
	userListPath    = "/proxy/cgi/user/list"
	userListAllPath = "/proxy/cgi/dept/user/listall"
	userSimplePath  = "/proxy/cgi/user/simplelist"
	userHeader      = "X-Directory-Query"
	userProfile     = `{"userId":"10001","name":"测试","gender":1,"mobile":"0123","phone":"0001",
		"email":"member@example.org","dept":[7,9],"deptDetail":[
		{"deptId":7,"position":"研发","weight":3,"sortId":4},
		{"deptId":9,"position":"测试","weight":4,"sortId":2}]}`
	userBrief    = `{"userId":"10001","name":"测试","gender":1,"dept":[7,9]}`
	secondMember = `{"userId":"00002","name":"","gender":0,"dept":[7]}`
)

func TestUsersRead(t *testing.T) {
	t.Run("typed entry points", testLegacyUserQueries)
	t.Run("get then send", testUserGetAndSend)
	t.Run("encoded account", testUserEncodedID)
	t.Run("list", testUserList)
	t.Run("list all preserves descendant and repeated accounts", testUserListAll)
	t.Run("list simple", testUserListSummaries)
	t.Run("empty department", testEmptyDepartment)
	t.Run("unknown account", testUnknownUser)
	t.Run("unexpected account", func(t *testing.T) {
		reply := sessionResult(t, secondMember)
		c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, reply)
		}), youdu.WithTokenProvider(&messageProvider{}))
		user, err := c.Users.Get(t.Context(), account)
		require.Error(t, err)
		assert.Nil(t, user)
	})
	t.Run("invalid input", testInvalidUserQuery)
	t.Run("invalid response", testInvalidUserResponse)
}

func checkUserQuery(t *testing.T, r *http.Request, path, key, value, token string) {
	t.Helper()
	assert.Equal(t, http.MethodGet, r.Method)
	assert.Equal(t, path, r.URL.Path)
	want := "accessToken=" + url.QueryEscape(token) + "&" + key + "=" + url.QueryEscape(value)
	assert.True(t, r.URL.RawQuery == want, "unexpected user query")
	body, err := io.ReadAll(r.Body)
	assert.NoError(t, err)
	assert.Zero(t, len(body))
}

func checkUserDetail(t *testing.T, u *youdu.User) {
	t.Helper()
	require.NotNil(t, u)
	assert.True(t, u.ID == account && u.Name == "测试" && u.Gender == 1)
	assert.True(t, u.Mobile == "0123" && u.Phone == "0001" && u.Email == "member@example.org")
	assert.Equal(t, []int{7, 9}, u.DeptIDs)
	require.Len(t, u.Positions, 2)
	first, second := u.Positions[0], u.Positions[1]
	assert.True(t, first.DeptID == 7 && first.Position == "研发" && first.Weight == 3 && first.SortID == 4)
	assert.True(t, second.DeptID == 9 && second.Position == "测试" && second.Weight == 4 && second.SortID == 2)
}

func testUserGetAndSend(t *testing.T) {
	const token = "directory+& /"
	issued := sessionResult(t, `{"accessToken":"`+token+`","expireIn":7200}`)
	profile := sessionResult(t, userProfile)
	var fetches, gets, sends atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /proxy/cgi/gettoken", func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		assert.Empty(t, r.Header.Get(userHeader))
		assert.True(t, r.URL.RawQuery == "")
		_, _ = io.WriteString(w, issued)
	})
	mux.HandleFunc("GET "+userGetPath, func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		checkUserQuery(t, r, userGetPath, "userId", account, token)
		assert.Equal(t, "profile", r.Header.Get(userHeader))
		_, _ = io.WriteString(w, profile)
	})
	mux.HandleFunc("POST "+messagePath, func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		assert.Empty(t, r.Header.Get(userHeader))
		assert.True(t, r.URL.RawQuery == "accessToken="+url.QueryEscape(token))
		checkText(t, r, account, "", greeting)
		_, _ = io.WriteString(w, messageOK)
	})
	client := newMessageClient(t, mux)
	u, err := client.Users.Get(t.Context(), account, youdu.WithRequestHeader(userHeader, "profile"))
	require.NoError(t, err)
	checkUserDetail(t, u)
	require.NoError(t, client.Messages.Send(t.Context(), youdu.ToUser(u.ID), youdu.Text(greeting)))
	assert.EqualValues(t, 1, fetches.Load())
	assert.EqualValues(t, 1, gets.Load())
	assert.EqualValues(t, 1, sends.Load())
}

func testUserEncodedID(t *testing.T) {
	const id = "甲+ &/=?%#"
	reply := sessionResult(t, fmt.Sprintf(`{"userId":%q}`, id))
	provider := &messageProvider{}
	c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkUserQuery(t, r, userGetPath, "userId", id, "sample-1")
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(provider))
	user, err := c.Users.Get(t.Context(), id)
	require.NoError(t, err)
	require.NotNil(t, user)
	assert.True(t, user.ID == id)
	assert.EqualValues(t, 1, provider.lookups.Load())
}

func memberClient(t *testing.T, path string, members ...string) *youdu.Client {
	t.Helper()
	result := sessionResult(t, `{"userList":[`+strings.Join(members, ",")+`]}`)
	provider := &messageProvider{}
	var requests atomic.Int32
	c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		checkUserQuery(t, r, path, "deptId", "7", fmt.Sprintf("sample-%d", n))
		assert.Equal(t, "members", r.Header.Get(userHeader))
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, mediaTokenError)
			return
		}
		_, _ = io.WriteString(w, result)
	}), youdu.WithTokenProvider(provider))
	t.Cleanup(func() {
		assert.EqualValues(t, 2, requests.Load())
		assert.EqualValues(t, 1, provider.invalidations.Load())
	})
	return c
}

func requireMemberPair[T any](t *testing.T, members []*T) {
	t.Helper()
	require.Len(t, members, 2)
	require.NotNil(t, members[0])
	require.NotNil(t, members[1])
	require.NotSame(t, members[0], members[1])
}

func testUserList(t *testing.T) {
	c := memberClient(t, userListPath, userProfile, secondMember)
	users, err := c.Users.List(t.Context(), 7, youdu.WithRequestHeader(userHeader, "members"))
	require.NoError(t, err)
	requireMemberPair(t, users)
	checkUserDetail(t, users[0])
	assert.True(t, users[1].ID == "00002" && users[1].Gender == 0 && users[1].Name == "")
}

func testUserListAll(t *testing.T) {
	const child = `{"gid":123,"userId":"00002","name":"子部门成员","dept":[9],
		"deptDetail":[{"deptId":9,"position":"开发"}]}`
	c := memberClient(t, userListAllPath, userProfile, child, secondMember)
	users, err := c.Users.ListAll(t.Context(), 7, youdu.WithRequestHeader(userHeader, "members"))
	require.NoError(t, err)
	require.Len(t, users, 3)
	checkUserDetail(t, users[0])
	requireMemberPair(t, users[1:])
	assert.Equal(t, "00002", users[1].ID)
	assert.Equal(t, []int{9}, users[1].DeptIDs)
	assert.Equal(t, []youdu.DeptPosition{{DeptID: 9, Position: "开发"}}, users[1].Positions)
	assert.Equal(t, "00002", users[2].ID)
	assert.Equal(t, []int{7}, users[2].DeptIDs)
}

func testUserListSummaries(t *testing.T) {
	c := memberClient(t, userSimplePath, userBrief, secondMember)
	users, err := c.Users.ListSummaries(t.Context(), 7, youdu.WithRequestHeader(userHeader, "members"))
	require.NoError(t, err)
	requireMemberPair(t, users)
	first := users[0]
	assert.True(t, first.ID == account && first.Name == "测试" && first.Gender == 1)
	assert.Equal(t, []int{7, 9}, first.DeptIDs)
	assert.True(t, users[1].ID == "00002")
}

func testEmptyDepartment(t *testing.T) {
	reply := sessionResult(t, `{"userList":[]}`)
	var calls atomic.Int32
	c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		path := userListPath
		switch n {
		case 2:
			path = userSimplePath
		case 3:
			path = userListAllPath
		}
		checkUserQuery(t, r, path, "deptId", "0", fmt.Sprintf("sample-%d", n))
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}))
	users, err := c.Users.List(t.Context(), 0)
	require.NoError(t, err)
	assert.NotNil(t, users)
	assert.Empty(t, users)
	simple, err := c.Users.ListSummaries(t.Context(), 0)
	require.NoError(t, err)
	assert.NotNil(t, simple)
	assert.Empty(t, simple)
	all, err := c.Users.ListAll(t.Context(), 0)
	require.NoError(t, err)
	assert.NotNil(t, all)
	assert.Empty(t, all)
	assert.EqualValues(t, 3, calls.Load())
}

func testUnknownUser(t *testing.T) {
	var calls atomic.Int32
	c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		checkUserQuery(t, r, userGetPath, "userId", "absent", "sample-1")
		_, _ = io.WriteString(w, `{"errcode":40001,"errmsg":"unknown user sample-1"}`)
	}), youdu.WithTokenProvider(&messageProvider{}))
	user, err := c.Users.Get(t.Context(), "absent")
	assert.Nil(t, user)
	var apiErr *youdu.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 40001, apiErr.Code)
	assert.Equal(t, http.StatusOK, apiErr.HTTPStatus)
	assert.False(t, strings.Contains(err.Error(), "sample-1"))
	assert.EqualValues(t, 1, calls.Load())
}

func testInvalidUserQuery(t *testing.T) {
	provider := &messageProvider{}
	var calls atomic.Int32
	c := newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }),
		youdu.WithTokenProvider(provider))
	for _, id := range []string{"", " ", "\xff", "one|two", "a\ufffd", strings.Repeat("a", 65)} {
		user, err := c.Users.Get(t.Context(), id)
		require.Error(t, err)
		assert.Nil(t, user)
	}
	users, err := c.Users.List(t.Context(), -1)
	require.Error(t, err)
	assert.Nil(t, users)
	all, err := c.Users.ListAll(t.Context(), -1)
	require.Error(t, err)
	assert.Nil(t, all)
	simple, err := c.Users.ListSummaries(t.Context(), -1)
	require.Error(t, err)
	assert.Nil(t, simple)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = c.Users.Get(ctx, account)
	assert.ErrorIs(t, err, context.Canceled)
	_, err = c.Users.ListAll(ctx, 7)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, calls.Load())
	assert.Zero(t, provider.lookups.Load())
}

func testInvalidUserResponse(t *testing.T) {
	for _, tc := range []struct{ name, plain string }{
		{"missing fields", `{}`},
		{"null list", `{"userId":null,"userList":null}`},
		{"numeric account", `{"userId":10001,"userList":[{"userId":10001}]}`},
		{"blank member ID", `{"userId":" ","userList":[{"userId":"10001"},{"userId":" "}]}`},
		{"invalid row", `{"userList":[null]}`},
		{"duplicate list", `{"userList":[],"userList":[]}`},
		{"ambiguous ID", `{"userId":"other","userId":"10001","userList":[{"userId":"other","USERID":"10001"}]}`},
		{"lossy ID", `{"userId":"\ud800","userList":[{"userId":"\ud800"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := sessionResult(t, tc.plain)
			c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, reply)
			}), youdu.WithTokenProvider(&messageProvider{}))
			u, err := c.Users.Get(t.Context(), account)
			require.Error(t, err)
			assert.Nil(t, u)
			users, err := c.Users.List(t.Context(), 7)
			require.Error(t, err)
			assert.Nil(t, users)
			all, err := c.Users.ListAll(t.Context(), 7)
			require.Error(t, err)
			assert.Nil(t, all)
			simple, err := c.Users.ListSummaries(t.Context(), 7)
			require.Error(t, err)
			assert.Nil(t, simple)
		})
	}
}

func testLegacyUserQueries(t *testing.T) {
	for _, name := range []string{"GetUser", "GetDeptUserList", "GetDeptUserSimpleList"} {
		_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
		assert.False(t, found, "legacy %s bypasses user validation", name)
	}
}
