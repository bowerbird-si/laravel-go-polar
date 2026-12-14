# Getting started

Install `laravel-go-polar`, create Polar checkout and customer portal sessions, and attach verified webhook middleware in Laravel for Go v0.3.

## Install

Use Go 1.27 or later. The root `polar` package depends only on the Go standard library and [laravel-go-webhooks](https://oss.bowerbird.si/go-webhooks/); the `laravelpolar` subpackage integrates with Laravel for Go v0.3.

```shellscript
go get github.com/bowerbird-si/laravel-go-polar
```

## Create checkout and customer portal sessions

Construct a `polar.Client` with your organization access token using `polar.NewClient` for Production (`https://api.polar.sh`) or `polar.NewSandboxClient` for Sandbox (`https://sandbox-api.polar.sh`).

```go
client, err := polar.NewSandboxClient(token)
if err != nil {
	return err
}

checkout, err := client.CreateCheckoutSession(
	ctx,
	polar.NewSingleProductCheckoutRequest("product-example").
		WithExternalCustomerID("user-123").
		WithSuccessURL("https://example.test/billing?checkout_id={CHECKOUT_ID}").
		WithReturnURL("https://example.test/account").
		WithMetadata("source", polar.MetadataString("web")),
)
if err != nil {
	return err
}

portal, err := client.CreateCustomerSession(
	ctx,
	polar.NewCustomerSessionRequestForExternalCustomerID("user-123").
		WithReturnURL("https://example.test/account"),
)
if err != nil {
	return err
}

checkoutRedirect, err := laravelpolar.RedirectCheckout(checkout)
if err != nil {
	return err
}
portalRedirect, err := laravelpolar.RedirectCustomerSession(portal)
if err != nil {
	return err
}
```

`laravelpolar.RedirectCheckout` and `laravelpolar.RedirectCustomerSession` check that the target URL uses `https://` without userinfo, control characters, whitespace, or backslashes, and return `303 See Other` with `Cache-Control: no-store`. Outside Laravel for Go, call `checkout.RedirectURL()` or `portal.RedirectURL()` for the same validation.

## Verify webhooks in Laravel for Go

Mount webhook routes on `Routes.Bare` or `Routes.API` so CSRF middleware does not reject external deliveries, and attach `laravelpolar.New(verifier)` before any route middleware that reads or parses the body. Mount user-initiated billing routes such as `/checkout` on `Routes.Web` behind your application's authentication and authorization middleware.

```go
laravel.Options{
	Routes: laravel.Routes{
		Bare: func(route *routing.Router, _ *config.Config) {
			route.Post("/webhooks/polar", func(r *web.Request) *web.Response {
				id, ok := laravelpolar.VerifiedID(r)
				if !ok {
					return web.NoContent().WithStatus(http.StatusUnauthorized)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					return web.NoContent().WithStatus(http.StatusBadRequest)
				}
				event, err := polar.ParseWebhookEvent(body)
				if err != nil {
					return web.NoContent().WithStatus(http.StatusBadRequest)
				}
				// Use id as the key in your endpoint-scoped idempotency store.
				_, _ = id, event
				return web.NoContent()
			}).Middleware(laravelpolar.New(verifier))
		},
		Web: func(route *routing.Router, _ *config.Config) {
			route.Post("/checkout", func(r *web.Request) *web.Response {
				session, err := client.CreateCheckoutSession(r.Context(), checkoutReq)
				if err != nil {
					return web.NoContent().WithStatus(http.StatusBadGateway)
				}
				resp, err := laravelpolar.RedirectCheckout(session)
				if err != nil {
					return web.NoContent().WithStatus(http.StatusBadGateway)
				}
				return resp
			}).Middleware(requireAuth)
		},
	},
}
```

On success, `laravelpolar.VerifyWebhook` restores `r.Body` with the exact authenticated bytes and attaches the verified `webhook-id` for `laravelpolar.VerifiedID(r)`. See [`laravelpolar/example_test.go`](../laravelpolar/example_test.go) for the compiled example.

## Error sentinels

Match client and webhook failures with `errors.Is` and extract details with `errors.As`:

| Sentinel | Details type | Trigger |
| --- | --- | --- |
| `polar.ErrInvalidAccessToken` | — | Blank access token or disallowed header bytes |
| `polar.ErrInvalidAPIVersion` | — | Empty or non-visible-ASCII `Polar-Version` header |
| `polar.ErrInvalidResponseLimit` | — | Non-positive `WithMaxResponseBytes` value |
| `polar.ErrInvalidURL` | `*polar.FieldError` | Base, success, return, or redirect URL failed validation |
| `polar.ErrInvalidRequest` | `*polar.FieldError` | Missing or blank required request field |
| `polar.ErrClientSetup` | — | Non-positive timeout or nil/uninitialized `*polar.Client` |
| `polar.ErrTransport` | — | Network, timeout, or response stream read failure |
| `polar.ErrAPIStatus` | `*polar.APIStatusError` | Non-2xx HTTP status (including blocked 3xx redirects) |
| `polar.ErrResponseTooLarge` | `*polar.ResponseTooLargeError` | Response body exceeded configured byte cap |
| `polar.ErrInvalidJSON` | — | Invalid UTF-8, malformed JSON, or missing required field |
| `polar.ErrWebhook` | wraps `webhooks.Err*` | Standard Webhooks secret, header, timestamp, or MAC failure |
| `polar.ErrUnexpectedEventType` | — | `AsSubscription` or `NormalizeSubscription` called on non-subscription event |

Next, read the [cookbook](cookbook.md) for tier mapping and legacy secret migration, or review the [security guide](security.md).
