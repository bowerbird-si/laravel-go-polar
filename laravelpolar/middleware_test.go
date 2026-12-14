package laravelpolar_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-polar"
	"github.com/bowerbird-si/laravel-go-polar/laravelpolar"
	"github.com/bowerbird-si/laravel-go-webhooks"
)

const (
	testWebhookID   = "msg_example"
	testWebhookPath = "/webhooks/polar"
	testSecret      = "whsec_ZXhhbXBsZS1rZXk="
)

var testWebhookBody = []byte("{ \"type\":\"subscription.active\", \"data\":{\"id\":\"subscription-example\"} }\n")

func testConfig() *config.Config {
	cfg := config.Default()
	cfg.App.Env = config.Testing
	return cfg
}

func newTestReceiver(t *testing.T, fixedNow time.Time, maxBody int64) (*laravel.App, *polar.WebhookVerifier) {
	t.Helper()
	verifier, err := polar.NewWebhookVerifierFromStandardSecret(testSecret)
	if err != nil {
		t.Fatalf("NewWebhookVerifierFromStandardSecret: %v", err)
	}
	mw := laravelpolar.New(verifier).
		WithMaxBodyBytes(maxBody).
		WithClock(func() time.Time { return fixedNow })

	app, err := laravel.New(laravel.Options{
		Config: testConfig(),
		Routes: laravel.Routes{
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Post(testWebhookPath, func(r *web.Request) *web.Response {
					id, ok := laravelpolar.VerifiedID(r)
					if !ok || id != testWebhookID {
						t.Errorf("VerifiedID = (%q, %v), want (%q, true)", id, ok, testWebhookID)
					}
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("ReadAll: %v", err)
						return web.NoContent().WithStatus(http.StatusInternalServerError)
					}
					ev, err := polar.ParseWebhookEvent(body)
					if err != nil || ev.Type != "subscription.active" {
						t.Errorf("ParseWebhookEvent = (%v, %v), want subscription.active", ev, err)
					}
					return &web.Response{
						Status: http.StatusOK,
						Header: http.Header{},
						Body:   body,
					}
				}).Middleware(mw)
			},
		},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app, verifier
}

func signedRequest(t *testing.T, verifier *polar.WebhookVerifier, now int64, body, signedBytes []byte) *http.Request {
	t.Helper()
	sig, err := verifier.Sign(testWebhookID, now, signedBytes)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, testWebhookPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("webhook-id", testWebhookID)
	req.Header.Set("webhook-timestamp", strconv.FormatInt(now, 10))
	req.Header.Set("webhook-signature", sig)
	return req
}

func TestAuthenticatedRouteReceivesIDAndUnchangedBody(t *testing.T) {
	fixed := time.Unix(1_750_000_000, 0)
	app, verifier := newTestReceiver(t, fixed, int64(len(testWebhookBody)))

	// Mutating a StandardVerifier() snapshot must not affect the mounted middleware.
	snapshot := verifier.StandardVerifier()
	*snapshot = webhooks.Verifier{}

	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, signedRequest(t, verifier, fixed.Unix(), testWebhookBody, testWebhookBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !bytes.Equal(rec.Body.Bytes(), testWebhookBody) {
		t.Errorf("body = %q, want %q", rec.Body.Bytes(), testWebhookBody)
	}
}

func TestRouteRejectsTamperingDuplicateHeadersAndOversize(t *testing.T) {
	fixed := time.Unix(1_750_000_000, 0)
	app, verifier := newTestReceiver(t, fixed, int64(len(testWebhookBody)))

	tampered := signedRequest(t, verifier, fixed.Unix(), []byte("{}"), testWebhookBody)

	duplicate := signedRequest(t, verifier, fixed.Unix(), testWebhookBody, testWebhookBody)
	duplicate.Header.Add("webhook-id", testWebhookID)

	oversizedBody := bytes.Repeat([]byte(" "), len(testWebhookBody)+1)
	oversized := signedRequest(t, verifier, fixed.Unix(), oversizedBody, oversizedBody)

	cases := []struct {
		name   string
		req    *http.Request
		status int
	}{
		{"tampered", tampered, http.StatusUnauthorized},
		{"duplicate", duplicate, http.StatusUnauthorized},
		{"oversized", oversized, http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, tc.req)
		if rec.Code != tc.status {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.status)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("%s: non-empty error body %q", tc.name, rec.Body.String())
		}
	}
}

