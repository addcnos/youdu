package callback

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// Session audit kinds for [Handler.Handle], alongside [KindText], [KindImage]
// and [KindFile]. A single picture and a mixed message can both be KindComplex.
const (
	KindSessionCreate = "session_create"
	KindSessionUpdate = "session_update"
	KindAudio         = "audio"
	KindComplex       = "complex"
	KindBroadcast     = "broadcast"
	KindSystem        = "system"
)

// KindLink identifies a link inside [SessionEvent.Parts], never a top-level event.
const KindLink = "link"

// SessionEvent is an audited session change, message or notice. Read the
// original kind, sender, creation time and optional package ID from [Event].
// A system notice may have no sender. See https://youdu.cn/doc#41-144.
type SessionEvent struct {
	redacted
	SessionID string // Multi-user conversation, when supplied.
	Version   int64  // Session version, when supplied.
	MessageID int64  // Message identifier. May be absent (zero) on changes and notices.
	Receiver  string // Direct recipient, when supplied.

	// A creation supplies the type, title, initial owner and members.
	// Updates can carry only a subset of the changed fields.
	Type          string
	Title         *string // Session or notice title. An omitted update is nil, an explicit empty title is non-nil.
	Owner         string
	Members       []string
	AddMembers    []string
	RemoveMembers []string

	// Parts preserves the order of all content, including repeated parts.
	// Session changes have no parts.
	Parts []SessionPart

	// Broadcasts and system notices distinguish actual recipients from
	// explicitly selected accounts and departments.
	Receivers           []string
	SelectedUsers       []string
	SelectedDepartments []SessionDepartment
}

// SessionDepartment is a selected department. ID zero selects everyone.
type SessionDepartment struct {
	ID   int
	Name string
}

// SessionPart holds one text, link, image, file or audio item. Download
// attachments using MediaID. Treat link URLs as untrusted user content.
type SessionPart struct {
	redacted
	Kind    string // KindText, KindLink, KindImage, KindFile or KindAudio.
	Content string // Text, including emoji and spacing.
	Title   string // Link title.
	URL     string // Link destination.
	MediaID string
	Name    string // Image or file name.
	Size    int64  // Attachment size in bytes.
}

// ParseSession decodes a verified event from the message audit application.
// It leaves ev unchanged. Unknown types, mixed payloads and malformed parts
// return a nil result and an error. Use [ParseApplication] for app messages.
func ParseSession(ev *Event) (*SessionEvent, error) {
	if ev == nil || ev.CreateTime <= 0 || (ev.Kind != KindSystem && !validText(ev.FromUser)) {
		return nil, errInvalidEvent
	}
	var msg SessionEvent
	body, err := msg.payload(ev)
	if err != nil {
		return nil, err
	}
	switch ev.Kind {
	case KindSessionCreate:
		err = msg.parseCreation(ev.FromUser, body)
	case KindSessionUpdate:
		err = msg.parseUpdate(body)
	case KindBroadcast, KindSystem:
		err = msg.parseNotice(body)
	default:
		if msg.MessageID <= 0 || (msg.Receiver == "" && msg.SessionID == "") {
			return nil, errInvalidEvent
		}
		msg.Parts, err = parseSessionParts(ev.Kind, body)
	}
	if err != nil {
		return nil, errInvalidEvent
	}
	return &msg, nil
}

func (s *SessionEvent) payload(ev *Event) (json.RawMessage, error) {
	var kind string
	var body json.RawMessage
	var version *int64
	fields := messageFields(&kind)
	fields["msgId"] = &s.MessageID
	switch ev.Kind {
	case KindBroadcast, KindSystem:
		fields["receivers"] = &s.Receivers
	case KindText, KindImage, KindFile, KindAudio, KindComplex:
		fields["receiver"] = &s.Receiver
		fallthrough
	case KindSessionCreate, KindSessionUpdate:
		fields["sessionId"] = &s.SessionID
		fields["version"] = &version
	default:
		return nil, errInvalidEvent
	}
	fields[ev.Kind] = &body
	if json.Unmarshal(ev.Raw, &fields) != nil || kind != ev.Kind || body == nil || s.MessageID < 0 {
		return nil, errInvalidEvent
	}
	if version != nil {
		s.Version = *version
	}
	if s.Version < 0 || (s.Receiver != "" && !validText(s.Receiver)) || (s.SessionID != "" && !validText(s.SessionID)) {
		return nil, errInvalidEvent
	}
	if (ev.Kind == KindSessionCreate || ev.Kind == KindSessionUpdate) && (version == nil || s.SessionID == "") {
		return nil, errInvalidEvent
	}
	return body, nil
}

func (s *SessionEvent) parseUpdate(body json.RawMessage) error {
	fields := protocol.Fields{
		titleKey: &s.Title, "owner": &s.Owner, "addMember": &s.AddMembers, "delMember": &s.RemoveMembers,
	}
	if json.Unmarshal(body, &fields) != nil || !validTexts(s.AddMembers) || !validTexts(s.RemoveMembers) ||
		(s.Owner != "" && !validText(s.Owner)) {
		return errInvalidEvent
	}
	if s.Title != nil {
		if strings.ContainsRune(*s.Title, utf8.RuneError) {
			return errInvalidEvent
		}
	} else if s.Owner == "" && len(s.AddMembers) == 0 && len(s.RemoveMembers) == 0 {
		return errInvalidEvent
	}
	return nil
}

