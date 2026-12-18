package callback

import (
	"encoding/json"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// Application message kinds for [Handler.Handle].
const (
	KindText  = "text"
	KindImage = "image"
	KindFile  = "file"
	KindSMS   = "sms"
)

// ApplicationMessage is the content of an incoming application callback.
// The sender, package ID and timestamp are available on the enclosing [Event].
// See https://youdu.cn/doc#41-138.
type ApplicationMessage struct {
	redacted
	Content string   // Text or SMS body, including any emoji.
	MediaID string   // Image or file identifier for downloading the attachment.
	Mobiles []string // SMS destinations in the order supplied by Youdu.
}

// ParseApplication decodes an event returned by [Codec.Parse] for a message
// application. It rejects session audit messages even when their kinds match.
// An error always returns a nil message.
func ParseApplication(ev *Event) (*ApplicationMessage, error) {
	if ev == nil || !validText(ev.PackageID) || !validText(ev.FromUser) || ev.CreateTime <= 0 {
		return nil, errInvalidEvent
	}

	// A session can also contain text or a file. Never dispatch a mixed
	// payload or use a session ID as a substitute for an application package ID.
	var kind string
	var data json.RawMessage
	fields := protocol.Fields{
		"msgType": &kind,
		KindText:  nil, KindImage: nil, KindFile: nil, KindSMS: nil,
		// These top-level fields belong to session callbacks (41-144).
		"msgId": nil, "sessionId": nil, "version": nil, "receiver": nil, "receivers": nil,
		"session_create": nil, "session_update": nil, "audio": nil, "complex": nil,
		"broadcast": nil, "system": nil,
	}
	switch ev.Kind {
	case KindText, KindImage, KindFile, KindSMS:
		fields[ev.Kind] = &data
	default:
		return nil, errInvalidEvent
	}
	if json.Unmarshal(ev.Raw, &fields) != nil || kind != ev.Kind {
		return nil, errInvalidEvent
	}
	if ev.Kind == KindImage || ev.Kind == KindFile {
		return parseAttachment(kind, data)
	}
	msg := new(ApplicationMessage)
	content := protocol.Fields{"content": &msg.Content}
	if ev.Kind == KindSMS {
		content["mobiles"] = &msg.Mobiles
	}
	if json.Unmarshal(data, &content) != nil || !validText(msg.Content) {
		return nil, errInvalidEvent
	}
	if ev.Kind == KindSMS && (len(msg.Mobiles) == 0 || !validMobiles(msg.Mobiles)) {
		return nil, errInvalidEvent
	}
	return msg, nil
}

func parseAttachment(kind string, data json.RawMessage) (*ApplicationMessage, error) {
	// The file example in 41-138 has a leading space, unlike the field
	// table. Accept either spelling for files, never both in one message.
	var id, spaced json.RawMessage
	const sampleFileKey = " media_id"
	fields := protocol.Fields{"media_id": &id, sampleFileKey: &spaced}
	if json.Unmarshal(data, &fields) != nil {
		return nil, errInvalidEvent
	}
	if spaced != nil {
		if kind != KindFile || id != nil {
			return nil, errInvalidEvent
		}
		id = spaced
	}
	var msg ApplicationMessage
	if json.Unmarshal(id, &msg.MediaID) != nil || !validText(msg.MediaID) {
		return nil, errInvalidEvent
	}
	return &msg, nil
}

func validMobiles(mobiles []string) bool {
	for _, number := range mobiles {
		if !validText(number) {
			return false
		}
	}
	return true
}

// SMSResult returns the encrypted delivery report for an SMS gateway request.
// Pass the numbers sent successfully and those that failed. A nil list is
// encoded as an empty array. Blank numbers cause [Codec.Encode] to fail.
// Use [Success] if the gateway does not report individual results.
func SMSResult(successful, failed []string) Reply {
	if !validMobiles(successful) || !validMobiles(failed) {
		return Reply{}
	}
	if successful == nil {
		successful = []string{}
	}
	if failed == nil {
		failed = []string{}
	}
	data, err := json.Marshal(struct {
		Success []string `json:"success"`
		Fail    []string `json:"fail"`
	}{successful, failed})
	if err != nil {
		return Reply{}
	}
	return Encrypted(data)
}
