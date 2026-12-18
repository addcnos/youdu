package youdu_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	userListKey = "userList"

	replacePath   = "/cgi/org/replaceall"
	jobPath       = "/cgi/getjobresult"
	jobParam      = "jobId"
	jobID         = "job-1"
	jobAccepted   = `{"jobId":"job-1"}`
	jobType       = "org_replace_all"
	callbackURL   = "https://example.invalid/sync"
	callbackToken = "synthetic-signature-key"
)

func TestReplaceAll(t *testing.T) {
	t.Run("complete snapshot", testSnapshot)
	t.Run("optional departments and credentials", func(t *testing.T) {
		c := directoryPost(t, replacePath, minimalPayload(), sessionResult(t, jobAccepted))
		id, err := c.Organization.ReplaceAll(t.Context(), minimalSnapshot())
		require.NoError(t, err)
		assert.Equal(t, jobID, id)
	})
	t.Run("reject invalid snapshots before sending", testInvalidSnapshots)
	t.Run("explicitly empty department export", func(t *testing.T) {
		req := minimalSnapshot()
		req.Departments = []youdu.DepartmentSnapshot{}
		req.Users[0].Dept = []int{99}
		id, err := invalidDirectoryClient(t).Organization.ReplaceAll(t.Context(), req)
		require.Error(t, err)
		assert.Empty(t, id)
	})
	t.Run("lost response", func(t *testing.T) {
		var calls atomic.Int32
		c := newMessageClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			assert.Equal(t, "/proxy"+replacePath, r.URL.Path)
			checkEncryptedPost(t, r, minimalPayload())
			panic(http.ErrAbortHandler)
		}), youdu.WithTokenProvider(&messageProvider{}))
		id, err := c.Organization.ReplaceAll(t.Context(), minimalSnapshot())
		require.Error(t, err)
		assert.Empty(t, id)
		assert.EqualValues(t, 1, calls.Load())
	})
	t.Run("invalid job ID", func(t *testing.T) {
		for _, reply := range []string{`{}`, `{"jobId":""}`, `{"jobId":1}`, `{"jobId":"a","jobId":"b"}`} {
			c := directoryPost(t, replacePath, minimalPayload(), sessionResult(t, reply))
			id, err := c.Organization.ReplaceAll(t.Context(), minimalSnapshot())
			require.Error(t, err)
			assert.Empty(t, id)
		}
	})
	t.Run("redact credentials without replay", func(t *testing.T) {
		req := minimalSnapshot()
		req.Users[0].PasswordHash = sampleHash
		req.Callback = &youdu.OrganizationCallback{URL: callbackURL, Token: callbackToken}
		want := minimalPayload()
		want[userListKey].([]map[string]any)[0][passwordKey] = sampleHash
		want["callback"] = map[string]string{"url": callbackURL, "token": callbackToken}
		reply := `{"errcode":100002,"errmsg":"` + callbackToken + " " + sampleHash + `"}`
		c := directoryPost(t, replacePath, want, reply)
		id, err := c.Organization.ReplaceAll(t.Context(), req)
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, 100002, apiErr.Code)
		assert.Empty(t, id)
		for _, value := range []any{req, req.Users[0], req.Callback, err, apiErr.Message} {
			checkCredentialLogs(t, value, sampleHash, callbackToken)
		}
	})
	t.Run("job", testJobResult)
}

func minimalSnapshot() youdu.ReplaceAllRequest {
	return youdu.ReplaceAllRequest{Users: []youdu.UserSnapshot{{UserID: account, Dept: []int{0}}}}
}

func minimalPayload() map[string]any {
	return map[string]any{userListKey: []map[string]any{
		{userIDField: account, nameKey: "", "gender": 0, deptKey: []int{0}},
	}}
}

func testSnapshot(t *testing.T) {
	req := youdu.ReplaceAllRequest{
		Departments: []youdu.DepartmentSnapshot{
			{ID: 8, Name: "一组", ParentID: 7, SortID: new(0)},
			{ID: 7, Name: deptName, Alias: "dev", SortID: new(0)},
			{ID: 9, Name: "二组", ParentID: 7},
			{ID: 10, Name: "三组", ParentID: 7},
		},
		Users: []youdu.UserSnapshot{{
			UserID: account, Name: "李", Gender: 1, Mobile: "0123", Phone: "0456", Email: "user@example.invalid",
			Dept: []int{7, 8}, DeptDetail: []youdu.DeptDetail{{DeptID: 8, Position: "工程师", Weight: 1, SortID: 3}},
			AuthType: new(youdu.AuthLocal), PasswordHash: sampleHash,
		}},
		Callback: &youdu.OrganizationCallback{URL: callbackURL, Token: callbackToken},
	}
	// Compare against the server fields independently of the snapshot types.
	const wire = `{
   "deptList":[
    {"id":8,"name":"一组","parentId":7,"sortId":0},
    {"id":7,"name":"研发部","parentId":0,"sortId":0,"alias":"dev"},
    {"id":9,"name":"二组","parentId":7},
    {"id":10,"name":"三组","parentId":7}
   ],
   "userList":[{
    "userId":"10001","name":"李","gender":1,"mobile":"0123","phone":"0456","email":"user@example.invalid",
    "dept":[7,8],"deptDetail":[{"deptId":8,"position":"工程师","weight":1,"sortId":3}],
    "authType":0,"passwd":%q
   }],
   "callback":{"url":%q,"token":%q}
 }`
	var want map[string]any
	require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(wire, sampleHash, callbackURL, callbackToken)), &want))
	c := directoryPost(t, replacePath, want, sessionResult(t, jobAccepted))
	id, err := c.Organization.ReplaceAll(t.Context(), req)
	require.NoError(t, err)
	assert.Equal(t, jobID, id)
}

