package callback_test

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/callback"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

// Frozen independently with OpenSSL AES-256-CBC and Python hashlib.
// Key bytes 0..31, prefix 0..15, all-zero IV, Youdu 32-byte padding.
const (
	otherApp     = "other"
	nullJSON     = "null"
	buin         = 123
	appID        = "test-app"
	aesKey       = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	token        = "token-for-fixture"
	stamp        = "1700000000"
	nonce        = "Z+A&/01"
	signature    = "696f8f53d64cd910268dcbad5bed84b1ebca32ce"
	signatureKey = "msg_signature"
	timestampKey = "timestamp"
	nonceKey     = "nonce"
	textKind     = "text"
	largeID      = "9007199254740993"
	ciphertext   = "Wm4EVwj7cZbwLlU9AsOmkv/p3+12rp6B5C72CAw30IF6Qep2eVUIfcJkRBdFI3qX" +
		"aGcsvB4eWxriC3X1tcOwqAtcR4M1Hqkkvy+dKp0LNLyVL3m1IBExW1igPGUUOz3W" +
		"dUvVtPWjus/kgvoiuqhWkDIx3ubQUWYtNamnYPPilVJebJwHLqc3UeE30NAed0e3" +
		"tkhmQdnPgbhubEdxF8QXsQ=="
	plaintext = `{"fromUser":"tester","createTime":1700000000,"packageId":9007199254740993,` +
		`"msgType":"text","text":{"content":"hello"}}`
)

func fixture() (url.Values, callback.Envelope) {
	q := url.Values{timestampKey: {stamp}, nonceKey: {nonce}, signatureKey: {signature}}
	return q, callback.Envelope{ToBuin: buin, ToApp: appID, Encrypt: ciphertext}
}

func newCodec(t *testing.T) *callback.Codec {
	t.Helper()
	c, err := callback.New(buin, appID, aesKey, token)
	require.NoError(t, err)
	return c
}

// Only used to exercise additional inputs after the independent fixed vector.
func signed(encrypted string) (url.Values, callback.Envelope) {
	q, env := fixture()
	env.Encrypt = encrypted
	parts := []string{token, stamp, nonce, encrypted}
	slices.Sort(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	q.Set(signatureKey, hex.EncodeToString(sum[:]))
	return q, env
}

func seal(t *testing.T, app, body string) (url.Values, callback.Envelope) {
	t.Helper()
	codec, err := crypto.New(aesKey, app)
	require.NoError(t, err)
	encrypted, err := codec.Encrypt([]byte(body))
	require.NoError(t, err)
	return signed(encrypted)
}

func TestCallbackCodec(t *testing.T) {
	t.Run("configuration", testConfiguration)
	t.Run("independent vector", testVector)
	t.Run("signature before decryption", testSignature)
	t.Run("target and frame", testTarget)
	t.Run("strict envelope", testEnvelope)
	t.Run("package IDs", testIDs)
	t.Run("invalid event", testInvalidEvent)
	t.Run("sensitive data", testSensitiveData)
	t.Run("replies", testReplies)
	t.Run("shared codec", testShared)
}

func testConfiguration(t *testing.T) {
	for _, tc := range []struct {
		buin            int
		app, key, token string
	}{
		{0, appID, aesKey, token},
		{-1, appID, aesKey, token},
		{buin, " ", aesKey, token},
		{buin, appID, "bad-key", token},
		{buin, appID, aesKey, " "},
	} {
		codec, err := callback.New(tc.buin, tc.app, tc.key, tc.token)
		require.Error(t, err)
		assert.Nil(t, codec)
		assert.False(t, strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "bad-key"))
	}
	q, env := fixture()
	for _, c := range []*callback.Codec{nil, {}} {
		assert.Error(t, c.Verify(q, env))
		data, err := c.Decrypt(env)
		assert.Error(t, err)
		assert.Nil(t, data)
		ev, err := c.Parse(q, env)
		assert.Error(t, err)
		assert.Nil(t, ev)
		data, err = c.Encode(callback.Success())
		assert.Error(t, err)
		assert.Nil(t, data)
	}
}

