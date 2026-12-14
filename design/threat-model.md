# Threat Model: `laravel-go-polar`

## Assets and trust boundaries

1. **Polar organization access token (`Authorization: Bearer`)** — grants API privileges over checkout and customer portal sessions. Must never leak into `fmt` output, `slog` logs, error strings, or third-party hosts via redirects or untrusted base URLs.
2. **Customer portal session token & URL (`CustomerSession.Token`, `CustomerPortalURL`) and checkout `ClientSecret` / `URL`** — grant pre-authenticated access to a customer's billing portal or checkout session. Must be redacted from formatting and structured logs and never cached by browsers or proxies (`Cache-Control: no-store`, `303 See Other`).
3. **Webhook signing secret** — authenticates Polar deliveries. Untrusted HTTP requests cross the network boundary into `laravelpolar.VerifyWebhook` or `polar.WebhookVerifier.VerifyAndParse`.
4. **Upstream API responses and incoming webhook bodies** — untrusted bytes that could be oversized, invalid UTF-8, malformed JSON, or unexpected event types.

## Threats and mitigations

| Threat | Mitigation in package | Application responsibility |
| --- | --- | --- |
| **Bearer token leakage on HTTP redirect** | `Client` sets `CheckRedirect` to return `http.ErrUseLastResponse`. Any 3xx response fails as `*APIStatusError` (`ErrAPIStatus`). | Do not manually retry redirects with the Polar Bearer token. |
| **Plaintext token transmission / SSRF via base URL** | `WithBaseURL` requires `https://` with non-empty host and valid port, rejecting userinfo, query, fragment, controls, whitespace, and backslashes. `WithInsecureLoopbackBaseURL` restricts `http://` strictly to exact `127.0.0.1`, `[::1]`, or `localhost`, disables proxies (`Proxy: nil`), and pins `localhost` dials strictly to `127.0.0.1`/`::1`. | Do not pass untrusted user input to `WithBaseURL` or `WithInsecureLoopbackBaseURL`. |
| **Header injection via config values** | Access token rejects blanks, controls, and non-ASCII bytes; `Polar-Version` rejects empty values and bytes outside visible ASCII (`0x21-0x7E`). | Load secrets from a secret manager or environment variables, never user input. |
| **Credential leakage in logs/traces** | `Client` stores the Bearer header behind an unexported pointer; `WebhookVerifier` delegates key storage to `webhooks.Verifier`'s unexported pointer. Value-receiver `Format`, `String`, `GoString`, and `LogValue` (`slog.LogValuer`) on `Client`, `CheckoutSession`, `CustomerSession`, `WebhookVerifier`, and `laravelpolar.VerifyWebhook` omit secrets and sensitive URLs. Errors never embed raw tokens, URLs, or response bodies. | Do not log `CheckoutSession.ClientSecret`, `CheckoutSession.URL`, `CustomerSession.Token`, or `CustomerSession.CustomerPortalURL` directly. |
| **Memory exhaustion from huge responses or webhooks** | `Client` reads response bodies incrementally up to `maxResponseBytes` (1 MiB default) and aborts before EOF when exceeded. `laravelpolar.VerifyWebhook` enforces `laravelwebhooks`' bounded streaming body cap (1 MiB default) before HMAC verification. | Keep body caps tight for your endpoints; configure upstream proxy and `web.Limits` limits too. |
| **Webhook forgery & replay** | Constant-time HMAC-SHA256 verification and inclusive timestamp freshness window (default 300 s) delegated to `laravel-go-webhooks`. `VerifyAndParse` authenticates raw bytes before parsing JSON. Duplicate or non-ASCII auth headers and announced/visible HTTP trailers are rejected by `laravelpolar.VerifyWebhook`. | Atomically claim `(endpoint, laravelpolar.VerifiedID(r))` in your application's idempotency store before applying billing changes; retain claims for at least the longer of Polar's retry horizon and the signature freshness window (including future skew). |
| **Ambiguous webhook secret encoding** | Explicit `NewWebhookVerifierFromStandardSecret` (`whsec_<base64>`) vs `NewWebhookVerifierFromLegacyUTF8Secret` (literal UTF-8 bytes) with no silent cross-mode fallback. | Use distinct random high-entropy secrets per endpoint and switch to `NewWebhookVerifierFromStandardSecret` when rotating. |
| **Open redirect / insecure redirect / caching of portal links** | `RedirectURL()`, `RedirectCheckout`, and `RedirectCustomerSession` validate `https://` without userinfo, control characters, whitespace, or backslashes, returning `303 See Other` with `Cache-Control: no-store`. | Only invoke redirect helpers on sessions returned directly by `Client`, and protect checkout/portal routes with your application's authentication and authorization. |
| **Untrusted JSON / parser bugs / nil misconfiguration** | Strict UTF-8 and case-sensitive JSON object decoding; fail-closed checks on nil/zero `Client`, `WebhookVerifier`, and `laravelpolar.VerifyWebhook`; four Go fuzz targets with committed synthetic corpus seeds. | Handle errors without panicking; treat unknown `SubscriptionStatus` values conservatively. |

## Fuzzing

Four Go fuzz targets with committed synthetic corpus files exercise untrusted inputs:

- `FuzzVerifyAndParse` (`testdata/fuzz/FuzzVerifyAndParse/`) — Standard Webhooks and legacy UTF-8 verification + JSON envelope decoding.
- `FuzzNormalizeSubscription` (`testdata/fuzz/FuzzNormalizeSubscription/`) — `ParseWebhookEvent`, `AsSubscription`, and `ProductTierMap.NormalizeSubscription`.
- `FuzzAPIResponses` (`testdata/fuzz/FuzzAPIResponses/`) — `CheckoutSession` and `CustomerSession` JSON decoding and HTTPS redirect URL validation.
- `laravelpolar.FuzzRedirectHelpers` (`laravelpolar/testdata/fuzz/FuzzRedirectHelpers/`) — `RedirectCheckout` and `RedirectCustomerSession` URL validation and header invariants.
