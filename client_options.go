package youdu

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/addcnos/youdu/v3/internal/crypto"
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

// WithFileLimit limits each plaintext file to n bytes. The default is 32 MiB
// to bound SDK buffering. It does not describe the server's upload limit.
// n must be positive and fit in a Youdu encrypted message.
func WithFileLimit(n int64) Option {
	return optionFunc(func(cfg *config) error {
		if n <= 0 || n > crypto.MaxMessageSize(cfg.appID) {
			return errors.New("youdu: invalid file limit")
		}
		cfg.fileLimit = n
		return nil
	})
}

// WithHTTPClient preserves the client's timeout, connection pool and redirect
// policy. With a nil transport or an [http.Transport], the SDK prevents
// transparent replays on reused connections. Eligible queries can still be
// retried once by the SDK unless disabled with [WithoutRetries].
// Check custom transports and redirects for duplicate writes and ensure
// redirects do not forward credentials to untrusted destinations.
func WithHTTPClient(client *http.Client) Option {
	return optionFunc(func(cfg *config) error {
		if client == nil {
			return errors.New("youdu: nil HTTP client")
		}
		cfg.httpClient = client
		return nil
	})
}

// WithTokenProvider makes authenticated requests use provider in place of
// the client's built-in token cache and refresh logic.
// Pass the same [TokenProvider] to multiple clients to share tokens by
// [TokenKey]. [NewClient] rejects both a nil interface and a nil pointer.
func WithTokenProvider(provider TokenProvider) Option {
	return optionFunc(func(cfg *config) error {
		v := reflect.ValueOf(provider)
		if provider == nil || (v.Kind() == reflect.Pointer && v.IsNil()) {
			return errors.New("youdu: nil token provider")
		}
		cfg.tokenProvider = provider
		return nil
	})
}

// WithRetryPolicy replaces the SDK's retry decision for eligible queries,
// including when using [WithHTTPClient]. It cannot enable retries for writes.
// Use [WithoutRetries] to disable SDK retries.
func WithRetryPolicy(policy RetryPolicy) Option {
	return optionFunc(func(cfg *config) error {
		if policy == nil {
			return errors.New("youdu: nil retry policy")
		}
		cfg.retryPolicy = policy
		return nil
	})
}

// WithoutRetries disables the SDK's automatic retries for safe queries.
// It does not change the behavior of a client supplied via [WithHTTPClient].
// When combined with [WithRetryPolicy], the last option wins.
func WithoutRetries() Option {
	return WithRetryPolicy(func(string, int, int, error) bool { return false })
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
