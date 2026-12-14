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
