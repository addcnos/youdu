package youdu

import (
	"context"
	"errors"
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
	ToUser  string       `json:"toUser,omitempty"`
	ToDept  string       `json:"toDept,omitempty"`
	MsgType MsgType      `json:"msgType"`
	Text    *TextContent `json:"text,omitempty"`
}

func (s *messageService) Send(ctx context.Context, to Recipient, body AppMessage, opts ...RequestOption) error {
	if err := to.validate(); err != nil {
		return err
	}
	req := appMessageRequest{ToUser: to.users, ToDept: to.departments}
	switch content := body.(type) {
	case TextContent:
		req.Text = &content
	case *TextContent:
		req.Text = content
	default:
		return errors.New("youdu: missing or unsupported application message")
	}
	if req.Text == nil || strings.TrimSpace(req.Text.Content) == "" || !utf8.ValidString(req.Text.Content) {
		return errors.New("youdu: expected non-blank UTF-8 message text")
	}
	req.MsgType = MsgTypeText
	op := operation{method: http.MethodPost, path: "/cgi/msg/send", accessToken: true}
	return s.client.do(ctx, op, req, nil, opts...)
}
