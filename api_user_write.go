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
// A nil State lets the server choose the initial state.
type CreateUserRequest struct {
	ID         string          `json:"userId"`
	Name       string          `json:"name"`
	Gender     int             `json:"gender"` // 0 for male, 1 for female.
	Mobile     string          `json:"mobile,omitempty"`
	Phone      string          `json:"phone,omitempty"`
	Email      string          `json:"email,omitempty"`
	DeptIDs    []int           `json:"dept"`
	State      *UserState      `json:"enableState,omitempty"`
	ShortCode  string          `json:"shortCode,omitempty"` // Up to 32 characters. Requires Youdu 2023.3.1.
	Attributes []UserAttribute `json:"attrs,omitempty"`
}

// UpdateUserRequest sends only the supplied fields. A nil pointer or slice
// omits the field. Use new("") to clear a string or new(0) to set Gender to 0.
// A non-nil empty slice sends an explicit empty array.
type UpdateUserRequest struct {
	ID         string          `json:"userId"`
	Name       *string         `json:"name,omitempty"`
	Gender     *int            `json:"gender,omitempty"`
	Mobile     *string         `json:"mobile,omitempty"`
	Phone      *string         `json:"phone,omitempty"`
	Email      *string         `json:"email,omitempty"`
	DeptIDs    []int           `json:"dept,omitzero"`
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

func (s *userService) Create(ctx context.Context, req CreateUserRequest, opts ...RequestOption) error {
	if len(req.DeptIDs) == 0 {
		return errors.New("youdu: missing department list")
	}
	if req.State != nil && !req.State.valid() {
		return errors.New("youdu: invalid user state")
	}
	fields := userFields{
		id: req.ID, name: &req.Name, gender: &req.Gender, mobile: &req.Mobile, phone: &req.Phone,
		email: &req.Email, deptIDs: req.DeptIDs, shortCode: &req.ShortCode, attributes: req.Attributes,
	}
	if err := fields.validate(); err != nil {
		return err
	}
	return s.write(ctx, "/cgi/user/create", req, opts...)
}

func (s *userService) Update(ctx context.Context, req UpdateUserRequest, opts ...RequestOption) error {
	if req.Name == nil && req.Gender == nil && req.Mobile == nil && req.Phone == nil && req.Email == nil &&
		req.DeptIDs == nil && req.ShortCode == nil && req.Attributes == nil {
		return errors.New("youdu: missing user changes")
	}
	fields := userFields{
		id: req.ID, name: req.Name, gender: req.Gender, mobile: req.Mobile, phone: req.Phone,
		email: req.Email, deptIDs: req.DeptIDs, shortCode: req.ShortCode, attributes: req.Attributes,
	}
	if err := fields.validate(); err != nil {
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

func (s *userService) SetPasswordChangeRequired(
	ctx context.Context, id string, required bool, opts ...RequestOption,
) error {
	if !validUserID(id) {
		return errors.New("youdu: invalid user ID")
	}
	value := "0"
	if required {
		value = "1"
	}
	return s.write(ctx, "/cgi/user/extend/update", map[string]string{
		userIDParam: id, "key": "needchangepwd", "value": value,
	}, opts...)
}

func (s *userService) write(ctx context.Context, path string, body any, opts ...RequestOption) error {
	op := operation{method: http.MethodPost, path: path, accessToken: true}
	return s.client.do(ctx, op, body, nil, opts...)
}

// userFields validates supplied values across creates, updates and organization
// snapshots. Each operation checks its own required fields and sends its original request.
type userFields struct {
	id         string
	name       *string
	gender     *int
	mobile     *string
	phone      *string
	email      *string
	deptIDs    []int
	shortCode  *string
	attributes []UserAttribute
}

func (f userFields) validate() error {
	const maxDepartments = 20
	if !validUserID(f.id) {
		return errors.New("youdu: invalid user ID")
	}
	if f.gender != nil && *f.gender != 0 && *f.gender != 1 {
		return errors.New("youdu: invalid gender")
	}
	if err := f.validateText(); err != nil {
		return err
	}
	if len(f.deptIDs) > maxDepartments {
		return errors.New("youdu: too many departments")
	}
	for _, id := range f.deptIDs {
		if id < 0 {
			return errors.New("youdu: negative department ID")
		}
	}
	for _, attr := range f.attributes {
		if !validMessageField(attr.Name) || !utf8.ValidString(attr.Value) {
			return errors.New("youdu: invalid user attribute")
		}
	}
	return nil
}

func (f userFields) validateText() error {
	const maxShortCode = 32
	for _, v := range []*string{f.name, f.mobile, f.phone, f.email, f.shortCode} {
		if v != nil && !utf8.ValidString(*v) {
			return errors.New("youdu: invalid user field encoding")
		}
	}
	if f.name != nil && utf8.RuneCountInString(*f.name) > maxUserFieldLength {
		return errors.New("youdu: user name too long")
	}
	if f.email != nil && utf8.RuneCountInString(*f.email) > maxUserFieldLength {
		return errors.New("youdu: email too long")
	}
	if f.shortCode != nil && utf8.RuneCountInString(*f.shortCode) > maxShortCode {
		return errors.New("youdu: short code too long")
	}
	return nil
}