func TestMiddlewareFailsClosedOnMisconfigurationAndRedactsSecrets(t *testing.T) {
	verifier, err := polar.NewWebhookVerifierFromStandardSecret(testSecret)
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	mw := laravelpolar.New(verifier)
	if mw.MaxBodyBytes() != laravelpolar.DefaultMaxBodyBytes {
		t.Errorf("MaxBodyBytes = %d, want %d", mw.MaxBodyBytes(), laravelpolar.DefaultMaxBodyBytes)
	}

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("mw", "ptr", mw, "val", *mw)
	for _, out := range []string{
		fmt.Sprintf("%v %+v %#v %s", mw, mw, mw, mw),
		fmt.Sprintf("%v %+v %#v %s", *mw, *mw, *mw, *mw),
		buf.String(),
	} {
		if strings.Contains(out, testSecret) || strings.Contains(out, "example-key") {
			t.Errorf("middleware formatting leaked secret: %q", out)
		}
	}

	called := false
	next := func(*web.Request) *web.Response {
		called = true
		return web.NoContent()
	}

	var nilMW *laravelpolar.VerifyWebhook
	if resp := nilMW.Handle(nil, next); resp.Status != http.StatusInternalServerError {
		t.Errorf("nil middleware status = %d, want 500", resp.Status)
	}
	var zeroMW laravelpolar.VerifyWebhook
	if resp := zeroMW.Handle(nil, next); resp.Status != http.StatusInternalServerError {
		t.Errorf("zero middleware status = %d, want 500", resp.Status)
	}
	nilVerifierMW := laravelpolar.New(nil)
	if resp := nilVerifierMW.Handle(nil, next); resp.Status != http.StatusInternalServerError {
		t.Errorf("nil verifier middleware status = %d, want 500", resp.Status)
	}
	negCapMW := laravelpolar.New(verifier).WithMaxBodyBytes(-1)
	if resp := negCapMW.Handle(nil, next); resp.Status != http.StatusInternalServerError {
		t.Errorf("negative cap middleware status = %d, want 500", resp.Status)
	}
	if called {
		t.Errorf("downstream handler was called on misconfigured middleware")
	}
}

func TestCheckoutAndPortalRedirectToHTTPSWithoutCaching(t *testing.T) {
	target := "https://example.test/checkout?session=example"
	checkout := polar.NewCheckoutSession("checkout-example", "open", target)
	customer := polar.NewCustomerSession("session-example", "customer-example", "example-session-token", target)

	r1, err := laravelpolar.RedirectCheckout(checkout)
	if err != nil {
		t.Fatalf("RedirectCheckout: %v", err)
	}
	r2, err := laravelpolar.RedirectCustomerSession(customer)
	if err != nil {
		t.Fatalf("RedirectCustomerSession: %v", err)
	}
	for _, resp := range []*web.Response{r1, r2} {
		if resp.Status != http.StatusSeeOther {
			t.Errorf("Status = %d, want 303", resp.Status)
		}
		if got := resp.Header.Get("Location"); got != target {
			t.Errorf("Location = %q, want %q", got, target)
		}
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", got)
		}
	}

	// Verify headers survive end-to-end through laravel.App.
	app, err := laravel.New(laravel.Options{
		Config: testConfig(),
		Routes: laravel.Routes{
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Post("/portal", func(*web.Request) *web.Response {
					resp, err := laravelpolar.RedirectCustomerSession(customer)
					if err != nil {
						return web.NoContent().WithStatus(http.StatusBadGateway)
					}
					return resp
				})
			},
		},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	defer func() { _ = app.Close() }()

	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/portal", nil))
	if rec.Code != http.StatusSeeOther {
		t.Errorf("wire status = %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != target {
		t.Errorf("wire Location = %q, want %q", got, target)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("wire Cache-Control = %q, want no-store", got)
	}
}

func TestRedirectsRejectUnsafeURLsAndNilSessions(t *testing.T) {
	if _, err := laravelpolar.RedirectCheckout(nil); !errors.Is(err, polar.ErrInvalidURL) {
		t.Errorf("nil checkout err = %v, want ErrInvalidURL", err)
	}
	if _, err := laravelpolar.RedirectCustomerSession(nil); !errors.Is(err, polar.ErrInvalidURL) {
		t.Errorf("nil customer err = %v, want ErrInvalidURL", err)
	}

	for _, raw := range []string{
		"//example.test/",
		"http://example.test/",
		"javascript:alert(1)",
		"https:///example.test/",
		"https://user@example.test/",
		"https://example.test/\r\n",
	} {
		_, err := laravelpolar.RedirectCheckout(polar.NewCheckoutSession("c", "open", raw))
		var fieldErr *polar.FieldError
		if !errors.As(err, &fieldErr) || !errors.Is(err, polar.ErrInvalidURL) || fieldErr.Field != "url" {
			t.Errorf("checkout %q: err = %v, want FieldError{url}", raw, err)
		}
		_, err = laravelpolar.RedirectCustomerSession(polar.NewCustomerSession("s", "c", "t", raw))
		if !errors.As(err, &fieldErr) || !errors.Is(err, polar.ErrInvalidURL) || fieldErr.Field != "customer_portal_url" {
			t.Errorf("customer %q: err = %v, want FieldError{customer_portal_url}", raw, err)
		}
	}
}
