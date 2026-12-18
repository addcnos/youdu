package youdu

import (
	"context"
	"io"
	"net/http"
)

type GetMediaRequest struct {
	MediaID string `json:"mediaId"`
}

type GetMediaResponse struct {
	Name string    `json:"name"`
	Size int32     `json:"size"`
	File io.Reader `json:"file"`
}

func (c *Client) GetMedia(
	ctx context.Context,
	request GetMediaRequest,
) (response GetMediaResponse, err error) {
	req, err := c.newQuery(ctx, http.MethodPost, "/cgi/media/get",
		withRequestBody(request), withRequestAccessToken(), withRequestEncrypt())
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response, withResponseBodyDecrypt())
	return
}
