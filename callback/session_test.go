package callback_test

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/callback"
)

const (
	dave        = "dave"
	auditGroup  = "group"
	alice       = "alice"
	bob         = "bob"
	greeting    = "hello"
	auditPrefix = `{"createTime":1492482675,"fromUser":"alice",`
	groupPrefix = auditPrefix + `"sessionId":"group","version":9007199254740993,`
	msgPrefix   = auditPrefix + `"msgId":4294967297,"receiver":"bob",`
	directText  = msgPrefix + textBody
	imageBody   = `{"name":"pic.jpg","image_id":"photo","size":"123"}`
	noticeBody  = `{"title":"Notice","content":[{"txt":"hello"}],` +
		`"select_dept":[{"id":0,"name":"All"}],"select_user":["bob"]}}`
)

func TestSessionEvents(t *testing.T) {
	t.Run("messages", testSessionMessages)
	t.Run("changes", testSessionChanges)
	t.Run("notices", testSessionNotices)
	t.Run("separate endpoints", testSessionEndpoints)
	t.Run("invalid messages", testInvalidSessionMessages)
	t.Run("invalid changes and notices", testInvalidSessionNotifications)
	t.Run("redelivery", testSessionRedelivery)
}

func auditImage() callback.SessionPart {
	return callback.SessionPart{Kind: callback.KindImage, MediaID: "photo", Name: "pic.jpg", Size: 123}
}

func testSessionMessages(t *testing.T) {
	image := auditImage()
	for _, tc := range []struct {
		name, kind, body string
		want             []callback.SessionPart
	}{
		{"text", callback.KindText, textBody, []callback.SessionPart{{Kind: callback.KindText, Content: greeting}}},
		{
			"single image", callback.KindComplex, `"msgType":"complex","complex":` + imageBody + `}`,
			[]callback.SessionPart{image},
		},
		{
			"image from field table", callback.KindImage,
			`"msgType":"image","image":{"name":"pic.jpg","media_id":"photo","size":123}}`,
			[]callback.SessionPart{image},
		},
		{
			"file", callback.KindFile, `"msgType":"file","file":{"name":"f","media_id":"attachment","size":"0"}}`,
			[]callback.SessionPart{{Kind: callback.KindFile, Name: "f", MediaID: "attachment"}},
		},
		{
			"audio", callback.KindAudio, `"msgType":"audio","audio":{"media_id":"sound","size":"9007199254740993"}}`,
			[]callback.SessionPart{{Kind: callback.KindAudio, MediaID: "sound", Size: 9007199254740993}},
		},
		{
			"mixed", callback.KindComplex, `"msgType":"complex","complex":[` + imageBody +
				`,{"title":"example","url":"https://example.org"},{"txt":"你好🌏"},{"txt":" "},` + imageBody + `]}`,
			[]callback.SessionPart{
				image,
				{Kind: callback.KindLink, Title: "example", URL: "https://example.org"},
				{Kind: callback.KindText, Content: "你好🌏"},
				{Kind: callback.KindText, Content: " "},
				image,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := groupPrefix + `"receiver":"bob","msgId":4294967297,"extra":true,` + tc.body
			want := callback.SessionEvent{
				SessionID: auditGroup, Version: 9007199254740993, Receiver: bob, MessageID: 4294967297, Parts: tc.want,
			}
			msg := checkSession(t, raw, tc.kind, want)
			if tc.kind == callback.KindComplex {
				assert.True(t, msg.MessageID == 4294967297 && msg.Parts[0].Kind == "image")
			}
		})
	}
	t.Run("direct", func(t *testing.T) {
		checkSession(t, directText, callback.KindText, callback.SessionEvent{
			Receiver: bob, MessageID: 4294967297, Parts: []callback.SessionPart{{Kind: callback.KindText, Content: greeting}},
		})
	})
	t.Run("large message ID", func(t *testing.T) {
		raw := groupPrefix + `"msgId":9223372036854775807,` + textBody
		checkSession(t, raw, callback.KindText, callback.SessionEvent{
			SessionID: auditGroup, Version: 9007199254740993, MessageID: 9223372036854775807,
			Parts: []callback.SessionPart{{Kind: callback.KindText, Content: greeting}},
		})
	})
}

