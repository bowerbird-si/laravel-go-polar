package laravelpolar

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-polar"
	"github.com/bowerbird-si/laravel-go-webhooks"
	"github.com/bowerbird-si/laravel-go-webhooks/laravelwebhooks"
)

// DefaultMaxBodyBytes is the default inclusive maximum webhook body size in
// bytes (1 MiB).
const DefaultMaxBodyBytes int64 = laravelwebhooks.DefaultMaxBodyBytes

// VerifiedID returns the authenticated webhook-id header value attached to ctx
// by [VerifyWebhook], and reports whether one is present.
//
// Because [*web.Request] implements [context.Context], handlers can pass r
// directly:
//
//	id, ok := laravelpolar.VerifiedID(r)
func VerifiedID(ctx context.Context) (string, bool) {
	return laravelwebhooks.VerifiedID(ctx)
}

// VerifyWebhook is Laravel for Go route middleware that authenticates incoming
// Polar webhook requests using a [*polar.WebhookVerifier].
//
// Mount it on Routes.Bare or Routes.API (so CSRF middleware does not reject
// external deliveries) before any route middleware that reads or parses the
// body. On success, the downstream handler receives the exact verified body
// bytes and the authenticated webhook-id via [VerifiedID]. Rejected requests
// receive an empty response with status 401 (authentication failure or
// duplicate/malformed verification headers), 413 (body exceeds cap), 400
// (unreadable body, announced or Laravel-visible HTTP trailers, or empty
// multipart body), or 500 (invalid middleware configuration or pre-epoch clock).
type VerifyWebhook struct {
	inner *laravelwebhooks.VerifyWebhook
}

// New binds a [VerifyWebhook] middleware to verifier with
// [DefaultMaxBodyBytes] and [time.Now] as the clock.
//
// Passing a nil or uninitialized verifier produces a middleware that fails
// closed with 500 Internal Server Error.
func New(verifier *polar.WebhookVerifier) *VerifyWebhook {
	var std *webhooks.Verifier
	if verifier != nil {
		std = verifier.StandardVerifier()
	}
	return &VerifyWebhook{
		inner: laravelwebhooks.New(std),
	}
}

// WithMaxBodyBytes returns a copy of m with the inclusive body byte cap set to
// bytes. A zero cap permits only an empty body. A negative cap causes the
// middleware to fail closed with 500 Internal Server Error.
func (m *VerifyWebhook) WithMaxBodyBytes(bytes int64) *VerifyWebhook {
	if m == nil {
		return nil
	}
	if m.inner == nil {
		return &VerifyWebhook{inner: laravelwebhooks.New(nil).WithMaxBodyBytes(bytes)}
	}
	return &VerifyWebhook{inner: m.inner.WithMaxBodyBytes(bytes)}
}

// WithClock returns a copy of m that reads the current time from now instead of
// [time.Now]. Passing nil restores [time.Now].
func (m *VerifyWebhook) WithClock(now func() time.Time) *VerifyWebhook {
	if m == nil {
		return nil
	}
	if m.inner == nil {
		return &VerifyWebhook{inner: laravelwebhooks.New(nil).WithClock(now)}
	}
	return &VerifyWebhook{inner: m.inner.WithClock(now)}
}

// MaxBodyBytes returns the configured inclusive body byte cap.
func (m *VerifyWebhook) MaxBodyBytes() int64 {
	if m == nil || m.inner == nil {
		return 0
	}
	return m.inner.MaxBodyBytes()
}

// String formats m without exposing secret key material.
func (m VerifyWebhook) String() string {
	return fmt.Sprintf("VerifyWebhook{maxBodyBytes: %d, inner: %v}", m.MaxBodyBytes(), m.inner)
}

// GoString formats m for %#v without exposing secret key material.
func (m VerifyWebhook) GoString() string {
	return fmt.Sprintf("laravelpolar.VerifyWebhook{maxBodyBytes: %d, inner: %#v}", m.MaxBodyBytes(), m.inner)
}

// Format implements [fmt.Formatter] so every fmt verb on both VerifyWebhook
// values and *VerifyWebhook pointers omits secret key material.
func (m VerifyWebhook) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, m.GoString())
		return
	}
	_, _ = io.WriteString(f, m.String())
}

// LogValue implements [slog.LogValuer] so structured logs never record secret
// key material for either values or pointers.
func (m VerifyWebhook) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int64("max_body_bytes", m.MaxBodyBytes()),
		slog.Any("inner", m.inner),
	)
}

// Handle implements [web.Middleware].
func (m *VerifyWebhook) Handle(r *web.Request, next web.Next) *web.Response {
	if m == nil || m.inner == nil {
		return web.NoContent().WithStatus(http.StatusInternalServerError)
	}
	return m.inner.Handle(r, next)
}
