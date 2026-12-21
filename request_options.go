package youdu

import (
	"errors"
	"net/http"
	"strings"
)

// RequestOption customizes a single outgoing request. Options are applied in
// order, and the first error stops the request before it is sent.
type RequestOption interface {
	applyRequest(*http.Request) error
}

// RequestOptionFunc adapts a function to a [RequestOption].
type RequestOptionFunc func(*http.Request) error

func (f RequestOptionFunc) applyRequest(req *http.Request) error {
	if f == nil {
		return errors.New("youdu: nil request option")
	}
	return f(req)
}

// WithRequestHeader sets a header for this request, replacing any previous value.
// Host overrides the HTTP authority without changing the connection address.
// Changing the authority disables SDK retries for this request.
func WithRequestHeader(name, value string) RequestOption {
	return RequestOptionFunc(func(req *http.Request) error {
		if !validHeaderName(name) || !validHeaderValue(value) {
			return errors.New("youdu: invalid request header")
		}
		if strings.EqualFold(name, "Host") {
			if _, err := normalizeBaseURL("http://" + value); err != nil || strings.Contains(value, "/") {
				return errors.New("youdu: invalid Host header")
			}
			req.Host = value
			return nil
		}
		req.Header.Set(name, value)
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
