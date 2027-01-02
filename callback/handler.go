package callback

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
)

// HandlerFunc runs synchronously with the HTTP request's context. It must
// be safe for concurrent calls. Return a valid [Reply] and nil on success.
// A non-nil error discards any reply. Returning the request's ctx.Err()
// directly or wrapped results in HTTP 503. Other errors result in HTTP 500.
type HandlerFunc func(context.Context, *Event) (Reply, error)

// Handler serves callbacks for a single application. Each request is
// authenticated before dispatch. Registration and serving are concurrent-safe.
type Handler struct {
	codec  *Codec
	parse  func(*Event) error
	mu     sync.RWMutex
	routes map[string]HandlerFunc
}

// NewAppMessageHandler sets [Event.AppMessage] before calling the registered
// handler. Use a separate codec and endpoint for each application. POST
// bodies are limited to 1 MiB, including the JSON envelope. A nil or
// uninitialized codec fails closed.
func NewAppMessageHandler(codec *Codec) *Handler {
	return &Handler{codec: codec, parse: func(ev *Event) error {
		var err error
		ev.AppMessage, err = ParseAppMessage(ev)
		return err
	}}
}

// NewSessionHandler binds a message audit endpoint to the audit application's
// codec. It uses the same POST limit and signature checks as [NewAppMessageHandler].
// Register [KindComplex] for both single images and mixed content. Register
// [KindImage] as well for servers using the image form of the field table.
func NewSessionHandler(codec *Codec) *Handler {
	return &Handler{codec: codec, parse: func(ev *Event) error {
		var err error
		ev.Session, err = ParseSession(ev)
		return err
	}}
}

// Handle registers or replaces the callback for kind. Passing nil removes it.
// Dispatch uses the original msgType within the endpoint's callback category.
// A request already executing a callback continues using that function.
func (h *Handler) Handle(kind string, fn HandlerFunc) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if fn == nil {
		delete(h.routes, kind)
		return
	}
	if h.routes == nil {
		h.routes = make(map[string]HandlerFunc)
	}
	h.routes[kind] = fn
}

// ServeHTTP dispatches the validated [Event] and writes its encoded reply.
// Youdu may redeliver notifications. Use available package or message IDs
// and acknowledge promptly after accepting the notification.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var e endpoint
	if h != nil {
		e = endpoint{codec: h.codec, dispatch: h.dispatch}
	}
	e.ServeHTTP(w, r)
}

func (h *Handler) dispatch(ctx context.Context, ev *Event) (Reply, int) {
	if err := h.parse(ev); err != nil {
		return Reply{}, http.StatusBadRequest
	}
	h.mu.RLock()
	fn := h.routes[ev.Kind]
	h.mu.RUnlock()
	if fn == nil {
		return Reply{}, http.StatusNotFound
	}
	reply, err := fn(ctx, ev)
	if err != nil {
		return Reply{}, handlerErrorStatus(ctx, err)
	}
	if reply.kind == packageAck {
		return Reply{}, http.StatusInternalServerError
	}
	return reply, http.StatusOK
}

func handlerErrorStatus(ctx context.Context, err error) int {
	if ctxErr := ctx.Err(); ctxErr != nil && errors.Is(err, ctxErr) {
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// Every endpoint verifies the envelope before exposing a typed callback.
// Only job notifications can return a plaintext package acknowledgement.
type endpoint struct {
	codec    *Codec
	dispatch func(context.Context, *Event) (Reply, int)
}

func (e endpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if e.codec == nil || e.codec.cipher == nil {
		http.Error(w, "callback unavailable", http.StatusInternalServerError)
		return
	}
	ev, status := e.readEvent(w, r)
	if status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	ctx := r.Context()
	if ctx.Err() != nil {
		http.Error(w, "callback canceled", http.StatusServiceUnavailable)
		return
	}
	reply, status := e.dispatch(ctx, ev)
	if status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	data, err := e.codec.Encode(reply)
	if err != nil {
		http.Error(w, "invalid reply", http.StatusInternalServerError)
		return
	}
	if ctx.Err() != nil {
		http.Error(w, "callback canceled", http.StatusServiceUnavailable)
		return
	}
	if reply.kind == packageAck {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	_, _ = w.Write(data)
}

func (e endpoint) readEvent(w http.ResponseWriter, r *http.Request) (*Event, int) {
	const maxBody = 1 << 20
	if r.ContentLength > maxBody {
		return nil, http.StatusRequestEntityTooLarge
	}
	// URL.Query silently discards malformed parameters, including duplicate
	// signing fields. Reject the complete request if any parameter is invalid.
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || r.Body == nil {
		return nil, http.StatusBadRequest
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return nil, http.StatusRequestEntityTooLarge
		}
		return nil, http.StatusBadRequest
	}
	var env Envelope
	if json.Unmarshal(data, &env) != nil {
		return nil, http.StatusBadRequest
	}
	ev, err := e.codec.Parse(q, env)
	if err != nil {
		if errors.Is(err, ErrInvalidSignature) || errors.Is(err, ErrWrongTarget) {
			return nil, http.StatusForbidden
		}
		return nil, http.StatusBadRequest
	}
	return ev, http.StatusOK
}
