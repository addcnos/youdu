package youdu

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type config struct {
	fileLimit     int64
	baseURL       string
	buin          int
	appID         string
	httpClient    *http.Client
	tokenProvider TokenProvider
	retryPolicy   RetryPolicy
	userAgent     string
}

func newConfig(baseURL string, buin int, appID string, opts []Option) (config, error) {
	baseURL, err := normalizeBaseURL(baseURL)
	if err != nil {
		return config{}, err
	}
	if buin <= 0 {
		return config{}, errors.New("youdu: buin must be positive")
	}
	if strings.TrimSpace(appID) == "" {
		return config{}, errors.New("youdu: missing app ID")
	}

	const defaultFileLimit = 32 << 20
	cfg := config{
		fileLimit:  defaultFileLimit,
		baseURL:    baseURL,
		buin:       buin,
		appID:      appID,
		httpClient: defaultHTTPClient,
		userAgent:  "go-youdu/3",
	}
	for _, opt := range opts {
		if opt == nil {
			return config{}, errors.New("youdu: nil client option")
		}
		if err := opt.apply(&cfg); err != nil {
			return config{}, err
		}
	}

	return cfg, nil
}

func normalizeBaseURL(raw string) (string, error) {
	// A parse error may contain credentials or query parameters from raw.
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", errors.New("youdu: base URL must be an absolute HTTP or HTTPS URL with a host")
	}
	if u.User != nil || strings.ContainsAny(raw, "?#") {
		return "", errors.New("youdu: base URL must not contain credentials, a query or a fragment")
	}
	if port := u.Port(); port != "" || strings.HasSuffix(u.Host, ":") {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", errors.New("youdu: invalid base URL port")
		}
	}
	if u.RawPath != "" && u.EscapedPath() != u.RawPath {
		// Escape literal text without losing encoded separators such as %2F.
		// Parse already validated each percent escape in the original path.
		escaped := (&url.URL{Path: u.RawPath}).EscapedPath()
		u.RawPath = strings.ReplaceAll(escaped, "%25", "%")
	}
	return strings.TrimRight(u.String(), "/"), nil
}
