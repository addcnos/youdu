package youdu

import (
	"context"
	"net/http"
)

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

func (c *Client) SendSysMessage(
	ctx context.Context, request MessageSysMessageRequest,
) (response Response, err error) {
	request.MsgType = MsgTypeSysMsg
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/msg/send",
		withRequestBody(request), withRequestAccessToken(), withRequestEncrypt())
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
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