func testSessionChanges(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		raw := groupPrefix + `"msgType":"session_create","session_create":` +
			`{"type":"multi","title":"Team","member":["alice","bob","charlie"]}}`
		checkSession(t, raw, callback.KindSessionCreate, callback.SessionEvent{
			SessionID: auditGroup, Version: 9007199254740993, Type: "multi", Owner: alice,
			Title: new("Team"), Members: []string{alice, bob, "charlie"},
		})
	})
	t.Run("update", func(t *testing.T) {
		raw := groupPrefix + `"msgType":"session_update","session_update":` +
			`{"owner":"bob","title":"New","addMember":["dave"],"delMember":["charlie"]}}`
		checkSession(t, raw, callback.KindSessionUpdate, callback.SessionEvent{
			SessionID: auditGroup, Version: 9007199254740993, Owner: bob, Title: new("New"),
			AddMembers: []string{dave}, RemoveMembers: []string{"charlie"},
		})
	})
	t.Run("partial update", func(t *testing.T) {
		raw := groupPrefix + `"msgType":"session_update","session_update":{"addMember":["dave"]}}`
		partial := checkSession(t, raw, callback.KindSessionUpdate, callback.SessionEvent{
			SessionID: auditGroup, Version: 9007199254740993, AddMembers: []string{dave},
		})
		clear := groupPrefix + `"msgType":"session_update","session_update":{"title":"","addMember":["dave"]}}`
		cleared := checkSession(t, clear, callback.KindSessionUpdate, callback.SessionEvent{
			SessionID: auditGroup, Version: 9007199254740993, AddMembers: []string{dave}, Title: new(""),
		})
		assert.Nil(t, partial.Title)
		assert.Equal(t, new(""), cleared.Title)
	})
}

func testSessionNotices(t *testing.T) {
	want := callback.SessionEvent{
		Title: new("Notice"), Receivers: []string{alice, bob}, SelectedUsers: []string{bob},
		SelectedDepartments: []callback.SessionDepartment{{ID: 0, Name: "All"}},
		Parts:               []callback.SessionPart{{Kind: callback.KindText, Content: greeting}},
	}
	t.Run("broadcast", func(t *testing.T) {
		raw := auditPrefix + `"receivers":["alice","bob"],"msgType":"broadcast","broadcast":` + noticeBody
		checkSession(t, raw, callback.KindBroadcast, want)
	})
	t.Run("system without sender", func(t *testing.T) {
		raw := `{"createTime":1,"receivers":["alice","bob"],"msgType":"system","system":` + noticeBody
		checkSession(t, raw, callback.KindSystem, want)
	})
	t.Run("system rich text", func(t *testing.T) {
		raw := `{"createTime":1,"receivers":["bob"],"msgType":"system","system":` +
			`{"title":"Notice","content":[{"title":"Docs","url":"https://example.org"},` + imageBody + `]}}`
		checkSession(t, raw, callback.KindSystem, callback.SessionEvent{
			Title: new("Notice"), Receivers: []string{bob}, Parts: []callback.SessionPart{
				{Kind: callback.KindLink, Title: "Docs", URL: "https://example.org"},
				auditImage(),
			},
		})
	})
	for _, kind := range []string{callback.KindBroadcast, callback.KindSystem} {
		t.Run(kind+" single image", func(t *testing.T) {
			raw := auditPrefix + `"receivers":["bob"],"msgType":"` + kind + `","` + kind + `":` +
				`{"title":"Picture","content":` + imageBody + `}}`
			checkSession(t, raw, kind, callback.SessionEvent{
				Title: new("Picture"), Receivers: []string{bob},
				Parts: []callback.SessionPart{auditImage()},
			})
		})
	}
}

