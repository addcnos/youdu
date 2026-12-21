package callback_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/callback"
)

const (
	credential = " synthetic-private-credential 🔑 "
	authBody   = prefix + `"msgType":"auth","passwd":"` + credential + `"}`
	jobHeader  = `{"fromUser":"sysOrgAssistant","createTime":1348831860,"packageId":9007199254740993,`
	jobPrefix  = jobHeader + `"msgType":"event","event":{"type":"org_replace_all","jobId":"job-1",`
	jobBody    = jobPrefix + `"errcode":0,"errmsg":"ok"}}`
	jobFailure = jobPrefix + `"errcode":-1,"errmsg":"failed"}}`
	jsonType   = "application/json"
	plainType  = "text/plain; charset=utf-8"
)

func TestBusinessCallback(t *testing.T) {
	t.Run("authentication", testAuthentication)
	t.Run("missing handlers", testMissingBusinessHandlers)
	t.Run("wait for verifier", testAuthWait)
	t.Run("private credentials", testAuthPrivacy)
	t.Run("job notifications", testJobEvents)
	t.Run("acknowledgement binding", testJobAcknowledgements)
	t.Run("invalid inputs", testInvalidBusinessCallbacks)
	t.Run("endpoint isolation", testBusinessIsolation)
}

func testMissingBusinessHandlers(t *testing.T) {
	c := newCodec(t)
	q, env := seal(t, appID, authBody)
	assertAuthStatus(t, respond(callback.NewAuthHandler(c, nil), request(t, q, env)), -1)
	q, env = seal(t, appID, jobBody)
	w := respond(callback.NewJobHandler(c, nil), request(t, q, env))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.False(t, strings.Contains(w.Body.String(), largeID))
}

func testAuthentication(t *testing.T) {
	c := newCodec(t)
	q, env := seal(t, appID, authBody)
	ev, err := c.Parse(q, env)
	require.NoError(t, err)
	auth, err := callback.ParseAuth(ev)
	require.NoError(t, err)
	assert.True(t, auth.UserID == alice && auth.PackageID == "0007" && auth.CreateTime == 1700000000)
	assert.True(t, auth.Password == credential)
	for _, tc := range []struct {
		name   string
		result callback.AuthResult
		err    error
		code   int
	}{
		{"success", callback.AuthAccepted, nil, 0},
		{"wrong password", callback.AuthRejected, nil, 300002},
		{"unknown account", callback.AuthAccountNotFound, nil, 300001},
		{"internal error", callback.AuthInternalError, nil, -1},
		{"zero value", 0, nil, -1},
		{"unrecognized result", 99, nil, -1},
		{"timeout", callback.AuthAccepted, context.DeadlineExceeded, -1},
		{"verifier error", callback.AuthAccepted, errors.New(credential), -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			h := callback.NewAuthHandler(c, func(ctx context.Context, got *callback.AuthRequest) (callback.AuthResult, error) {
				calls++
				assert.NoError(t, ctx.Err())
				assert.True(t, reflect.DeepEqual(auth, got))
				return tc.result, tc.err
			})
			w := respond(h, request(t, q, env))
			assert.Equal(t, 1, calls)
			assertAuthStatus(t, w, tc.code)
			if tc.err == nil {
				body, err := c.Encode(tc.result.Reply())
				require.NoError(t, err)
				assert.True(t, bytes.Equal(body, w.Body.Bytes()))
			}
		})
	}
	t.Run("panic", func(t *testing.T) {
		h := callback.NewAuthHandler(c, func(context.Context, *callback.AuthRequest) (callback.AuthResult, error) {
			panic(credential)
		})
		assertAuthStatus(t, respond(h, request(t, q, env)), -1)
	})
}

func assertAuthStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, jsonType, w.Header().Get("Content-Type"))
	require.False(t, strings.Contains(w.Body.String(), strings.TrimSpace(credential)))
	var fields map[string]json.RawMessage
	require.True(t, json.Unmarshal(w.Body.Bytes(), &fields) == nil && len(fields) == 2)
	var code *int
	var message string
	require.True(t, json.Unmarshal(fields["errcode"], &code) == nil && code != nil)
	require.True(t, json.Unmarshal(fields["errmsg"], &message) == nil && message != "")
	assert.Equal(t, want, *code)
}

