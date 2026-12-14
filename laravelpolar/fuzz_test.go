package laravelpolar_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-polar"
	"github.com/bowerbird-si/laravel-go-polar/laravelpolar"
)

func FuzzRedirectHelpers(f *testing.F) {
	seeds := []string{
		"https://example.test/checkout?session=example",
		"http://example.test/checkout",
		"//example.test/checkout",
		"javascript:alert(1)",
		"https://user@example.test/portal",
		"https://example.test/\r\nX-Injected: 1",
		"https:///example.test/",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		resp, err := laravelpolar.RedirectCheckout(&polar.CheckoutSession{
			ID:     "checkout-example",
			Status: "open",
			URL:    raw,
		})
		if err == nil {
			if resp.Status != http.StatusSeeOther {
				t.Fatalf("status = %d, want 303", resp.Status)
			}
			if resp.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", resp.Header.Get("Cache-Control"))
			}
			loc := resp.Header.Get("Location")
			if !strings.HasPrefix(loc, "https://") || strings.ContainsAny(loc, "\r\n") {
				t.Fatalf("unsafe Location accepted: %q", loc)
			}
		}

		resp, err = laravelpolar.RedirectCustomerSession(&polar.CustomerSession{
			ID:                "session-example",
			Token:             "example-token",
			CustomerID:        "customer-example",
			CustomerPortalURL: raw,
		})
		if err == nil {
			if resp.Status != http.StatusSeeOther || resp.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected portal redirect response: %+v", resp)
			}
		}
	})
}
