package youdu_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

const (
	messageApp   = "message-app"
	msgTypeField = "msgType"
	messagePath  = "/proxy/cgi/msg/send"
	messageOK    = `{"errcode":0,"errmsg":"ok"}`
	greeting     = "你好"
	account      = "10001"
)

func messageKey() string { return base64.StdEncoding.EncodeToString(make([]byte, 32)) }

type stubMessages struct{}

func (stubMessages) Send(context.Context, youdu.Recipient, youdu.AppMessage, ...youdu.RequestOption) error {
	return nil
}

func (stubMessages) SetBadge(context.Context, youdu.BadgeRequest, ...youdu.RequestOption) error {
	return nil
}

func (stubMessages) Popup(context.Context, youdu.Recipient, youdu.PopupRequest, ...youdu.RequestOption) error {
	return nil
}

func TestSendText(t *testing.T) {
	t.Run("typed entry point", func(t *testing.T) {
		for _, name := range []string{"SendTextMessage", "SendMessage"} {
			_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
			assert.False(t, found, "legacy %s bypasses recipient validation", name)
		}
	})
	t.Run("external implementation", func(t *testing.T) {
		var service youdu.MessageService = stubMessages{}
		client := &youdu.Client{Messages: service}
		require.NoError(t, client.Messages.Send(t.Context(), youdu.ToUser(account), youdu.Text(greeting)))
	})
	t.Run("encrypted delivery", testTextDelivery)
	t.Run("recipients", testTextRecipients)
	t.Run("local validation", testInvalidText)
	t.Run("write failures", testTextFailures)
	t.Run("interrupted response", testSendReadError)
	t.Run("long text", func(t *testing.T) {
		content := strings.Repeat("👋", 601)
		client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checkText(t, r, account, "", content)
			_, _ = io.WriteString(w, messageOK)
		}), youdu.WithTokenProvider(&messageProvider{}))
		body := youdu.Text(content)
		require.NoError(t, client.Messages.Send(t.Context(), youdu.ToUser(account), &body))
	})
}

func newMessageClient(t *testing.T, h http.Handler, opts ...youdu.Option) *youdu.Client {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	client, err := youdu.NewClient(server.URL+"/proxy/", 123, messageApp, messageKey(), opts...)
	require.NoError(t, err)
	return client
}

func checkText(t *testing.T, r *http.Request, users, depts, content string) {
	t.Helper()
	want := map[string]any{msgTypeField: "text", "text": map[string]string{"content": content}}
	if users != "" {
		want["toUser"] = users
	}
	if depts != "" {
		want["toDept"] = depts
	}
	checkMessage(t, r, want)
}

func checkMessage(t *testing.T, r *http.Request, want map[string]any) {
	t.Helper()
	assert.Equal(t, messagePath, r.URL.Path)
	checkEncryptedPost(t, r, want)
}

// Decode the wire payload independently of the SDK's request types.
func checkEncryptedPost(t *testing.T, r *http.Request, want map[string]any) {
	t.Helper()
	assert.Equal(t, http.MethodPost, r.Method)
	assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
	var envelope map[string]any
	if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&envelope)) {
		return
	}
	assert.Equal(t, 3, len(envelope))
	assert.EqualValues(t, 123, envelope["buin"])
	assert.Equal(t, messageApp, envelope["appId"])
	codec, err := crypto.New(messageKey(), messageApp)
	if !assert.NoError(t, err) {
		return
	}
	ciphertext, _ := envelope["encrypt"].(string)
	plain, err := codec.Decrypt(ciphertext)
	if !assert.NoError(t, err) {
		return
	}
	expected, err := json.Marshal(want)
	assert.NoError(t, err)
	var got any
	if !assert.NoError(t, json.Unmarshal(plain, &got)) {
		return
	}
	encoded, err := json.Marshal(got)
	assert.NoError(t, err)
	assert.True(t, string(encoded) == string(expected), "unexpected encrypted request payload")
}