func testInvalidSnapshots(t *testing.T) {
	service := invalidDirectoryClient(t).Organization
	reject := func(req youdu.ReplaceAllRequest) {
		t.Helper()
		id, err := service.ReplaceAll(t.Context(), req)
		assert.Error(t, err)
		assert.Empty(t, id)
	}
	reject(youdu.ReplaceAllRequest{})
	for _, depts := range [][]youdu.DepartmentSnapshot{
		{{Name: deptName}},
		{{ID: 7}},
		{{ID: 7, Name: deptName, ParentID: 99}},
		{{ID: 7, Name: deptName}, {ID: 7, Name: deptName}},
		{{ID: 7, Name: deptName, Alias: "one"}, {ID: 8, Name: deptName, Alias: "one"}},
		{{ID: 7, Name: deptName, SortID: new(0)}, {ID: 8, Name: deptName, SortID: new(0)}},
		{{ID: 7, Name: deptName, ParentID: 8}, {ID: 8, Name: deptName, ParentID: 7}},
	} {
		req := minimalSnapshot()
		req.Departments = depts
		reject(req)
	}
	for _, u := range []youdu.UserSnapshot{
		{Dept: []int{0}},
		{UserID: account},
		{UserID: account, Dept: []int{99}},
		{UserID: account, Dept: []int{0}, Gender: 2},
		{UserID: account, Dept: []int{0, 0}},
		{UserID: account, Dept: []int{0}, DeptDetail: []youdu.DeptDetail{{DeptID: 9}}},
		{UserID: account, Dept: []int{0}, AuthType: new(youdu.AuthType(1))},
		{UserID: account, Dept: []int{0}, PasswordHash: " "},
		{UserID: account, Dept: []int{0}, Name: strings.Repeat("李", 65)},
	} {
		req := minimalSnapshot()
		req.Departments = []youdu.DepartmentSnapshot{{ID: 7, Name: deptName}}
		req.Users[0] = u
		reject(req)
	}
	req := minimalSnapshot()
	req.Users = append(req.Users, req.Users[0])
	reject(req)
	req.Users[1].UserID = "0002"
	req.Users[0].Mobile, req.Users[1].Mobile = "123", "123"
	reject(req)
	for _, cb := range []youdu.OrganizationCallback{
		{},
		{URL: "bad"},
		{URL: "file:///test"},
		{URL: callbackURL, Token: " "},
		{URL: callbackURL + "?x=1\n"},
	} {
		req := minimalSnapshot()
		req.Callback = &cb
		reject(req)
	}
}

func testJobResult(t *testing.T) {
	const id = "job +&/01"
	query := url.Values{jobParam: {id}}
	states := []youdu.JobStatus{youdu.JobRunning, youdu.JobAlreadyExists, youdu.JobSucceeded, youdu.JobFailed}
	for i, state := range states {
		t.Run(fmt.Sprint(i+1), func(t *testing.T) {
			data := fmt.Sprintf(`{"type":"org_replace_all","result":%d,"desc":"details"}`, i+1)
			c := directoryGet(t, jobPath, query, sessionResult(t, data))
			job, err := c.Organization.Job(t.Context(), id)
			require.NoError(t, err)
			assert.Equal(t, &youdu.JobResult{Type: jobType, Status: state, Description: "details"}, job)
			assert.Equal(t, i+1 == 3, job.Succeeded())
		})
	}
	t.Run("invalid", func(t *testing.T) {
		_, err := invalidDirectoryClient(t).Organization.Job(t.Context(), " ")
		require.Error(t, err)
		for _, reply := range []string{
			`{}`, `{"type":"other","result":3}`, `{"type":"org_replace_all","result":5}`,
			`{"type":"org_replace_all","result":4,"result":3}`, `{"type":"org_replace_all"}`,
		} {
			c := directoryGet(t, jobPath, query, sessionResult(t, reply))
			result, err := c.Organization.Job(t.Context(), id)
			require.Error(t, err)
			assert.Nil(t, result)
		}
	})
	t.Run("query error", func(t *testing.T) {
		c := directoryGet(t, jobPath, query, fileFailure)
		result, err := c.Organization.Job(t.Context(), id)
		var apiErr *youdu.Error
		require.ErrorAs(t, err, &apiErr)
		assert.Nil(t, result)
	})
}
