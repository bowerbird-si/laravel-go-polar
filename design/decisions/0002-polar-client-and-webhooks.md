# ADR 0002: Polar REST Client, Webhook Verification, and Laravel Adapter Split

## Status

Accepted (2026-12-14)

## Context

Integrations with Polar.sh need three capabilities: creating hosted checkout and customer portal sessions over Polar's REST API, authenticating incoming webhook deliveries, and mapping Polar subscription events and product IDs into application billing state. In Go, `go.laravel.com` v0.3.0 includes packages that do not build on 32-bit `GOARCH=386` (`pagination`), whereas the core Polar client, webhook verifier, and tier mapper have no framework dependency.

## Decision

1. **Framework-free root package (`polar`) + Laravel subpackage (`laravelpolar`).** Keep `github.com/bowerbird-si/laravel-go-polar` dependent only on the Go standard library and `github.com/bowerbird-si/laravel-go-webhooks` v0.1.0, enforced by `TestCoreStaysFrameworkFree` and verified under `GOARCH=386`. Place Laravel for Go middleware (`VerifyWebhook`, `VerifiedID`) and redirect helpers (`RedirectCheckout`, `RedirectCustomerSession`) in `laravelpolar`.
2. **Hardened REST client (`Client`).** Call `POST /v1/checkouts/` and `POST /v1/customer-sessions/` with HTTP redirects disabled (`http.ErrUseLastResponse`), incremental bounded response reads (1 MiB default), HTTPS base-URL validation (plus loopback-only proxy-bypass localhost-pinned mode for local tests), and secret redaction behind an unexported pointer.
3. **Explicit webhook secret constructors.** Delegate HMAC-SHA256 verification and Laravel route middleware to `laravel-go-webhooks`, exposing `NewWebhookVerifierFromStandardSecret` (`whsec_<base64>`) and `NewWebhookVerifierFromLegacyUTF8Secret` (verbatim UTF-8 bytes).
4. **Caller-configured tier mapping.** Provide `ProductTierMap` with immutable copy-on-modify builders so callers explicitly configure product mappings, optional default and inactive tiers, and fallback metadata customer keys.

## Consequences

- Non-Laravel Go services can import `github.com/bowerbird-si/laravel-go-polar` without pulling in `go.laravel.com`.
- Redirect helpers return non-cacheable `303 See Other` (`Cache-Control: no-store`) responses and reject non-HTTPS URLs.
- Idiomatic Go differences from `laravel-rust-polar` (functional options, sentinel/typed errors, `context.Context` propagation, value-receiver formatting redaction) are documented in `docs/differences-from-rust.md`.
