package youdu

import (
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
)

// SystemPart is a [Text] or [Link] inside a system notice.
type SystemPart interface {
	AppMessage
	systemPart()
}

func (TextContent) systemPart() {}
func (LinkContent) systemPart() {}

// SystemNotice describes a system notification. Title must contain 1 to 64
// characters. Parts must contain at least one text or link, in display order.
type SystemNotice struct {
	Title string
	Parts []SystemPart

	// PopDuration is the popup lifetime in seconds. Leave it nil to omit it.
	// Zero or negative values keep the popup open until dismissed.
	PopDuration *int

	// OnlyOnline restricts [ToAll] to members who are online at send time.
	// Offline members will not receive the notice when they reconnect.
	// Setting it for specific users or departments is invalid. Verify your
	// server honors this flag before relying on it to exclude offline users.
	OnlyOnline bool
}

// SystemContent is a system notification accepted by [MessageService.Send].
type SystemContent SystemNotice

// System builds a notice for a client configured with the system message
// application's ID and AES key. It copies the duration and each text or link
// so callers can reuse the inputs. Use [ToAll] explicitly for a broadcast.
func System(notice SystemNotice) SystemContent {
	notice.Parts = slices.Clone(notice.Parts)
	for i, part := range notice.Parts {
		switch v := part.(type) {
		case *TextContent:
			notice.Parts[i] = clonePtr(v)
		case *LinkContent:
			notice.Parts[i] = clonePtr(v)
		}
	}
	notice.PopDuration = clonePtr(notice.PopDuration)
	return SystemContent(notice)
}

func clonePtr[T any](v *T) *T {
	if v == nil {
		return nil
	}
	return new(*v)
}

func (SystemContent) appMessage() {}

// SMSContent is a mobile user's reply received by the SMS gateway.
type SMSContent struct {
	From    string `json:"from"`
	Content string `json:"content"`
}

// SMS forwards an incoming reply from a phone number to Youdu recipients.
// Youdu truncates the reply to 600 characters. Outgoing SMS delivery uses
// a separate application callback.
func SMS(from, content string) SMSContent {
	return SMSContent{From: from, Content: content}
}

func (SMSContent) appMessage() {}

// MailAction selects the type of enterprise mail notification.
type MailAction string

const (
	// MailNew announces a new message.
	MailNew MailAction = "new"
	// MailUnread sets the mailbox's unread count, including zero.
	MailUnread MailAction = "unread"
)

// MailNotice describes a new message or an unread count update.
type MailNotice struct {
	// Action defaults to [MailNew].
	Action MailAction
	// SentAt is encoded as Unix seconds. A zero value uses the server's receipt time.
	SentAt time.Time

	// These fields apply only to [MailNew]. FromUser takes precedence over
	// FromEmail. An empty Link uses the enterprise mail sign-in flow.
	Subject   string
	FromUser  string
	FromEmail string
	Link      string

	// UnreadCount is the absolute count for [MailUnread]. Zero clears it.
	UnreadCount int
}

// MailContent is an enterprise mail notification accepted by [MessageService.Send].
type MailContent MailNotice

// Mail builds a notification for a client configured with the enterprise mail
// application's ID and AES key. Address it to [ToUsers] or [ToEmails].
func Mail(notice MailNotice) MailContent {
	return MailContent(notice)
}

func (MailContent) appMessage() {}

// The server example spells the key "onliyOnline", while the parameter
// table says "onlyOnline". Follow the example and send just one key.
type systemAudience struct {
	OnlyOnline bool `json:"onliyOnline"`
}

type systemPayload struct {
	Title       string       `json:"title"`
	PopDuration *int         `json:"popDuration,omitempty"`
	Parts       []textOrLink `json:"msg"`
}

func (r *appMessageRequest) setSystem(c *SystemContent) error {
	if c == nil || !validMessageTitle(c.Title) {
		return errors.New("youdu: expected a system title of 1 to 64 characters")
	}
	if len(c.Parts) == 0 {
		return errors.New("youdu: expected at least one system message part")
	}
	if r.ToDept == allDepartments {
		r.ToDept = ""
		r.ToAll = &systemAudience{OnlyOnline: c.OnlyOnline}
	} else if c.OnlyOnline {
		return errors.New("youdu: OnlyOnline requires ToAll")
	}

	parts := make([]textOrLink, len(c.Parts))
	for i, part := range c.Parts {
		if _, err := parts[i].setPart(part); err != nil {
			return fmt.Errorf("system message part at index %d: %w", i, err)
		}
	}
	r.MsgType = MsgTypeSysMsg
	r.System = &systemPayload{Title: c.Title, PopDuration: c.PopDuration, Parts: parts}
	return nil
}

func (r *appMessageRequest) setSMS(c *SMSContent) error {
	if c == nil || !validMessageField(c.From) {
		return errors.New("youdu: invalid SMS source phone number")
	}
	if !validMessageField(c.Content) {
		return errors.New("youdu: expected non-blank UTF-8 SMS content")
	}
	r.MsgType, r.SMS = MsgTypeSMS, c
	return nil
}

type mailPayload struct {
	Action      MailAction `json:"action"`
	Subject     string     `json:"subject,omitempty"`
	FromUser    string     `json:"fromUser,omitempty"`
	FromEmail   string     `json:"fromEmail,omitempty"`
	Time        *int64     `json:"time,omitempty"`
	Link        string     `json:"link,omitempty"`
	UnreadCount *int       `json:"unreadCount,omitempty"`
}

func (r *appMessageRequest) setMail(c *MailContent) error {
	if c == nil {
		return errors.New("youdu: missing mail notification")
	}
	mail := &mailPayload{Action: c.Action}
	if !c.SentAt.IsZero() {
		mail.Time = new(c.SentAt.Unix())
	}
	switch c.Action {
	case "", MailNew:
		if c.UnreadCount != 0 {
			return errors.New("youdu: unread count requires MailUnread")
		}
		if !utf8.ValidString(c.Subject) || !utf8.ValidString(c.Link) {
			return errors.New("youdu: invalid mail subject or link")
		}
		mail.Action, mail.Subject, mail.Link = MailNew, c.Subject, c.Link
		if c.FromUser != "" {
			if !validAccount(c.FromUser) {
				return errors.New("youdu: invalid mail sender account")
			}
			mail.FromUser = c.FromUser
		} else if c.FromEmail != "" {
			if !validAccount(c.FromEmail) {
				return errors.New("youdu: invalid mail sender address")
			}
			mail.FromEmail = c.FromEmail
		}
	case MailUnread:
		if c.UnreadCount < 0 {
			return errors.New("youdu: negative unread count")
		}
		if c.Subject != "" || c.FromUser != "" || c.FromEmail != "" || c.Link != "" {
			return errors.New("youdu: subject, sender and link require MailNew")
		}
		mail.UnreadCount = new(c.UnreadCount)
	default:
		return errors.New("youdu: unsupported mail action")
	}
	r.MsgType, r.Mail = MsgTypeMail, mail
	return nil
}
