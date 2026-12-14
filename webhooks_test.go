package polar_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/bowerbird-si/laravel-go-polar"
	"github.com/bowerbird-si/laravel-go-webhooks"
)

const (
	testSecret = "whsec_ZXhhbXBsZS1rZXk="
	testLegacy = "polar_whs_example"
	testBody   = `{"type":"subscription.updated","data":{"id":"subscription-example"}}`
	testID     = "msg_example"
	testNow    = int64(1_750_000_000)
	testStamp  = "1750000000"
)

func mustEvent(t *testing.T, eventType string, data any) *polar.WebhookEvent {
	t.Helper()
	b, err := json.Marshal(map[string]any{"type": eventType, "data": data})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	ev, err := polar.ParseWebhookEvent(b)
	if err != nil {
		t.Fatalf("ParseWebhookEvent: %v", err)
	}
	return ev
}

func TestVerifiesStandardSecretAndPreservesEnvelope(t *testing.T) {
	verifier, err := polar.NewWebhookVerifierFromStandardSecret(testSecret)
	if err != nil {
		t.Fatalf("NewWebhookVerifierFromStandardSecret: %v", err)
	}
	// Golden HMAC-SHA256 vector shared with laravel-rust-polar.
	const wantSig = "v1,m6eKhHZfzSnNkUULElbWVpr2PJRfwrii9Fwd5PxYp0M="
	sig, err := verifier.Sign(testID, testNow, []byte(testBody))
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if sig != wantSig {
		t.Fatalf("Sign = %q, want %q", sig, wantSig)
	}
	parsed, err := verifier.VerifyAndParse(testID, testStamp, wantSig, []byte(testBody), testNow)
	if err != nil {
		t.Fatalf("VerifyAndParse: %v", err)
	}
	if parsed.Type != "subscription.updated" {
		t.Errorf("Type = %q, want subscription.updated", parsed.Type)
	}
	if parsed.Timestamp != nil {
		t.Errorf("Timestamp = %v, want nil", parsed.Timestamp)
	}
	sub, err := parsed.AsSubscription()
	if err != nil {
		t.Fatalf("AsSubscription: %v", err)
	}
	if sub.ID != "subscription-example" {
		t.Errorf("ID = %q, want subscription-example", sub.ID)
	}
}

func TestVerifiesExplicitLegacyKeyAndExposesStandardVerifier(t *testing.T) {
	verifier, err := polar.NewWebhookVerifierFromLegacyUTF8Secret(testLegacy)
	if err != nil {
		t.Fatalf("NewWebhookVerifierFromLegacyUTF8Secret: %v", err)
	}
	// Golden HMAC-SHA256 vector shared with laravel-rust-polar.
	const wantSig = "v1,s/2KNptGPL/lauOMNbWekCD1S6r3VDrluNgBJlzy9/0="
	sig, err := verifier.StandardVerifier().Sign(testID, testNow, []byte(testBody))
	if err != nil {
		t.Fatalf("StandardVerifier().Sign: %v", err)
	}
	if sig != wantSig {
		t.Fatalf("sig = %q, want %q", sig, wantSig)
	}
	if err := verifier.Verify(testID, testStamp, wantSig, []byte(testBody), testNow); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if err := verifier.StandardVerifier().Verify(testID, testStamp, wantSig, []byte(testBody), testNow); err != nil {
		t.Fatalf("StandardVerifier().Verify: %v", err)
	}

	// Mutating the returned copy must not affect verifier.
	snapshot := verifier.StandardVerifier()
	*snapshot = webhooks.Verifier{}
	if err := verifier.Verify(testID, testStamp, wantSig, []byte(testBody), testNow); err != nil {
		t.Fatalf("mutating StandardVerifier() copy broke verifier: %v", err)
	}
}

