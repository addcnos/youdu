package callback

import (
	"encoding/json"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// Message kinds for [Handler.Handle]. Text, image and file may also occur
// on a separate [NewSessionHandler] endpoint.
const (
	KindText  = "text"
	KindImage = "image"
	KindFile  = "file"
	KindSMS   = "sms"
)

// AppMessage holds the text, attachment or SMS data of an incoming application message.
// The sender, package ID and timestamp are available on the enclosing [Event].
// See https://youdu.cn/doc#41-138.
type AppMessage struct {
	redacted
	Content string   // Text or SMS body, including any emoji.
	MediaID string   // Image or file identifier for downloading the attachment.
	Mobiles []string // SMS destinations in the order supplied by Youdu.
}

// ParseAppMessage decodes an application message returned by [Codec.Parse].
// It leaves ev unchanged and rejects session audit events even when their
// kinds match. An error always returns a nil message.
func ParseAppMessage(ev *Event) (*AppMessage, error) {
	if ev == nil || !validText(ev.PackageID) || !validText(ev.FromUser) || ev.CreateTime <= 0 {
		return nil, errInvalidEvent
	}

	// A session can also contain text or a file. Never dispatch a mixed
	// payload or use a session ID as a substitute for an application package ID.
	var kind string
	var data json.RawMessage
	fields := messageFields(&kind)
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
	msg := new(AppMessage)
	content := protocol.Fields{contentKey: &msg.Content}
	if ev.Kind == KindSMS {
		content["mobiles"] = &msg.Mobiles
	}
	if json.Unmarshal(data, &content) != nil || !validText(msg.Content) {
		return nil, errInvalidEvent
	}
	if ev.Kind == KindSMS && (len(msg.Mobiles) == 0 || !validTexts(msg.Mobiles)) {
		return nil, errInvalidEvent
	}
	return msg, nil
}

func parseAttachment(kind string, data json.RawMessage) (*AppMessage, error) {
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
	var msg AppMessage
	if json.Unmarshal(id, &msg.MediaID) != nil || !validText(msg.MediaID) {
		return nil, errInvalidEvent
	}
	return &msg, nil
}

// SMSResult returns the encrypted delivery report for an SMS gateway request.
// Pass the numbers sent successfully and those that failed. A nil list is
// encoded as an empty array. Blank numbers cause [Codec.Encode] to fail.
// Use [Success] if the gateway does not report individual results.
func SMSResult(successful, failed []string) Reply {
	if !validTexts(successful) || !validTexts(failed) {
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
