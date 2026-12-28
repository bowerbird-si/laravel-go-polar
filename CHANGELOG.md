# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0) and `github.com/bowerbird-si/laravel-go-webhooks` v0.3.0 (was v0.1.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).
- Updated `github.com/bowerbird-si/laravel-go-webhooks` to v0.3.0.

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-polar v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-polar@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-polar v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-polar v0.1.0
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-polar@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-polar v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.0] - 2026-12-14

### Added

- Framework-free `polar` package (`github.com/bowerbird-si/laravel-go-polar`):
  - `Client` for Polar checkout sessions (`POST /v1/checkouts/`) and customer portal sessions (`POST /v1/customer-sessions/`) over Production or Sandbox with HTTP redirects disabled, incremental bounded response reads (1 MiB default), HTTPS base-URL validation, loopback-only proxy-bypass test mode, and closure-backed credential redaction.
  - `CreateCheckoutRequest`, `CheckoutSession`, `CreateCustomerSessionRequest`, `CustomerSession`, and `MetadataValue` with strict RFC 8259 JSON decoding, duplicate-key and unpaired-surrogate rejection, and HTTPS `RedirectURL()` validation.
  - `WebhookVerifier` built on `github.com/bowerbird-si/laravel-go-webhooks` v0.1.0 supporting Standard Webhooks `whsec_<base64>` secrets and explicit legacy UTF-8 Polar secrets, verifying raw bytes before JSON decoding in `VerifyAndParse`.
  - `ProductTierMap` and `SubscriptionStatus` for configurable product-to-tier mapping, inactive tier precedence, and external customer ID extraction.
- Laravel for Go v0.3 adapter (`github.com/bowerbird-si/laravel-go-polar/laravelpolar`):
  - `VerifyWebhook` route middleware and `VerifiedID(ctx)` helper with bounded body reading, fail-closed configuration checks, and injectable test clock (`WithClock`).
  - `RedirectCheckout` and `RedirectCustomerSession` helpers returning non-cacheable HTTPS `303 See Other` (`Cache-Control: no-store`) responses.
- User documentation (`docs/`), specification (`design/SPEC.md`), threat model (`design/threat-model.md`), and five Go fuzz targets with committed synthetic corpora.
