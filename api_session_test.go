package youdu_test

import (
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
	"github.com/addcnos/youdu/v3/internal/crypto"
)

const (
	sessionPath     = "/proxy/cgi/session/"
	sessionID       = "s+1 /?&=%会话"
	sessionTitle    = "上线讨论"
	sessionTitleKey = "title"
	sessionOwner    = "u1"
	sessionJSON     = `{"sessionId":"s+1 /?&=%会话","title":"上线讨论","owner":"u1",
		"version":4294967297,"type":"multi","member":["u2","u1","u3"]}`
)

func createSessionRequest() youdu.CreateSessionRequest {
	return youdu.CreateSessionRequest{
		Title: sessionTitle, Creator: sessionOwner, Members: []string{"u2", sessionOwner, "u3"},
	}
}

func sessionResult(t *testing.T, plain string) string {
	t.Helper()
	codec, err := crypto.New(messageKey(), messageApp)
	require.NoError(t, err)
	ciphertext, err := codec.Encrypt([]byte(plain))
	require.NoError(t, err)
	return fmt.Sprintf(`{"errcode":0,"encrypt":%q}`, ciphertext)
}

func TestSessionLifecycle(t *testing.T) {
	t.Run("typed entry points", func(t *testing.T) {
		for _, name := range []string{"CreateSession", "GetSession", "UpdateSession"} {
			_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
			assert.False(t, found, "legacy %s bypasses session validation", name)
		}
	})
	t.Run("64 character title and creator", func(t *testing.T) {
		result := sessionResult(t, sessionJSON)
		client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, result)
		}), youdu.WithTokenProvider(&messageProvider{}))
		req := createSessionRequest()
		req.Title = strings.Repeat("会", 64)
		req.Creator = strings.Repeat("人", 64)
		req.Members[1] = req.Creator
		_, err := client.Sessions.Create(t.Context(), req)
		require.NoError(t, err)
	})
	t.Run("create get update", testSessionLifecycle)
	t.Run("partial updates", testSessionUpdates)
	t.Run("invalid input", testInvalidSessions)
	t.Run("retries", testSessionRetries)
	t.Run("lost write response", testSessionLostResponse)
	t.Run("invalid response", testSessionResponse)
	t.Run("invalid response ID", testInvalidSessionIDResponse)
}

func testSessionLifecycle(t *testing.T) {
	initial := sessionResult(t, sessionJSON)
	updated := sessionResult(t, `{"sessionId":"s+1 /?&=%会话","title":"上线复盘","owner":"u1",
		"version":4294967298,"type":"multi","member":["u1","u3","u4"]}`)
	var calls atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		query := url.Values{"accessToken": {fmt.Sprintf("sample-%d", n)}}
		assert.Equal(t, fmt.Sprintf("step-%d", n), r.Header.Get("X-Request-ID"))
		result := initial
		switch n {
		case 1:
			assert.Equal(t, sessionPath+"create", r.URL.Path)
			checkEncryptedPost(t, r, map[string]any{
				sessionTitleKey: sessionTitle, "creator": sessionOwner,
				"type": "multi", "member": []string{"u2", sessionOwner, "u3"},
			})
		case 2:
			assert.Equal(t, sessionPath+"get", r.URL.Path)
			assert.Equal(t, http.MethodGet, r.Method)
			query.Set("sessionId", sessionID)
			data, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.True(t, len(data) == 0, "unexpected GET body")
		case 3:
			assert.Equal(t, sessionPath+"update", r.URL.Path)
			checkEncryptedPost(t, r, map[string]any{
				"sessionId": sessionID, "opUser": "u3", sessionTitleKey: "上线复盘",
				"addMember": []string{"u4"}, "delMember": []string{"u2"},
			})
			result = updated
		default:
			t.Error("unexpected extra session request")
		}
		assert.True(t, reflect.DeepEqual(query, r.URL.Query()), "unexpected session query")
		_, _ = io.WriteString(w, result)
	}), youdu.WithTokenProvider(provider))

	ctx := t.Context()
	want := youdu.Session{
		ID: sessionID, Title: sessionTitle, Owner: sessionOwner, Version: 4294967297,
		Type: youdu.SessionTypeMulti, Members: []string{"u2", sessionOwner, "u3"},
	}
	created, err := client.Sessions.Create(ctx, createSessionRequest(), youdu.WithRequestHeader("X-Request-ID", "step-1"))
	require.NoError(t, err)
	checkSession(t, want, created)
	require.IsType(t, int64(0), created.Version)

	got, err := client.Sessions.Get(ctx, created.ID, youdu.WithRequestHeader("X-Request-ID", "step-2"))
	require.NoError(t, err)
	checkSession(t, want, got)
	changed, err := client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
		ID: got.ID, Operator: "u3", Title: new("上线复盘"), AddMembers: []string{"u4"}, RemoveMembers: []string{"u2"},
	}, youdu.WithRequestHeader("X-Request-ID", "step-3"))
	require.NoError(t, err)
	want.Title = "上线复盘"
	want.Version++
	want.Members = []string{sessionOwner, "u3", "u4"}
	checkSession(t, want, changed)
	assert.EqualValues(t, 3, calls.Load())
	assert.Equal(t, calls.Load(), provider.lookups.Load())
}

