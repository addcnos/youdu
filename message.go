package youdu

import (
	"context"
	"net/http"
)

type ImageMessageRequest struct {
	ToUser  string       `json:"toUser"`
	ToDept  string       `json:"toDept"`
	MsgType MsgType      `json:"msgType"`
	Image   MessageMedia `json:"image"`
}

type FileMessageRequest struct {
	ToUser  string       `json:"toUser"`
	ToDept  string       `json:"toDept"`
	MsgType MsgType      `json:"msgType"`
	File    MessageMedia `json:"file"`
}

type MpNewsMessageRequest struct {
	ToUser  string          `json:"toUser"`
	ToDept  string          `json:"toDept"`
	MsgType MsgType         `json:"msgType"`
	MpNews  []MessageMpNews `json:"mpnews"`
}

type LinkMessageRequest struct {
	ToUser  string      `json:"toUser"`
	ToDept  string      `json:"toDept"`
	MsgType MsgType     `json:"msgType"`
	Link    MessageLink `json:"link"`
}

type ExLinkMessageRequest struct {
	ToUser  string          `json:"toUser"`
	ToDept  string          `json:"toDept"`
	MsgType MsgType         `json:"msgType"`
	ExLink  []MessageExLink `json:"exlink"`
}

//nolint:modernize // Keep toAll in the payload even when its fields are zero.
type MessageSysMessageRequest struct {
	ToUser  string                  `json:"toUser,omitempty"`
	ToDept  string                  `json:"toDept,omitempty"`
	ToAll   MessageSysMessageToAll  `json:"toAll,omitempty"`
	MsgType MsgType                 `json:"msgType"`
	SysMsg  MessageSysMessageSysMsg `json:"sysMsg"`
}

type PopWindowMessageRequest struct {
	ToUser    string           `json:"toUser"`
	ToDept    string           `json:"toDept"`
	PopWindow MessagePopWindow `json:"popWindow"`
}

// sendLegacyMessage serves the remaining typed v2 methods until their content
// types move to MessageService.
func (c *Client) sendLegacyMessage(ctx context.Context, request any) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/msg/send",
		withRequestBody(request), withRequestAccessToken(), withRequestEncrypt())
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}

func (c *Client) SendImageMessage(ctx context.Context, request ImageMessageRequest) (response Response, err error) {
	request.MsgType = MsgTypeImage
	return c.sendLegacyMessage(ctx, request)
}

func (c *Client) SendFileMessage(ctx context.Context, request FileMessageRequest) (response Response, err error) {
	request.MsgType = MsgTypeFile
	return c.sendLegacyMessage(ctx, request)
}

func (c *Client) SendMpNewsMessage(ctx context.Context, request MpNewsMessageRequest) (response Response, err error) {
	request.MsgType = MsgTypeMpNews
	return c.sendLegacyMessage(ctx, request)
}

func (c *Client) SendLinkMessage(
	ctx context.Context, request LinkMessageRequest,
) (response Response, err error) {
	request.MsgType = MsgTypeLink
	return c.sendLegacyMessage(ctx, request)
}

func (c *Client) SendExLinkMessage(
	ctx context.Context, request ExLinkMessageRequest,
) (response Response, err error) {
	request.MsgType = MsgTypeExLink
	return c.sendLegacyMessage(ctx, request)
}

func (c *Client) SendSysMessage(
	ctx context.Context, request MessageSysMessageRequest,
) (response Response, err error) {
	request.MsgType = MsgTypeSysMsg
	return c.sendLegacyMessage(ctx, request)
}

func (c *Client) SendPopWindowMessage(
	ctx context.Context, request PopWindowMessageRequest,
) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/popwindow",
		withRequestBody(request),
		withRequestEncrypt(),
		withRequestType(SpecialRequestType),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}
