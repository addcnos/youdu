package youdu_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

const (
	noticeApp = "app-A"
	badgePath = "/proxy/cgi/set.ent.notice"
	popupPath = "/proxy/cgi/popwindow"
)

type noticeCall func(context.Context, youdu.MessageService, ...youdu.RequestOption) error

func badgeCall(req youdu.BadgeRequest) noticeCall {
	return func(ctx context.Context, messages youdu.MessageService, opts ...youdu.RequestOption) error {
		return messages.SetBadge(ctx, req, opts...)
	}
}

func popupCall(to youdu.Recipient, req youdu.PopupRequest) noticeCall {
	return func(ctx context.Context, messages youdu.MessageService, opts ...youdu.RequestOption) error {
		return messages.Popup(ctx, to, req, opts...)
	}
}

func TestBadgePopup(t *testing.T) {
	t.Run("typed entry point", func(t *testing.T) {
		_, found := reflect.TypeFor[*youdu.Client]().MethodByName("SendPopWindowMessage")
		assert.False(t, found, "legacy popup bypasses validation and uses an obsolete envelope")
	})
	t.Run("payloads", testBadgePopupPayloads)
	t.Run("invalid input", testBadgePopupValidation)
	for _, tc := range []struct {
		name string
		call noticeCall
	}{
		{"badge", badgeCall(youdu.BadgeRequest{Account: account, Count: 1})},
		{"popup", popupCall(youdu.ToUser(account), youdu.PopupRequest{Tip: greeting})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testBadgePopupFailures(t, tc.call)
		})
	}
}

