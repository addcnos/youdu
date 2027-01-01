package youdu_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/callback"
)

func TestPublicAPI(t *testing.T) {
	server, key := mockMessageServer()
	t.Cleanup(server.Close)
	client, err := youdu.NewClient(server.URL, 123, "example", key)
	require.NoError(t, err)

	t.Run("service interfaces", func(t *testing.T) {
		requireService[youdu.AuthService](t, &client.Auth)
		requireService[youdu.DepartmentService](t, &client.Departments)
		requireService[youdu.GroupService](t, &client.Groups)
		requireService[youdu.MediaService](t, &client.Media)
		requireService[youdu.MenuService](t, &client.Menus)
		requireService[youdu.MessageService](t, &client.Messages)
		requireService[youdu.OrganizationService](t, &client.Organization)
		requireService[youdu.SessionService](t, &client.Sessions)
		requireService[youdu.SSOService](t, &client.SSO)
		requireService[youdu.UserService](t, &client.Users)

		var _ interface {
			Get(context.Context, string, ...youdu.RequestOption) (*youdu.User, error)
			List(context.Context, int, ...youdu.RequestOption) ([]*youdu.User, error)
			ListAll(context.Context, int, ...youdu.RequestOption) ([]*youdu.User, error)
			ListSummaries(context.Context, int, ...youdu.RequestOption) ([]*youdu.UserSummary, error)
		} = client.Users
		var _ interface {
			Send(context.Context, youdu.Recipient, youdu.AppMessage, ...youdu.RequestOption) error
		} = client.Messages
		var _ interface {
			Send(context.Context, string, youdu.SessionTarget, youdu.SessionMessage, ...youdu.RequestOption) error
		} = client.Sessions
	})

	t.Run("default options", func(t *testing.T) {
		user, err := client.Users.Get(t.Context(), account)
		require.NoError(t, err)
		require.NotNil(t, user)
		assert.Equal(t, account, user.ID)
		require.NoError(t, client.Messages.Send(t.Context(), youdu.ToUser(user.ID), youdu.Text(greeting)))
	})

	t.Run("client and request options", func(t *testing.T) {
		custom, err := youdu.NewClient(server.URL, 123, "example", key, youdu.WithUserAgent("client/1"))
		require.NoError(t, err)
		user, err := custom.Users.Get(t.Context(), account, youdu.WithRequestHeader("X-Request-ID", "lookup"))
		require.NoError(t, err)
		require.NotNil(t, user)
		require.NoError(t, custom.Messages.Send(t.Context(), youdu.ToUser(user.ID), youdu.Text(greeting),
			youdu.WithUserAgent("request/1")))
	})

	t.Run("callback handlers", func(t *testing.T) {
		codec, err := callback.New(123, "example", key, "callback-token")
		require.NoError(t, err)
		for _, handler := range []http.Handler{callback.NewAppMessageHandler(codec), callback.NewSessionHandler(codec)} {
			assert.NotNil(t, handler)
		}
	})

	t.Run("no flat client methods", func(t *testing.T) {
		for _, name := range []string{
			"GetToken", "Identify",
			"CreateUser", "GetUser", "UpdateUser", "UpdateUserPosition", "DeleteUser", "BatchDeleteUser",
			"GetDeptUserList", "GetDeptUserSimpleList", "GetUserEnableState", "UpdateUserEnableState",
			"GetDeptList", "GetDeptAliasList", "GetDeptIDByAlias", "CreateDept", "UpdateDept", "DeleteDept",
			"CreateGroup", "GetGroupInfo", "GetGroupList", "UpdateGroup", "DeleteGroup",
			"IsGroupMember", "AddGroupMember", "DelGroupMember",
			"UploadMedia", "SearchMedia", "GetMedia",
			"SendMessage", "SendTextMessage", "SendImageMessage", "SendFileMessage", "SendMpNewsMessage",
			"SendLinkMessage", "SendExLinkMessage", "SendSysMessage", "SendPopWindowMessage",
			"CreateSession", "GetSession", "UpdateSession", "SendSessionMessage", "SendTextSessionMessage",
			"SendImageSessionMessage", "SendFileSessionMessage", "SendVoiceSessionMessage", "SendVideoSessionMessage",
		} {
			_, old := reflect.TypeOf(client).MethodByName(name)
			assert.False(t, old, "unexpected v2 method Client.%s", name)
		}
	})
}

// Taking the field's address checks its exact declared type at compile time.
func requireService[T any](t *testing.T, field *T) {
	t.Helper()
	require.NotNil(t, *field)
}