func TestRequiresStrictStandardEncodingAndRedactsSecrets(t *testing.T) {
	for _, invalid := range []string{testLegacy, "", "whsec_", "whsec_!", "whsec_ZQ", "whsec_ZQ==\n"} {
		_, err := polar.NewWebhookVerifierFromStandardSecret(invalid)
		if !errors.Is(err, polar.ErrWebhook) || !errors.Is(err, webhooks.ErrInvalidSecret) {
			t.Errorf("secret %q: err = %v, want ErrWebhook + ErrInvalidSecret", invalid, err)
		}
	}
	if _, err := polar.NewWebhookVerifierFromLegacyUTF8Secret(""); !errors.Is(err, polar.ErrWebhook) {
		t.Errorf("empty legacy secret err = %v, want ErrWebhook", err)
	}
	if _, err := polar.NewWebhookVerifierFromLegacyUTF8Secret("\xff"); !errors.Is(err, polar.ErrWebhook) {
		t.Errorf("invalid UTF-8 legacy secret err = %v, want ErrWebhook", err)
	}

	legacy, err := polar.NewWebhookVerifierFromLegacyUTF8Secret(testLegacy)
	if err != nil {
		t.Fatalf("legacy: %v", err)
	}
	standard, err := polar.NewWebhookVerifierFromStandardSecret(testSecret)
	if err != nil {
		t.Fatalf("standard: %v", err)
	}
	assertRedacted(t, "legacy verifier pointer", legacy, testLegacy)
	assertRedacted(t, "legacy verifier value", *legacy, testLegacy)
	assertRedacted(t, "legacy verifier nested unexported", struct{ inner polar.WebhookVerifier }{inner: *legacy}, testLegacy)
	assertRedacted(t, "standard verifier pointer", standard, testSecret, "example-key")
	assertRedacted(t, "standard verifier value", *standard, testSecret, "example-key")
	assertRedacted(t, "standard verifier nested unexported", struct{ inner polar.WebhookVerifier }{inner: *standard}, testSecret, "example-key")
}

func TestVerifiesBeforeParsingEvenWhenJSONIsInvalid(t *testing.T) {
	verifier, err := polar.NewWebhookVerifierFromStandardSecret(testSecret)
	if err != nil {
		t.Fatalf("NewWebhookVerifierFromStandardSecret: %v", err)
	}
	invalidJSON := []byte("{")
	sig, err := verifier.Sign(testID, testNow, invalidJSON)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if _, err := verifier.VerifyAndParse(testID, testStamp, sig, invalidJSON, testNow); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("valid sig + invalid JSON = %v, want ErrInvalidJSON", err)
	}
	if _, err := verifier.VerifyAndParse(testID, testStamp, "v1,invalid", invalidJSON, testNow); !errors.Is(err, polar.ErrWebhook) {
		t.Errorf("invalid sig + invalid JSON = %v, want ErrWebhook", err)
	}
	if _, err := verifier.VerifyAndParse(testID, testStamp, sig, []byte(testBody), testNow); !errors.Is(err, polar.ErrWebhook) {
		t.Errorf("mismatched body = %v, want ErrWebhook", err)
	}
}

func TestVerifiesSignedFieldsAndInclusiveClockBoundaries(t *testing.T) {
	base, err := polar.NewWebhookVerifierFromStandardSecret(testSecret)
	if err != nil {
		t.Fatalf("NewWebhookVerifierFromStandardSecret: %v", err)
	}
	verifier := base.WithToleranceSecs(5)
	sig, err := verifier.Sign(testID, testNow, []byte(testBody))
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	signatures := "v2,ignored v1,invalid " + sig
	for _, clock := range []int64{testNow - 5, testNow, testNow + 5} {
		if err := verifier.Verify(testID, testStamp, signatures, []byte(testBody), clock); err != nil {
			t.Errorf("clock %d rejected: %v", clock, err)
		}
	}
	for _, clock := range []int64{testNow - 6, testNow + 6} {
		if err := verifier.Verify(testID, testStamp, sig, []byte(testBody), clock); !errors.Is(err, webhooks.ErrTimestampOutOfTolerance) {
			t.Errorf("clock %d = %v, want ErrTimestampOutOfTolerance", clock, err)
		}
	}
	if err := verifier.Verify("msg_other", testStamp, sig, []byte(testBody), testNow); !errors.Is(err, webhooks.ErrSignatureMismatch) {
		t.Errorf("wrong ID = %v, want ErrSignatureMismatch", err)
	}
	if err := verifier.Verify(testID, "+1750000000", sig, []byte(testBody), testNow); !errors.Is(err, webhooks.ErrInvalidTimestamp) {
		t.Errorf("+timestamp = %v, want ErrInvalidTimestamp", err)
	}
	if err := verifier.Verify(testID, "01750000000", sig, []byte(testBody), testNow); !errors.Is(err, webhooks.ErrSignatureMismatch) {
		t.Errorf("leading zero timestamp = %v, want ErrSignatureMismatch", err)
	}
}