func testVector(t *testing.T) {
	c := newCodec(t)
	q, env := fixture()
	q.Set("accessToken", "ignored")
	require.NoError(t, c.Verify(q, env))
	raw, err := c.Decrypt(env)
	require.NoError(t, err)
	assert.True(t, string(raw) == plaintext)
	ev, err := c.Parse(q, env)
	require.NoError(t, err)
	assert.Equal(t, largeID, ev.PackageID)
	assert.Equal(t, textKind, ev.Kind)
	assert.Equal(t, "tester", ev.FromUser)
	assert.EqualValues(t, 1700000000, ev.CreateTime)
	assert.True(t, string(ev.Raw) == plaintext)
	// Legitimate redelivery retains its ID, without sharing decrypted buffers.
	ev.Raw[0] = 0
	again, err := c.Parse(q, env)
	require.NoError(t, err)
	assert.Equal(t, largeID, again.PackageID)
	assert.True(t, string(again.Raw) == plaintext)
	assert.False(t, strings.Contains(fmt.Sprintf("%+v %#v", c, c), token))
}

func testSignature(t *testing.T) {
	c := newCodec(t)
	reject := func(q url.Values, env callback.Envelope) {
		t.Helper()
		assert.ErrorIs(t, c.Verify(q, env), callback.ErrInvalidSignature)
		ev, err := c.Parse(q, env)
		require.ErrorIs(t, err, callback.ErrInvalidSignature)
		assert.Nil(t, ev)
	}
	for _, key := range []string{timestampKey, nonceKey, signatureKey} {
		q, env := fixture()
		q.Add(key, q.Get(key))
		reject(q, env)
		q.Set(key, "")
		reject(q, env)
		q.Del(key)
		reject(q, env)
	}
	for key, value := range map[string]string{
		timestampKey: "1700000001", nonceKey: "tampered", signatureKey: strings.Repeat("z", 40),
	} {
		q, env := fixture()
		q.Set(key, value)
		reject(q, env)
	}
	q, env := fixture()
	env.Encrypt = "not-base64"
	reject(q, env)
	env.Encrypt = ""
	reject(q, env)
	q, env = fixture()
	other, err := callback.New(buin, appID, aesKey, "business-token")
	require.NoError(t, err)
	q.Set("token", token)
	assert.ErrorIs(t, other.Verify(q, env), callback.ErrInvalidSignature)
	// Sorting alone would let timestamp and nonce trade places.
	q.Set(timestampKey, nonce)
	q.Set(nonceKey, stamp)
	reject(q, env)
}

func testTarget(t *testing.T) {
	c := newCodec(t)
	q, env := fixture()
	for _, bad := range []callback.Envelope{
		{ToBuin: buin + 1, ToApp: appID, Encrypt: env.Encrypt},
		{ToBuin: buin, ToApp: otherApp, Encrypt: env.Encrypt},
	} {
		assert.ErrorIs(t, c.Verify(q, bad), callback.ErrWrongTarget)
		raw, err := c.Decrypt(bad)
		require.ErrorIs(t, err, callback.ErrWrongTarget)
		assert.Nil(t, raw)
		ev, err := c.Parse(q, bad)
		require.ErrorIs(t, err, callback.ErrWrongTarget)
		assert.Nil(t, ev)
	}
	_, wrong := seal(t, otherApp, plaintext)
	for _, data := range []string{wrong.Encrypt, "not-base64", "AA=="} {
		q, env := signed(data)
		require.NoError(t, c.Verify(q, env))
		raw, err := c.Decrypt(env)
		require.Error(t, err)
		assert.Nil(t, raw)
		ev, err := c.Parse(q, env)
		require.Error(t, err)
		assert.Nil(t, ev)
		assert.False(t, strings.Contains(err.Error(), data))
	}
}

func testEnvelope(t *testing.T) {
	q, want := fixture()
	var env callback.Envelope
	body := `{"toBuin":123,"toApp":"test-app","encrypt":"` + ciphertext + `","extra":1}`
	require.NoError(t, json.Unmarshal([]byte(body), &env))
	require.NoError(t, newCodec(t).Verify(q, env))
	assert.True(t, want == env)
	for _, bad := range []string{
		`{"toBuin":0,"toBuin":123,"toApp":"test-app","encrypt":"x"}`,
		`{"toBuin":123,"ToApp":"test-app","encrypt":"x"}`,
		`{"toBuin":123,"toApp":"test-app","encrypt":"a","encrypt":"b"}`,
		`{"toBuin":123,"toApp":"test-app"}`, nullJSON,
	} {
		assert.Error(t, json.Unmarshal([]byte(bad), &env))
	}
}

