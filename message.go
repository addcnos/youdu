package youdu

import (
	"context"
	"net/http"
)

type PopWindowMessageRequest struct {
	ToUser    string           `json:"toUser"`
	ToDept    string           `json:"toDept"`
	PopWindow MessagePopWindow `json:"popWindow"`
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
