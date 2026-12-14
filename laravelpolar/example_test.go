package laravelpolar_test

import (
	"io"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-polar"
	"github.com/bowerbird-si/laravel-go-polar/laravelpolar"
)

func ExampleNew() {
	client, err := polar.NewSandboxClient("example-access-token")
	if err != nil {
		panic(err)
	}
	verifier, err := polar.NewWebhookVerifierFromStandardSecret("whsec_ZXhhbXBsZS1rZXk=")
	if err != nil {
		panic(err)
	}
	checkoutReq := polar.NewSingleProductCheckoutRequest("product-example").
		WithSuccessURL("https://example.test/success?checkout_id={CHECKOUT_ID}")

	// Replace with your application's authentication and authorization middleware
	// (for example, a server-verified session check). This placeholder fails closed.
	requireAuth := web.MiddlewareFunc(func(*web.Request, web.Next) *web.Response {
		return web.NoContent().WithStatus(http.StatusUnauthorized)
	})

	_ = laravel.Options{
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
					// Use id in your endpoint-scoped idempotency store.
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
}
