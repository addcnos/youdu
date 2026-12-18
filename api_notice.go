package youdu

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"
)

// BadgeRequest sets the unread count for a single Youdu account.
type BadgeRequest struct {
	Account string `json:"account"`
	Count   int    `json:"count"`         // Nonnegative. Zero clears the badge.
	Tip     string `json:"tip,omitempty"` // Optional hint.
}

func (s *messageService) SetBadge(ctx context.Context, req BadgeRequest, opts ...RequestOption) error {
	if !validAccount(req.Account) {
		return errors.New("youdu: expected one badge account")
	}
	if req.Count < 0 {
		return errors.New("youdu: negative badge count")
	}
	if !utf8.ValidString(req.Tip) {
		return errors.New("youdu: invalid badge tip")
	}
	return s.sendNotice(ctx, "/cgi/set.ent.notice", req, opts...)
}

// PopupPosition selects a location on the recipient's screen.
type PopupPosition int

const (
	PopupCenter PopupPosition = iota
	PopupTopLeft
	PopupTopRight
	PopupBottomRight
	PopupBottomLeft
)

// PopupMode determines how to open a popup URL. Values other than
// [PopupModeBrowser] and [PopupModeWindow] use the application's settings.
type PopupMode int

const (
	PopupModeDefault PopupMode = iota
	PopupModeBrowser
	PopupModeWindow
)

// PopupForever keeps the window open until dismissed.
const PopupForever = -1

// PopupRequest describes a popup for [MessageService.Popup]. Supply a URL,
// a plain text tip, or both. Youdu gives the URL priority when both are set.
type PopupRequest struct {
	URL      string        `json:"url,omitempty"`
	Tip      string        `json:"tip,omitempty"`
	Title    string        `json:"title,omitempty"`
	Width    int           `json:"width,omitempty"`
	Height   int           `json:"height,omitempty"`
	Duration int           `json:"duration,omitempty"`  // Seconds or [PopupForever]. Zero defaults to five seconds.
	Position PopupPosition `json:"position,omitempty"`  // Defaults to [PopupCenter].
	NoticeID string        `json:"notice_id,omitempty"` // Optional ID to prevent duplicate popups.
	Mode     PopupMode     `json:"pop_mode,omitempty"`
}

func (s *messageService) Popup(ctx context.Context, to Recipient, req PopupRequest, opts ...RequestOption) error {
	if err := to.validate(); err != nil {
		return err
	}
	if to.emails != "" {
		return errors.New("youdu: popup requires users or departments")
	}
	if !utf8.ValidString(req.URL) || !utf8.ValidString(req.Tip) ||
		!utf8.ValidString(req.Title) || !utf8.ValidString(req.NoticeID) {
		return errors.New("youdu: popup fields must be valid UTF-8")
	}
	if strings.TrimSpace(req.URL) == "" {
		req.URL = ""
	}
	if strings.TrimSpace(req.Tip) == "" {
		req.Tip = ""
	}
	if req.URL == "" && req.Tip == "" {
		return errors.New("youdu: popup requires a URL or tip")
	}
	if req.Width < 0 || req.Height < 0 {
		return errors.New("youdu: negative popup dimensions")
	}
	if req.Duration < PopupForever {
		return errors.New("youdu: invalid popup duration")
	}
	if req.Position < PopupCenter || req.Position > PopupBottomLeft {
		return errors.New("youdu: invalid popup position")
	}
	body := struct {
		ToUser    string       `json:"toUser,omitempty"`
		ToDept    string       `json:"toDept,omitempty"`
		PopWindow PopupRequest `json:"popWindow"`
	}{ToUser: to.users, ToDept: to.departments, PopWindow: req}
	return s.sendNotice(ctx, "/cgi/popwindow", body, opts...)
}

func (s *messageService) sendNotice(ctx context.Context, path string, body any, opts ...RequestOption) error {
	op := operation{method: http.MethodPost, path: path, encode: s.client.encodeNotice}
	return s.client.do(ctx, op, body, nil, opts...)
}
