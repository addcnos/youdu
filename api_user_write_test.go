package youdu_test

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	nameKey        = "name"
	genderKey      = "gender"
	valueKey       = "value"
	userIDField    = "userId"
	attrsKey       = "attrs"
	deptKey        = "dept"
	userPath       = "/proxy/cgi/user/"
	changePassword = "needchangepwd"
)

func userPostClient(t *testing.T, path string, want map[string]any, reply string) *youdu.Client {
	t.Helper()
	var calls atomic.Int32
	t.Cleanup(func() { assert.EqualValues(t, 1, calls.Load()) })
	return newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, userPath+path, r.URL.Path)
		assert.True(t, len(r.URL.Query()) == 1 && r.URL.Query().Get("accessToken") == "sample-1", "unexpected query")
		checkEncryptedPost(t, r, want)
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}))
}

func offlineUsers(t *testing.T) youdu.UserService {
	t.Helper()
	provider := &messageProvider{}
	t.Cleanup(func() { assert.Zero(t, provider.lookups.Load()) })
	return newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("invalid request reached server")
	}), youdu.WithTokenProvider(provider)).Users
}

func TestUsersWrite(t *testing.T) {
	t.Run("migrated", func(t *testing.T) {
		for _, name := range []string{"CreateUser", "UpdateUser", "UpdateUserPosition"} {
			_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
			assert.False(t, found)
		}
	})
	t.Run("required zero values", func(t *testing.T) {
		c := userPostClient(t, "create", map[string]any{
			userIDField: account, nameKey: "", genderKey: 0, deptKey: []int{0},
		}, messageOK)
		require.NoError(t, c.Users.Create(t.Context(), youdu.CreateUserRequest{UserID: account, Dept: []int{0}}))
	})
	t.Run("create", testCreateUser)
	t.Run("partial update", func(t *testing.T) {
		c := userPostClient(t, "update", map[string]any{userIDField: account, nameKey: "", genderKey: 0}, messageOK)
		require.NoError(t, c.Users.Update(t.Context(), youdu.UpdateUserRequest{
			UserID: account, Name: new(""), Gender: new(0),
		}))
	})
	t.Run("contacts and custom fields", func(t *testing.T) {
		c := userPostClient(t, "update", map[string]any{
			userIDField: account, "phone": "", "mobile": "", "shortCode": "", "email": "", deptKey: []int{7},
			attrsKey: []map[string]string{{nameKey: "岗位", valueKey: ""}},
		}, messageOK)
		require.NoError(t, c.Users.Update(t.Context(), youdu.UpdateUserRequest{
			UserID: account, Phone: new(""), Mobile: new(""), Email: new(""), ShortCode: new(""), Dept: []int{7},
			Attributes: []youdu.UserAttribute{{Name: "岗位"}},
		}))
	})
	t.Run("explicit empty lists", func(t *testing.T) {
		c := userPostClient(t, "update", map[string]any{userIDField: account, deptKey: []int{}, attrsKey: []any{}}, messageOK)
		require.NoError(t, c.Users.Update(t.Context(), youdu.UpdateUserRequest{
			UserID: account, Dept: []int{}, Attributes: []youdu.UserAttribute{},
		}))
	})
	t.Run("position", func(t *testing.T) {
		c := userPostClient(t, "positionupdate", map[string]any{
			userIDField: account, "deptId": 0, "position": "", "weight": 3, "sortId": 0,
		}, messageOK)
		require.NoError(t, c.Users.UpdatePosition(t.Context(), youdu.UpdatePositionRequest{
			UserID: account, DeptID: 0, Position: new(""), Weight: new(3), SortID: new(0),
		}))
	})
	t.Run("position weight only", func(t *testing.T) {
		c := userPostClient(t, "positionupdate", map[string]any{userIDField: account, "deptId": 7, "weight": 0}, messageOK)
		require.NoError(t, c.Users.UpdatePosition(t.Context(), youdu.UpdatePositionRequest{
			UserID: account, DeptID: 7, Weight: new(0),
		}))
	})
	for _, value := range []string{"0", "1"} {
		t.Run("password change "+value, func(t *testing.T) {
			c := userPostClient(t, "extend/update", map[string]any{
				userIDField: account, "key": changePassword, valueKey: value,
			}, messageOK)
			require.NoError(t, c.Users.UpdateExtension(t.Context(), youdu.UpdateExtensionRequest{
				UserID: account, RequirePasswordChange: value == "1",
			}))
		})
	}
	t.Run("invalid input", testInvalidUserWrites)
	t.Run("no replay", testUserWriteFailures)
	t.Run("business error", func(t *testing.T) {
		want := map[string]any{userIDField: account, genderKey: 0}
		c := userPostClient(t, "update", want, `{"errcode":404,"errmsg":"unknown"}`)
		err := c.Users.Update(t.Context(), youdu.UpdateUserRequest{UserID: account, Gender: new(0)})
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, 404, apiErr.Code)
	})
}