func checkSession(t *testing.T, raw, kind string, want callback.SessionEvent) *callback.SessionEvent {
	t.Helper()
	c := newCodec(t)
	q, env := seal(t, appID, raw)
	ev, err := c.Parse(q, env)
	require.NoError(t, err)
	require.Equal(t, kind, ev.Kind)
	require.Nil(t, ev.Session)
	msg, err := callback.ParseSession(ev)
	require.NoError(t, err)
	require.True(t, reflect.DeepEqual(&want, msg), "unexpected session payload")
	assert.True(t, string(ev.Raw) == raw)
	assert.True(t, fmt.Sprintf("%#v", *msg) == "[REDACTED]")
	for _, part := range msg.Parts {
		assert.True(t, fmt.Sprint(part) == "[REDACTED]")
	}
	ev.Session = msg
	manual, err := c.Encode(callback.Success())
	require.NoError(t, err)
	h := callback.NewSessionHandler(c)
	calls := 0
	h.Handle(kind, func(_ context.Context, got *callback.Event) (callback.Reply, error) {
		calls++
		assert.True(t, reflect.DeepEqual(ev, got), "handler and manual events differ")
		assert.Nil(t, got.AppMessage)
		return callback.Success(), nil
	})
	w := respond(h, request(t, q, env))
	assert.Equal(t, 1, calls)
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, accepted, w.Body.String())
	assert.Equal(t, manual, w.Body.Bytes())
	return msg
}

func testSessionEndpoints(t *testing.T) {
	c := newCodec(t)
	app, audit := callback.NewAppMessageHandler(c), callback.NewSessionHandler(c)
	q, env := seal(t, appID, directText)
	assert.Equal(t, http.StatusNotFound, respond(audit, request(t, q, env)).Code)
	calls := 0
	fn := func(context.Context, *callback.Event) (callback.Reply, error) {
		calls++
		return callback.Success(), nil
	}
	for _, kind := range []string{callback.KindText, callback.KindFile, callback.KindImage, callback.KindComplex} {
		app.Handle(kind, fn)
		audit.Handle(kind, fn)
	}
	for _, body := range []string{
		directText, msgPrefix + `"msgType":"complex","complex":` + imageBody + `}`,
		msgPrefix + `"msgType":"file","file":{"media_id":"attachment","name":"f","size":1}}`,
	} {
		q, env = seal(t, appID, body)
		assert.Equal(t, http.StatusBadRequest, respond(app, request(t, q, env)).Code)
	}
	for _, body := range []string{
		plaintext, prefix + `"msgType":"file","file":{"media_id":"attachment"}}`,
		prefix + `"msgType":"image","image":{"media_id":"photo"}}`,
	} {
		q, env = seal(t, appID, body)
		assert.Equal(t, http.StatusBadRequest, respond(audit, request(t, q, env)).Code)
	}
	q, env = seal(t, appID, directText)
	q.Set(signatureKey, private)
	assert.Equal(t, http.StatusForbidden, respond(audit, request(t, q, env)).Code)
	q, env = seal(t, otherApp, directText)
	assert.Equal(t, http.StatusBadRequest, respond(audit, request(t, q, env)).Code)
	assert.Zero(t, calls)
}

func testSessionRedelivery(t *testing.T) {
	q, env := seal(t, appID, prefix+`"msgId":9007199254740993,"receiver":"bob",`+textBody)
	h := callback.NewSessionHandler(newCodec(t))
	calls := 0
	h.Handle(callback.KindText, func(_ context.Context, ev *callback.Event) (callback.Reply, error) {
		calls++
		assert.Equal(t, "0007", ev.PackageID)
		assert.Equal(t, int64(9007199254740993), ev.Session.MessageID)
		return callback.Success(), nil
	})
	for range 2 {
		assert.Equal(t, http.StatusOK, respond(h, request(t, q, env)).Code)
	}
	assert.Equal(t, 2, calls)
}