func testTextDelivery(t *testing.T) {
	var fetches, sends atomic.Int32
	codec, err := crypto.New(messageKey(), messageApp)
	require.NoError(t, err)
	const token = "test+ /&token"
	cipher, err := codec.Encrypt([]byte(`{"accessToken":"` + token + `","expireIn":7200}`))
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /proxy/cgi/gettoken", func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		assert.True(t, r.URL.RawQuery == "")
		assert.Empty(t, r.Header.Get("X-Request-ID"))
		assert.Equal(t, "default-agent", r.UserAgent())
		writeMessageToken(w, cipher)
	})
	mux.HandleFunc("POST "+messagePath, func(w http.ResponseWriter, r *http.Request) {
		n := sends.Add(1)
		assert.True(t, r.URL.RawQuery == "accessToken="+url.QueryEscape(token), "incorrect authentication")
		checkText(t, r, account, "", greeting)
		if n == 1 {
			assert.Equal(t, "once", r.Header.Get("X-Request-ID"))
			assert.Equal(t, "override", r.UserAgent())
		} else {
			assert.Empty(t, r.Header.Get("X-Request-ID"))
			assert.Equal(t, "default-agent", r.UserAgent())
		}
		_, _ = io.WriteString(w, messageOK)
	})
	client := newMessageClient(t, mux, youdu.WithUserAgent("default-agent"))
	ctx := t.Context()
	err = client.Messages.Send(ctx, youdu.ToUser(account), youdu.Text(greeting),
		youdu.WithRequestHeader("X-Request-ID", "once"), youdu.WithUserAgent("override"))
	require.NoError(t, err)
	assert.EqualValues(t, 1, sends.Load())
	err = client.Messages.Send(ctx, youdu.ToUser(account), youdu.Text(greeting))
	require.NoError(t, err)
	assert.EqualValues(t, 2, sends.Load())
	assert.EqualValues(t, 1, fetches.Load())
}

type messageProvider struct {
	lookups       atomic.Int32
	invalidations atomic.Int32
}

func (p *messageProvider) Token(context.Context, youdu.TokenKey) (string, error) {
	return fmt.Sprintf("sample-%d", p.lookups.Add(1)), nil
}

func (p *messageProvider) Invalidate(youdu.TokenKey, string) { p.invalidations.Add(1) }

func messageTargets() ([]string, []int, []string) {
	users := make([]string, 1000)
	for i := range users {
		users[i] = strconv.Itoa(i + 1)
	}
	depts := make([]int, 100)
	ids := make([]string, len(depts))
	for i := range depts {
		depts[i] = i + 1
		ids[i] = strconv.Itoa(i + 1)
	}
	return users, depts, ids
}

func testTextRecipients(t *testing.T) {
	const pair = "a|b"
	users, depts, ids := messageTargets()
	accounts := []string{"a", "b"}
	departments := []int{2, 7}
	base := youdu.ToUsers(accounts...)
	mixed := base.WithDepartments(departments...)
	accounts[0], departments[0] = "", 0
	for _, tc := range []struct {
		name         string
		to           youdu.Recipient
		users, depts string
	}{
		{"users", base, pair, ""},
		{"departments", youdu.ToDepartments(3, 4), "", "3|4"},
		{"mixed", mixed, pair, "2|7"},
		{"append departments", mixed.WithDepartments(9), pair, "2|7|9"},
		{"explicit broadcast", youdu.ToAll(), "", "0"},
		{"maximum", youdu.ToUsers(users...).WithDepartments(depts...), strings.Join(users, "|"), strings.Join(ids, "|")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			const content = "  你好 👋\n"
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends.Add(1)
				checkText(t, r, tc.users, tc.depts, content)
				_, _ = io.WriteString(w, messageOK)
			}), youdu.WithTokenProvider(&messageProvider{}))
			require.NoError(t, client.Messages.Send(t.Context(), tc.to, youdu.Text(content)))
			assert.EqualValues(t, 1, sends.Load())
		})
	}
}

