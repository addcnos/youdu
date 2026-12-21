package youdu

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// OrganizationService manages full directory replacements through [Client.Organization].
// See https://youdu.cn/doc#41-150.
type OrganizationService interface {
	// ReplaceAll submits a complete snapshot. Omitted users and departments
	// may be removed. The returned job ID confirms submission only. The SDK
	// never polls or retries this write. If the response is lost, check the
	// directory before deciding whether to submit again.
	ReplaceAll(ctx context.Context, req ReplaceAllRequest, opts ...RequestOption) (string, error)

	// Job queries a single replacement job. A nil error means the query
	// succeeded. Check [JobResult.Status] for the outcome of the replacement.
	// The default client may retry the query once.
	Job(ctx context.Context, id string, opts ...RequestOption) (*JobResult, error)
}

type organizationService struct{ client *Client }

// ReplaceAllRequest is the desired state of the entire directory. Supply at
// least one user. Set Departments to nil to omit the department list. A
// supplied list must be non-empty and form a tree rooted at ID 0. Omit the
// root itself. Never log the JSON representation of this request.
type ReplaceAllRequest struct {
	sensitiveFields
	Departments []DepartmentSnapshot  `json:"deptList,omitempty"`
	Users       []UserSnapshot        `json:"userList"`
	Callback    *OrganizationCallback `json:"callback,omitempty"`
}

// DepartmentSnapshot assigns a positive ID to one department. Names can have
// up to 32 characters. Supplied aliases must be unique across the directory.
// Siblings must have distinct explicit SortID values, including zero.
type DepartmentSnapshot struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID int    `json:"parentId"`
	SortID   *int   `json:"sortId,omitempty"`
	Alias    string `json:"alias,omitempty"`
}

// UserSnapshot is one account in the replacement. Name may be empty.
// Use nil to omit AuthType or new(AuthLocal) for explicit local authentication.
// PasswordHash is the server's precomputed passwd value, never plaintext.
type UserSnapshot struct {
	sensitiveFields
	ID           string         `json:"userId"`
	Name         string         `json:"name"`
	Gender       int            `json:"gender"` // 0 for male, 1 for female.
	Mobile       string         `json:"mobile,omitempty"`
	Phone        string         `json:"phone,omitempty"`
	Email        string         `json:"email,omitempty"`
	DeptIDs      []int          `json:"dept"` // One to 20 department IDs.
	Positions    []DeptPosition `json:"deptDetail,omitempty"`
	AuthType     *AuthType      `json:"authType,omitempty"`
	PasswordHash string         `json:"passwd,omitempty"`
}

// OrganizationCallback configures the optional completion notification.
// URL is the HTTP or HTTPS destination. Token is a signing secret.
type OrganizationCallback struct {
	sensitiveFields
	URL   string `json:"url,omitempty"`
	Token string `json:"token,omitempty"`
}

// JobStatus describes the server's progress on a directory replacement.
type JobStatus int

const (
	JobRunning       JobStatus = 1 // The replacement is still running.
	JobAlreadyExists JobStatus = 2 // A sync job already exists.
	JobSucceeded     JobStatus = 3 // The directory was replaced successfully.
	JobFailed        JobStatus = 4 // The replacement failed.
)

// JobResult is the latest state of an organization replacement job.
type JobResult struct {
	Type        string    `json:"type"` // Always "org_replace_all".
	Status      JobStatus `json:"result"`
	Description string    `json:"desc"`
}

// Succeeded reports whether the replacement has completed successfully.
func (r JobResult) Succeeded() bool { return r.Status == JobSucceeded }

const jobIDField = "jobId"

func (s *organizationService) ReplaceAll(
	ctx context.Context, req ReplaceAllRequest, opts ...RequestOption,
) (string, error) {
	if err := req.validate(); err != nil {
		return "", err
	}
	op := operation{method: http.MethodPost, path: "/cgi/org/replaceall", accessToken: true}
	var id string
	result := protocol.Fields{jobIDField: &id}
	if err := s.client.do(ctx, op, req, &result, opts...); err != nil {
		if req.Callback != nil || slices.ContainsFunc(req.Users, func(u UserSnapshot) bool { return u.PasswordHash != "" }) {
			err = credentialError(err)
		}
		return "", err
	}
	if !validDirectoryKey(id) {
		return "", errors.New("youdu: invalid job ID in response")
	}
	return id, nil
}

func (s *organizationService) Job(ctx context.Context, id string, opts ...RequestOption) (*JobResult, error) {
	if !validDirectoryKey(id) {
		return nil, errors.New("youdu: invalid job ID")
	}
	op := operation{method: http.MethodGet, path: "/cgi/getjobresult", accessToken: true, replayable: true}
	var job JobResult
	result := protocol.Fields{"type": &job.Type, "result": &job.Status, "desc": &job.Description}
	if err := s.client.do(ctx, op, url.Values{jobIDField: {id}}, &result, opts...); err != nil {
		return nil, err
	}
	if job.Type != "org_replace_all" || job.Status < JobRunning || job.Status > JobFailed {
		return nil, errors.New("youdu: invalid organization job result")
	}
	return &job, nil
}
