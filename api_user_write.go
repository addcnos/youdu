package youdu

import (
	"context"
	"errors"
	"net/http"
	"unicode/utf8"
)

// UserAttribute is a named custom field in the enterprise directory.
type UserAttribute struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// CreateUserRequest creates an account in 1 to 20 departments. Name may be empty.
// A nil EnableState lets the server choose the initial state.
type CreateUserRequest struct {
	UserID      string          `json:"userId"`
	Name        string          `json:"name"`
	Gender      int             `json:"gender"` // 0 for male, 1 for female.
	Mobile      string          `json:"mobile,omitempty"`
	Phone       string          `json:"phone,omitempty"`
	Email       string          `json:"email,omitempty"`
	Dept        []int           `json:"dept"`
	EnableState *EnableState    `json:"enableState,omitempty"`
	ShortCode   string          `json:"shortCode,omitempty"` // Up to 32 characters. Requires Youdu 2023.3.1.
	Attributes  []UserAttribute `json:"attrs,omitempty"`
}

// UpdateUserRequest sends only the supplied fields. A nil pointer or slice
// omits the field. Use new("") to clear a string or new(0) to set Gender to 0.
// A non-nil empty slice sends an explicit empty array.
type UpdateUserRequest struct {
	UserID     string          `json:"userId"`
	Name       *string         `json:"name,omitempty"`
	Gender     *int            `json:"gender,omitempty"`
	Mobile     *string         `json:"mobile,omitempty"`
	Phone      *string         `json:"phone,omitempty"`
	Email      *string         `json:"email,omitempty"`
	Dept       []int           `json:"dept,omitzero"`
	ShortCode  *string         `json:"shortCode,omitempty"` // Requires Youdu 2023.3.1.
	Attributes []UserAttribute `json:"attrs,omitzero"`
}

// UpdatePositionRequest changes one membership. Nil fields are left alone.
// Larger weights rank positions first. Larger sort IDs rank users first.
type UpdatePositionRequest struct {
	UserID   string  `json:"userId"`
	DeptID   int     `json:"deptId"`
	Position *string `json:"position,omitempty"`
	Weight   *int    `json:"weight,omitempty"`
	SortID   *int    `json:"sortId,omitempty"`
}

// UpdateExtensionRequest sets the needchangepwd switch. False turns it off.
type UpdateExtensionRequest struct {
	UserID                string
	RequirePasswordChange bool
}

func (s *userService) Create(ctx context.Context, req CreateUserRequest, opts ...RequestOption) error {
	if len(req.Dept) == 0 {
		return errors.New("youdu: missing department list")
	}
	if req.EnableState != nil && !req.EnableState.valid() {
		return errors.New("youdu: invalid enable state")
	}
	fields := UpdateUserRequest{
		UserID: req.UserID, Name: &req.Name, Gender: &req.Gender, Mobile: &req.Mobile, Phone: &req.Phone,
		Email: &req.Email, Dept: req.Dept, ShortCode: &req.ShortCode, Attributes: req.Attributes,
	}
	if err := fields.validate(); err != nil {
		return err
	}
	return s.write(ctx, "/cgi/user/create", req, opts...)
}

func (s *userService) Update(ctx context.Context, req UpdateUserRequest, opts ...RequestOption) error {
	if req.Name == nil && req.Gender == nil && req.Mobile == nil && req.Phone == nil && req.Email == nil &&
		req.Dept == nil && req.ShortCode == nil && req.Attributes == nil {
		return errors.New("youdu: missing user changes")
	}
	if err := req.validate(); err != nil {
		return err
	}
	return s.write(ctx, "/cgi/user/update", req, opts...)
}

func (s *userService) UpdatePosition(ctx context.Context, req UpdatePositionRequest, opts ...RequestOption) error {
	if !validUserID(req.UserID) || req.DeptID < 0 {
		return errors.New("youdu: invalid user or department ID")
	}
	if req.Position == nil && req.Weight == nil && req.SortID == nil {
		return errors.New("youdu: missing position changes")
	}
	if req.Position != nil && !utf8.ValidString(*req.Position) {
		return errors.New("youdu: invalid position")
	}
	return s.write(ctx, "/cgi/user/positionupdate", req, opts...)
}

func (s *userService) UpdateExtension(ctx context.Context, req UpdateExtensionRequest, opts ...RequestOption) error {
	if !validUserID(req.UserID) {
		return errors.New("youdu: invalid user ID")
	}
	value := "0"
	if req.RequirePasswordChange {
		value = "1"
	}
	return s.write(ctx, "/cgi/user/extend/update", map[string]string{
		userIDParam: req.UserID, "key": "needchangepwd", "value": value,
	}, opts...)
}

func (s *userService) write(ctx context.Context, path string, body any, opts ...RequestOption) error {
	op := operation{method: http.MethodPost, path: path, accessToken: true}
	return s.client.do(ctx, op, body, nil, opts...)
}

func (req UpdateUserRequest) validate() error {
	const maxDepartments = 20
	if !validUserID(req.UserID) {
		return errors.New("youdu: invalid user ID")
	}
	if req.Gender != nil && *req.Gender != 0 && *req.Gender != 1 {
		return errors.New("youdu: invalid gender")
	}
	if err := req.validateText(); err != nil {
		return err
	}
	if len(req.Dept) > maxDepartments {
		return errors.New("youdu: too many departments")
	}
	for _, id := range req.Dept {
		if id < 0 {
			return errors.New("youdu: negative department ID")
		}
	}
	for _, attr := range req.Attributes {
		if !validMessageField(attr.Name) || !utf8.ValidString(attr.Value) {
			return errors.New("youdu: invalid user attribute")
		}
	}
	return nil
}

func (req UpdateUserRequest) validateText() error {
	const maxShortCode = 32
	for _, v := range []*string{req.Name, req.Mobile, req.Phone, req.Email, req.ShortCode} {
		if v != nil && !utf8.ValidString(*v) {
			return errors.New("youdu: invalid user field encoding")
		}
	}
	if req.Name != nil && utf8.RuneCountInString(*req.Name) > maxUserFieldLength {
		return errors.New("youdu: user name too long")
	}
	if req.Email != nil && utf8.RuneCountInString(*req.Email) > maxUserFieldLength {
		return errors.New("youdu: email too long")
	}
	if req.ShortCode != nil && utf8.RuneCountInString(*req.ShortCode) > maxShortCode {
		return errors.New("youdu: short code too long")
	}
	return nil
}
