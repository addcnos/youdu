package youdu

import (
	"errors"
	"fmt"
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

// System is a notification for the system message application.
// Title must contain 1 to 64 characters. Supply at least one text or link in
// display order. Do not change Parts, its elements or PopDuration during Send.
type System struct {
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

func (System) appMessage() {}

// SMSContent is a mobile user's reply received by the SMS gateway.
type SMSContent struct {
	From    string `json:"from"`
	Content string `json:"content"`
}

// IncomingSMS forwards an incoming reply from a phone number to Youdu recipients.
// Youdu truncates the reply to 600 characters. Outgoing SMS delivery uses
// a separate application callback.
func IncomingSMS(from, content string) SMSContent {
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

// Mail describes a new message or an unread count update for the enterprise
// mail application. Address it to user accounts or [ToEmails].
type Mail struct {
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

func (Mail) appMessage() {}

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

func (r *appMessageRequest) setSystem(c *System) error {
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
	r.MsgType = msgTypeSysMsg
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
	r.MsgType, r.SMS = msgTypeSMS, c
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

func (r *appMessageRequest) setMail(c *Mail) error {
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
	r.MsgType, r.Mail = msgTypeMail, mail
	return nil
}
