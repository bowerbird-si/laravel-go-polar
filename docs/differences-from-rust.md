# Differences from the Rust package

Compare the Go API, error handling, and Laravel for Go integration with the companion Rust package [`laravel-rust-polar`](https://oss.bowerbird.si/polar/).

Both packages implement the same Polar REST endpoints (`POST /v1/checkouts/` and `POST /v1/customer-sessions/`), disable HTTP redirects, enforce a 1 MiB default response byte cap, validate HTTPS URLs and loopback test origins identically, produce identical Standard Webhooks and legacy UTF-8 HMAC-SHA256 signatures, and normalize subscription statuses, tiers, and customer IDs with the same rules. The deliberate differences below follow Go and Laravel for Go idioms.

| Area | `laravel-rust-polar` (Rust) | `laravel-go-polar` (Go) |
| --- | --- | --- |
| Package split | Single crate with default `laravel` Cargo feature (`--no-default-features` for core only) | Framework-free root package `polar` (Go stdlib + `laravel-go-webhooks`) plus `laravelpolar` subpackage for Laravel for Go v0.3 |
| Client construction | `PolarClient::new`, `PolarClient::sandbox`, `PolarClient::builder(token).with_*().build()` | `polar.NewClient(token, opts...)` and `polar.NewSandboxClient(token, opts...)` using functional `ClientOption` values |
| Cancellation and timeouts | Async futures (`async fn`) cancelled by dropping the future | Synchronous methods taking `context.Context` (`CreateCheckoutSession(ctx, req)`, `CreateCustomerSession(ctx, req)`); non-positive timeouts rejected with `ErrClientSetup` |
| Error representation | Non-exhaustive `PolarError` enum | Sentinel errors (`ErrInvalidAccessToken`, `ErrAPIStatus`, `ErrResponseTooLarge`, `ErrWebhook`, etc.) matched with `errors.Is`, plus `*FieldError`, `*APIStatusError`, and `*ResponseTooLargeError` for `errors.As`; webhook errors wrap both `polar.ErrWebhook` and `webhooks.Err*` |
| Subscription status type | Non-exhaustive `SubscriptionStatus` enum with `Unknown(String)` variant | Defined string type `polar.SubscriptionStatus` with exported constants (`StatusActive`, `StatusPaused`, etc.) that preserves any unknown or empty status verbatim |
| Redirect helpers | `session.into_redirect_response()` method on `CheckoutSession` and `CustomerSession` (under `laravel` feature) | `laravelpolar.RedirectCheckout(session)` and `laravelpolar.RedirectCustomerSession(session)` in `laravelpolar`, backed by core `session.RedirectURL()` for framework-free callers |
| Verified webhook ID | `request.extension::<VerifiedWebhookId>()` with `.as_str()` | `id, ok := laravelpolar.VerifiedID(r)` via `context.Context` |
| Middleware clock injection | Internal test helper in `laravel-rust-webhooks` | Exported `(*laravelpolar.VerifyWebhook).WithClock(func() time.Time)` so application tests can pin the clock |
| Redacted output | Custom `fmt::Debug` implementations | Value-receiver `Format`, `String`, `GoString`, and `LogValue` (`slog.LogValuer`) omit credentials and sensitive URLs for both values and pointers; `Client` stores the Bearer header behind an unexported pointer |
| Nil and zero values | Prevented at compile time by Rust's type system | Checked at runtime: nil/zero `*Client` returns `ErrClientSetup`, nil/zero `*WebhookVerifier` returns `ErrWebhook`, and nil/zero `*laravelpolar.VerifyWebhook`, nil verifier, or negative cap fails closed with `500` |
| Route mounting & CSRF | Route-level middleware without CSRF on non-web routes | Mount webhook routes on `Routes.Bare` or `Routes.API` (outside `Routes.Web`'s `ValidateCSRFToken` stack) |