func (s *SessionEvent) parseCreation(creator string, body json.RawMessage) error {
	fields := protocol.Fields{"type": &s.Type, titleKey: &s.Title, "member": &s.Members}
	if json.Unmarshal(body, &fields) != nil || s.Type != "multi" || s.Title == nil || !validText(*s.Title) ||
		!validTexts(s.Members) || !slices.Contains(s.Members, creator) {
		return errInvalidEvent
	}
	s.Owner = creator
	return nil
}

func (s *SessionEvent) parseNotice(body json.RawMessage) error {
	var content json.RawMessage
	var departments []json.RawMessage
	fields := protocol.Fields{
		titleKey: &s.Title, contentKey: &content, "select_user": &s.SelectedUsers, "select_dept": &departments,
	}
	if json.Unmarshal(body, &fields) != nil || s.Title == nil || !validText(*s.Title) || !validTexts(s.SelectedUsers) ||
		len(s.Receivers) == 0 || !validTexts(s.Receivers) {
		return errInvalidEvent
	}
	for _, row := range departments {
		var id *int
		var dept SessionDepartment
		if json.Unmarshal(row, &protocol.Fields{"id": &id, "name": &dept.Name}) != nil || id == nil || *id < 0 ||
			strings.ContainsRune(dept.Name, utf8.RuneError) {
			return errInvalidEvent
		}
		dept.ID = *id
		s.SelectedDepartments = append(s.SelectedDepartments, dept)
	}
	var err error
	s.Parts, err = parseSessionParts(KindComplex, content)
	return err
}

// Youdu uses a complex object for one image and an array for mixed content.
// The field table also documents image.media_id as a standalone message.
func parseSessionParts(kind string, body json.RawMessage) ([]SessionPart, error) {
	if kind == KindComplex && len(body) > 0 && body[0] == '[' {
		return parseMixedParts(body)
	}
	part, err := parseSessionPart(kind, body)
	if err != nil {
		return nil, err
	}
	return []SessionPart{part}, nil
}

const (
	inlineText = "txt"
	titleKey   = "title"
)

func parseMixedParts(data json.RawMessage) ([]SessionPart, error) {
	var rows []json.RawMessage
	if json.Unmarshal(data, &rows) != nil || len(rows) == 0 {
		return nil, errInvalidEvent
	}
	parts := make([]SessionPart, len(rows))
	for i, row := range rows {
		// Determine the variant first. The strict decode below checks for
		// duplicates and competing fields before accepting any part.
		var keys map[string]json.RawMessage
		if json.Unmarshal(row, &keys) != nil {
			return nil, errInvalidEvent
		}
		kind := KindComplex
		switch {
		case keys[inlineText] != nil:
			kind = inlineText
		case keys["url"] != nil:
			kind = KindLink
		}
		part, err := parseSessionPart(kind, row)
		if err != nil {
			return nil, err
		}
		parts[i] = part
	}
	return parts, nil
}

func parseSessionPart(kind string, data json.RawMessage) (SessionPart, error) {
	p := SessionPart{Kind: kind}
	fields := protocol.Fields{
		inlineText: nil, contentKey: nil, titleKey: nil, "url": nil,
		"image_id": nil, "media_id": nil, "name": nil, "size": nil,
	}
	switch kind {
	case KindText, inlineText:
		p.Kind = KindText
		key := contentKey
		if kind == inlineText {
			key = inlineText
		}
		fields[key] = &p.Content
		if json.Unmarshal(data, &fields) != nil || p.Content == "" || strings.ContainsRune(p.Content, utf8.RuneError) {
			return SessionPart{}, errInvalidEvent
		}
	case KindLink:
		fields[titleKey], fields["url"] = &p.Title, &p.URL
		if json.Unmarshal(data, &fields) != nil || !validText(p.Title) || !validText(p.URL) {
			return SessionPart{}, errInvalidEvent
		}
	default:
		if err := p.parseMedia(data, fields); err != nil {
			return SessionPart{}, err
		}
	}
	return p, nil
}

func (p *SessionPart) parseMedia(data json.RawMessage, fields protocol.Fields) error {
	var size json.RawMessage
	fields["size"] = &size
	fields["name"] = &p.Name
	if p.Kind == KindComplex {
		p.Kind = KindImage
		fields["image_id"] = &p.MediaID
	} else {
		fields["media_id"] = &p.MediaID
	}
	if json.Unmarshal(data, &fields) != nil || !validText(p.MediaID) || (p.Kind != KindAudio && !validText(p.Name)) {
		return errInvalidEvent
	}
	// Examples quote byte counts. Also accept JSON integers without a
	// float64 round trip, which would lose precision on large values.
	value := string(size)
	if len(size) > 0 && size[0] == '"' {
		if json.Unmarshal(size, &value) != nil {
			return errInvalidEvent
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || !digits(value) {
		return errInvalidEvent
	}
	p.Size = n
	return nil
}
