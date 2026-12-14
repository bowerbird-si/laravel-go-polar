# Specification: `laravel-go-polar`

The authority on what `laravel-go-polar` does. Change it in the same pull request as the behaviour.

## Purpose

`laravel-go-polar` provides a hardened Polar.sh REST client for checkout sessions and customer portal sessions, Standard Webhooks signature verification (and explicit legacy UTF-8 Polar secrets), configurable product-to-tier subscription mapping, and Laravel for Go v0.3 route middleware and redirect helpers.

It is split into two packages in one Go module:

- `github.com/bowerbird-si/laravel-go-polar` (`package polar`): framework-free core depending only on the Go standard library and `github.com/bowerbird-si/laravel-go-webhooks` v0.1.0 (which itself uses only the Go standard library at its root). Builds cleanly on 32-bit `GOARCH=386`.
- `github.com/bowerbird-si/laravel-go-polar/laravelpolar` (`package laravelpolar`): Laravel for Go v0.3 integration adding `VerifyWebhook` route middleware, `VerifiedID(ctx)`, and non-cacheable HTTPS `303 See Other` redirect helpers.

## Public API

### REST client (`package polar`)

- `Environment`: `EnvironmentProduction` (`https://api.polar.sh`, default) and `EnvironmentSandbox` (`https://sandbox-api.polar.sh`).
- `NewClient(accessToken string, opts ...ClientOption) (*Client, error)` and `NewSandboxClient(accessToken string, opts ...ClientOption) (*Client, error)`.
- Options: `WithEnvironment`, `WithBaseURL`, `WithInsecureLoopbackBaseURL`, `WithAPIVersion`, `WithTimeout`, `WithConnectTimeout`, `WithMaxResponseBytes`.
- `(*Client).CreateCheckoutSession(ctx, req)` -> `POST /v1/checkouts/` returning `*CheckoutSession`.
- `(*Client).CreateCustomerSession(ctx, req)` -> `POST /v1/customer-sessions/` returning `*CustomerSession`.
- Request builders: `NewCheckoutRequest`, `NewSingleProductCheckoutRequest`, `NewCustomerSessionRequestForCustomerID`, `NewCustomerSessionRequestForExternalCustomerID`, `MetadataString`, `MetadataInt`, `MetadataBool`.
- Redirect validation: `(*CheckoutSession).RedirectURL()` and `(*CustomerSession).RedirectURL()`.

### Webhook verification (`package polar`)

- `NewWebhookVerifierFromStandardSecret(secret string) (*WebhookVerifier, error)` for Standard Webhooks `whsec_<base64>` secrets.
- `NewWebhookVerifierFromLegacyUTF8Secret(secret string) (*WebhookVerifier, error)` for legacy Polar secrets signed verbatim as UTF-8 bytes.
- `(*WebhookVerifier).WithToleranceSecs(uint64)`, `ToleranceSecs()`, `Valid()`, `Sign`, `Verify`, `VerifyAndParse`, `StandardVerifier()`.
- `ParseWebhookEvent(body []byte) (*WebhookEvent, error)`, `(*WebhookEvent).IsSubscriptionEvent()`, `(*WebhookEvent).AsSubscription()`.

### Subscription normalization (`package polar`)

- `SubscriptionStatus` constants (`StatusIncomplete`, `StatusIncompleteExpired`, `StatusTrialing`, `StatusActive`, `StatusPastDue`, `StatusCanceled`, `StatusUnpaid`, `StatusPaused`, `StatusRevoked`), `String()`, `IsInactive()`.
- `ProductTierMap`: `NewProductTierMap()`, `MapProduct`, `WithDefaultTier`, `WithInactiveTier`, `WithMetadataCustomerKeys`, `TierForProduct`, `NormalizeSubscription`.

### Laravel for Go adapter (`package laravelpolar`)

