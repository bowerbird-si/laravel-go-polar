package laravelpolar

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-polar"
)

// RedirectCheckout returns a non-cacheable 303 See Other redirect response to
// the checkout session's HTTPS URL.
//
// It validates that session is non-nil and that session.URL() is an https:// URL
// without userinfo, control characters, whitespace, or backslashes, returning
// [polar.ErrInvalidURL] otherwise.
func RedirectCheckout(session *polar.CheckoutSession) (*web.Response, error) {
	target, err := session.RedirectURL()
	if err != nil {
		return nil, err
	}
	return nonCacheableSeeOther(target), nil
}

// RedirectCustomerSession returns a non-cacheable 303 See Other redirect
// response to the customer portal session's HTTPS URL.
//
// It validates that session is non-nil and that session.CustomerPortalURL() is an
// https:// URL without userinfo, control characters, whitespace, or
// backslashes, returning [polar.ErrInvalidURL] otherwise.
func RedirectCustomerSession(session *polar.CustomerSession) (*web.Response, error) {
	target, err := session.RedirectURL()
	if err != nil {
		return nil, err
	}
	return nonCacheableSeeOther(target), nil
}

func nonCacheableSeeOther(target string) *web.Response {
	return web.Redirect(target).
		WithStatus(http.StatusSeeOther).
		WithHeader("Cache-Control", "no-store")
}
