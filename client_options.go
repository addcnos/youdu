package youdu

import (
	"errors"
	"net/http"
	"strings"
)

// Option configures a [Client] created by [NewClient].
type Option interface {
	apply(*config) error
}

// SharedOption can set a client default or override it for one request.
type SharedOption interface {
	Option
	RequestOption
}

type optionFunc func(*config) error

func (f optionFunc) apply(cfg *config) error { return f(cfg) }

// WithHTTPClient uses client as supplied, without modifying it or wrapping its transport.
func WithHTTPClient(client *http.Client) Option {
	return optionFunc(func(cfg *config) error {
		if client == nil {
			return errors.New("youdu: nil HTTP client")
		}
		cfg.httpClient = client
		return nil
	})
}

// WithUserAgent replaces the default "go-youdu/3" User-Agent when passed to
// [NewClient]. Passed to a service method, it overrides only that request.
func WithUserAgent(userAgent string) SharedOption {
	return userAgentOption(userAgent)
}

type userAgentOption string

func (ua userAgentOption) validate() error {
	if strings.TrimSpace(string(ua)) == "" {
		return errors.New("youdu: empty User-Agent")
	}
	if !validHeaderValue(string(ua)) {
		return errors.New("youdu: invalid User-Agent header")
	}
	return nil
}

func (ua userAgentOption) apply(cfg *config) error {
	if err := ua.validate(); err != nil {
		return err
	}
	cfg.userAgent = string(ua)
	return nil
}

func (ua userAgentOption) applyRequest(req *http.Request) error {
	if err := ua.validate(); err != nil {
		return err
	}
	req.Header.Set("User-Agent", string(ua))
	return nil
}
