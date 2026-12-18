package youdu

import (
	"context"
	"errors"
	"net/http"
)

// SessionTarget selects one account or one existing multi-user session for
// [SessionService.Send]. Use [Direct] or [InSession]. The zero value is invalid.
type SessionTarget struct {
	id    string
	multi bool
}

// Direct addresses one account without creating a session.
func Direct(account string) SessionTarget {
	return SessionTarget{id: account}
}

// InSession addresses an existing multi-user conversation by [Session.ID].
func InSession(id string) SessionTarget {
	return SessionTarget{id: id, multi: true}
}

type sessionMessageRequest struct {
	Sender    string              `json:"sender"`
	Receiver  string              `json:"receiver,omitempty"`
	SessionID string              `json:"sessionId,omitempty"`
	MsgType   msgType             `json:"msgType"`
	Text      *TextContent        `json:"text,omitempty"`
	Image     *ImageContent       `json:"image,omitempty"`
	File      *SessionFileContent `json:"file,omitempty"`
	Voice     *VoiceContent       `json:"voice,omitempty"`
	Video     *VideoContent       `json:"video,omitempty"`
}

func (s *sessionService) Send(
	ctx context.Context, sender string, to SessionTarget, body SessionMessage, opts ...RequestOption,
) error {
	if !validAccount(sender) {
		return errors.New("youdu: invalid session sender")
	}
	req := sessionMessageRequest{Sender: sender}
	if to.multi {
		if !validMessageField(to.id) {
			return errors.New("youdu: invalid session ID")
		}
		req.SessionID = to.id
	} else {
		if !validAccount(to.id) {
			return errors.New("youdu: invalid direct recipient")
		}
		req.Receiver = to.id
	}
	if err := req.setContent(body); err != nil {
		return err
	}
	op := operation{method: http.MethodPost, path: "/cgi/session/send", accessToken: true}
	return s.client.do(ctx, op, req, nil, opts...)
}

func (r *sessionMessageRequest) setContent(body SessionMessage) error {
	// Match the supported concrete types so embedding SessionMessage cannot
	// introduce arbitrary fields into the encrypted request.
	switch c := body.(type) {
	case TextContent:
		r.Text = &c
	case *TextContent:
		r.Text = c
	case ImageContent:
		r.Image = &c
	case *ImageContent:
		r.Image = c
	case SessionFileContent:
		r.File = &c
	case *SessionFileContent:
		r.File = c
	case VoiceContent:
		r.Voice = &c
	case *VoiceContent:
		r.Voice = c
	case VideoContent:
		r.Video = &c
	case *VideoContent:
		r.Video = c
	}

	switch {
	case r.Text != nil:
		if !validMessageField(r.Text.Content) {
			return errors.New("youdu: expected non-blank UTF-8 message text")
		}
		r.MsgType = msgTypeText
	case r.Image != nil:
		if !validMessageField(r.Image.MediaID) {
			return errors.New("youdu: invalid image media ID")
		}
		r.MsgType = msgTypeImage
	case r.File != nil:
		if !validMessageField(r.File.MediaID) || !validMessageField(r.File.Name) || r.File.Size < 0 {
			return errors.New("youdu: session file requires a media ID, name and nonnegative size")
		}
		r.MsgType = msgTypeFile
	case r.Voice != nil:
		if !validMessageField(r.Voice.MediaID) {
			return errors.New("youdu: invalid voice media ID")
		}
		r.MsgType = msgTypeVoice
	case r.Video != nil:
		if !validMessageField(r.Video.MediaID) {
			return errors.New("youdu: invalid video media ID")
		}
		r.MsgType = msgTypeVideo
	default:
		return errors.New("youdu: missing or unsupported session message")
	}
	return nil
}
