package callback_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/callback"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

const (
	prefix   = `{"fromUser":"alice","createTime":1700000000,"packageId":"0007",`
	textBody = `"msgType":"text","text":{"content":"hello"}}`
	smsBody  = prefix + `"msgType":"sms","sms":{"mobiles":["0001","0002"],"content":"验证码"}}`
	accepted = `{"errcode":0,"errmsg":"ok"}`
	rejected = `{"errcode":40001,"errmsg":"denied"}`
	private  = "synthetic-private-data"
)

func request(t *testing.T, q url.Values, env callback.Envelope) *http.Request {
	t.Helper()
	data, err := json.Marshal(env)
	require.NoError(t, err)
	return httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/callback?"+q.Encode(), bytes.NewReader(data))
}

func respond(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAppMessageHandler(t *testing.T) {
	t.Run("same high and low level result", testAppMessages)
	t.Run("SMS result", testSMSResult)
	t.Run("redelivery", testRedelivery)
	t.Run("invalid input", testHandlerInputs)
	t.Run("malformed messages", testBadMessages)
	t.Run("handler failures", testHandlerFailures)
	t.Run("synchronous", testSynchronousHandler)
	t.Run("concurrent registration", testConcurrentHandler)
}

func testAppMessages(t *testing.T) {
	cases := []struct {
		name, kind, body, id string
		want                 callback.AppMessage
	}{
		{"text", callback.KindText, plaintext, largeID, callback.AppMessage{Content: "hello"}},
		{
			"text extension", callback.KindText,
			prefix + `"extension":7,"msgType":"text","text":{"content":"你好\ud83c\udf0f"}}`, "0007",
			callback.AppMessage{Content: "你好🌏"},
		},
		{
			"image", callback.KindImage, prefix + `"msgType":"image","image":{"media_id":"img"}}`, "0007",
			callback.AppMessage{MediaID: "img"},
		},
		{
			"file", callback.KindFile, prefix + `"msgType":"file","file":{"media_id":"doc"}}`, "0007",
			callback.AppMessage{MediaID: "doc"},
		},
		{
			"file sample", callback.KindFile, prefix + `"msgType":"file","file":{" media_id":"doc"}}`, "0007",
			callback.AppMessage{MediaID: "doc"},
		},
		{
			"sms", callback.KindSMS, smsBody, "0007",
			callback.AppMessage{Content: "验证码", Mobiles: []string{"0001", "0002"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newCodec(t)
			q, env := seal(t, appID, tc.body)
			event, err := c.Parse(q, env)
			require.NoError(t, err)
			msg, err := callback.ParseAppMessage(event)
			require.NoError(t, err)
			assert.Nil(t, event.AppMessage)
			// Keep plaintext and phone numbers out of assertion failures.
			assert.True(t, reflect.DeepEqual(&tc.want, msg), "unexpected application message")
			assert.Equal(t, tc.id, event.PackageID)
			event.AppMessage = msg
			h := callback.NewAppMessageHandler(c)
			calls := 0
			type ctxKey struct{}
			ctx := context.WithValue(t.Context(), ctxKey{}, true)
			h.Handle(tc.kind, func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
				calls++
				assert.Equal(t, true, ctx.Value(ctxKey{}))
				assert.True(t, string(ev.Raw) == tc.body)
				assert.True(t, reflect.DeepEqual(event, ev), "handler and manual events differ")
				return callback.Success(), nil
			})
			w := respond(h, request(t, q, env).WithContext(ctx))
			assert.Equal(t, 1, calls)
			assert.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
			assert.JSONEq(t, accepted, w.Body.String())
			manual, err := c.Encode(callback.Success())
			require.NoError(t, err)
			assert.Equal(t, manual, w.Body.Bytes())
		})
	}
}

func testSMSResult(t *testing.T) {
	c := newCodec(t)
	q, env := seal(t, appID, smsBody)
	h := callback.NewAppMessageHandler(c)
	h.Handle(callback.KindSMS, func(_ context.Context, ev *callback.Event) (callback.Reply, error) {
		ids := ev.AppMessage.Mobiles
		return callback.SMSResult(ids[:1], ids[1:]), nil
	})
	w := respond(h, request(t, q, env))
	require.Equal(t, http.StatusOK, w.Code)
	manual, err := c.Encode(callback.SMSResult([]string{"0001"}, []string{"0002"}))
	require.NoError(t, err)
	want := `{"success":["0001"],"fail":["0002"]}`
	checkSMSReply(t, w.Body.Bytes(), want)
	checkSMSReply(t, manual, want)
	all, err := c.Encode(callback.SMSResult([]string{"0001"}, nil))
	require.NoError(t, err)
	checkSMSReply(t, all, `{"success":["0001"],"fail":[]}`)
	data, err := c.Encode(callback.SMSResult([]string{" "}, nil))
	assert.Error(t, err)
	assert.Nil(t, data)
}

func checkSMSReply(t *testing.T, data []byte, want string) {
	t.Helper()
	var body struct {
		Code    *int   `json:"errcode"`
		Message string `json:"errmsg"`
		Encrypt string `json:"encrypt"`
	}
	require.NoError(t, json.Unmarshal(data, &body))
	require.Equal(t, new(0), body.Code)
	require.Equal(t, "ok", body.Message)
	crypt, err := crypto.New(aesKey, appID)
	require.NoError(t, err)
	plain, err := crypt.Decrypt(body.Encrypt)
	require.NoError(t, err)
	var actual, expected any
	require.True(t, json.Unmarshal(plain, &actual) == nil)
	require.True(t, json.Unmarshal([]byte(want), &expected) == nil)
	assert.True(t, reflect.DeepEqual(expected, actual), "unexpected SMS delivery result")
}

func testRedelivery(t *testing.T) {
	h := callback.NewAppMessageHandler(newCodec(t))
	q, env := fixture()
	var ids []string
	h.Handle(callback.KindText, func(_ context.Context, event *callback.Event) (callback.Reply, error) {
		ids = append(ids, event.PackageID)
		return callback.Success(), nil
	})
	for range 2 {
		assert.Equal(t, http.StatusOK, respond(h, request(t, q, env)).Code)
	}
	assert.Equal(t, []string{largeID, largeID}, ids)
}

func testHandlerInputs(t *testing.T) {
	h := callback.NewAppMessageHandler(newCodec(t))
	calls := 0
	h.Handle(callback.KindText, func(context.Context, *callback.Event) (callback.Reply, error) {
		calls++
		return callback.Success(), nil
	})
	reject := func(r *http.Request, status int) {
		t.Helper()
		w := respond(h, r)
		assert.Equal(t, status, w.Code)
		assert.Zero(t, calls)
		assert.False(t, strings.Contains(w.Body.String(), private) || strings.Contains(w.Body.String(), token))
		assert.NotContains(t, w.Body.String(), "errcode")
	}
	q, env := fixture()
	r := request(t, q, env)
	r.Method = http.MethodGet
	reject(r, http.StatusMethodNotAllowed)
	r = request(t, q, env)
	r.URL.RawQuery += "&nonce=%zz"
	reject(r, http.StatusBadRequest)
	bad := env
	bad.ToApp = otherApp
	reject(request(t, q, bad), http.StatusForbidden)
	bad = env
	bad.ToBuin++
	reject(request(t, q, bad), http.StatusForbidden)
	q.Set(signatureKey, private)
	reject(request(t, q, env), http.StatusForbidden)
	q, env = seal(t, otherApp, plaintext)
	reject(request(t, q, env), http.StatusBadRequest)
	q, env = fixture()
	body, err := json.Marshal(env)
	require.NoError(t, err)
	for _, raw := range []string{"", nullJSON, string(body) + "{}", private} {
		r = request(t, q, env)
		r.Body = io.NopCloser(strings.NewReader(raw))
		reject(r, http.StatusBadRequest)
	}
	for _, size := range []int64{-1, 1<<20 + 1} {
		r = request(t, q, env)
		r.Body = io.NopCloser(strings.NewReader(string(body) + strings.Repeat(" ", 1<<20)))
		r.ContentLength = size
		reject(r, http.StatusRequestEntityTooLarge)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reject(request(t, q, env).WithContext(ctx), http.StatusServiceUnavailable)
}

func testBadMessages(t *testing.T) {
	c := newCodec(t)
	h := callback.NewAppMessageHandler(c)
	calls := 0
	for _, kind := range []string{callback.KindText, callback.KindImage, callback.KindFile, callback.KindSMS, "unknown"} {
		h.Handle(kind, func(context.Context, *callback.Event) (callback.Reply, error) {
			calls++
			return callback.Success(), nil
		})
	}
	_, err := callback.ParseAppMessage(nil)
	require.Error(t, err)
	for _, raw := range []string{
		`{"fromUser":"a","msgId":123,"createTime":1,` + textBody,
		prefix + `"sessionId":"audit",` + textBody,
		prefix + `"msgId":42,"msgType":"file","file":{"media_id":"doc"}}`,
		prefix + `"receiver":"b",` + textBody,
		prefix + `"receivers":["b"],` + textBody,
		prefix + `"broadcast":{},` + textBody,
		prefix + `"system":{},` + textBody,
		prefix + `"session_create":{},` + textBody,
		prefix + `"session_update":{},` + textBody,
		prefix + `"audio":{},` + textBody,
		prefix + `"complex":[],` + textBody,
		prefix + `"version":1,` + textBody,
		`{"fromUser":"a","createTime":1,` + textBody,
		`{"packageId":"p","createTime":1,` + textBody,
		`{"packageId":"p","fromUser":"a",` + textBody,
		prefix + `"msgType":"text","text":null}`,
		prefix + `"msgType":"text","text":{"content":"\ud800"}}`,
		prefix + `"msgType":"text","text":{"content":"x","content":"y"}}`,
		prefix + `"msgType":"image","image":{"media_id":" "}}`,
		prefix + `"msgType":"image","image":{" media_id":"img"}}`,
		prefix + `"msgType":"file","file":{"media_id":"doc"," media_id":"other"}}`,
		prefix + `"msgType":"file","file":{"media_id":"doc","Media_id":"other"}}`,
		prefix + `"msgType":"file","image":{"media_id":"img"}}`,
		prefix + `"msgType":"sms","sms":{"mobiles":[],"content":"a"}}`,
		prefix + `"msgType":"sms","sms":{"mobiles":[""],"content":"a"}}`,
		prefix + `"msgType":"sms","sms":{"mobiles":["1"]}}`,
		prefix + `"msgType":"sms","sms":{"mobiles":["1"],"content":" "}}`,
		prefix + `"msgType":"unknown","unknown":{}}`,
		prefix + `"image":{"media_id":"img"},` + textBody,
	} {
		q, env := seal(t, appID, raw)
		ev, err := c.Parse(q, env)
		require.NoError(t, err)
		msg, err := callback.ParseAppMessage(ev)
		assert.Error(t, err)
		assert.True(t, msg == nil)
		w := respond(h, request(t, q, env))
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Zero(t, calls)
	}
}

func testHandlerFailures(t *testing.T) {
	q, env := fixture()
	h := callback.NewAppMessageHandler(newCodec(t))
	assert.Equal(t, http.StatusNotFound, respond(h, request(t, q, env)).Code)
	assert.Equal(t, http.StatusInternalServerError, respond(callback.NewAppMessageHandler(nil), request(t, q, env)).Code)
	var unconfigured callback.Handler
	unconfigured.Handle(callback.KindText, func(context.Context, *callback.Event) (callback.Reply, error) {
		return callback.Success(), nil
	})
	assert.Equal(t, http.StatusInternalServerError, respond(&unconfigured, request(t, q, env)).Code)
	h.Handle(callback.KindText, func(context.Context, *callback.Event) (callback.Reply, error) {
		return callback.Failure(40001, "denied"), nil
	})
	w := respond(h, request(t, q, env))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, rejected, w.Body.String())
	for _, fn := range []callback.HandlerFunc{
		func(context.Context, *callback.Event) (callback.Reply, error) {
			return callback.Success(), errors.New(private)
		},
		func(context.Context, *callback.Event) (callback.Reply, error) { return callback.Reply{}, nil },
	} {
		h.Handle(callback.KindText, fn)
		w = respond(h, request(t, q, env))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.False(t, strings.Contains(w.Body.String(), private) || strings.Contains(w.Body.String(), "errcode"))
	}
	h.Handle(callback.KindText, nil)
	assert.Equal(t, http.StatusNotFound, respond(h, request(t, q, env)).Code)
}

func testSynchronousHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q, env := seal(t, appID, smsBody)
		h := callback.NewAppMessageHandler(newCodec(t))
		release := make(chan struct{})
		started := false
		h.Handle(callback.KindSMS, func(context.Context, *callback.Event) (callback.Reply, error) {
			started = true
			<-release
			return callback.Success(), nil
		})
		r := request(t, q, env)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(w, r.WithContext(ctx))
		}()
		synctest.Wait()
		assert.True(t, started)
		assert.Empty(t, w.Body.String())
		cancel()
		close(release)
		<-done
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.NotContains(t, w.Body.String(), "errcode")
	})
}

func testConcurrentHandler(t *testing.T) {
	q, env := fixture()
	h := callback.NewAppMessageHandler(newCodec(t))
	var count atomic.Int32
	var wg sync.WaitGroup
	fn := func(context.Context, *callback.Event) (callback.Reply, error) {
		count.Add(1)
		return callback.Success(), nil
	}
	h.Handle(callback.KindText, fn)
	for range 12 {
		r := request(t, q, env)
		wg.Go(func() {
			h.Handle(callback.KindText, fn)
			assert.Equal(t, http.StatusOK, respond(h, r).Code)
		})
	}
	wg.Wait()
	assert.EqualValues(t, 12, count.Load())
}