func testAuthWait(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		t.Run(fmt.Sprintf("timeout=%t", timeout), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newCodec(t)
				q, env := seal(t, appID, authBody)
				started, release := make(chan struct{}), make(chan struct{})
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				h := callback.NewAuthHandler(c, func(got context.Context, _ *callback.AuthRequest) (callback.AuthResult, error) {
					assert.True(t, got == ctx)
					close(started)
					<-release
					return callback.AuthAccepted, nil
				})
				w := httptest.NewRecorder()
				r := request(t, q, env).WithContext(ctx)
				done := make(chan struct{})
				go func() { defer close(done); h.ServeHTTP(w, r) }()
				<-started
				synctest.Wait()
				assert.Zero(t, w.Body.Len())
				assert.Empty(t, w.Header().Get("Content-Type"))
				if timeout {
					<-ctx.Done()
				}
				close(release)
				<-done
				if timeout {
					assert.Equal(t, http.StatusServiceUnavailable, w.Code)
					assert.False(t, strings.Contains(w.Body.String(), "errcode"))
				} else {
					assertAuthStatus(t, w, 0)
				}
			})
		})
	}
}

func testAuthPrivacy(t *testing.T) {
	const redactedValue = "[REDACTED]"
	c := newCodec(t)
	q, env := seal(t, appID, authBody)
	ev, err := c.Parse(q, env)
	require.NoError(t, err)
	auth, err := callback.ParseAuth(ev)
	require.NoError(t, err)
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))
	for _, value := range []any{auth, *auth, ev, *ev} {
		logger.Info("callback", "value", value)
		data, err := json.Marshal(value)
		require.NoError(t, err)
		assert.False(t, strings.Contains(string(data)+log.String(), strings.TrimSpace(credential)))
		// Unsupported verbs can cause fmt to print fields recursively.
		for _, format := range []string{"%v", "%+v", "%#v", "%d", "%f"} {
			assert.True(t, fmt.Sprintf(format, value) == redactedValue, "unredacted format %s", format)
		}
	}
}

func testJobEvents(t *testing.T) {
	c := newCodec(t)
	for _, tc := range []struct {
		name, raw, packageID string
		code                 int
		message              string
	}{
		{"success", jobBody, largeID, 0, "ok"},
		{"failed task", jobFailure, largeID, -1, "failed"},
		{"leading zeros", strings.Replace(jobBody, largeID, `"0007"`, 1), "0007", 0, "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, env := seal(t, appID, tc.raw)
			ev, err := c.Parse(q, env)
			require.NoError(t, err)
			job, err := callback.ParseJob(ev)
			require.NoError(t, err)
			assert.True(t, job.JobID == "job-1" && job.PackageID == tc.packageID)
			assert.True(t, job.Code == tc.code && job.Message == tc.message && job.CreateTime == 1348831860)
			assert.Equal(t, tc.code == 0, job.Succeeded())
			calls := 0
			for _, plain := range []bool{true, false} {
				want, contentType := accepted, jsonType
				reply := callback.Success()
				if plain {
					want, contentType = tc.packageID, plainType
					reply = job.Ack()
				}
				body, err := c.Encode(reply)
				require.NoError(t, err)
				assert.Equal(t, want, string(body))
				h := callback.NewJobHandler(c, func(_ context.Context, got *callback.JobEvent) (callback.Reply, error) {
					calls++
					assert.True(t, reflect.DeepEqual(job, got))
					if plain {
						return got.Ack(), nil
					}
					return callback.Success(), nil
				})
				for range 2 {
					w := respond(h, request(t, q, env))
					assert.Equal(t, http.StatusOK, w.Code)
					assert.Equal(t, contentType, w.Header().Get("Content-Type"))
					assert.Equal(t, want, w.Body.String())
				}
			}
			assert.Equal(t, 4, calls)
		})
	}
}

func testJobAcknowledgements(t *testing.T) {
	c := newCodec(t)
	q, env := seal(t, appID, jobBody)
	for _, tc := range []struct {
		name  string
		reply callback.Reply
		err   error
	}{
		{"missing reply", callback.Reply{}, nil},
		{"wrong package", callback.JobEvent{PackageID: "other-package"}.Ack(), nil},
		{"unrelated result", callback.SMSResult(nil, nil), nil},
		{"task status", callback.Failure(-1, "failed"), nil},
		{"failed receipt", callback.Success(), errors.New(private)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := callback.NewJobHandler(c, func(_ context.Context, job *callback.JobEvent) (callback.Reply, error) {
				job.PackageID = "other-package"
				return tc.reply, tc.err
			})
			w := respond(h, request(t, q, env))
			assert.Equal(t, http.StatusInternalServerError, w.Code)
			assert.False(t, strings.Contains(w.Body.String(), private) || strings.Contains(w.Body.String(), largeID))
		})
	}
	for _, id := range []string{"", " ", "a\nb"} {
		data, err := c.Encode(callback.JobEvent{PackageID: id}.Ack())
		assert.Error(t, err)
		assert.Nil(t, data)
	}
}

