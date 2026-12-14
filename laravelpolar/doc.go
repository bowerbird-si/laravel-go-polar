// Package laravelpolar integrates [github.com/bowerbird-si/laravel-go-polar]
// with Laravel for Go v0.3.
//
// It provides [VerifyWebhook] route middleware built on
// [github.com/bowerbird-si/laravel-go-webhooks/laravelwebhooks], [VerifiedID]
// for endpoint-scoped delivery deduplication, and non-cacheable HTTPS 303
// redirect helpers ([RedirectCheckout] and [RedirectCustomerSession]).
package laravelpolar
