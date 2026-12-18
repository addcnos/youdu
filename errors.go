package youdu

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Error describes an HTTP failure or a nonzero Youdu status code.
type Error struct {
	Code       int    `json:"errcode"`
	Message    string `json:"errmsg"`
	HTTPStatus int    `json:"-"`
}

func (e *Error) Error() string {
	if e.HTTPStatus != 0 && e.Code == 0 {
		return fmt.Sprintf("youdu: HTTP %d %s", e.HTTPStatus, e.Message)
	}
	return fmt.Sprintf("code: %d, message: %s", e.Code, e.Message)
}

func newProtocolError(message string) error {
	return &Error{
		Code:    -1,
		Message: message,
	}
}

// Preserve errors.Is while exposing only sanitized causes through Unwrap.
type redactedError struct {
	message  string
	original error
	cause    error
}

func (e *redactedError) Error() string        { return e.message }
func (e *redactedError) GoString() string     { return e.message }
func (e *redactedError) Unwrap() error        { return e.cause }
func (e *redactedError) Is(target error) bool { return errors.Is(e.original, target) }

// url.Error checks its immediate cause for Timeout.
func (e *redactedError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(e.original, &timeout) && timeout.Timeout()
}

func requestError(query string, err error) error {
	return sanitizeError(err, query, false)
}

// A credential-bearing submission can echo any part of a snapshot in an
// error. Keep status codes and errors.Is without repeating untrusted text.
func credentialError(err error) error {
	return sanitizeError(err, "", true)
}

func sanitizeError(err error, query string, credentials bool) error {
	redact := func(text string) string {
		if credentials {
			return "youdu: credential-bearing request failed"
		}
		return redactTokens(query, text)
	}
	switch e := err.(type) {
	case nil:
		return nil
	case *url.Error:
		clean := *e
		if credentials {
			// Custom options and transports may put secrets in either field.
			clean.Op, clean.URL = "request", "[REDACTED]"
		} else {
			clean.URL, _, _ = strings.Cut(e.URL, "?")
		}
		clean.Err = sanitizeError(e.Err, query, credentials)
		return &clean
	case *Error:
		clean := *e
		clean.Message = redact(e.Message)
		return &clean
	}
	if message := redact(err.Error()); message != err.Error() {
		return &redactedError{message: message, original: err, cause: sanitizeError(errors.Unwrap(err), query, credentials)}
	}
	return err
}

func redactTokens(query, text string) string {
	params, _ := url.ParseQuery(query)
	for key, values := range params {
		if key != "token" && key != "accessToken" {
			continue
		}
		for _, value := range values {
			if value != "" {
				text = strings.ReplaceAll(text, url.QueryEscape(value), "[REDACTED]")
				text = strings.ReplaceAll(text, value, "[REDACTED]")
			}
		}
	}
	return text
}
