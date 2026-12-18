package youdu

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

// MessageService sends application messages using the client's credentials.
// Access it through [Client.Messages]. Applications can supply their own
// implementation in tests.
type MessageService interface {
	// Send delivers body to the selected users and departments. It rejects
	// invalid recipients and content before requesting an access token.
	// Use [ToAll] explicitly to send to everyone.
	//
	// A nonzero Youdu status returns an [Error]. A transport failure can
	// leave delivery uncertain. The SDK does not retry sends. A client
	// supplied via [WithHTTPClient] controls its own retries.
	// See https://youdu.cn/doc#41-137.
	Send(ctx context.Context, to Recipient, body AppMessage, opts ...RequestOption) error
}

type messageService struct {
	client *Client
}

type appMessageRequest struct {
	ToUser        string           `json:"toUser,omitempty"`
	ToDept        string           `json:"toDept,omitempty"`
	MsgType       MsgType          `json:"msgType"`
	Text          *TextContent     `json:"text,omitempty"`
	Image         *ImageContent    `json:"image,omitempty"`
	File          *FileContent     `json:"file,omitempty"`
	Link          *linkPayload     `json:"link,omitempty"`
	News          []articlePayload `json:"mpnews,omitempty"`
	ExternalLinks []ExternalLink   `json:"exlink,omitempty"`
}

// The wire format uses numeric flags, including explicit zeroes.
type linkPayload struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Action int    `json:"action"`
}

type articlePayload struct {
	Title     string `json:"title"`
	MediaID   string `json:"media_id"`
	Content   string `json:"content"`
	Digest    string `json:"digest,omitempty"`
	ShowFront int    `json:"showFront"`
}

func (s *messageService) Send(ctx context.Context, to Recipient, body AppMessage, opts ...RequestOption) error {
	if err := to.validate(); err != nil {
		return err
	}
	req := appMessageRequest{ToUser: to.users, ToDept: to.departments}
	if err := req.setContent(body); err != nil {
		return err
	}
	op := operation{method: http.MethodPost, path: "/cgi/msg/send", accessToken: true}
	return s.client.do(ctx, op, req, nil, opts...)
}

func (r *appMessageRequest) setContent(body AppMessage) error {
	switch c := body.(type) {
	case TextContent:
		return r.setText(&c)
	case *TextContent:
		return r.setText(c)
	case ImageContent:
		return r.setImage(&c)
	case *ImageContent:
		return r.setImage(c)
	case FileContent:
		return r.setFile(&c)
	case *FileContent:
		return r.setFile(c)
	case LinkContent:
		return r.setLink(&c)
	case *LinkContent:
		return r.setLink(c)
	case NewsContent:
		return r.setNews(&c)
	case *NewsContent:
		return r.setNews(c)
	case ExternalLinksContent:
		return r.setExternalLinks(&c)
	case *ExternalLinksContent:
		return r.setExternalLinks(c)
	default:
		return errors.New("youdu: missing or unsupported application message")
	}
}

func validMessageField(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.ValidString(s)
}

func (r *appMessageRequest) setText(c *TextContent) error {
	if c == nil || !validMessageField(c.Content) {
		return errors.New("youdu: expected non-blank UTF-8 message text")
	}
	r.MsgType, r.Text = MsgTypeText, c
	return nil
}

func (r *appMessageRequest) setImage(c *ImageContent) error {
	if c == nil || !validMessageField(c.MediaID) {
		return errors.New("youdu: invalid image media ID")
	}
	r.MsgType, r.Image = MsgTypeImage, c
	return nil
}

func (r *appMessageRequest) setFile(c *FileContent) error {
	if c == nil || !validMessageField(c.MediaID) {
		return errors.New("youdu: invalid file media ID")
	}
	r.MsgType, r.File = MsgTypeFile, c
	return nil
}

func validateLink(title, url string) error {
	const maxTitle = 64
	if !validMessageField(title) || utf8.RuneCountInString(title) > maxTitle {
		return errors.New("youdu: expected a link title of 1 to 64 characters")
	}
	if !validMessageField(url) {
		return errors.New("youdu: invalid link URL")
	}
	return nil
}

func (r *appMessageRequest) setLink(c *LinkContent) error {
	if c == nil {
		return errors.New("youdu: missing link")
	}
	if err := validateLink(c.Title, c.URL); err != nil {
		return err
	}
	r.MsgType = MsgTypeLink
	r.Link = &linkPayload{Title: c.Title, URL: c.URL}
	if c.SSO {
		r.Link.Action = 1
	}
	return nil
}

const maxMessageItems = 5

func (r *appMessageRequest) setNews(c *NewsContent) error {
	if c == nil || len(c.Articles) == 0 || len(c.Articles) > maxMessageItems {
		return errors.New("youdu: expected 1 to 5 articles")
	}
	r.MsgType = MsgTypeMpNews
	r.News = make([]articlePayload, len(c.Articles))
	for i, a := range c.Articles {
		if !validMessageField(a.Title) || !validMessageField(a.CoverMediaID) ||
			!validMessageField(a.Content) || !utf8.ValidString(a.Digest) {
			return fmt.Errorf("youdu: invalid article at index %d", i)
		}
		r.News[i] = articlePayload{Title: a.Title, MediaID: a.CoverMediaID, Content: a.Content, Digest: a.Digest}
		if a.ShowCover {
			r.News[i].ShowFront = 1
		}
	}
	return nil
}

func (r *appMessageRequest) setExternalLinks(c *ExternalLinksContent) error {
	if c == nil || len(c.Links) == 0 || len(c.Links) > maxMessageItems {
		return errors.New("youdu: expected 1 to 5 external links")
	}
	for i, link := range c.Links {
		if err := validateLink(link.Title, link.URL); err != nil {
			return fmt.Errorf("external link at index %d: %w", i, err)
		}
		if !validMessageField(link.CoverMediaID) || !utf8.ValidString(link.Digest) {
			return fmt.Errorf("youdu: invalid external link at index %d", i)
		}
	}
	r.MsgType, r.ExternalLinks = MsgTypeExLink, c.Links
	return nil
}
