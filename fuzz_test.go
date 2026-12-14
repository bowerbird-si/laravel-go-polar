package polar_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-polar"
)

func FuzzVerifyAndParse(f *testing.F) {
	verifier, err := polar.NewWebhookVerifierFromStandardSecret("whsec_ZXhhbXBsZS1rZXk=")
	if err != nil {
		f.Fatalf("NewWebhookVerifierFromStandardSecret: %v", err)
	}
	legacy, err := polar.NewWebhookVerifierFromLegacyUTF8Secret("polar_whs_example")
	if err != nil {
		f.Fatalf("NewWebhookVerifierFromLegacyUTF8Secret: %v", err)
	}

	const now int64 = 1_750_000_000
	f.Add("msg_example", "1750000000", "v1,Fw/EMEsZmshWSz/FxS2sbk19MHmhFNWEWymjarGxp30=", []byte(`{"type":"subscription.active","data":{"id":"subscription-example"}}`))
	f.Add("msg_example", "+1750000000", "v1,invalid", []byte(`{}`))
	f.Add("msg_example", "1750000000", "v1,invalid", []byte(`{"type":123,"data":{}}`))
	f.Add("msg_example", "1750000000", "v1,invalid", []byte(`{"type":"subscription.updated","data":{"id":"subscription-example"}}`))
	f.Add("msg_example", "1750000000", "v1,invalid", []byte(`{"type":"subscription.updated","data":`))
	f.Add("msg_example", "1750000000", "v1,invalid", []byte(`{"type":"example.future","timestamp":"2026-01-01T00:00:00Z","data":[null,42,false]}`))

	f.Fuzz(func(t *testing.T, id, timestamp, signatures string, body []byte) {
		_, err := verifier.VerifyAndParse(id, timestamp, signatures, body, now)
		if err != nil && !errors.Is(err, polar.ErrWebhook) && !errors.Is(err, polar.ErrInvalidJSON) {
			t.Fatalf("unexpected standard VerifyAndParse error: %v", err)
		}
		_, err = legacy.VerifyAndParse(id, timestamp, signatures, body, now)
		if err != nil && !errors.Is(err, polar.ErrWebhook) && !errors.Is(err, polar.ErrInvalidJSON) {
			t.Fatalf("unexpected legacy VerifyAndParse error: %v", err)
		}

		// Whenever id is valid, test a signed delivery round-trip.
		sig, signErr := verifier.Sign(id, now, body)
		if signErr != nil {
			return
		}
		ev, verifyErr := verifier.VerifyAndParse(id, "1750000000", sig, body, now)
		if verifyErr != nil && !errors.Is(verifyErr, polar.ErrInvalidJSON) {
			t.Fatalf("signed round-trip unexpected error: %v", verifyErr)
		}
		if verifyErr == nil && ev == nil {
			t.Fatalf("nil event with nil error")
		}
	})
}