func testIDs(t *testing.T) {
	c := newCodec(t)
	for _, tc := range []struct{ raw, want string }{
		{`"0007"`, "0007"},
		{`"abc-123"`, "abc-123"},
		{`"9007199254740993"`, largeID},
		{"0", "0"},
		{"18446744073709551616", "18446744073709551616"},
	} {
		q, env := seal(t, appID, `{"msgType":"file","packageId":`+tc.raw+`}`)
		ev, err := c.Parse(q, env)
		require.NoError(t, err)
		assert.Equal(t, tc.want, ev.PackageID)
	}
	q, env := seal(t, appID, `{"msgType":"session_create","sessionId":"a"}`)
	event, err := c.Parse(q, env)
	require.NoError(t, err)
	assert.Empty(t, event.PackageID)
	assert.Equal(t, "session_create", event.Kind)
}

func testInvalidEvent(t *testing.T) {
	c := newCodec(t)
	for _, body := range []string{
		"", nullJSON, `[]`, `{}`, `{"msgType":" "}`, `{"msgType":"text"}{}`,
		`{"msgType":"text","msgType":"auth"}`, `{"msgType":"text","MsgType":"auth"}`,
		`{"msgType":"text","packageId":1,"packageId":2}`,
		`{"msgType":"text","packageId":null}`, `{"msgType":"text","packageId":false}`,
		`{"msgType":"text","packageId":1.5}`, `{"msgType":"text","packageId":1e10}`,
		`{"msgType":"text","packageId":-1}`, `{"msgType":"text","packageId":""}`,
		`{"msgType":"text","packageId":"\ud800"}`, `{"msgType":"auth","createTime":"synthetic-secret"}`,
	} {
		q, env := seal(t, appID, body)
		ev, err := c.Parse(q, env)
		require.Error(t, err)
		assert.Nil(t, ev)
		assert.False(t, strings.Contains(err.Error(), "synthetic-secret"))
	}
}

func testSensitiveData(t *testing.T) {
	const sentinel = "fixture-private-field"
	c := newCodec(t)
	q, env := seal(t, appID, `{"msgType":"auth","passwd":"`+sentinel+`"}`)
	ev, err := c.Parse(q, env)
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(ev.Raw), sentinel))
	for _, v := range []any{ev, callback.Encrypted(ev.Raw)} {
		body, err := json.Marshal(v)
		require.NoError(t, err)
		assert.False(t, strings.Contains(string(body), sentinel))
		assert.False(t, strings.Contains(fmt.Sprintf("%s", v), sentinel))
	}
}

func testReplies(t *testing.T) {
	c := newCodec(t)
	data, err := c.Encode(callback.Success())
	require.NoError(t, err)
	assert.JSONEq(t, `{"errcode":0,"errmsg":"ok"}`, string(data))
	data, err = c.Encode(callback.Failure(40001, "denied"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"errcode":40001,"errmsg":"denied"}`, string(data))

	const payload = `{"success":["0001"],"fail":[]}`
	data, err = c.Encode(callback.Encrypted(json.RawMessage(payload)))
	require.NoError(t, err)
	var wire map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &wire))
	assert.Len(t, wire, 3)
	assert.Equal(t, "0", string(wire["errcode"]))
	assert.Equal(t, `"ok"`, string(wire["errmsg"]))
	var encrypted string
	require.NoError(t, json.Unmarshal(wire["encrypt"], &encrypted))
	crypt, err := crypto.New(aesKey, appID)
	require.NoError(t, err)
	plain, err := crypt.Decrypt(encrypted)
	require.NoError(t, err)
	assert.True(t, string(plain) == payload)

	for _, bad := range []callback.Reply{
		{},
		callback.Failure(0, "ok"), callback.Failure(-1, " "),
		callback.Encrypted(nil), callback.Encrypted(json.RawMessage(nullJSON)), callback.Encrypted(json.RawMessage("{")),
	} {
		data, err = c.Encode(bad)
		assert.Error(t, err)
		assert.Nil(t, data)
	}
}

func testShared(t *testing.T) {
	c := newCodec(t)
	q, env := fixture()
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			ev, err := c.Parse(q, env)
			require.NoError(t, err)
			assert.Equal(t, largeID, ev.PackageID)
			_, err = c.Encode(callback.Encrypted(ev.Raw))
			require.NoError(t, err)
		})
	}
}
