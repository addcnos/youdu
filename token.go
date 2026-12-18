package youdu

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// TokenKey identifies one application on a Youdu server. A provider shared
// by multiple clients should use the entire key to isolate cached tokens.
type TokenKey struct {
	// BaseURL is the server URL from [NewClient], including any reverse
	// proxy path and with trailing slashes removed.
	BaseURL string
	// Buin is the enterprise ID.
	Buin int
	// AppID identifies the application within the enterprise.
	AppID string
}

// TokenProvider supplies application access tokens for [Client].
// By default, each client caches its own token and shares an in-flight
// refresh among concurrent callers. Use [WithTokenProvider] to share tokens
// across clients or obtain them from an external service.
//
// A custom provider replaces both token acquisition and caching. It owns
// expiration, refresh coordination and invalidation. Both methods must be
// safe for concurrent use, including calls for the same [TokenKey].
// Treat tokens as secrets and keep them out of logs and error messages.
type TokenProvider interface {
	// Token returns a valid, non-blank access token for key. [Client.GetToken]
	// and each authenticated request attempt, including retries, call Token.
	// A cached token may be reused while it is valid.
	//
	// Honor ctx while waiting for a token. If callers share a refresh,
	// cancelling one caller should leave the others free to wait for it.
	// Returning an error stops the request before it is sent. The SDK does
	// not fall back to its built-in provider.
	//
	// Calling GetToken or an authenticated method on a client that uses
	// this provider would call Token recursively.
	Token(ctx context.Context, key TokenKey) (string, error)

	// Invalidate reports that Youdu rejected token for key with code
	// 100001 or 100002. The SDK calls it synchronously, even for writes
	// and requests that have exhausted their retry budget.
	//
	// Atomically remove the cached entry only if its value still matches
	// token. For example, if a request used A and another caller has since
	// cached B, Invalidate(key, A) must leave B in place. Repeated reports
	// for an already removed token should have no effect.
	//
	// The next call to Token can obtain a replacement. Invalidation alone
	// does not cause the SDK to replay the rejected request.
	Invalidate(key TokenKey, token string)
}

func (c *Client) tokenKey() TokenKey {
	return TokenKey{BaseURL: c.config.baseURL, Buin: c.config.buin, AppID: c.config.appID}
}

// GetToken returns the current application access token. Authenticated SDK
// methods call it automatically.
func (c *Client) GetToken(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	value, err := c.config.tokenProvider.Token(ctx, c.tokenKey())
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", errors.New("youdu: empty access token")
	}
	return value, nil
}

// Each Client is bound to one key. Keep its credentials and refresh lifetime
// local to that client, even when different clients share an HTTP transport.
type cachedTokenProvider struct {
	client    *Client
	mu        sync.Mutex
	token     string
	refreshAt time.Time
	pending   *tokenRefresh
}

type tokenRefresh struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	token   string
	err     error
}

func (p *cachedTokenProvider) Token(ctx context.Context, key TokenKey) (string, error) {
	if key != p.client.tokenKey() {
		return "", errors.New("youdu: unexpected token key")
	}
	p.mu.Lock()
	if p.token != "" && time.Now().Before(p.refreshAt) {
		token := p.token
		p.mu.Unlock()
		return token, nil
	}
	call := p.pending
	if call == nil {
		// The first caller may leave before the other callers are done.
		refreshCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		call = &tokenRefresh{done: make(chan struct{}), cancel: cancel}
		p.pending = call
		go p.refresh(refreshCtx, call)
	}
	call.waiters++
	p.mu.Unlock()

	select {
	case <-call.done:
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return call.token, call.err
	case <-ctx.Done():
		p.mu.Lock()
		call.waiters--
		if call.waiters == 0 && p.pending == call {
			p.pending = nil
			call.cancel()
		}
		p.mu.Unlock()
		return "", ctx.Err()
	}
}

func (p *cachedTokenProvider) refresh(ctx context.Context, call *tokenRefresh) {
	defer call.cancel()
	value, refreshAt, err := p.client.fetchToken(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	// An abandoned refresh must not overwrite a newer one.
	if p.pending == call {
		p.pending = nil
		if err == nil {
			p.token, p.refreshAt = value, refreshAt
		}
	}
	call.token, call.err = value, err
	close(call.done)
}

func (p *cachedTokenProvider) Invalidate(key TokenKey, token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if key == p.client.tokenKey() && p.token == token {
		p.token = ""
	}
}

func (c *Client) fetchToken(ctx context.Context) (string, time.Time, error) {
	var accessToken string
	var expireIn int64
	result := protocol.Fields{"accessToken": &accessToken, "expireIn": &expireIn}
	// gettoken takes encrypted Unix seconds, without an application token.
	start := time.Now()
	op := operation{method: http.MethodPost, path: "/cgi/gettoken"}
	if err := c.do(ctx, op, start.Unix(), &result); err != nil {
		return "", time.Time{}, err
	}
	const maxSeconds = math.MaxInt64 / int64(time.Second)
	if strings.TrimSpace(accessToken) == "" || expireIn <= 0 || expireIn > maxSeconds {
		return "", time.Time{}, errors.New("youdu: invalid token response")
	}
	ttl := time.Duration(expireIn) * time.Second
	if !time.Now().Before(start.Add(ttl)) {
		return "", time.Time{}, errors.New("youdu: received expired token")
	}
	// Renew 10% early, capped at ten minutes for long-lived tokens.
	const maxSkew = 10 * time.Minute
	const skewDivisor = 10
	return accessToken, start.Add(ttl - min(ttl/skewDivisor, maxSkew)), nil
}