func testCreateUser(t *testing.T) {
	id := strings.Repeat("人", 64)
	code := strings.Repeat("号", 32)
	dept := make([]int, 20)
	for i := range dept {
		dept[i] = i + 1
	}
	c := userPostClient(t, "create", map[string]any{
		userIDField: id, nameKey: id, genderKey: 1, deptKey: dept, "mobile": "123", "phone": "456",
		"email": "a@example.org", "shortCode": code, "enableState": 0,
		attrsKey: []map[string]string{{nameKey: "岗位", valueKey: "研发"}},
	}, messageOK)
	require.NoError(t, c.Users.Create(t.Context(), youdu.CreateUserRequest{
		UserID: id, Name: id, Gender: 1, Dept: dept, Mobile: "123", Phone: "456", Email: "a@example.org",
		ShortCode: code, EnableState: new(youdu.EnableUnactivatedState),
		Attributes: []youdu.UserAttribute{{Name: "岗位", Value: "研发"}},
	}))
}

func testInvalidUserWrites(t *testing.T) {
	users := offlineUsers(t)
	ctx := t.Context()
	for _, req := range []youdu.CreateUserRequest{
		{UserID: account},
		{Dept: []int{1}},
		{UserID: account, Dept: make([]int, 21)},
		{UserID: account, Gender: -1, Dept: []int{1}},
		{UserID: account, EnableState: new(youdu.EnableState(2)), Dept: []int{1}},
		{UserID: account, Dept: []int{1}, ShortCode: strings.Repeat("号", 33)},
	} {
		assert.Error(t, users.Create(ctx, req))
	}
	for _, req := range []youdu.UpdateUserRequest{
		{UserID: account},
		{UserID: "one|two", Name: new("")},
		{UserID: strings.Repeat("a", 65), Gender: new(0)},
		{UserID: account, Name: new(strings.Repeat("人", 65))},
		{UserID: account, Email: new(strings.Repeat("x", 65))},
		{UserID: account, Dept: make([]int, 21)},
		{UserID: account, Dept: []int{-1}},
		{UserID: account, ShortCode: new(strings.Repeat("a", 33))},
		{UserID: account, Gender: new(2)},
		{UserID: account, Attributes: []youdu.UserAttribute{{Name: " "}}},
		{UserID: account, Phone: new("\xff")},
	} {
		assert.Error(t, users.Update(ctx, req))
	}
	assert.Error(t, users.UpdatePosition(ctx, youdu.UpdatePositionRequest{UserID: account, DeptID: 7}))
	assert.Error(t, users.UpdatePosition(ctx, youdu.UpdatePositionRequest{UserID: account, DeptID: -1, Weight: new(0)}))
	assert.Error(t, users.UpdateExtension(ctx, youdu.UpdateExtensionRequest{}))
}

func testUserWriteFailures(t *testing.T) {
	var calls atomic.Int32
	c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "write", r.Header.Get(userHeader))
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusServiceUnavailable)
	}), youdu.WithTokenProvider(&messageProvider{}))
	ctx := t.Context()
	opt := youdu.WithRequestHeader(userHeader, "write")
	assert.Error(t, c.Users.Create(ctx, youdu.CreateUserRequest{UserID: account, Dept: []int{7}}, opt))
	assert.Error(t, c.Users.Update(ctx, youdu.UpdateUserRequest{UserID: account, Gender: new(0)}, opt))
	assert.Error(t, c.Users.UpdatePosition(ctx, youdu.UpdatePositionRequest{UserID: account, Weight: new(0)}, opt))
	assert.Error(t, c.Users.UpdateExtension(ctx, youdu.UpdateExtensionRequest{UserID: account}, opt))
	assert.EqualValues(t, 4, calls.Load())
}
