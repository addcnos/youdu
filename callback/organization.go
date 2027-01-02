package callback

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

const eventKind = "event"

// JobEvent reports completion of a full directory replacement. JobID
// identifies the submitted job. PackageID identifies this notification
// and is preserved exactly across redelivery. See https://youdu.cn/doc#41-150.
type JobEvent struct {
	redacted
	JobID      string
	PackageID  string
	CreateTime int64  // Unix seconds.
	Code       int    // The job's errcode. Zero means the replacement succeeded.
	Message    string // The server's errmsg, which may contain directory data.
}

// Succeeded reports the outcome of the replacement, independently of receipt.
func (job JobEvent) Succeeded() bool { return job.Code == 0 }

// Ack acknowledges receipt with just the plaintext package ID, even if the
// job failed. Use [Success] instead if your Youdu server expects global JSON.
// The two formats are alternatives. Never concatenate them.
func (job JobEvent) Ack() Reply {
	return Reply{kind: packageAck, packageID: job.PackageID}
}

func validPackageID(id string) bool {
	return validText(id) && strings.IndexFunc(id, unicode.IsControl) == -1
}

// ParseJob reads an org_replace_all notification from a verified [Codec.Parse]
// event. A nonzero job status is a valid notification. Malformed notifications
// and unrelated events return a nil result and an error.
func ParseJob(ev *Event) (*JobEvent, error) {
	if ev == nil || ev.Kind != eventKind || ev.FromUser != "sysOrgAssistant" ||
		ev.CreateTime <= 0 || !validPackageID(ev.PackageID) {
		return nil, errInvalidEvent
	}
	var kind, typ, id string
	var code *int
	var message *string
	body := protocol.Fields{"type": &typ, "jobId": &id, "errcode": &code, "errmsg": &message}
	fields := messageFields(&kind)
	fields[eventKind] = &body
	if json.Unmarshal(ev.Raw, &fields) != nil || kind != eventKind || typ != "org_replace_all" ||
		!validText(id) || code == nil || message == nil {
		return nil, errInvalidEvent
	}
	return &JobEvent{JobID: id, PackageID: ev.PackageID, CreateTime: ev.CreateTime, Code: *code, Message: *message}, nil
}

// JobFunc accepts a completion notification. Record it idempotently, then
// return [JobEvent.Ack] or [Success] and nil. Return an error if receipt
// failed. Calls may be concurrent, including redeliveries.
type JobFunc func(context.Context, *JobEvent) (Reply, error)

// NewJobHandler serves directory replacement notifications. Use the signing
// token configured for the notification URL. Errors follow the same HTTP
// status rules as [HandlerFunc]. Unrelated replies and acknowledgements
// for a different package return HTTP 500.
func NewJobHandler(codec *Codec, receive JobFunc) http.Handler {
	return endpoint{codec: codec, dispatch: func(ctx context.Context, ev *Event) (Reply, int) {
		job, err := ParseJob(ev)
		if err != nil {
			return Reply{}, http.StatusBadRequest
		}
		if receive == nil {
			return Reply{}, http.StatusInternalServerError
		}
		reply, err := receive(ctx, job)
		if err != nil {
			return Reply{}, handlerErrorStatus(ctx, err)
		}
		if reply.kind != success && (reply.kind != packageAck || reply.packageID != ev.PackageID) {
			return Reply{}, http.StatusInternalServerError
		}
		return reply, http.StatusOK
	}}
}
