package youdu

import (
	"errors"
	"net/http"
	"strings"
)

// RequestOption customizes a single outgoing request. The SDK checks built-in
// options in order before encoding the body or looking up a token. If any is
// invalid, no custom option runs. Otherwise, options apply in order to the
// prepared request, stopping at the first error.
type RequestOption interface {
	applyRequest(*http.Request) error
}

var errNilRequestOption = errors.New("youdu: nil request option")

// Only inspect known SDK types. A custom option may need the body or token.
func validateRequestOptions(opts []RequestOption) error {
	for _, opt := range opts {
		switch o := opt.(type) {
		case nil:
			return errNilRequestOption
		case RequestOptionFunc:
			if o == nil {
				return errNilRequestOption
			}
		case invalidRequestHeader:
			return o.err
		case userAgentOption:
			if err := o.validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

// RequestOptionFunc adapts a function to a [RequestOption].
type RequestOptionFunc func(*http.Request) error

func (f RequestOptionFunc) applyRequest(req *http.Request) error {
	if f == nil {
		return errNilRequestOption
	}
	return f(req)
}

type invalidRequestHeader struct{ err error }

func (o invalidRequestHeader) applyRequest(*http.Request) error { return o.err }

// WithRequestHeader sets a header for this request, replacing any previous value.
// Host overrides the HTTP authority without changing the connection address.
// Changing the authority disables SDK retries for this request.
func WithRequestHeader(name, value string) RequestOption {
	if !validHeaderName(name) || !validHeaderValue(value) {
		return invalidRequestHeader{errors.New("youdu: invalid request header")}
	}
	host := strings.EqualFold(name, "Host")
	if host {
		if _, err := normalizeBaseURL("http://" + value); err != nil || strings.Contains(value, "/") {
			return invalidRequestHeader{errors.New("youdu: invalid Host header")}
		}
	}
	return RequestOptionFunc(func(req *http.Request) error {
		if host {
			req.Host = value
		} else {
			req.Header.Set(name, value)
		}
		return nil
	})
}

func validHeaderName(name string) bool {
	const punctuation = "!#$%&'*+-.^_`|~"
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(punctuation, r) {
			continue
		}
		return false
	}
	return name != ""
}

func validHeaderValue(value string) bool {
	for _, r := range value {
		if (r < ' ' && r != '\t') || r == '\x7f' {
			return false
		}
	}
	return true
}