func TestPreservesUnknownEventsAndRejectsInvalidTypedData(t *testing.T) {
	ev, err := polar.ParseWebhookEvent([]byte(`{"type":"future.event","timestamp":"2026-01-01T00:00:00Z","data":{"example":true}}`))
	if err != nil {
		t.Fatalf("ParseWebhookEvent: %v", err)
	}
	if ev.Timestamp == nil || *ev.Timestamp != "2026-01-01T00:00:00Z" {
		t.Errorf("Timestamp = %v, want 2026-01-01T00:00:00Z", ev.Timestamp)
	}
	var payload map[string]any
	if err := json.Unmarshal(ev.Data, &payload); err != nil || payload["example"] != true {
		t.Errorf("Data = %s, err = %v", ev.Data, err)
	}
	if ev.IsSubscriptionEvent() {
		t.Errorf("IsSubscriptionEvent() = true, want false")
	}
	if _, err := ev.AsSubscription(); !errors.Is(err, polar.ErrUnexpectedEventType) {
		t.Errorf("AsSubscription = %v, want ErrUnexpectedEventType", err)
	}

	for _, body := range [][]byte{
		[]byte(`{}`),
		[]byte(`{"type":"subscription.updated"}`),
		[]byte(`{"TYPE":"subscription.updated","DATA":{}}`),
		[]byte(`{"type":"subscription.updated","data":{}}{}`),
	} {
		if _, err := polar.ParseWebhookEvent(body); !errors.Is(err, polar.ErrInvalidJSON) {
			t.Errorf("ParseWebhookEvent(%s) = %v, want ErrInvalidJSON", body, err)
		}
	}

	invalid := mustEvent(t, "subscription.updated", map[string]any{"id": 3})
	if _, err := invalid.AsSubscription(); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("invalid id type = %v, want ErrInvalidJSON", err)
	}
}

func TestNormalizesLifecycleOverridesAndProductTier(t *testing.T) {
	m := polar.NewProductTierMap().
		MapProduct("product-example", "tier-other").
		MapProduct("product-example", "tier-example").
		WithInactiveTier("tier-inactive").
		WithDefaultTier("tier-fallback")

	cases := []struct {
		eventType string
		status    polar.SubscriptionStatus
		tier      string
	}{
		{"subscription.active", polar.StatusActive, "tier-example"},
		{"subscription.canceled", polar.StatusCanceled, "tier-example"},
		{"subscription.revoked", polar.StatusRevoked, "tier-inactive"},
		{"subscription.updated", polar.StatusUnpaid, "tier-inactive"},
	}

	for _, tc := range cases {
		ev := mustEvent(t, tc.eventType, map[string]any{
			"id":                   "subscription-example",
			"status":               "unpaid",
			"product_id":           "product-example",
			"current_period_end":   "2026-01-01T00:00:00Z",
			"cancel_at_period_end": true,
		})
		sync, err := m.NormalizeSubscription(ev)
		if err != nil {
			t.Fatalf("%s: NormalizeSubscription: %v", tc.eventType, err)
		}
		if sync.ExternalID != "subscription-example" {
			t.Errorf("%s: ExternalID = %q", tc.eventType, sync.ExternalID)
		}
		if sync.ProductID == nil || *sync.ProductID != "product-example" {
			t.Errorf("%s: ProductID = %v", tc.eventType, sync.ProductID)
		}
		if sync.Status != tc.status {
			t.Errorf("%s: Status = %q, want %q", tc.eventType, sync.Status, tc.status)
		}
		if sync.Tier == nil || *sync.Tier != tc.tier {
			t.Errorf("%s: Tier = %v, want %q", tc.eventType, sync.Tier, tc.tier)
		}
		if sync.CurrentPeriodEnd == nil || *sync.CurrentPeriodEnd != "2026-01-01T00:00:00Z" {
			t.Errorf("%s: CurrentPeriodEnd = %v", tc.eventType, sync.CurrentPeriodEnd)
		}
		if !sync.CancelAtPeriodEnd {
			t.Errorf("%s: CancelAtPeriodEnd = false, want true", tc.eventType)
		}
	}
}

