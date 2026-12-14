# Troubleshooting

Diagnose webhook signature mismatches, timestamp drift, blocked HTTP redirects, URL validation errors, and response size caps in `laravel-go-polar`.

## Webhook verification fails with `webhooks.ErrSignatureMismatch`

- Confirm you pass the **exact raw request bytes** received over HTTP, not re-serialized JSON.
- Confirm you selected the matching constructor for the signing scheme shown on Polar's webhook endpoint page (determined by when the signing secret was generated or reset, not when the endpoint was created): `polar.NewWebhookVerifierFromStandardSecret` for Standard Webhooks `whsec_<base64>` secrets, and `polar.NewWebhookVerifierFromLegacyUTF8Secret` for legacy secrets signed verbatim as UTF-8 bytes (including any `whsec_` prefix).
- Check whether a reverse proxy stripped or duplicated `webhook-id`, `webhook-timestamp`, or `webhook-signature` headers (`laravelpolar.VerifyWebhook` rejects duplicate verification headers with `401`).

## Webhook verification fails with `webhooks.ErrTimestampOutOfTolerance`

The default freshness window is 300 seconds inclusive in either direction. Synchronize host clocks with NTP, or adjust the window with `(*polar.WebhookVerifier).WithToleranceSecs`.

## `polar.ErrAPIStatus` on a 3xx redirect

`polar.Client` executes requests over `http.Transport` without following HTTP redirects so your `Authorization: Bearer` token is never forwarded to another origin and every 3xx response reports `*polar.APIStatusError`. Check that your base URL points directly to `https://api.polar.sh` (Production) or `https://sandbox-api.polar.sh` (Sandbox) without a redirecting path.

## `polar.ErrInvalidURL` when configuring `WithBaseURL`

`polar.WithBaseURL` requires `https://` with a non-empty host, valid port, and no userinfo, query string, fragment, whitespace, control characters, or backslashes. For local integration tests against an `httptest` server on `127.0.0.1`, `[::1]`, or `localhost`, use `polar.WithInsecureLoopbackBaseURL`.

## `polar.ErrResponseTooLarge`

The default response body cap is 1 MiB (`polar.DefaultMaxResponseBytes`). If an API response legitimately exceeds that cap, raise it explicitly with `polar.WithMaxResponseBytes`.

## `413` or `400` from `laravelpolar.VerifyWebhook`

- `413 Payload Too Large`: the request body exceeded `WithMaxBodyBytes` (default 1 MiB) or Laravel's `Limits.Body` (default 2 MiB). Raise `WithMaxBodyBytes` and, if above 2 MiB, raise the route's `web.Limits{Body: ...}`.
- `400 Bad Request`: the request carried announced or visible HTTP trailers, an unreadable body, or an empty `multipart/form-data` stream.
- `500 Internal Server Error`: the middleware or verifier is nil/uninitialized, `WithMaxBodyBytes` is negative, or the configured clock returned a pre-epoch timestamp.
