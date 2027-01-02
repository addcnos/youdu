package callback_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/callback"
)

func TestCallbackRequestContext(t *testing.T) {
	for _, tc := range []struct {
		name     string
		run      func(context.Context, context.CancelFunc) error
		want     int
		wantAuth int
	}{
		{"canceled with reply", func(_ context.Context, cancel context.CancelFunc) error {
			cancel()
			return nil
		}, http.StatusServiceUnavailable, http.StatusServiceUnavailable},
		{"canceled with error", func(ctx context.Context, cancel context.CancelFunc) error {
			cancel()
			return ctx.Err()
		}, http.StatusServiceUnavailable, http.StatusServiceUnavailable},
		{"wrapped deadline", func(ctx context.Context, _ context.CancelFunc) error {
			<-ctx.Done()
			return fmt.Errorf("%s: %w", private, ctx.Err())
		}, http.StatusServiceUnavailable, http.StatusServiceUnavailable},
		{"child deadline", func(ctx context.Context, _ context.CancelFunc) error {
			child, stop := context.WithTimeout(ctx, time.Millisecond)
			defer stop()
			<-child.Done()
			return fmt.Errorf("%s: %w", private, child.Err())
		}, http.StatusInternalServerError, http.StatusOK},
		{"child canceled", func(ctx context.Context, _ context.CancelFunc) error {
			child, stop := context.WithCancel(ctx)
			stop()
			return child.Err()
		}, http.StatusInternalServerError, http.StatusOK},
		{"business error", func(context.Context, context.CancelFunc) error {
			return errors.New(private)
		}, http.StatusInternalServerError, http.StatusOK},
		{"canceled with unrelated error", func(_ context.Context, cancel context.CancelFunc) error {
			cancel()
			return errors.New(private)
		}, http.StatusInternalServerError, http.StatusServiceUnavailable},
		{"canceled with deadline error", func(_ context.Context, cancel context.CancelFunc) error {
			cancel()
			return context.DeadlineExceeded
		}, http.StatusInternalServerError, http.StatusServiceUnavailable},
	} {
		check := func(kind string, want int) {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(t.Context(), time.Second)
					defer cancel()
					calls := 0
					h, body := contextHandler(t, kind, func(got context.Context) error {
						calls++
						return tc.run(got, cancel)
					})
					q, env := seal(t, appID, body)
					w := respond(h, request(t, q, env).WithContext(ctx))
					require.Equal(t, 1, calls)
					assert.False(t, strings.Contains(w.Body.String(), private))
					if want == http.StatusOK {
						assertAuthStatus(t, w, -1)
						return
					}
					assert.Equal(t, want, w.Code)
					assert.False(t, strings.Contains(w.Body.String(), strings.TrimSpace(credential)))
					assert.NotContains(t, w.Body.String(), "errcode")
					assert.NotContains(t, w.Body.String(), largeID)
				})
			})
		}
		check("application", tc.want)
		check("session", tc.want)
		check("job", tc.want)
		check("auth", tc.wantAuth)
	}
}

func contextHandler(t *testing.T, kind string, run func(context.Context) error) (http.Handler, string) {
	c := newCodec(t)
	switch kind {
	case "auth":
		return callback.NewAuthHandler(c, func(ctx context.Context, _ *callback.AuthRequest) (callback.AuthResult, error) {
			return callback.AuthAccepted, run(ctx)
		}), authBody
	case "job":
		return callback.NewJobHandler(c, func(ctx context.Context, job *callback.JobEvent) (callback.Reply, error) {
			return job.Ack(), run(ctx)
		}), jobBody
	}
	h, body := callback.NewAppMessageHandler(c), prefix+textBody
	if kind == "session" {
		h, body = callback.NewSessionHandler(c), directText
	}
	h.Handle(callback.KindText, func(ctx context.Context, _ *callback.Event) (callback.Reply, error) {
		return callback.Success(), run(ctx)
	})
	return h, body
}
