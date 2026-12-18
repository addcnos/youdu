package youdu_test

import (
	"context"
	"encoding/json"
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
	sessionIDField  = "sessionId"
	sessionSendPath = "/proxy/cgi/session/send"
	sessionSender   = "sender-01"
	sessionFilename = "会议记录.pdf"
	sessionFileID   = "file-id"
)

func TestSessionSend(t *testing.T) {
	t.Run("typed entry point", func(t *testing.T) {
		for _, name := range []string{
			"SendSessionMessage", "SendTextSessionMessage", "SendImageSessionMessage",
			"SendFileSessionMessage", "SendVoiceSessionMessage", "SendVideoSessionMessage",
		} {
			_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
			assert.False(t, found, "legacy %s bypasses session validation", name)
		}
	})
	t.Run("payloads", testSessionPayloads)
	t.Run("content types", testSessionTypes)
	t.Run("invalid input", testInvalidSessionSend)
	t.Run("write failures", testSessionSendFailures)
}

func testSessionPayloads(t *testing.T) {
	const (
		text       = "你好 👋\n明天见"
		size int64 = 4294967297
	)
	for _, target := range []struct {
		name  string
		to    youdu.SessionTarget
		field string
		id    string
	}{
		{"direct", youdu.Direct(account), "receiver", account},
		{"multi", youdu.InSession(sessionID), sessionIDField, sessionID},
	} {
		t.Run(target.name, func(t *testing.T) {
			for _, tc := range []struct {
				body youdu.SessionMessage
				want string
			}{
				{youdu.Text(text), `{"msgType":"text","text":{"content":"你好 👋\n明天见"}}`},
				{youdu.Image("img-1"), `{"msgType":"image","image":{"media_id":"img-1"}}`},
				{
					youdu.SessionFile(sessionFileID, sessionFilename, size),
					`{"msgType":"file","file":{"media_id":"file-id","name":"会议记录.pdf","size":4294967297}}`,
				},
				{youdu.Voice("voice-1"), `{"msgType":"voice","voice":{"media_id":"voice-1"}}`},
				{youdu.Video("video-1"), `{"msgType":"video","video":{"media_id":"video-1"}}`},
			} {
				var want map[string]any
				require.NoError(t, json.Unmarshal([]byte(tc.want), &want))
				want[target.field] = target.id
				want["sender"] = sessionSender
				t.Run(want["msgType"].(string), func(t *testing.T) {
					checkSessionSend(t, target.to, tc.body, want)
				})
			}
		})
	}
	t.Run("empty file", func(t *testing.T) {
		body := youdu.SessionFile(sessionFileID, sessionFilename, 0)
		var want map[string]any
		require.NoError(t, json.Unmarshal([]byte(`{
			"sender":"sender-01","receiver":"10001","msgType":"file",
			"file":{"media_id":"file-id","name":"会议记录.pdf","size":0}
		}`), &want))
		checkSessionSend(t, youdu.Direct(account), &body, want)
	})
}

func checkSessionSend(t *testing.T, to youdu.SessionTarget, body youdu.SessionMessage, want map[string]any) {
	t.Helper()
	var requests atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		assert.Equal(t, sessionSendPath, r.URL.Path)
		wantQuery := url.Values{"accessToken": {"sample-1"}}
		assert.True(t, r.URL.RawQuery == wantQuery.Encode(), "unexpected session authentication")
		assert.Equal(t, "session-agent", r.UserAgent())
		assert.Equal(t, "send-1", r.Header.Get("X-Request-ID"))
		checkEncryptedPost(t, r, want)
		_, _ = io.WriteString(w, messageOK)
	}), youdu.WithTokenProvider(provider))
	err := client.Sessions.Send(t.Context(), sessionSender, to, body,
		youdu.WithUserAgent("session-agent"), youdu.WithRequestHeader("X-Request-ID", "send-1"))
	require.NoError(t, err)
	assert.EqualValues(t, 1, requests.Load())
	assert.EqualValues(t, 1, provider.lookups.Load())
}

func testSessionTypes(t *testing.T) {
	// A file in an application message needs only a media ID.
	for _, body := range []youdu.AppMessage{
		youdu.File(sessionFileID), youdu.Link("session link", portalURL), youdu.News(), youdu.ExternalLinks(),
		youdu.System(youdu.SystemNotice{}), youdu.SMS(account, greeting), youdu.Mail(youdu.MailNotice{}),
	} {
		_, ok := body.(youdu.SessionMessage)
		assert.False(t, ok, "%T must be application-only", body)
	}
	for _, body := range []youdu.SessionMessage{
		youdu.SessionFile(sessionFileID, sessionFilename, 1), youdu.Voice("audio"), youdu.Video("movie"),
	} {
		_, ok := body.(youdu.AppMessage)
		assert.False(t, ok, "%T must be session-only", body)
	}
}