- `VerifyWebhook`: `New(verifier *polar.WebhookVerifier)`, `WithMaxBodyBytes(int64)`, `WithClock(func() time.Time)`, `MaxBodyBytes()`, `Handle(*web.Request, web.Next) *web.Response`.
- `VerifiedID(ctx context.Context) (string, bool)`.
- `RedirectCheckout(*polar.CheckoutSession) (*web.Response, error)` and `RedirectCustomerSession(*polar.CustomerSession) (*web.Response, error)`.

## Configuration

| Option | Type | Default |
| --- | --- | --- |
| `Environment` | `polar.Environment` | `EnvironmentProduction` (`https://api.polar.sh`) |
| `WithTimeout` | `time.Duration` | `15s` (`DefaultTimeout`) |
| `WithConnectTimeout` | `time.Duration` | `5s` (`DefaultConnectTimeout`) |
| `WithMaxResponseBytes` | `int64` | `1048576` (`DefaultMaxResponseBytes`, 1 MiB) |
| `WithAPIVersion` | `string` | unset (no `Polar-Version` header sent) |
| `WithToleranceSecs` | `uint64` | `300` seconds inclusive in either direction |
| `WithMetadataCustomerKeys` | `...string` | `"user_id"`, `"userId"` |
| `laravelpolar.WithMaxBodyBytes` | `int64` | `1048576` (`DefaultMaxBodyBytes`, 1 MiB) |
| `laravelpolar.WithClock` | `func() time.Time` | `time.Now` |

## Behaviour at the edges

- **Redirects:** `Client` executes requests directly over `http.Transport` without following redirects; every 3xx response (including responses with malformed `Location` headers) fails as `*APIStatusError` (`errors.Is(err, ErrAPIStatus)`) without contacting any redirect target.
- **Response streaming cap:** successful responses are read chunk-by-chunk up to `maxResponseBytes` inclusive (capped at `math.MaxInt` on 32-bit platforms); oversized chunked streams return `*ResponseTooLargeError` (`errors.Is(err, ErrResponseTooLarge)`) before EOF.
- **Strict JSON and UTF-8:** decoders reject invalid UTF-8, non-JSON Unicode whitespace, unpaired UTF-16 surrogate escapes, trailing JSON tokens, duplicate object members (including Unicode-escaped duplicates), missing required fields, non-object envelopes, and `int64` overflows with `ErrInvalidJSON`. Recognized field names are matched case-sensitively, and distinct unknown fields are ignored.
- **Nil and zero values:** nil/zero `*Client` returns `ErrClientSetup`; nil/zero `*WebhookVerifier` returns `ErrWebhook` wrapping `webhooks.ErrInvalidSecret`; nil/zero `*laravelpolar.VerifyWebhook`, nil verifier, or negative body cap fails closed with `500 Internal Server Error`.
- **Concurrency:** `Client`, `WebhookVerifier`, `CreateCheckoutRequest`, `CreateCustomerSessionRequest`, `ProductTierMap`, and `laravelpolar.VerifyWebhook` are immutable after construction (all `With*` methods and `StandardVerifier()` return independent copies) and safe for concurrent use.
- **Redaction:** `Client`, `CheckoutSession`, and `CustomerSession` store credentials behind unexported closures (and `WebhookVerifier` / `laravelpolar.VerifyWebhook` delegate key storage to `webhooks.Verifier`), omitting them in `String`, `GoString`, `Format`, `LogValue`, and `encoding/json` serialization for both direct and nested values/pointers.

## Out of scope

- Full Polar REST API coverage beyond checkout sessions (`POST /v1/checkouts/`) and customer portal sessions (`POST /v1/customer-sessions/`).
- Application-specific tier names, database schemas, or idempotency storage backends.
- Out-of-order event timestamp persistence (documented in `docs/security.md` as an application responsibility).

## Borrowed behaviour

- Mirrors the contract of `bowerbird-si/laravel-rust-polar` v0.1.0 with idiomatic Go types and error sentinels (documented in `docs/differences-from-rust.md`).
- Delegates Standard Webhooks v1 HMAC-SHA256 verification and Laravel route middleware framing to `github.com/bowerbird-si/laravel-go-webhooks` v0.1.0, following the [Standard Webhooks specification](https://github.com/standard-webhooks/standard-webhooks).