// Report only the mismatched field, never the decrypted session.
func checkSession(t *testing.T, want youdu.Session, got *youdu.Session) {
	t.Helper()
	require.NotNil(t, got)
	assert.True(t, got.ID == want.ID, "session ID mismatch")
	assert.True(t, got.Title == want.Title, "session title mismatch")
	assert.True(t, got.Owner == want.Owner, "session owner mismatch")
	assert.True(t, got.Version == want.Version, "session version mismatch")
	assert.True(t, got.Type == want.Type, "session type mismatch")
	assert.True(t, reflect.DeepEqual(got.Members, want.Members), "session members mismatch")
}

func testSessionUpdates(t *testing.T) {
	result := sessionResult(t, sessionJSON)
	for _, tc := range []struct {
		name   string
		change youdu.UpdateSessionRequest
		key    string
		value  any
	}{
		{"rename", youdu.UpdateSessionRequest{Title: new(sessionTitle)}, sessionTitleKey, sessionTitle},
		{"replacement in title", youdu.UpdateSessionRequest{Title: new("a\ufffdb")}, sessionTitleKey, "a\ufffdb"},
		{"explicit empty title", youdu.UpdateSessionRequest{Title: new("")}, sessionTitleKey, ""},
		{"add only", youdu.UpdateSessionRequest{AddMembers: []string{"u4", "u5"}}, "addMember", []string{"u4", "u5"}},
		{"remove only", youdu.UpdateSessionRequest{RemoveMembers: []string{"u3"}}, "delMember", []string{"u3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.change
			req.ID, req.Operator = sessionID, sessionOwner
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				checkEncryptedPost(t, r, map[string]any{"sessionId": sessionID, "opUser": sessionOwner, tc.key: tc.value})
				_, _ = io.WriteString(w, result)
			}), youdu.WithTokenProvider(&messageProvider{}))
			got, err := client.Sessions.Update(t.Context(), req)
			require.NoError(t, err)
			require.NotNil(t, got)
		})
	}
}