func testInvalidBusinessCallbacks(t *testing.T) {
	c := newCodec(t)
	a, err := callback.ParseAuth(nil)
	assert.True(t, a == nil && err != nil)
	j, err := callback.ParseJob(nil)
	assert.True(t, j == nil && err != nil)
	calls := 0
	auth := callback.NewAuthHandler(c, func(context.Context, *callback.AuthRequest) (callback.AuthResult, error) {
		calls++
		return callback.AuthAccepted, nil
	})
	job := callback.NewJobHandler(c, func(context.Context, *callback.JobEvent) (callback.Reply, error) {
		calls++
		return callback.Success(), nil
	})
	for i, raw := range []string{
		plaintext, jobBody,
		`{"msgType":"auth","passwd":"x","fromUser":"alice","createTime":1}`,
		`{"msgType":"auth","passwd":"x","packageId":1,"createTime":1}`,
		`{"msgType":"auth","passwd":"x","packageId":1,"fromUser":"alice"}`,
		prefix + `"msgType":"auth"}`,
		prefix + `"msgType":"auth","passwd":""}`,
		prefix + `"msgType":"auth","passwd":null}`,
		prefix + `"msgType":"auth","passwd":123}`,
		prefix + `"msgType":"auth","passwd":"\ud800"}`,
		prefix + `"msgType":"auth","passwd":"x","Passwd":"y"}`,
		prefix + `"msgType":"auth","passwd":"x","passwd":"y"}`,
		prefix + `"msgType":"auth","passwd":"x","event":{}}`,
		prefix + `"msgType":"auth","passwd":"x","text":{}}`,
	} {
		q, env := seal(t, appID, raw)
		ev, err := c.Parse(q, env)
		require.NoError(t, err)
		got, err := callback.ParseAuth(ev)
		assert.True(t, got == nil && err != nil, "auth case %d", i)
		assert.Equal(t, http.StatusBadRequest, respond(auth, request(t, q, env)).Code, "auth case %d", i)
	}
	for i, raw := range []string{
		plaintext, authBody,
		strings.Replace(jobBody, "sysOrgAssistant", "someone", 1),
		strings.Replace(jobBody, "org_replace_all", "other", 1),
		strings.Replace(jobBody, `"packageId":`+largeID+`,`, "", 1),
		strings.Replace(jobBody, `"createTime":1348831860,`, "", 1),
		strings.Replace(jobBody, `"event":{`, `"event":{},"event":{`, 1),
		strings.Replace(jobBody, `"job-1"`, `""`, 1),
		strings.Replace(jobBody, `"msgType":`, `"passwd":"x","msgType":`, 1),
		jobHeader + `"msgType":"event"}`,
		jobPrefix + `"errmsg":"ok"}}`,
		jobPrefix + `"errcode":0}}`,
		jobPrefix + `"errcode":null,"errmsg":"ok"}}`,
		jobPrefix + `"errcode":0,"errmsg":null}}`,
		jobPrefix + `"errcode":0,"errcode":1,"errmsg":"ok"}}`,
		jobPrefix + `"JobId":"x","errcode":0,"errmsg":"ok"}}`,
	} {
		q, env := seal(t, appID, raw)
		ev, err := c.Parse(q, env)
		require.NoError(t, err)
		got, err := callback.ParseJob(ev)
		assert.True(t, got == nil && err != nil, "job case %d", i)
		assert.Equal(t, http.StatusBadRequest, respond(job, request(t, q, env)).Code, "job case %d", i)
	}
	for _, tc := range []struct {
		h    http.Handler
		body string
	}{{auth, authBody}, {job, jobBody}} {
		q, env := seal(t, appID, tc.body)
		q.Set(signatureKey, private)
		assert.Equal(t, http.StatusForbidden, respond(tc.h, request(t, q, env)).Code)
		q, env = seal(t, appID, tc.body)
		env.ToApp = otherApp
		assert.Equal(t, http.StatusForbidden, respond(tc.h, request(t, q, env)).Code)
	}
	assert.Zero(t, calls)
}

func testBusinessIsolation(t *testing.T) {
	c := newCodec(t)
	calls := 0
	for _, tc := range []struct {
		h   *callback.Handler
		raw string
	}{
		{callback.NewAppMessageHandler(c), prefix + `"passwd":"x",` + textBody},
		{callback.NewSessionHandler(c), msgPrefix + `"event":{},` + textBody},
	} {
		tc.h.Handle(callback.KindText, func(context.Context, *callback.Event) (callback.Reply, error) {
			calls++
			return callback.Success(), nil
		})
		q, env := seal(t, appID, tc.raw)
		assert.Equal(t, http.StatusBadRequest, respond(tc.h, request(t, q, env)).Code)
	}
	assert.Zero(t, calls)
	h := callback.NewAppMessageHandler(c)
	h.Handle(callback.KindText, func(context.Context, *callback.Event) (callback.Reply, error) {
		return callback.JobEvent{PackageID: largeID}.Ack(), nil
	})
	q, env := fixture()
	assert.Equal(t, http.StatusInternalServerError, respond(h, request(t, q, env)).Code)
}
