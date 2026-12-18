package youdu

import (
	"context"
	"net/http"
)

type CreateUserRequest struct {
	UserID      string      `json:"userId"`
	Name        string      `json:"name"`
	Gender      int         `json:"gender"`
	Mobile      string      `json:"mobile"`
	Phone       string      `json:"phone"`
	Email       string      `json:"email"`
	Dept        []int       `json:"dept"`
	EnableState EnableState `json:"enableState"`
	ShortCode   string      `json:"shortCode"`
}

type UpdateUserRequest struct {
	UserID    string `json:"userId"`
	Name      string `json:"name"`
	Gender    int    `json:"gender"`
	Mobile    string `json:"mobile"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	Dept      []int  `json:"dept"`
	ShortCode string `json:"shortCode"`
}

type UpdateUserPositionRequest struct {
	UserID   string `json:"userId"`
	DeptID   int    `json:"deptId"`
	Position string `json:"position"`
	Weight   int    `json:"weight"`
	SortID   int    `json:"sortId"`
}

type BatchDeleteUserRequest struct {
	DelList []string `json:"delList"`
}

type UserEnableStateResponse struct {
	EnableState int `json:"enableState"`
}

type UpdateUserEnableStateRequest struct {
	UserIDList  []string    `json:"userIdList"`
	EnableState EnableState `json:"enableState"`
}

func (c *Client) CreateUser(ctx context.Context, request CreateUserRequest) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/user/create",
		withRequestAccessToken(),
		withRequestEncrypt(),
		withRequestBody(request),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}

func (c *Client) UpdateUser(ctx context.Context, request UpdateUserRequest) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/user/update",
		withRequestAccessToken(),
		withRequestEncrypt(),
		withRequestBody(request),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}

func (c *Client) UpdateUserPosition(
	ctx context.Context, request UpdateUserPositionRequest,
) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/user/positionupdate",
		withRequestAccessToken(),
		withRequestEncrypt(),
		withRequestBody(request),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}

func (c *Client) DeleteUser(ctx context.Context, userID string) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/user/delete",
		withRequestAccessToken(),
		withRequestEncrypt(),
		withRequestParamsKV("userId", userID),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}

func (c *Client) BatchDeleteUser(ctx context.Context, request BatchDeleteUserRequest) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/user/batchdelete",
		withRequestAccessToken(),
		withRequestEncrypt(),
		withRequestBody(request),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}

func (c *Client) GetUserEnableState(ctx context.Context, userID string) (response UserEnableStateResponse, err error) {
	req, err := c.newGetQuery(ctx, "/cgi/user/enable/state",
		withRequestAccessToken(),
		withRequestEncrypt(),
		withRequestParamsKV("userId", userID),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response, withResponseDecrypt())
	return
}

func (c *Client) UpdateUserEnableState(
	ctx context.Context, request UpdateUserEnableStateRequest,
) (response Response, err error) {
	req, err := c.newRequest(ctx, http.MethodPost, "/cgi/user/enable/stateupdate",
		withRequestAccessToken(),
		withRequestEncrypt(),
		withRequestBody(request),
	)
	if err != nil {
		return
	}

	err = c.sendRequest(req, &response)
	return
}