func FuzzNormalizeSubscription(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{"type":"subscription.active","data":{"id":"subscription-example","status":"unpaid","product_id":"product-example","customer":{"external_id":"customer-example"}}}`),
		[]byte(`{"type":"checkout.created","data":{"id":"checkout-example"}}`),
		[]byte(`{"type":"subscription.updated","data":{"id":"subscription-example","customer":42}}`),
		[]byte(`{"type":"subscription.updated","data":{"id":"subscription-example","metadata":{"user_id":1,"userId":"customer-example"}}}`),
		[]byte(`{"type":"subscription.revoked","data":{"id":"subscription-example","status":"active","customer_id":"customer-example"}}`),
		[]byte(`{"type":"subscription.updated","data":{"id":"subscription-example","status":"future","metadata":null}}`),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	tiers := polar.NewProductTierMap().
		MapProduct("product-example", "tier-example").
		WithDefaultTier("tier-default").
		WithInactiveTier("tier-inactive")

	f.Fuzz(func(t *testing.T, body []byte) {
		ev, err := polar.ParseWebhookEvent(body)
		if err != nil {
			if !errors.Is(err, polar.ErrInvalidJSON) {
				t.Fatalf("unexpected ParseWebhookEvent error: %v", err)
			}
			return
		}
		sync, err := tiers.NormalizeSubscription(ev)
		if err != nil {
			if !errors.Is(err, polar.ErrUnexpectedEventType) && !errors.Is(err, polar.ErrInvalidJSON) {
				t.Fatalf("unexpected NormalizeSubscription error: %v", err)
			}
			return
		}
		if sync.Status.IsInactive() {
			if sync.Tier == nil || *sync.Tier != "tier-inactive" {
				t.Fatalf("inactive status %q got tier %v, want tier-inactive", sync.Status, sync.Tier)
			}
		}
	})
}

func FuzzAPIResponses(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{"id":"checkout-example","status":"confirmed","url":"https://example.test/checkout","customer_id":"customer-example","client_secret":"example-secret","amount":2000,"currency":"usd","expires_at":"2026-01-01T00:00:00Z"}`),
		[]byte(`{"id":"checkout-example","status":"open","url":"https://example.test/checkout","amount":9223372036854775808}`),
		[]byte("{\"id\":\"\xff\"}"),
		[]byte(`{"id":"session-example","customer_id":"customer-example","token":null,"customer_portal_url":[]}`),
		[]byte(`{"id":"checkout-example","status":"open","url":"https://example.test/checkout"}`),
		[]byte(`{"id":"session-example","customer_id":"customer-example","token":"example-token","customer_portal_url":"https://example.test/portal"}`),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, body []byte) {
		var checkout polar.CheckoutSession
		if err := json.Unmarshal(body, &checkout); err == nil {
			if u, rerr := checkout.RedirectURL(); rerr == nil {
				if !strings.HasPrefix(u, "https://") {
					t.Fatalf("accepted non-https checkout redirect URL %q", u)
				}
			}
		}
		var customer polar.CustomerSession
		if err := json.Unmarshal(body, &customer); err == nil {
			if u, rerr := customer.RedirectURL(); rerr == nil {
				if !strings.HasPrefix(u, "https://") {
					t.Fatalf("accepted non-https customer redirect URL %q", u)
				}
			}
		}
	})
}

func FuzzMetadataValue(f *testing.F) {
	seeds := [][]byte{
		[]byte(`"example"`),
		[]byte(`true`),
		[]byte(`false`),
		[]byte(`0`),
		[]byte(`-9223372036854775808`),
		[]byte(`9223372036854775807`),
		[]byte(`9223372036854775808`),
		[]byte(`12.5`),
		[]byte(`null`),
		[]byte(`[]`),
		[]byte(`{}`),
		[]byte(`"\uD800"`),
		[]byte(`"\uD83D\uDE00"`),
		[]byte("\"\xff\""),
		[]byte(`"ok" trailing`),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		var mv polar.MetadataValue
		err := mv.UnmarshalJSON(raw)
		if err != nil {
			if !errors.Is(err, polar.ErrInvalidJSON) {
				t.Fatalf("unexpected MetadataValue.UnmarshalJSON error %v", err)
			}
			var viaJSON polar.MetadataValue
			if jsonErr := json.Unmarshal(raw, &viaJSON); jsonErr == nil {
				t.Fatalf("json.Unmarshal accepted %q rejected by UnmarshalJSON", raw)
			}
			return
		}
		if !mv.Valid() {
			t.Fatalf("accepted MetadataValue is not Valid() for %q", raw)
		}
		encoded, err := json.Marshal(mv)
		if err != nil {
			t.Fatalf("Marshal valid MetadataValue failed: %v", err)
		}
		var roundTrip polar.MetadataValue
		if err := json.Unmarshal(encoded, &roundTrip); err != nil {
			t.Fatalf("round-trip Unmarshal(%s) failed: %v", encoded, err)
		}
		if roundTrip != mv {
			t.Fatalf("round-trip mismatch: got %+v, want %+v", roundTrip, mv)
		}
	})
}
