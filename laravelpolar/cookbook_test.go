package laravelpolar_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-polar"
	"github.com/bowerbird-si/laravel-go-polar/laravelpolar"
)

// TestCookbookRecipes compiles and verifies the recipes shown in docs/getting-started.md
// and docs/cookbook.md.
func TestCookbookRecipes(t *testing.T) {
	// Getting started: create checkout and customer portal sessions and redirect.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/checkouts/":
			_, _ = w.Write([]byte(`{"id":"checkout-1","url":"https://example.test/checkout","status":"open"}`))
		case "/v1/customer-sessions/":
			_, _ = w.Write([]byte(`{"id":"sess-1","token":"tok-1","customer_id":"cust-1","customer_portal_url":"https://example.test/portal"}`))
		}
	}))
	defer srv.Close()

	client, err := polar.NewSandboxClient(
		"example-token",
		polar.WithInsecureLoopbackBaseURL(srv.URL),
		polar.WithAPIVersion("2026-10"),
		polar.WithConnectTimeout(5*time.Second),
		polar.WithTimeout(15*time.Second),
		polar.WithMaxResponseBytes(256*1024),
	)
	if err != nil {
		t.Fatalf("NewSandboxClient: %v", err)
	}

	checkout, err := client.CreateCheckoutSession(
		context.Background(),
		polar.NewSingleProductCheckoutRequest("product-example").
			WithExternalCustomerID("user-123").
			WithSuccessURL("https://example.test/billing?checkout_id={CHECKOUT_ID}").
			WithReturnURL("https://example.test/account").
			WithMetadata("source", polar.MetadataString("web")),
	)
	if err != nil {
		t.Fatalf("CreateCheckoutSession: %v", err)
	}
	portal, err := client.CreateCustomerSession(
		context.Background(),
		polar.NewCustomerSessionRequestForExternalCustomerID("user-123").
			WithReturnURL("https://example.test/account"),
	)
	if err != nil {
		t.Fatalf("CreateCustomerSession: %v", err)
	}
	if resp, err := laravelpolar.RedirectCheckout(checkout); err != nil || resp.Status != http.StatusSeeOther {
		t.Fatalf("RedirectCheckout = (%v, %v)", resp, err)
	}
	if resp, err := laravelpolar.RedirectCustomerSession(portal); err != nil || resp.Status != http.StatusSeeOther {
		t.Fatalf("RedirectCustomerSession = (%v, %v)", resp, err)
	}

	// Cookbook: tier mapping, raw delivery verification, legacy secret selection, fixed clock.
	buildVerifier := func(secret string, usesStandardWebhooks bool) (*polar.WebhookVerifier, error) {
		if usesStandardWebhooks {
			return polar.NewWebhookVerifierFromStandardSecret(secret)
		}
		return polar.NewWebhookVerifierFromLegacyUTF8Secret(secret)
	}

	verifier, err := buildVerifier("whsec_ZXhhbXBsZS1rZXk=", true)
	if err != nil {
		t.Fatalf("standard verifier: %v", err)
	}
	if _, err := buildVerifier("polar_whs_example", false); err != nil {
		t.Fatalf("legacy verifier: %v", err)
	}

	body := []byte(`{"type":"subscription.active","data":{"id":"sub-1","product_id":"prod_team_monthly","metadata":{"account_id":"acct-1"}}}`)
	var now int64 = 1_750_000_000
	sig, err := verifier.Sign("msg_cookbook", now, body)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	event, err := verifier.VerifyAndParse("msg_cookbook", strconv.FormatInt(now, 10), sig, body, now)
	if err != nil {
		t.Fatalf("VerifyAndParse: %v", err)
	}

	tiers := polar.NewProductTierMap().
		MapProduct("prod_basic_monthly", "basic").
		MapProduct("prod_team_monthly", "team").
		WithDefaultTier("basic").
		WithInactiveTier("free").
		WithMetadataCustomerKeys("account_id", "user_id")
	sync, err := tiers.NormalizeSubscription(event)
	if err != nil {
		t.Fatalf("NormalizeSubscription: %v", err)
	}
	if sync.Status != polar.StatusActive || sync.Tier == nil || *sync.Tier != "team" {
		t.Fatalf("sync = (%q, %v), want (active, team)", sync.Status, sync.Tier)
	}
	if sync.ExternalCustomerID == nil || *sync.ExternalCustomerID != "acct-1" {
		t.Fatalf("ExternalCustomerID = %v, want acct-1", sync.ExternalCustomerID)
	}

	fixed := time.Unix(now, 0)
	mw := laravelpolar.New(verifier).
		WithMaxBodyBytes(64 * 1024).
		WithClock(func() time.Time { return fixed })
	if mw.MaxBodyBytes() != 64*1024 {
		t.Fatalf("MaxBodyBytes = %d, want 65536", mw.MaxBodyBytes())
	}
}
