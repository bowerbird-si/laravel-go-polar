# laravel-go-polar

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-polar/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-polar/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-polar) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-polar/) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Polar.sh REST checkout and customer-portal client, verified webhooks, and configurable subscription mapping for Laravel for Go. Create checkout sessions (`POST /v1/checkouts/`) and customer portal sessions (`POST /v1/customer-sessions/`) over a redirect-disabled, response-bounded HTTPS client, authenticate Standard Webhooks or explicit legacy UTF-8 Polar deliveries before parsing JSON, and map subscription products to application tiers with `ProductTierMap`.

## Quick start

```shellscript
go get github.com/bowerbird-si/laravel-go-polar
```

```go
package polar_test

import (
	"fmt"
	"strconv"

	"github.com/bowerbird-si/laravel-go-polar"
)

func Example() {
	verifier, err := polar.NewWebhookVerifierFromStandardSecret("whsec_ZXhhbXBsZS1rZXk=")
	if err != nil {
		panic(err)
	}

	var timestamp int64 = 1_750_000_000
	body := []byte(`{"type":"subscription.active","data":{"id":"subscription-example","product_id":"product-example"}}`)
	signature, err := verifier.Sign("msg_example", timestamp, body)
	if err != nil {
		panic(err)
	}

	event, err := verifier.VerifyAndParse("msg_example", strconv.FormatInt(timestamp, 10), signature, body, timestamp)
	if err != nil {
		panic(err)
	}

	tiers := polar.NewProductTierMap().MapProduct("product-example", "tier-example")
	subscription, err := tiers.NormalizeSubscription(event)
	if err != nil {
		panic(err)
	}

	_ = polar.NewSingleProductCheckoutRequest("product-example").
		WithSuccessURL("https://example.test/success?checkout_id={CHECKOUT_ID}").
		WithReturnURL("https://example.test/account")

	fmt.Println(*subscription.Tier)
	// Output: tier-example
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles and runs it. See [`laravelpolar/example_test.go`](laravelpolar/example_test.go) for Laravel for Go route middleware and redirect setup.

## Installation and configuration

Import `github.com/bowerbird-si/laravel-go-polar` for the framework-free REST client, webhook verifier, and tier mapper. Import `github.com/bowerbird-si/laravel-go-polar/laravelpolar` to attach `VerifyWebhook` route middleware and HTTPS redirect helpers in Laravel for Go v0.4.

Read [Getting started](docs/getting-started.md), the [cookbook](docs/cookbook.md), [differences from the Rust package](docs/differences-from-rust.md), and the [security guide](docs/security.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-polar` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
34 tests · 5 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-polar`](https://github.com/bowerbird-si/laravel-rust-polar): the Rust version of this package.
- [`laravel-go-webhooks`](https://github.com/bowerbird-si/laravel-go-webhooks): standard Webhooks HMAC-SHA256 verification and Laravel route middleware.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Built for Laravel for Go. Webhook authentication builds on [laravel-go-webhooks](https://github.com/bowerbird-si/laravel-go-webhooks) and the [Standard Webhooks specification](https://github.com/standard-webhooks/standard-webhooks).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
