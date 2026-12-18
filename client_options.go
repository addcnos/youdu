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

// WithUserAgent replaces the default "go-youdu/3" User-Agent header.
func WithUserAgent(userAgent string) Option {
	return optionFunc(func(cfg *config) error {
		if strings.TrimSpace(userAgent) == "" {
			return errors.New("youdu: empty User-Agent")
		}
		for _, r := range userAgent {
			if (r < ' ' && r != '\t') || r == '\x7f' {
				return errors.New("youdu: invalid User-Agent header")
			}
		}
		cfg.userAgent = userAgent
		return nil
	})
}
