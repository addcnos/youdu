package youdu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// DepartmentService manages the department tree through [Client.Departments].
// The root has ID zero. Lists preserve server order and contain non-nil
// pointers. The default client can retry queries once, but never writes.
// See https://youdu.cn/doc#41-146.
type DepartmentService interface {
	// List returns the specified department and its immediate children.
	// Pass zero to start at the root.
	List(ctx context.Context, id int, opts ...RequestOption) ([]*Department, error)

	// Aliases returns all mappings between department IDs and aliases.
	Aliases(ctx context.Context, opts ...RequestOption) ([]*DepartmentAlias, error)

	// IDByAlias resolves one non-empty alias. Pass the original, unescaped
	// value. Check the error before using an ID of zero.
	IDByAlias(ctx context.Context, alias string, opts ...RequestOption) (int, error)

	// Create adds a department and returns its positive ID.
	Create(ctx context.Context, req CreateDepartmentRequest, opts ...RequestOption) (int, error)

	// Update changes only the supplied fields of a non-root department.
	Update(ctx context.Context, req UpdateDepartmentRequest, opts ...RequestOption) error

	// Delete removes an empty, non-root department. The server checks for
	// children and members. The SDK never replays this GET.
	Delete(ctx context.Context, id int, opts ...RequestOption) error

	// MoveAfter places deptID immediately after afterID. Use zero for afterID
	// to move the department to the first position. Requires Youdu 2023.3.1 or later.
	MoveAfter(ctx context.Context, deptID, afterID int, opts ...RequestOption) error
}

type departmentService struct{ client *Client }

// Department describes one node in the directory tree.
type Department struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID int    `json:"parentId"`
	SortID   int    `json:"sortId"`
}

// DepartmentAlias associates a department with an external identifier.
type DepartmentAlias struct {
	ID    int    `json:"id"`
	Alias string `json:"alias"`
}

func (s *departmentService) List(ctx context.Context, id int, opts ...RequestOption) ([]*Department, error) {
	if id < 0 {
		return nil, errors.New("youdu: negative department ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/dept/list", accessToken: true, replayable: true}
	var rows []json.RawMessage
	result := protocol.Fields{"deptList": &rows}
	if err := s.client.do(ctx, op, url.Values{"id": {strconv.Itoa(id)}}, &result, opts...); err != nil {
		return nil, err
	}
	return directoryRows(rows, decodeDepartment)
}

func decodeDepartment(data json.RawMessage) (*Department, error) {
	var d Department
	var id *int
	fields := protocol.Fields{"id": &id, directoryNameField: &d.Name, "parentId": &d.ParentID, "sortId": &d.SortID}
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	if id == nil || *id < 0 {
		return nil, errors.New("youdu: missing or invalid department ID")
	}
	d.ID = *id
	return &d, nil
}

const (
	departmentAliasPath = "/cgi/dept/getid"
	directoryNameField  = "name"
)

func (s *departmentService) Aliases(ctx context.Context, opts ...RequestOption) ([]*DepartmentAlias, error) {
	op := operation{method: http.MethodGet, path: departmentAliasPath, accessToken: true, replayable: true}
	var rows []json.RawMessage
	// A nil field destination rejects the other getid response shape.
	result := protocol.Fields{"aliasList": &rows, "id": nil}
	if err := s.client.do(ctx, op, url.Values{}, &result, opts...); err != nil {
		return nil, err
	}
	return directoryRows(rows, decodeDepartmentAlias)
}

func decodeDepartmentAlias(data json.RawMessage) (*DepartmentAlias, error) {
	var id *int
	var alias string
	if err := json.Unmarshal(data, &protocol.Fields{"id": &id, "alias": &alias}); err != nil {
		return nil, err
	}
	if id == nil || *id < 0 || !validDirectoryKey(alias) {
		return nil, errors.New("youdu: invalid department alias mapping")
	}
	return &DepartmentAlias{ID: *id, Alias: alias}, nil
}

func (s *departmentService) IDByAlias(ctx context.Context, alias string, opts ...RequestOption) (int, error) {
	if !validDirectoryKey(alias) {
		return 0, errors.New("youdu: invalid department alias")
	}
	op := operation{method: http.MethodGet, path: departmentAliasPath, accessToken: true, replayable: true}
	var id *int
	result := protocol.Fields{"id": &id, "aliasList": nil}
	if err := s.client.do(ctx, op, url.Values{"alias": {alias}}, &result, opts...); err != nil {
		return 0, err
	}
	if id == nil || *id < 0 {
		return 0, errors.New("youdu: missing or invalid department ID")
	}
	return *id, nil
}

// Reject identifiers that encoding/json may have decoded lossily.
func validDirectoryKey(key string) bool {
	return validMessageField(key) && !strings.ContainsRune(key, utf8.RuneError)
}

func directoryRows[T any](rows []json.RawMessage, decode func(json.RawMessage) (*T, error)) ([]*T, error) {
	if rows == nil {
		return nil, errors.New("youdu: missing directory list")
	}
	result := make([]*T, len(rows))
	for i, row := range rows {
		item, err := decode(row)
		if err != nil {
			return nil, err
		}
		result[i] = item
	}
	return result, nil
}