func testInvalidText(t *testing.T) {
	var requests atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, messageOK)
	}), youdu.WithTokenProvider(provider))
	users, depts, _ := messageTargets()
	body := youdu.Text(greeting)
	user := youdu.ToUser(account)
	for _, tc := range []struct {
		name string
		to   youdu.Recipient
		body youdu.AppMessage
	}{
		{"zero recipient", youdu.Recipient{}, body},
		{"no users", youdu.ToUsers(), body},
		{"no departments", youdu.ToDepartments(), body},
		{"blank account", youdu.ToUser(" \t"), body},
		{"invalid account encoding", youdu.ToUser("\xff"), body},
		{"separator", youdu.ToUser("a|b"), body},
		{"empty among users", youdu.ToUsers("a", "").WithDepartments(1), body},
		{"empty users with departments", youdu.ToUsers().WithDepartments(1), body},
		{"empty added list", user.WithDepartments(), body},
		{"zero department", youdu.ToDepartments(0), body},
		{"zero among departments", user.WithDepartments(1, 0), body},
		{"negative department", youdu.ToDepartments(-1), body},
		{"mixed broadcast", youdu.ToAll().WithDepartments(1), body},
		{"too many users", youdu.ToUsers(append(users, "next")...), body},
		{"too many departments", youdu.ToDepartments(append(depts, 101)...), body},
		{"too many combined", user.WithDepartments(depts...).WithDepartments(101), body},
		{"empty content", user, youdu.Text("")},
		{"blank content", user, youdu.Text(" \n\t")},
		{"invalid content encoding", user, youdu.Text("\xff")},
		{"nil message", user, nil},
		{"typed nil", user, (*youdu.TextContent)(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := client.Messages.Send(t.Context(), tc.to, tc.body)
			require.Error(t, err)
			assert.Zero(t, provider.lookups.Load())
			assert.Zero(t, requests.Load())
			if tc.name == "zero recipient" {
				t.Logf("error=%T lookups=%d requests=%d", err, provider.lookups.Load(), requests.Load())
			}
		})
	}
}

func testSendReadError(t *testing.T) {
	const reply = `{"errcode":0,"errmsg":"private reply"}`
	for _, tc := range []struct {
		name, prefix string
		cause        error
	}{
		{"before body", "", context.DeadlineExceeded},
		{"after opening brace", "{", context.Canceled},
		{"inside value", `{"errmsg":"private reply`, context.DeadlineExceeded},
		{"before closing brace", strings.TrimSuffix(reply, "}"), context.Canceled},
		{"waiting for EOF", reply, context.DeadlineExceeded},
		{"unconfirmed token rejection", `{"errcode":100002}`, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			provider := &messageProvider{}
			transport := ssoTransport(func(r *http.Request) (*http.Response, error) {
				sends.Add(1)
				checkText(t, r, account, "", greeting)
				assert.NoError(t, r.Body.Close())
				failure := fmt.Errorf("read %s: %w", r.URL.Query().Get("accessToken"), tc.cause)
				body := io.MultiReader(strings.NewReader(tc.prefix), iotest.ErrReader(failure))
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
			})
			client, err := youdu.NewClient("https://example.invalid/proxy", 123, messageApp, messageKey(),
				youdu.WithTokenProvider(provider), youdu.WithHTTPClient(&http.Client{Transport: transport}),
				youdu.WithRetryPolicy(func(string, int, int, error) bool { return true }))
			require.NoError(t, err)
			err = client.Messages.Send(t.Context(), youdu.ToUser(account), youdu.Text(greeting))
			assert.ErrorIs(t, err, tc.cause)
			assert.EqualValues(t, 1, sends.Load())
			assert.Zero(t, provider.invalidations.Load())
			for e := err; e != nil; e = errors.Unwrap(e) {
				checkCredentialLogs(t, e, "private reply", "sample-1")
			}
		})
	}
}

func testTextFailures(t *testing.T) {
	for _, tc := range []struct {
		name          string
		code          int
		status        int
		invalidations int32
	}{
		{"business error", 40001, http.StatusOK, 0},
		{"token expired", 100002, http.StatusOK, 1},
		{"unavailable", 0, http.StatusServiceUnavailable, 0},
		{"lost response", 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sends atomic.Int32
			provider := &messageProvider{}
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends.Add(1)
				checkText(t, r, account, "", greeting)
				if tc.status == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(map[string]any{"errcode": tc.code, "errmsg": "rejected"})
			}), youdu.WithTokenProvider(provider), youdu.WithRetryPolicy(func(string, int, int, error) bool { return true }))
			err := client.Messages.Send(t.Context(), youdu.ToUser(account), youdu.Text(greeting))
			require.Error(t, err)
			if tc.status == 0 {
				var transportErr *url.Error
				require.ErrorAs(t, err, &transportErr)
			} else {
				var apiErr *youdu.Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, tc.status, apiErr.HTTPStatus)
				assert.Equal(t, tc.code, apiErr.Code)
				if tc.code != 0 {
					assert.Equal(t, "rejected", apiErr.Message)
				}
			}
			assert.EqualValues(t, 1, sends.Load())
			assert.EqualValues(t, 1, provider.lookups.Load())
			assert.Equal(t, tc.invalidations, provider.invalidations.Load())
			t.Logf("error=%T lookups=%d sends=%d", err, provider.lookups.Load(), sends.Load())
		})
	}
}
