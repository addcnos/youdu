package youdu_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	groupInfoPath   = "/cgi/group/info"
	groupListPath   = "/cgi/group/list"
	groupMemberPath = "/cgi/group/ismember"
	groupID         = "0012"
	groupAccount    = "甲 +&/01"
	groupName       = "团队"
	groupListData   = `{"groupList":[{"id":"0012","name":"团队"},{"id":"13","name":"项目"}]}`
)

func TestGroupsRead(t *testing.T) {
	t.Run("migrated", func(t *testing.T) { checkMigrated(t, "GetGroupInfo", "GetGroupList", "IsGroupMember") })
	t.Run("group and members", func(t *testing.T) {
		reply := sessionResult(t, `{"id":"0012","name":"团队","members":[
   {"account":"10001","name":"小陈","mobile":"0123"},{"account":"0002","name":"李"}]}`)
		c := directoryGet(t, groupInfoPath, url.Values{"id": {groupID}}, reply)
		group, err := c.Groups.Get(t.Context(), groupID)
		require.NoError(t, err)
		assert.Equal(t, &youdu.Group{ID: groupID, Name: groupName, Members: []*youdu.GroupMember{
			{Account: account, Name: "小陈", Mobile: "0123"}, {Account: "0002", Name: "李"},
		}}, group)
	})
	expected := []*youdu.GroupSummary{{ID: groupID, Name: groupName}, {ID: "13", Name: "项目"}}
	t.Run("list all", func(t *testing.T) {
		c := directoryGet(t, groupListPath, nil, sessionResult(t, groupListData))
		groups, err := c.Groups.List(t.Context())
		require.NoError(t, err)
		assert.Equal(t, expected, groups)
	})
	t.Run("list by account", func(t *testing.T) {
		c := directoryGet(t, groupListPath, url.Values{userIDField: {groupAccount}}, sessionResult(t, groupListData))
		groups, err := c.Groups.ListByUser(t.Context(), groupAccount)
		require.NoError(t, err)
		assert.Equal(t, expected, groups)
	})
	t.Run("empty", func(t *testing.T) {
		c := directoryGet(t, groupListPath, nil, sessionResult(t, `{"groupList":[]}`))
		groups, err := c.Groups.List(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []*youdu.GroupSummary{}, groups)
	})
	t.Run("not a member", func(t *testing.T) {
		q := url.Values{"id": {groupID}, userIDField: {groupAccount}}
		c := directoryGet(t, groupMemberPath, q, sessionResult(t, `{"belong":false}`))
		belongs, err := c.Groups.IsMember(t.Context(), groupID, groupAccount)
		require.NoError(t, err)
		assert.False(t, belongs)
	})
	t.Run("retry with header", testGroupMembershipRetry)
	t.Run("invalid requests", func(t *testing.T) {
		c := invalidDirectoryClient(t)
		_, err := c.Groups.Get(t.Context(), " ")
		assert.Error(t, err)
		_, err = c.Groups.ListByUser(t.Context(), "")
		assert.Error(t, err)
		_, err = c.Groups.IsMember(t.Context(), groupID, "")
		assert.Error(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err = c.Groups.List(ctx)
		assert.ErrorIs(t, err, context.Canceled)
	})
	t.Run("malformed responses", testInvalidGroupRead)
	t.Run("membership error", func(t *testing.T) {
		c := directoryGet(t, groupMemberPath, url.Values{"id": {groupID}, userIDField: {account}}, fileFailure)
		_, err := c.Groups.IsMember(t.Context(), groupID, account)
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, 40001, apiErr.Code)
	})
}

func testGroupMembershipRetry(t *testing.T) {
	var calls atomic.Int32
	reply := sessionResult(t, `{"belong":true}`)
	c := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "membership", r.Header.Get(directoryHeader))
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			_, _ = io.WriteString(w, mediaTokenError)
			return
		}
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}))
	opt := youdu.WithRequestHeader(directoryHeader, "membership")
	ok, err := c.Groups.IsMember(t.Context(), groupID, account, opt)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.EqualValues(t, 2, calls.Load())
}

func testInvalidGroupRead(t *testing.T) {
	q := url.Values{"id": {groupID}, userIDField: {account}}
	for _, data := range []string{`{}`, `{"belong":null}`, `{"belong":0}`, `{"belong":true,"belong":false}`} {
		c := directoryGet(t, groupMemberPath, q, sessionResult(t, data))
		_, err := c.Groups.IsMember(t.Context(), groupID, account)
		assert.Error(t, err)
	}
	for _, data := range []string{
		`{"id":"12","members":[]}`, `{"id":"0012","members":[null]}`, `{"id":"0012","members":[{"account":"a|b"}]}`,
	} {
		c := directoryGet(t, groupInfoPath, url.Values{"id": {groupID}}, sessionResult(t, data))
		group, err := c.Groups.Get(t.Context(), groupID)
		assert.Error(t, err)
		assert.Nil(t, group)
	}
	for _, data := range []string{
		`{"groupList":null}`, `{"groupList":[null]}`, `{"groupList":[{"id":1}]}`, `{"groupList":[{"id":"x","ID":"y"}]}`,
	} {
		c := directoryGet(t, groupListPath, nil, sessionResult(t, data))
		groups, err := c.Groups.List(t.Context())
		assert.Error(t, err)
		assert.Nil(t, groups)
	}
}
