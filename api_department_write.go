package youdu

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// CreateDepartmentRequest places a new department under ParentID (zero for
// the root). Leave ID zero for server assignment. Names are 1 to 32 characters.
// A supplied alias must be unique. Youdu can reassign an existing alias.
type CreateDepartmentRequest struct {
	ID       int    `json:"id,omitempty"`
	Name     string `json:"name"`
	ParentID int    `json:"parentId"`
	SortID   *int   `json:"sortId,omitempty"`
	Alias    string `json:"alias,omitempty"`
}

// UpdateDepartmentRequest leaves nil fields unchanged. Set ParentID to new(0)
// to move to the root or SortID to new(0) to request automatic ordering.
type UpdateDepartmentRequest struct {
	ID       int     `json:"id"`
	Name     *string `json:"name,omitempty"`
	ParentID *int    `json:"parentId,omitempty"`
	SortID   *int    `json:"sortId,omitempty"`
	Alias    *string `json:"alias,omitempty"`
}

func validDirectoryName(name string) bool {
	const maxNameLength = 32
	return validMessageField(name) && utf8.RuneCountInString(name) <= maxNameLength
}

func (s *departmentService) Create(
	ctx context.Context, req CreateDepartmentRequest, opts ...RequestOption,
) (int, error) {
	if req.ID < 0 || req.ParentID < 0 || (req.ID != 0 && req.ID == req.ParentID) {
		return 0, errors.New("youdu: invalid department or parent ID")
	}
	if !validDirectoryName(req.Name) || (req.Alias != "" && !validDirectoryKey(req.Alias)) {
		return 0, errors.New("youdu: invalid department name or alias")
	}
	op := operation{method: http.MethodPost, path: "/cgi/dept/create", accessToken: true}
	var id int
	result := protocol.Fields{"id": &id}
	if err := s.client.do(ctx, op, req, &result, opts...); err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, errors.New("youdu: missing or invalid created department ID")
	}
	return id, nil
}

func (s *departmentService) Update(ctx context.Context, req UpdateDepartmentRequest, opts ...RequestOption) error {
	if req.ID <= 0 || (req.ParentID != nil && (*req.ParentID < 0 || *req.ParentID == req.ID)) {
		return errors.New("youdu: invalid department or parent ID")
	}
	if req.Name == nil && req.ParentID == nil && req.SortID == nil && req.Alias == nil {
		return errors.New("youdu: missing department changes")
	}
	if (req.Name != nil && !validDirectoryName(*req.Name)) || (req.Alias != nil && !validDirectoryKey(*req.Alias)) {
		return errors.New("youdu: invalid department name or alias")
	}
	op := operation{method: http.MethodPost, path: "/cgi/dept/update", accessToken: true}
	return s.client.do(ctx, op, req, nil, opts...)
}

func (s *departmentService) Delete(ctx context.Context, id int, opts ...RequestOption) error {
	if id <= 0 {
		return errors.New("youdu: deleting a department requires a positive ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/dept/delete", accessToken: true}
	return s.client.do(ctx, op, url.Values{"id": {strconv.Itoa(id)}}, nil, opts...)
}

func (s *departmentService) MoveAfter(ctx context.Context, deptID, afterID int, opts ...RequestOption) error {
	if deptID <= 0 || afterID < 0 || deptID == afterID {
		return errors.New("youdu: invalid department sort target")
	}
	op := operation{method: http.MethodPost, path: "/cgi/dept/sort", accessToken: true}
	return s.client.do(ctx, op, map[string]int{"id": deptID, "behindDeptId": afterID}, nil, opts...)
}