func TestUsesTierFallbackOnlyForNonInactiveStates(t *testing.T) {
	m := polar.NewProductTierMap().WithDefaultTier("tier-fallback")
	missing := mustEvent(t, "subscription.updated", map[string]any{"id": "subscription-example"})
	sync, err := m.NormalizeSubscription(missing)
	if err != nil {
		t.Fatalf("NormalizeSubscription: %v", err)
	}
	if sync.Status != polar.SubscriptionStatus("") {
		t.Errorf("Status = %q, want empty", sync.Status)
	}
	if sync.Tier == nil || *sync.Tier != "tier-fallback" {
		t.Errorf("Tier = %v, want tier-fallback", sync.Tier)
	}
	if sync.CancelAtPeriodEnd {
		t.Errorf("CancelAtPeriodEnd = true, want false")
	}

	inactive := mustEvent(t, "subscription.revoked", map[string]any{"id": "subscription-example"})
	revokedSync, err := m.NormalizeSubscription(inactive)
	if err != nil {
		t.Fatalf("NormalizeSubscription revoked: %v", err)
	}
	if revokedSync.Tier != nil {
		t.Errorf("revoked Tier = %v, want nil", revokedSync.Tier)
	}
	if _, ok := m.TierForProduct("product-example"); ok {
		t.Errorf("TierForProduct found unmapped product")
	}
}

func TestResolvesIDsInOrderAndSkipsEmptyOrNonStringMetadata(t *testing.T) {
	m := polar.NewProductTierMap()
	payload := map[string]any{
		"id":                   "subscription-example",
		"customer_id":          "customer-top",
		"external_customer_id": "external-top",
		"customer": map[string]any{
			"id":          "customer-nested",
			"external_id": "external-nested",
		},
		"metadata": map[string]any{
			"user_id":          5,
			"userId":           "external-metadata",
			"example_customer": "custom",
		},
	}

	sync, err := m.NormalizeSubscription(mustEvent(t, "subscription.updated", payload))
	if err != nil {
		t.Fatalf("NormalizeSubscription 1: %v", err)
	}
	if sync.CustomerID == nil || *sync.CustomerID != "customer-top" {
		t.Errorf("CustomerID = %v, want customer-top", sync.CustomerID)
	}
	if sync.ExternalCustomerID == nil || *sync.ExternalCustomerID != "external-nested" {
		t.Errorf("ExternalCustomerID = %v, want external-nested", sync.ExternalCustomerID)
	}

	payload["customer"].(map[string]any)["external_id"] = nil
	payload["customer_id"] = nil
	sync, err = m.NormalizeSubscription(mustEvent(t, "subscription.updated", payload))
	if err != nil {
		t.Fatalf("NormalizeSubscription 2: %v", err)
	}
	if sync.CustomerID == nil || *sync.CustomerID != "customer-nested" {
		t.Errorf("CustomerID = %v, want customer-nested", sync.CustomerID)
	}
	if sync.ExternalCustomerID == nil || *sync.ExternalCustomerID != "external-top" {
		t.Errorf("ExternalCustomerID = %v, want external-top", sync.ExternalCustomerID)
	}

	payload["external_customer_id"] = nil
	for _, ignored := range []any{false, "", 5, nil} {
		payload["metadata"].(map[string]any)["user_id"] = ignored
		sync, err = m.NormalizeSubscription(mustEvent(t, "subscription.updated", payload))
		if err != nil {
			t.Fatalf("NormalizeSubscription ignored=%v: %v", ignored, err)
		}
		if sync.ExternalCustomerID == nil || *sync.ExternalCustomerID != "external-metadata" {
			t.Errorf("ignored=%v: ExternalCustomerID = %v, want external-metadata", ignored, sync.ExternalCustomerID)
		}
	}

	custom := m.WithMetadataCustomerKeys("example_customer")
	sync, err = custom.NormalizeSubscription(mustEvent(t, "subscription.updated", payload))
	if err != nil {
		t.Fatalf("NormalizeSubscription custom: %v", err)
	}
	if sync.ExternalCustomerID == nil || *sync.ExternalCustomerID != "custom" {
		t.Errorf("ExternalCustomerID = %v, want custom", sync.ExternalCustomerID)
	}
}