func testInvalidSessionMessages(t *testing.T) {
	msg, err := callback.ParseSession(nil)
	assert.Error(t, err)
	assert.True(t, msg == nil)
	rejectSessions(t, []string{
		plaintext,
		auditPrefix + `"msgId":1,` + textBody,
		auditPrefix + `"receiver":"bob",` + textBody,
		`{"createTime":1,"msgId":1,"receiver":"bob",` + textBody,
		`{"fromUser":"a","msgId":1,"receiver":"bob",` + textBody,
		auditPrefix + `"msgId":9223372036854775808,"receiver":"bob",` + textBody,
		msgPrefix + `"MsgId":1,` + textBody,
		msgPrefix + `"msgId":1,` + textBody,
		msgPrefix + `"version":-1,` + textBody,
		auditPrefix + `"msgId":1,"receiver":"\ud800",` + textBody,
		msgPrefix + `"receivers":["b"],` + textBody,
		msgPrefix + `"sms":{},` + textBody,
		msgPrefix + `"session_update":{},` + textBody,
		msgPrefix + `"msgType":"text","text":{"content":"x","Content":"y"}}`,
		msgPrefix + `"msgType":"text","text":{"txt":"x","content":"y"}}`,
		msgPrefix + `"msgType":"text","text":{"txt":"x"}}`,
		msgPrefix + `"msgType":"text","text":{"content":"\ud800"}}`,
		msgPrefix + `"msgType":"file","file":{"name":"x","media_id":"id","size":-1}}`,
		msgPrefix + `"msgType":"file","file":{"media_id":"id","size":1}}`,
		msgPrefix + `"msgType":"audio","audio":{"media_id":"id","size":"1.5"}}`,
		msgPrefix + `"msgType":"audio","audio":{"media_id":"id","size":null}}`,
		msgPrefix + `"msgType":"audio","audio":{"media_id":""}}`,
		msgPrefix + `"msgType":"complex","complex":null}`,
		msgPrefix + `"msgType":"complex","complex":[]}`,
		msgPrefix + `"msgType":"complex","complex":{"txt":"single"}}`,
		msgPrefix + `"msgType":"complex","complex":[{"txt":"hello"},{"audio":"x"}]}`,
		msgPrefix + `"msgType":"complex","complex":[{"txt":"x","image_id":"photo","name":"f","size":1}]}`,
		msgPrefix + `"msgType":"complex","complex":[{"txt":"x","txt":"y"}]}`,
		msgPrefix + `"msgType":"complex","complex":[{"txt":"x","content":"y"}]}`,
		msgPrefix + `"msgType":"complex","complex":[{"title":"missing URL"}]}`,
		msgPrefix + `"msgType":"complex","complex":[{"image_id":"a","media_id":"b","name":"f","size":1}]}`,
		msgPrefix + `"msgType":"unknown","unknown":{}}`,
	})
}

func testInvalidSessionNotifications(t *testing.T) {
	rejectSessions(t, []string{
		auditPrefix + `"sessionId":"x","msgType":"session_update","session_update":{"owner":"bob"}}`,
		groupPrefix + `"msgType":"session_create","session_create":{"type":"multi","title":"t","member":[]}}`,
		groupPrefix + `"msgType":"session_create","session_create":` +
			`{"type":"multi","title":"t","member":["bob","cathy","dave"]}}`,
		groupPrefix + `"msgType":"session_update","session_update":{"addMember":[""]}}`,
		groupPrefix + `"msgType":"session_update","session_update":{}}`,
		groupPrefix + `"msgType":"session_update","session_update":{"owner":"a","Owner":"b"}}`,
		auditPrefix + `"msgType":"broadcast","broadcast":` + noticeBody,
		`{"createTime":1,"receivers":["a"],"msgType":"broadcast","broadcast":` + noticeBody,
		auditPrefix + `"receivers":[""],"msgType":"system","system":` + noticeBody,
		auditPrefix + `"receivers":["a"],"msgType":"system","system":{"title":"t","content":[]}}`,
		auditPrefix + `"receivers":["a"],"msgType":"system","system":{"content":[{"txt":"a"}]}}`,
		auditPrefix + `"receivers":["a"],"msgType":"system","system":` +
			`{"title":"t","content":[{"txt":"a"}],"select_dept":[{"name":"missing id"}]}}`,
	})
}

func rejectSessions(t *testing.T, bodies []string) {
	t.Helper()
	c := newCodec(t)
	h := callback.NewSessionHandler(c)
	calls := 0
	for i, raw := range bodies {
		q, env := seal(t, appID, raw)
		ev, err := c.Parse(q, env)
		require.NoError(t, err)
		msg, err := callback.ParseSession(ev)
		require.Error(t, err, "case %d", i)
		assert.True(t, msg == nil)
		h.Handle(ev.Kind, func(context.Context, *callback.Event) (callback.Reply, error) {
			calls++
			return callback.Success(), nil
		})
		w := respond(h, request(t, q, env))
		assert.Equal(t, http.StatusBadRequest, w.Code, "case %d", i)
		assert.False(t, strings.Contains(w.Body.String(), "errcode"))
		assert.Zero(t, calls)
	}
}
