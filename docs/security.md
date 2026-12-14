# Security

Protect Polar billing credentials, pre-authenticated customer portal URLs, and webhook delivery authenticity in production deployments of `laravel-go-polar`.

## API credentials and transport

- Load `POLAR_ACCESS_TOKEN` from your secret store or environment. Never log tokens, `CheckoutSession.ClientSecret`, `CheckoutSession.URL`, `CustomerSession.Token`, or `CustomerSession.CustomerPortalURL`. `Client`, `CheckoutSession`, `CustomerSession`, `WebhookVerifier`, and `laravelpolar.VerifyWebhook` omit sensitive fields in `fmt` and `slog` output for both values and pointers.
- Use `polar.NewClient` (Production) or `polar.NewSandboxClient` (Sandbox). Only pass a trusted `https://` origin to `polar.WithBaseURL`; reserve `polar.WithInsecureLoopbackBaseURL` strictly for local loopback testing.
- `polar.Client` disables HTTP redirects so Bearer tokens are never sent to another origin, sets TLS 1.2 as the minimum protocol version, and bounds response body reads incrementally (1 MiB default).
- Mount checkout and customer-portal creation routes behind your application's authentication and authorization checks so users can only open billing sessions for their own account.

## Webhook authentication and replay protection

- Always verify webhooks on the **exact raw request bytes** before parsing JSON: use `laravelpolar.New(verifier)` in Laravel for Go routes or `(*polar.WebhookVerifier).VerifyAndParse` outside Laravel.
- Use `polar.NewWebhookVerifierFromStandardSecret` when Polar's webhook endpoint page shows a Standard Webhooks `whsec_<base64>` secret (secrets generated or reset on or after September 8, 2026), and `polar.NewWebhookVerifierFromLegacyUTF8Secret` only for legacy Polar secrets signed verbatim as UTF-8 bytes (including any `whsec_` prefix). Generate distinct high-entropy secrets per endpoint.
- Deduplicate verified deliveries using `laravelpolar.VerifiedID(r)` (or the `webhook-id` header) scoped per endpoint in an atomic store before updating subscriptions. Retain claimed IDs for at least the longer of Polar's retry horizon and the signature freshness window (including allowed future clock skew).
- Delivery-ID deduplication stops duplicate processing of the same delivery, but deliveries can still arrive out of order. Guard subscription state transitions by comparing event timestamps (or reconciling against Polar's current state) before applying updates.
- Mount webhook routes on `Routes.Bare` or `Routes.API` (outside `Routes.Web`'s CSRF middleware). Under Laravel for Go v0.3's default global stack, `middleware.SpoofMethods` inspects `X-HTTP-Method-Override`, `_method` query parameters, and `_method` form fields before routing; for JSON Polar webhooks without method-override headers or query parameters it leaves the request unchanged, and you can remove `middleware.SpoofMethods{}` in `laravel.Options.Middleware` if needed.

See the [threat model](../design/threat-model.md) for the full risk table, the [cookbook](cookbook.md) for secret migration patterns, and the [security policy](../SECURITY.md) to report vulnerabilities.