func TestPausedAndResumedSubscriptionsSwitchTiers(t *testing.T) {
	m := polar.NewProductTierMap().
		MapProduct("product-example", "tier-paid").
		WithInactiveTier("tier-inactive")

	paused := mustEvent(t, "subscription.paused", map[string]any{
		"id":         "subscription-example",
		"status":     "active",
		"product_id": "product-example",
	})
	pausedSync, err := m.NormalizeSubscription(paused)
	if err != nil {
		t.Fatalf("paused: %v", err)
	}
	if pausedSync.Status != polar.StatusPaused || pausedSync.Tier == nil || *pausedSync.Tier != "tier-inactive" {
		t.Errorf("paused = (%q, %v), want (paused, tier-inactive)", pausedSync.Status, pausedSync.Tier)
	}

	noInactive := polar.NewProductTierMap().MapProduct("product-example", "tier-paid")
	if sync, err := noInactive.NormalizeSubscription(paused); err != nil || sync.Tier != nil {
		t.Errorf("paused without inactive tier = (%v, %v), want (nil, nil)", sync, err)
	}

	resumed := mustEvent(t, "subscription.resumed", map[string]any{
		"id":         "subscription-example",
		"status":     "active",
		"product_id": "product-example",
	})
	resumedSync, err := m.NormalizeSubscription(resumed)
	if err != nil {
		t.Fatalf("resumed: %v", err)
	}
	if resumedSync.Status != polar.StatusActive || resumedSync.Tier == nil || *resumedSync.Tier != "tier-paid" {
		t.Errorf("resumed = (%q, %v), want (active, tier-paid)", resumedSync.Status, resumedSync.Tier)
	}

	resumedStale := mustEvent(t, "subscription.resumed", map[string]any{
		"id":         "subscription-example",
		"status":     "paused",
		"product_id": "product-example",
	})
	resumedStaleSync, err := m.NormalizeSubscription(resumedStale)
	if err != nil {
		t.Fatalf("resumed stale: %v", err)
	}
	if resumedStaleSync.Status != polar.StatusActive || resumedStaleSync.Tier == nil || *resumedStaleSync.Tier != "tier-paid" {
		t.Errorf("resumed stale = (%q, %v), want (active, tier-paid)", resumedStaleSync.Status, resumedStaleSync.Tier)
	}

	resumedTrialing := mustEvent(t, "subscription.resumed", map[string]any{
		"id":         "subscription-example",
		"status":     "trialing",
		"product_id": "product-example",
	})
	resumedTrialingSync, err := m.NormalizeSubscription(resumedTrialing)
	if err != nil {
		t.Fatalf("resumed trialing: %v", err)
	}
	if resumedTrialingSync.Status != polar.StatusTrialing || resumedTrialingSync.Tier == nil || *resumedTrialingSync.Tier != "tier-paid" {
		t.Errorf("resumed trialing = (%q, %v), want (trialing, tier-paid)", resumedTrialingSync.Status, resumedTrialingSync.Tier)
	}
}

func TestRoundTripsKnownAndFutureStatusStrings(t *testing.T) {
	m := polar.NewProductTierMap()
	cases := []struct {
		raw      string
		inactive bool
	}{
		{"incomplete", false},
		{"incomplete_expired", true},
		{"trialing", false},
		{"active", false},
		{"past_due", false},
		{"canceled", false},
		{"unpaid", true},
		{"paused", true},
		{"revoked", true},
		{"future_status", false},
	}
	for _, tc := range cases {
		ev := mustEvent(t, "subscription.updated", map[string]any{
			"id":     "subscription-example",
			"status": tc.raw,
		})
		sync, err := m.NormalizeSubscription(ev)
		if err != nil {
			t.Fatalf("%s: %v", tc.raw, err)
		}
		if sync.Status.String() != tc.raw {
			t.Errorf("Status.String() = %q, want %q", sync.Status.String(), tc.raw)
		}
		if sync.Status.IsInactive() != tc.inactive {
			t.Errorf("Status(%q).IsInactive() = %v, want %v", tc.raw, sync.Status.IsInactive(), tc.inactive)
		}
	}
}