func testInvalidSessionSend(t *testing.T) {
	provider := &messageProvider{}
	var requests atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, messageOK)
	}), youdu.WithTokenProvider(provider))
	to := youdu.Direct(account)
	text := youdu.Text(greeting)
	type wrapped struct{ youdu.SessionMessage }
	for _, tc := range []struct {
		name   string
		sender string
		to     youdu.SessionTarget
		body   youdu.SessionMessage
	}{
		{"missing sender", " ", to, text},
		{"multiple senders", "user1|user2", to, text},
		{"invalid sender", "\xff", to, text},
		{"missing target", sessionSender, youdu.SessionTarget{}, text},
		{"blank receiver", sessionSender, youdu.Direct(" "), text},
		{"multiple receivers", sessionSender, youdu.Direct("user1|user2"), text},
		{"invalid receiver", sessionSender, youdu.Direct("\xff"), text},
		{"blank session", sessionSender, youdu.InSession("\t"), text},
		{"invalid session", sessionSender, youdu.InSession("\xff"), text},
		{"no content", sessionSender, to, nil},
		{"embedded interface", sessionSender, to, wrapped{text}},
		{"blank text", sessionSender, to, youdu.Text(" ")},
		{"invalid text", sessionSender, to, youdu.Text("\xff")},
		{"blank image", sessionSender, to, youdu.Image("")},
		{"blank file ID", sessionSender, to, youdu.SessionFile("", sessionFilename, 1)},
		{"blank filename", sessionSender, to, youdu.SessionFile(sessionFileID, " ", 1)},
		{"invalid filename", sessionSender, to, youdu.SessionFile(sessionFileID, "\xff", 1)},
		{"negative size", sessionSender, to, youdu.SessionFile(sessionFileID, sessionFilename, -1)},
		{"blank voice", sessionSender, to, youdu.Voice(" ")},
		{"invalid video", sessionSender, to, youdu.Video("\xff")},
		{"nil text", sessionSender, to, (*youdu.TextContent)(nil)},
		{"nil image", sessionSender, to, (*youdu.ImageContent)(nil)},
		{"nil file", sessionSender, to, (*youdu.SessionFileContent)(nil)},
		{"nil voice", sessionSender, to, (*youdu.VoiceContent)(nil)},
		{"nil video", sessionSender, to, (*youdu.VideoContent)(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := client.Sessions.Send(t.Context(), tc.sender, tc.to, tc.body)
			require.Error(t, err)
			assert.Zero(t, provider.lookups.Load())
			assert.Zero(t, requests.Load())
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, client.Sessions.Send(ctx, sessionSender, to, text), context.Canceled)
	assert.Zero(t, provider.lookups.Load())
	assert.Zero(t, requests.Load())
}

func testSessionSendFailures(t *testing.T) {
	for _, tc := range []struct {
		name          string
		status        int
		code          int
		invalidations int32
	}{
		{"rejected recipient", http.StatusOK, 40001, 0},
		{"expired token", http.StatusOK, 100002, 1},
		{"server error", http.StatusServiceUnavailable, 0, 0},
		{"response dropped", 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			provider := &messageProvider{}
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends.Add(1)
				assert.Equal(t, sessionSendPath, r.URL.Path)
				n, err := io.Copy(io.Discard, r.Body)
				assert.NoError(t, err)
				assert.Positive(t, n)
				if tc.status == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprintf(w, `{"errcode":%d,"errmsg":"rejected sample-1"}`, tc.code)
			}), youdu.WithTokenProvider(provider), youdu.WithRetryPolicy(func(string, int, int, error) bool { return true }))
			err := client.Sessions.Send(t.Context(), sessionSender, youdu.InSession(sessionID), youdu.Text(greeting))
			require.Error(t, err)
			assert.False(t, strings.Contains(err.Error(), "sample-1"), "access token exposed")
			if tc.status == 0 {
				var transportErr *url.Error
				require.ErrorAs(t, err, &transportErr)
			} else {
				var apiErr *youdu.Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, tc.status, apiErr.HTTPStatus)
				assert.Equal(t, tc.code, apiErr.Code)
			}
			assert.EqualValues(t, 1, sends.Load())
			assert.EqualValues(t, 1, provider.lookups.Load())
			assert.Equal(t, tc.invalidations, provider.invalidations.Load())
		})
	}
}
