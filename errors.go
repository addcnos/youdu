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

func newError(code int, message string) error {
	return &Error{
		Code:    code,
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
func (e *redactedError) Unwrap() error        { return e.cause }
func (e *redactedError) Is(target error) bool { return errors.Is(e.original, target) }

func requestError(query string, err error) error {
	switch e := err.(type) {
	case nil:
		return nil
	case *url.Error:
		clean := *e
		clean.URL, _, _ = strings.Cut(e.URL, "?")
		clean.Err = requestError(query, e.Err)
		return &clean
	case *Error:
		clean := *e
		clean.Message = redactTokens(query, e.Message)
		return &clean
	}
	if message := redactTokens(query, err.Error()); message != err.Error() {
		return &redactedError{message: message, original: err, cause: requestError(query, errors.Unwrap(err))}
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
