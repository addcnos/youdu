// Package callback verifies and decodes Youdu server callbacks and encodes
// their replies. It is independent of the HTTP server and outbound API client.
//
// Use [Codec.Parse] for untrusted input. [Codec.Decrypt] alone does not
// authenticate a callback. See https://youdu.cn/doc#41-136.
package callback

import (
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/addcnos/youdu/v3/internal/crypto"
	"github.com/addcnos/youdu/v3/internal/protocol"
)

var (
	// ErrInvalidSignature indicates missing, ambiguous or invalid signing data.
	ErrInvalidSignature = errors.New("youdu: invalid callback signature")
	// ErrWrongTarget indicates a different destination enterprise or application.
	ErrWrongTarget = errors.New("youdu: wrong callback target")

	errUninitialized   = errors.New("youdu: uninitialized callback codec")
	errInvalidEnvelope = errors.New("youdu: invalid callback envelope")
	errInvalidEvent    = errors.New("youdu: invalid callback event")
)

// Codec holds one application's callback credentials. A Codec created by
// [New] is safe for concurrent use.
type Codec struct {
	redacted
	buin   int
	appID  string
	token  string
	cipher *crypto.Codec
}

// New binds the enterprise number and application ID to a Base64-encoded
// AES key and the signing token from the application's callback settings.
// An outbound access token cannot be used in place of the signing token.
func New(buin int, appID, aesKey, token string) (*Codec, error) {
	if buin <= 0 || !validText(appID) || !validText(token) {
		return nil, errors.New("youdu: invalid callback configuration")
	}
	cipher, err := crypto.New(aesKey, appID)
	if err != nil {
		return nil, err
	}
	return &Codec{buin: buin, appID: appID, token: token, cipher: cipher}, nil
}

// fmt recursively prints unexported fields and byte slices. Keep the
// signing token, decrypted event and unencrypted reply data out of logs.
type redacted struct{}

func (redacted) String() string         { return "[REDACTED]" }
func (r redacted) GoString() string     { return r.String() }
func (r redacted) LogValue() slog.Value { return slog.StringValue(r.String()) }

// String and GoString alone do not cover invalid formatting verbs. Even
// an accidental %d must not let fmt print credentials in its diagnostic.
func (r redacted) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, r.String())
}

// Envelope is the JSON body sent by Youdu. Keep Encrypt unchanged for
// signature verification. The destination fields are outside the signature.
type Envelope struct {
	ToBuin  int    `json:"toBuin"`
	ToApp   string `json:"toApp"`
	Encrypt string `json:"encrypt"`
}

// UnmarshalJSON rejects duplicate and case-variant protocol fields.
func (env *Envelope) UnmarshalJSON(data []byte) error {
	var v Envelope
	fields := protocol.Fields{"toBuin": &v.ToBuin, "toApp": &v.ToApp, "encrypt": &v.Encrypt}
	if err := json.Unmarshal(data, &fields); err != nil || v.ToBuin <= 0 || !validText(v.ToApp) || !validText(v.Encrypt) {
		return errInvalidEnvelope
	}
	*env = v
	return nil
}

// Verify authenticates the ciphertext using msg_signature, timestamp and
// nonce from the callback URL, then checks the destination. Each parameter
// must occur exactly once. Verify does not decrypt or reject redeliveries.
func (c *Codec) Verify(q url.Values, env Envelope) error {
	if c == nil || c.cipher == nil {
		return errUninitialized
	}
	signature, timestamp, nonce := q.Get("msg_signature"), q.Get("timestamp"), q.Get("nonce")
	if len(q["msg_signature"]) != 1 || len(q["timestamp"]) != 1 || len(q["nonce"]) != 1 ||
		len(signature) != sha1.Size*2 || !digits(timestamp) || !validText(nonce) || env.Encrypt == "" {
		return ErrInvalidSignature
	}
	got, err := hex.DecodeString(signature)
	if err != nil {
		return ErrInvalidSignature
	}

	// Youdu specifies SHA-1 over the four lexically sorted values, with
	// no separator. Feed them directly to the hash in that order.
	parts := []string{c.token, timestamp, nonce, env.Encrypt}
	slices.Sort(parts)
	digest := sha1.New()
	for _, part := range parts {
		if _, err := io.WriteString(digest, part); err != nil {
			return ErrInvalidSignature
		}
	}
	if subtle.ConstantTimeCompare(got, digest.Sum(nil)) != 1 {
		return ErrInvalidSignature
	}
	return c.checkTarget(env)
}

