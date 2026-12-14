package polar

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidAccessToken reports a blank access token or one containing
	// disallowed HTTP header bytes.
	ErrInvalidAccessToken = errors.New("polar: invalid Polar access token")
	// ErrInvalidAPIVersion reports an empty Polar-Version header or one
	// containing bytes outside visible ASCII (0x21-0x7E).
	ErrInvalidAPIVersion = errors.New("polar: invalid Polar API version")
	// ErrInvalidResponseLimit reports a non-positive response body byte limit.
	ErrInvalidResponseLimit = errors.New("polar: Polar response byte limit must be positive")
	// ErrInvalidURL reports an API, return, success, or redirect URL that failed
	// validation.
	ErrInvalidURL = errors.New("polar: invalid URL")
	// ErrInvalidRequest reports a missing or blank required request field.
	ErrInvalidRequest = errors.New("polar: missing or blank Polar request value")
	// ErrClientSetup reports that the Polar HTTP client could not be initialized
	// or was used uninitialized.
	ErrClientSetup = errors.New("polar: could not initialize the Polar HTTP client")
	// ErrTransport reports that the HTTP request or response transfer failed.
	ErrTransport = errors.New("polar: Polar HTTP request failed")
	// ErrAPIStatus reports that the Polar API returned a non-2xx HTTP status.
	ErrAPIStatus = errors.New("polar: Polar API returned non-2xx HTTP status")
	// ErrResponseTooLarge reports that a Polar API response exceeded the
	// configured byte limit.
	ErrResponseTooLarge = errors.New("polar: Polar API response exceeds byte limit")
	// ErrInvalidJSON reports a payload that did not match the expected JSON shape.
	ErrInvalidJSON = errors.New("polar: invalid Polar JSON payload")
	// ErrWebhook reports a Standard Webhooks signing or verification failure.
	ErrWebhook = errors.New("polar: webhook error")
	// ErrUnexpectedEventType reports that a subscription operation was attempted
	// on a non-subscription webhook event.
	ErrUnexpectedEventType = errors.New("polar: expected a Polar subscription event")
)

// FieldError attaches the offending field name to [ErrInvalidURL] or
// [ErrInvalidRequest] without embedding the raw input value.
type FieldError struct {
	// Field is the name of the input field that failed validation.
	Field string
	// Err is the underlying sentinel ([ErrInvalidURL] or [ErrInvalidRequest]).
	Err error
}

// Error formats the validation failure using only the field name.
func (e *FieldError) Error() string {
	if e == nil {
		return "polar: invalid input"
	}
	if errors.Is(e.Err, ErrInvalidURL) {
		return fmt.Sprintf("polar: invalid URL for %s", e.Field)
	}
	if errors.Is(e.Err, ErrInvalidRequest) {
		return fmt.Sprintf("polar: missing or blank Polar request value for %s", e.Field)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s (%s)", e.Err.Error(), e.Field)
	}
	return fmt.Sprintf("polar: invalid field %s", e.Field)
}

// Unwrap returns the underlying sentinel error for [errors.Is].
func (e *FieldError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// APIStatusError reports a non-2xx HTTP status code returned by Polar without
// embedding response body bytes.
type APIStatusError struct {
	// Status is the numeric HTTP status code returned by Polar.
	Status int
}

// Error formats the HTTP status failure.
func (e *APIStatusError) Error() string {
	if e == nil {
		return ErrAPIStatus.Error()
	}
	return fmt.Sprintf("polar: Polar API returned HTTP %d", e.Status)
}

// Unwrap returns [ErrAPIStatus] for [errors.Is].
func (e *APIStatusError) Unwrap() error {
	return ErrAPIStatus
}

// ResponseTooLargeError reports that an API response exceeded the configured
// inclusive byte cap.
type ResponseTooLargeError struct {
	// MaxBytes is the configured maximum number of response bytes.
	MaxBytes int64
}

// Error formats the response size failure.
func (e *ResponseTooLargeError) Error() string {
	if e == nil {
		return ErrResponseTooLarge.Error()
	}
	return fmt.Sprintf("polar: Polar API response exceeds %d bytes", e.MaxBytes)
}

// Unwrap returns [ErrResponseTooLarge] for [errors.Is].
func (e *ResponseTooLargeError) Unwrap() error {
	return ErrResponseTooLarge
}