func TestRustGoldenCorpusCompatibility(t *testing.T) {
	// Golden signed delivery vector from laravel-rust-polar fuzz corpus.
	verifier, err := polar.NewWebhookVerifierFromStandardSecret(testSecret)
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	const goldenSig = "v1,Fw/EMEsZmshWSz/FxS2sbk19MHmhFNWEWymjarGxp30="
	goldenBody := []byte(`{"type":"subscription.active","data":{"id":"subscription-example"}}`)
	ev, err := verifier.VerifyAndParse(testID, testStamp, goldenSig, goldenBody, testNow)
	if err != nil {
		t.Fatalf("golden signed delivery failed: %v", err)
	}
	if ev.Type != "subscription.active" {
		t.Errorf("Type = %q, want subscription.active", ev.Type)
	}

	// Rejects invalid UTF-8 and int64 overflow just like serde_json.
	var checkout polar.CheckoutSession
	if err := json.Unmarshal([]byte(`{"id":"checkout-example","status":"open","url":"https://example.test/checkout","amount":9223372036854775808}`), &checkout); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("int64 overflow err = %v, want ErrInvalidJSON", err)
	}
	if err := json.Unmarshal([]byte("{\"id\":\"\xff\",\"status\":\"open\",\"url\":\"https://example.test/checkout\"}"), &checkout); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("invalid UTF-8 err = %v, want ErrInvalidJSON", err)
	}
	var portal polar.CustomerSession
	if err := json.Unmarshal([]byte(`{"id":"session-example","customer_id":"customer-example","token":null,"customer_portal_url":[]}`), &portal); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("malformed portal err = %v, want ErrInvalidJSON", err)
	}
	if ev, err := polar.ParseWebhookEvent([]byte(`{"type":"subscription.updated","data":{"id":"subscription-example","customer":42}}`)); err != nil {
		t.Fatalf("envelope parse: %v", err)
	} else if _, err := ev.AsSubscription(); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("invalid customer type err = %v, want ErrInvalidJSON", err)
	}
	if _, err := polar.ParseWebhookEvent([]byte(`{"type":"example.future","timestamp":"2026-01-01T00:00:00Z","data":[null,42,false]}`)); err != nil {
		t.Errorf("unknown event with array data failed: %v", err)
	}

	// Duplicate JSON members (literal and Unicode-escaped) are rejected
	// recursively across envelopes, nested data, metadata, and objects in arrays.
	duplicateInputs := [][]byte{
		[]byte(`{"type":"checkout.created","type":"subscription.active","data":{"id":"sub-1"}}`),
		[]byte(`{"\u0074ype":"checkout.created","type":"subscription.active","data":{"id":"sub-1"}}`),
		[]byte(`{"type":"subscription.active","data":{"id":"sub-1"},"data":{"id":"sub-2"}}`),
		[]byte(`{"type":"checkout.created","data":{"id":"c-1","id":"c-2"}}`),
		[]byte(`{"type":"subscription.updated","data":{"id":"sub-1","metadata":{"user_id":"u1","\u0075ser_id":"u2"}}}`),
		[]byte(`{"type":"checkout.created","data":{"items":[{"id":"1","id":"2"}]}}`),
		[]byte(`{"type":"checkout.created","data":{"items":[{"nested":{"\u0061":1,"a":2}}]}}`),
	}
	for _, raw := range duplicateInputs {
		if _, err := polar.ParseWebhookEvent(raw); !errors.Is(err, polar.ErrInvalidJSON) {
			t.Errorf("duplicate envelope %s err = %v, want ErrInvalidJSON", raw, err)
		}
	}
	dupSub := &polar.WebhookEvent{
		Type: "subscription.active",
		Data: json.RawMessage(`{"id":"sub-1","id":"sub-2"}`),
	}
	if _, err := dupSub.AsSubscription(); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("duplicate subscription field err = %v, want ErrInvalidJSON", err)
	}
	if err := json.Unmarshal([]byte(`{"id":"c","id":"c2","status":"open","url":"https://example.test/c"}`), &checkout); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("duplicate checkout field err = %v, want ErrInvalidJSON", err)
	}
	if err := json.Unmarshal([]byte(`{"id":"s","token":"t","token":"t2","customer_id":"c","customer_portal_url":"https://example.test/p"}`), &portal); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("duplicate portal field err = %v, want ErrInvalidJSON", err)
	}

	// Non-JSON Unicode whitespace and unpaired UTF-16 surrogates are rejected.
	if _, err := polar.ParseWebhookEvent([]byte("\u00a0" + `{"type":"checkout.created","data":{}}`)); !errors.Is(err, polar.ErrInvalidJSON) {
		t.Errorf("NBSP leading whitespace err = %v, want ErrInvalidJSON", err)
	}
	for _, raw := range []string{
		`{"type":"checkout.created","data":{"id":"\uD800"}}`,
		`{"type":"checkout.created","data":{"id":"\uDC00"}}`,
		`{"type":"checkout.created","data":{"id":"\uD83D\u0041"}}`,
	} {
		if _, err := polar.ParseWebhookEvent([]byte(raw)); !errors.Is(err, polar.ErrInvalidJSON) {
			t.Errorf("unpaired surrogate %s err = %v, want ErrInvalidJSON", raw, err)
		}
	}
	// Valid surrogate pairs and literal escaped backslashes remain accepted.
	for _, raw := range []string{
		`{"type":"checkout.created","data":{"id":"\uD83D\uDE00"}}`,
		`{"type":"checkout.created","data":{"id":"\\uD800"}}`,
	} {
		if _, err := polar.ParseWebhookEvent([]byte(raw)); err != nil {
			t.Errorf("valid escape %s rejected: %v", raw, err)
		}
	}
}