func testBadgePopupPayloads(t *testing.T) {
	user := youdu.ToUser(account)
	full := youdu.PopupRequest{
		URL: portalURL, Tip: greeting, Title: "待办", Width: 400, Height: 300,
		Duration: youdu.PopupForever, Position: youdu.PopupBottomRight,
		NoticeID: "event-42", Mode: youdu.PopupModeWindow,
	}
	for _, tc := range []struct {
		name string
		path string
		call noticeCall
		want string
	}{
		{
			"clear badge", badgePath, badgeCall(youdu.BadgeRequest{Account: account, Count: 0}),
			`{"account":"10001","count":0}`,
		},
		{
			"badge with tip", badgePath, badgeCall(youdu.BadgeRequest{Account: account, Count: 8, Tip: greeting}),
			`{"account":"10001","count":8,"tip":"你好"}`,
		},
		{
			"tip", popupPath, popupCall(user, youdu.PopupRequest{Tip: greeting}),
			`{"toUser":"10001","popWindow":{"tip":"你好"}}`,
		},
		{
			"blank URL does not override tip", popupPath, popupCall(user, youdu.PopupRequest{URL: " ", Tip: greeting}),
			`{"toUser":"10001","popWindow":{"tip":"你好"}}`,
		},
		{
			"application mode", popupPath, popupCall(user, youdu.PopupRequest{Tip: greeting, Mode: 3}),
			`{"toUser":"10001","popWindow":{"tip":"你好","pop_mode":3}}`,
		},
		{"browser", popupPath, popupCall(youdu.ToDepartments(2, 7), youdu.PopupRequest{
			URL: portalURL, Duration: 10, Mode: youdu.PopupModeBrowser,
		}), `{"toDept":"2|7","popWindow":{"url":"https://example.org/home?a=1&b=2","duration":10,"pop_mode":1}}`},
		{
			"all fields", popupPath, popupCall(youdu.ToUsers("a", "b").WithDepartments(1), full),
			`{"toUser":"a|b","toDept":"1","popWindow":{"url":"https://example.org/home?a=1&b=2",
			"tip":"你好","title":"待办","width":400,"height":300,"duration":-1,
			"position":3,"notice_id":"event-42","pop_mode":2}}`,
		},
		{
			"explicit broadcast", popupPath, popupCall(youdu.ToAll(), youdu.PopupRequest{Tip: greeting}),
			`{"toDept":"0","popWindow":{"tip":"你好"}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want any
			require.NoError(t, json.Unmarshal([]byte(tc.want), &want))
			codec, err := crypto.New(messageKey(), noticeApp)
			require.NoError(t, err)
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, tc.path, r.URL.Path)
				assert.True(t, r.URL.RawQuery == "", "unexpected query or access token")
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
				assert.Equal(t, "notice-agent", r.UserAgent())
				assert.Equal(t, "once", r.Header.Get("X-Request-ID"))
				var envelope map[string]string
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&envelope)) {
					return
				}
				assert.Len(t, envelope, 2)
				assert.Equal(t, noticeApp, envelope["app_id"])
				plain, err := codec.Decrypt(envelope["msg_encrypt"])
				if !assert.NoError(t, err) {
					return
				}
				var got any
				assert.NoError(t, json.Unmarshal(plain, &got))
				assert.True(t, reflect.DeepEqual(want, got), "unexpected decrypted notice")
				_, _ = io.WriteString(w, messageOK)
			}))
			defer server.Close()
			provider := &messageProvider{}
			client, err := youdu.NewClient(server.URL+"/proxy/", 123, noticeApp, messageKey(),
				youdu.WithTokenProvider(provider))
			require.NoError(t, err)
			err = tc.call(t.Context(), client.Messages, youdu.WithUserAgent("notice-agent"),
				youdu.WithRequestHeader("X-Request-ID", "once"))
			require.NoError(t, err)
			assert.EqualValues(t, 1, calls.Load())
			assert.Zero(t, provider.lookups.Load())
		})
	}
}

func testBadgePopupValidation(t *testing.T) {
	var calls atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, messageOK)
	}), youdu.WithTokenProvider(provider))
	user := youdu.ToUser(account)
	valid := youdu.PopupRequest{Tip: greeting}
	for _, tc := range []struct {
		name string
		call noticeCall
	}{
		{"blank account", badgeCall(youdu.BadgeRequest{Account: " "})},
		{"multiple accounts", badgeCall(youdu.BadgeRequest{Account: "a|b"})},
		{"negative count", badgeCall(youdu.BadgeRequest{Account: account, Count: -1})},
		{"bad badge tip", badgeCall(youdu.BadgeRequest{Account: account, Tip: "\xff"})},
		{"no recipients", popupCall(youdu.Recipient{}, valid)},
		{"invalid department", popupCall(youdu.ToDepartments(0), valid)},
		{"mailbox", popupCall(youdu.ToEmails(mailbox), valid)},
		{"no content", popupCall(user, youdu.PopupRequest{Title: greeting})},
		{"blank content", popupCall(user, youdu.PopupRequest{URL: " ", Tip: "\t"})},
		{"invalid URL encoding", popupCall(user, youdu.PopupRequest{URL: "\xff", Tip: greeting})},
		{"invalid tip encoding", popupCall(user, youdu.PopupRequest{URL: portalURL, Tip: "\xff"})},
		{"invalid title", popupCall(user, youdu.PopupRequest{Tip: greeting, Title: "\xff"})},
		{"invalid notice ID", popupCall(user, youdu.PopupRequest{Tip: greeting, NoticeID: "\xff"})},
		{"negative width", popupCall(user, youdu.PopupRequest{Tip: greeting, Width: -1})},
		{"negative height", popupCall(user, youdu.PopupRequest{Tip: greeting, Height: -1})},
		{"bad duration", popupCall(user, youdu.PopupRequest{Tip: greeting, Duration: -2})},
		{"negative position", popupCall(user, youdu.PopupRequest{Tip: greeting, Position: -1})},
		{"bad position", popupCall(user, youdu.PopupRequest{Tip: greeting, Position: 5})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, tc.call(t.Context(), client.Messages))
			assert.Zero(t, calls.Load())
			assert.Zero(t, provider.lookups.Load())
		})
	}
}

func testBadgePopupFailures(t *testing.T, call noticeCall) {
	for _, tc := range []struct {
		name   string
		status int
		code   int
	}{
		{"business error", http.StatusOK, 100002},
		{"unavailable", http.StatusServiceUnavailable, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			provider := &messageProvider{}
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, `{"errcode":100002,"errmsg":"rejected"}`)
			}), youdu.WithTokenProvider(provider), youdu.WithRetryPolicy(func(string, int, int, error) bool { return true }))
			err := call(t.Context(), client.Messages)
			var apiErr *youdu.Error
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tc.status, apiErr.HTTPStatus)
			assert.Equal(t, tc.code, apiErr.Code)
			assert.EqualValues(t, 1, calls.Load())
			assert.Zero(t, provider.lookups.Load())
			assert.Zero(t, provider.invalidations.Load())
		})
	}
	t.Run("timeout after write", func(t *testing.T) {
		var writes atomic.Int32
		transport := ssoTransport(func(r *http.Request) (*http.Response, error) {
			n, err := io.Copy(io.Discard, r.Body)
			assert.NoError(t, err)
			assert.NoError(t, r.Body.Close())
			assert.Positive(t, n)
			writes.Add(1)
			return nil, context.DeadlineExceeded
		})
		client, err := youdu.NewClient("https://example.invalid", 123, noticeApp, messageKey(),
			youdu.WithHTTPClient(&http.Client{Transport: transport}))
		require.NoError(t, err)
		require.ErrorIs(t, call(t.Context(), client.Messages), context.DeadlineExceeded)
		assert.EqualValues(t, 1, writes.Load())
	})
}