func testInvalidSessions(t *testing.T) {
	var calls atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}), youdu.WithTokenProvider(provider))
	check := func(t *testing.T, s *youdu.Session, err error) {
		t.Helper()
		require.Error(t, err)
		assert.True(t, s == nil, "unexpected session after validation failure")
		assert.Zero(t, calls.Load())
		assert.Zero(t, provider.lookups.Load())
	}
	for _, tc := range []struct {
		name string
		edit func(*youdu.CreateSessionRequest)
	}{
		{"blank title", func(r *youdu.CreateSessionRequest) { r.Title = " " }},
		{"invalid title", func(r *youdu.CreateSessionRequest) { r.Title = "\xff" }},
		{"long title", func(r *youdu.CreateSessionRequest) { r.Title = strings.Repeat("会", 65) }},
		{"blank creator", func(r *youdu.CreateSessionRequest) { r.Creator = " " }},
		{"long creator", func(r *youdu.CreateSessionRequest) {
			r.Creator = strings.Repeat("人", 65)
			r.Members[1] = r.Creator
		}},
		{"missing creator", func(r *youdu.CreateSessionRequest) { r.Creator = "u4" }},
		{"too few members", func(r *youdu.CreateSessionRequest) { r.Members = r.Members[:2] }},
		{"duplicate members", func(r *youdu.CreateSessionRequest) { r.Members[2] = r.Members[0] }},
		{"blank member", func(r *youdu.CreateSessionRequest) { r.Members[2] = " " }},
		{"invalid member", func(r *youdu.CreateSessionRequest) { r.Members[2] = "\xff" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := createSessionRequest()
			tc.edit(&req)
			got, err := client.Sessions.Create(t.Context(), req)
			check(t, got, err)
		})
	}
	for _, id := range []string{" ", "\xff"} {
		got, err := client.Sessions.Get(t.Context(), id)
		check(t, got, err)
	}
	for _, tc := range []struct {
		name string
		edit func(*youdu.UpdateSessionRequest)
	}{
		{"missing ID", func(r *youdu.UpdateSessionRequest) { r.ID = "" }},
		{"missing operator", func(r *youdu.UpdateSessionRequest) { r.Operator = " " }},
		{"no changes", func(r *youdu.UpdateSessionRequest) { r.Title = nil }},
		{"bad title", func(r *youdu.UpdateSessionRequest) { r.Title = new("\xff") }},
		{"bad addition", func(r *youdu.UpdateSessionRequest) { r.AddMembers = []string{" "} }},
		{"bad removal", func(r *youdu.UpdateSessionRequest) { r.RemoveMembers = []string{"\xff"} }},
		{"conflicting changes", func(r *youdu.UpdateSessionRequest) {
			r.AddMembers = []string{"u4"}
			r.RemoveMembers = []string{"u4"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := youdu.UpdateSessionRequest{ID: sessionID, Operator: sessionOwner, Title: new(sessionTitle)}
			tc.edit(&req)
			got, err := client.Sessions.Update(t.Context(), req)
			check(t, got, err)
		})
	}
	t.Run("replacement character in session ID", func(t *testing.T) {
		const id = "s-\ufffd"
		const want = "youdu: invalid session ID"
		ctx := t.Context()
		got, err := client.Sessions.Get(ctx, id)
		assert.EqualError(t, err, want)
		assert.Nil(t, got)
		got, err = client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
			ID: id, Operator: sessionOwner, Title: new(sessionTitle),
		})
		assert.EqualError(t, err, want)
		assert.Nil(t, got)
		err = client.Sessions.Send(ctx, sessionOwner, youdu.InSession(id), youdu.Text(greeting))
		assert.EqualError(t, err, want)
		assert.Zero(t, provider.lookups.Load())
		assert.Zero(t, calls.Load())
	})
}

func testSessionRetries(t *testing.T) {
	const getSession = "get"
	success := sessionResult(t, sessionJSON)
	for _, tc := range []struct {
		name   string
		status int
		code   int
	}{
		{"expired token", http.StatusOK, 100002},
		{"HTTP 503", http.StatusServiceUnavailable, 0},
	} {
		for _, op := range []string{"create", getSession, "update"} {
			t.Run(op+" "+tc.name, func(t *testing.T) {
				var calls atomic.Int32
				provider := &messageProvider{}
				client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					n := calls.Add(1)
					assert.Equal(t, sessionPath+op, r.URL.Path)
					assert.True(t, r.URL.Query().Get("accessToken") == fmt.Sprintf("sample-%d", n), "unexpected token")
					if op == getSession {
						assert.True(t, r.URL.Query().Get("sessionId") == sessionID, "session query ID mismatch")
					}
					if n == 1 {
						w.WriteHeader(tc.status)
						_, _ = io.WriteString(w, `{"errcode":100002,"errmsg":"rejected"}`)
						return
					}
					_, _ = io.WriteString(w, success)
				}), youdu.WithTokenProvider(provider))
				ctx := t.Context()
				var got *youdu.Session
				var err error
				switch op {
				case getSession:
					got, err = client.Sessions.Get(ctx, sessionID)
				case "create":
					got, err = client.Sessions.Create(ctx, createSessionRequest())
				case "update":
					got, err = client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
						ID: sessionID, Operator: sessionOwner, Title: new(sessionTitle),
					})
				}
				if op == getSession {
					require.NoError(t, err)
					require.NotNil(t, got)
					assert.True(t, got.ID == sessionID, "unexpected ID after retry")
					assert.EqualValues(t, 2, calls.Load())
				} else {
					assert.True(t, got == nil, "unexpected session after write failure")
					var apiErr *youdu.Error
					require.ErrorAs(t, err, &apiErr)
					assert.Equal(t, tc.status, apiErr.HTTPStatus)
					assert.Equal(t, tc.code, apiErr.Code)
					assert.EqualValues(t, 1, calls.Load())
				}
				assert.Equal(t, calls.Load(), provider.lookups.Load())
				if tc.code != 0 {
					assert.EqualValues(t, 1, provider.invalidations.Load())
				} else {
					assert.Zero(t, provider.invalidations.Load())
				}
			})
		}
	}
}

