# Cookbook

Configure product-to-tier subscription mapping, verify raw webhook deliveries without Laravel, migrate legacy Polar secrets, and tune client timeouts and response caps.

## Map Polar products to application tiers

Keep all product IDs and tier names in application configuration with `polar.ProductTierMap`:

```go
tiers := polar.NewProductTierMap().
	MapProduct("prod_basic_monthly", "basic").
	MapProduct("prod_team_monthly", "team").
	WithDefaultTier("basic").
	WithInactiveTier("free").
	WithMetadataCustomerKeys("account_id", "user_id")

sync, err := tiers.NormalizeSubscription(event)
if err != nil {
	return err
}
if sync.Status == polar.StatusActive && sync.Tier != nil {
	// Apply *sync.Tier for sync.ExternalCustomerID.
}
```

When a subscription resolves to `StatusRevoked`, `StatusPaused`, `StatusIncompleteExpired`, or `StatusUnpaid`, `NormalizeSubscription` selects the configured inactive tier (or `nil` if unset) instead of the product mapping or default tier.

## Verify raw deliveries without Laravel

Import only `github.com/bowerbird-si/laravel-go-polar` to use the REST client, webhook verifier, and tier mapper without `go.laravel.com`:

```go
func handleRawDelivery(
	secret, id, timestamp, signatures string,
	body []byte,
	nowUnixSecs int64,
) error {
	verifier, err := polar.NewWebhookVerifierFromStandardSecret(secret)
	if err != nil {
		return err
	}
	event, err := verifier.VerifyAndParse(id, timestamp, signatures, body, nowUnixSecs)
	if err != nil {
		return err
	}
	if event.IsSubscriptionEvent() {
		tiers := polar.NewProductTierMap().MapProduct("prod_team", "team")
		_, err = tiers.NormalizeSubscription(event)
		return err
	}
	return nil
}
```

`VerifyAndParse` verifies the constant-time HMAC-SHA256 signature and timestamp freshness window on the exact raw bytes before decoding JSON.

## Migrate a legacy Polar webhook secret

Polar determines the signing scheme from when the **signing secret** was generated or reset (as shown on your Polar webhook endpoint page), not when the endpoint itself was created. Resetting the secret on an older endpoint can switch it to Standard Webhooks (`whsec_<base64>`), while older unrotated secrets sign using the entire secret string verbatim as UTF-8 bytes (including any `whsec_` prefix). Choose the matching constructor explicitly:

```go
func buildVerifier(secret string, usesStandardWebhooks bool) (*polar.WebhookVerifier, error) {
	if usesStandardWebhooks {
		return polar.NewWebhookVerifierFromStandardSecret(secret)
	}
	return polar.NewWebhookVerifierFromLegacyUTF8Secret(secret)
}
```

Polar invalidates the previous signing secret immediately when you reset it in the dashboard. Update your configuration to the new secret and switch to `polar.NewWebhookVerifierFromStandardSecret` at the same time (removing any legacy verifier), or create a second endpoint first if you need zero-downtime cutover.

## Pin an API version, timeouts, and response limit

```go
client, err := polar.NewClient(
	token,
	polar.WithEnvironment(polar.EnvironmentProduction),
	polar.WithAPIVersion("2026-10"),
	polar.WithConnectTimeout(5*time.Second),
	polar.WithTimeout(15*time.Second),
	polar.WithMaxResponseBytes(256*1024),
)
```

## Test a Laravel webhook route with a fixed clock

Pin the middleware clock with `WithClock` in tests so you can check freshness boundaries without sleeping:

```go
fixed := time.Unix(1_750_000_000, 0)
mw := laravelpolar.New(verifier).
	WithMaxBodyBytes(64 * 1024).
	WithClock(func() time.Time { return fixed })
```

See [`laravelpolar/cookbook_test.go`](../laravelpolar/cookbook_test.go) for the compiled test backing these recipes.