func (c *Codec) checkTarget(env Envelope) error {
	if env.ToBuin != c.buin || env.ToApp != c.appID {
		return ErrWrongTarget
	}
	return nil
}

// Decrypt checks the destination and the application ID inside the encrypted
// frame. Call [Codec.Verify] on the same envelope first. Use [Codec.Parse]
// instead if you also need the common event fields.
func (c *Codec) Decrypt(env Envelope) ([]byte, error) {
	if c == nil || c.cipher == nil {
		return nil, errUninitialized
	}
	if err := c.checkTarget(env); err != nil {
		return nil, err
	}
	return c.cipher.Decrypt(env.Encrypt)
}

// Event contains common callback fields and the complete decrypted JSON.
// Raw may contain a login password. Keep it out of logs.
type Event struct {
	redacted
	Kind       string          `json:"msgType"`
	PackageID  string          `json:"packageId,omitempty"` // Empty if omitted, e.g. a session callback.
	FromUser   string          `json:"fromUser,omitempty"`
	CreateTime int64           `json:"createTime,omitempty"` // Unix seconds.
	Raw        json.RawMessage `json:"-"`
	// Application is populated by [NewHandler] before dispatch. When using
	// [Codec.Parse] directly, decode it with [ParseApplication].
	Application *ApplicationMessage `json:"-"`
	// Session is populated by [NewSessionHandler] for message audit events.
	// When using [Codec.Parse] directly, decode it with [ParseSession].
	Session *SessionEvent `json:"-"`
}

// Parse verifies the callback before decryption and returns nil on any error.
// It preserves integer and string package IDs without floating-point conversion.
// Unknown message types are retained for the caller to handle explicitly.
func (c *Codec) Parse(q url.Values, env Envelope) (*Event, error) {
	if err := c.Verify(q, env); err != nil {
		return nil, err
	}
	raw, err := c.cipher.Decrypt(env.Encrypt)
	if err != nil {
		return nil, err
	}
	ev := &Event{Raw: raw}
	var id json.RawMessage
	fields := protocol.Fields{
		"msgType": &ev.Kind, "packageId": &id, "fromUser": &ev.FromUser, "createTime": &ev.CreateTime,
	}
	if !utf8.Valid(raw) || json.Unmarshal(raw, &fields) != nil ||
		!validText(ev.Kind) || strings.ContainsRune(ev.FromUser, utf8.RuneError) {
		return nil, errInvalidEvent
	}
	if id != nil {
		switch {
		case id[0] == '"':
			if json.Unmarshal(id, &ev.PackageID) != nil || !validText(ev.PackageID) {
				return nil, errInvalidEvent
			}
		case digits(string(id)):
			ev.PackageID = string(id)
		default:
			return nil, errInvalidEvent
		}
	}
	return ev, nil
}

func validText(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsRune(s, utf8.RuneError)
}

func validTexts(values []string) bool {
	for _, value := range values {
		if !validText(value) {
			return false
		}
	}
	return true
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

const contentKey = "content"

// Reserve known message bodies and routing fields. Each endpoint enables
// only its own fields, so shared kinds cannot cross endpoints.
func messageFields(kind *string) protocol.Fields {
	return protocol.Fields{
		"msgType": kind,
		KindText:  nil, KindImage: nil, KindFile: nil, KindSMS: nil,
		passwordKey: nil, eventKind: nil,
		// These top-level fields belong to session callbacks (41-144).
		"msgId": nil, "sessionId": nil, "version": nil, "receiver": nil, "receivers": nil,
		KindSessionCreate: nil, KindSessionUpdate: nil, KindAudio: nil, KindComplex: nil,
		KindBroadcast: nil, KindSystem: nil,
	}
}