func testSessionResponse(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"missing ciphertext", messageOK},
		{"missing session ID", sessionResult(t, `{"title":"unknown"}`)},
		{"different session ID", sessionResult(t, `{"sessionId":"another"}`)},
		{"duplicate session ID", sessionResult(t, fmt.Sprintf(`{"sessionId":"another","sessionId":%q}`, sessionID))},
		{"ambiguous session ID", sessionResult(t, fmt.Sprintf(`{"SessionID":"another","sessionId":%q}`, sessionID))},
		{"overflow", sessionResult(t, fmt.Sprintf(`{"sessionId":%q,"version":9223372036854775808}`, sessionID))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tc.body)
			}), youdu.WithTokenProvider(&messageProvider{}))
			got, err := client.Sessions.Get(t.Context(), sessionID)
			assert.Error(t, err)
			assert.True(t, got == nil, "unexpected session after decoding failure")
			got, err = client.Sessions.Update(t.Context(), youdu.UpdateSessionRequest{
				ID: sessionID, Operator: sessionOwner, Title: new(sessionTitle),
			})
			assert.Error(t, err)
			assert.True(t, got == nil, "unexpected session after update decoding failure")
		})
	}
}

func testInvalidSessionIDResponse(t *testing.T) {
	for _, tc := range []struct{ name, plain string }{
		{"unpaired surrogate", `{"sessionId":"s-\ud800"}`},
		{"replacement character", `{"sessionId":"s-\ufffd"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := sessionResult(t, tc.plain)
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, reply)
			}), youdu.WithTokenProvider(&messageProvider{}))
			check := func(got *youdu.Session, err error) {
				t.Helper()
				assert.EqualError(t, err, "youdu: missing session ID in response")
				assert.True(t, got == nil, "unexpected session with invalid ID")
			}
			ctx := t.Context()
			check(client.Sessions.Create(ctx, createSessionRequest()))
			check(client.Sessions.Get(ctx, sessionID))
			check(client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
				ID: sessionID, Operator: sessionOwner, Title: new(sessionTitle),
			}))
		})
	}
}

func testSessionLostResponse(t *testing.T) {
	var writes atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		assert.NoError(t, err)
		assert.Positive(t, n)
		writes.Add(1)
		panic(http.ErrAbortHandler)
	}), youdu.WithTokenProvider(provider), youdu.WithRetryPolicy(func(string, int, int, error) bool { return true }))

	ctx := t.Context()
	var transportErr *url.Error
	got, err := client.Sessions.Create(ctx, createSessionRequest())
	require.ErrorAs(t, err, &transportErr)
	assert.True(t, got == nil, "unexpected session after losing create response")
	assert.EqualValues(t, 1, writes.Load())
	got, err = client.Sessions.Update(ctx, youdu.UpdateSessionRequest{
		ID: sessionID, Operator: sessionOwner, AddMembers: []string{"u4"},
	})
	require.ErrorAs(t, err, &transportErr)
	assert.True(t, got == nil, "unexpected session after losing update response")
	assert.EqualValues(t, 2, writes.Load())
	assert.EqualValues(t, 2, provider.lookups.Load())
}
