package callback

import (
	"bytes"
	"encoding/json"
	"errors"
	"unicode/utf8"
)

// Reply describes a single callback response. Use [Success], [Failure],
// [Encrypted], [AuthResult.Reply] or [JobEvent.Ack]. The zero value cannot
// acknowledge a request.
type Reply struct {
	redacted
	kind      replyKind
	code      int
	message   string
	data      json.RawMessage
	packageID string
}

type replyKind int

const (
	success replyKind = iota + 1
	failure
	encrypted
	packageAck
)

// Success acknowledges a callback with the standard global success status.
func Success() Reply { return Reply{kind: success} }

// Failure returns a nonzero Youdu status code and a public message.
// Do not include credentials or internal error details in the message.
func Failure(code int, message string) Reply {
	return Reply{kind: failure, code: code, message: message}
}

// Encrypted acknowledges success with a copy of a JSON business result.
// Pass plaintext JSON. [Codec.Encode] encrypts it for this application.
func Encrypted(data json.RawMessage) Reply {
	return Reply{kind: encrypted, data: bytes.Clone(data)}
}

var errInvalidReply = errors.New("youdu: invalid callback reply")

// Encode returns the complete response body. [JobEvent.Ack] produces the
// plaintext package ID. Other replies use JSON with an optional encrypted
// business result. Invalid replies return no bytes.
func (c *Codec) Encode(reply Reply) ([]byte, error) {
	if c == nil || c.cipher == nil {
		return nil, errUninitialized
	}
	wire := struct {
		Code    int    `json:"errcode"`
		Message string `json:"errmsg"`
		Encrypt string `json:"encrypt,omitempty"`
	}{Message: "ok"}
	switch reply.kind {
	case packageAck:
		if !validPackageID(reply.packageID) {
			return nil, errInvalidReply
		}
		return []byte(reply.packageID), nil
	case success:
	case failure:
		if reply.code == 0 || !validText(reply.message) {
			return nil, errInvalidReply
		}
		wire.Code, wire.Message = reply.code, reply.message
	case encrypted:
		if !utf8.Valid(reply.data) || !json.Valid(reply.data) || bytes.Equal(bytes.TrimSpace(reply.data), []byte("null")) {
			return nil, errInvalidReply
		}
		data, err := c.cipher.Encrypt(reply.data)
		if err != nil {
			return nil, err
		}
		wire.Encrypt = data
	default:
		return nil, errInvalidReply
	}
	return json.Marshal(wire)
}
