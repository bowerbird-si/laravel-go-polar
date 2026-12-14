package polar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/bowerbird-si/laravel-go-webhooks"
)

// WebhookVerifier authenticates Polar webhook deliveries using the configured
// endpoint signing key.
//
// A WebhookVerifier is immutable after construction and safe for concurrent use
// across goroutines. Signing key bytes are stored inside [webhooks.Verifier]
// behind an unexported pointer and omitted from [WebhookVerifier.String],
// [WebhookVerifier.GoString], [WebhookVerifier.Format], and
// [WebhookVerifier.LogValue] for both values and pointers.
type WebhookVerifier struct {
	standard *webhooks.Verifier
}

// NewWebhookVerifierFromStandardSecret configures an endpoint using a Standard
// Webhooks whsec_<base64> secret.
func NewWebhookVerifierFromStandardSecret(secret string) (*WebhookVerifier, error) {
	v, err := webhooks.NewFromSerializedSecret(secret)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWebhook, err)
	}
	return &WebhookVerifier{standard: v}, nil
}

// NewWebhookVerifierFromLegacyUTF8Secret configures an endpoint using a
// nonempty valid UTF-8 legacy Polar signing secret verbatim as its UTF-8 bytes
// (including any whsec_ prefix).
func NewWebhookVerifierFromLegacyUTF8Secret(secret string) (*WebhookVerifier, error) {
	if !utf8.ValidString(secret) {
		return nil, fmt.Errorf("%w: %w", ErrWebhook, webhooks.ErrInvalidSecret)
	}
	v, err := webhooks.NewFromRawKey([]byte(secret))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWebhook, err)
	}
	return &WebhookVerifier{standard: v}, nil
}

// Valid reports whether v is non-nil and holds a configured signing key.
func (v *WebhookVerifier) Valid() bool {
	return v != nil && v.standard.Valid()
}

// WithToleranceSecs returns a copy of v with the inclusive clock tolerance, in
// seconds, applied to both past and future deliveries. Passing a nil receiver
// returns nil.
func (v *WebhookVerifier) WithToleranceSecs(secs uint64) *WebhookVerifier {
	if v == nil {
		return nil
	}
	return &WebhookVerifier{standard: v.standard.WithToleranceSecs(secs)}
}

// ToleranceSecs returns the configured inclusive timestamp tolerance in seconds.
func (v *WebhookVerifier) ToleranceSecs() uint64 {
	if v == nil {
		return 0
	}
	return v.standard.ToleranceSecs()
}

// Sign computes a v1,<base64> signature for id, timestamp (Unix seconds), and
// exact body bytes for testing.
func (v *WebhookVerifier) Sign(id string, timestamp int64, body []byte) (string, error) {
	if !v.Valid() {
		return "", fmt.Errorf("%w: %w", ErrWebhook, webhooks.ErrInvalidSecret)
	}
	sig, err := v.standard.Sign(id, timestamp, body)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrWebhook, err)
	}
	return sig, nil
}

// Verify authenticates the original header values and exact body bytes against
// nowUnixSecs. HTTP receivers must reject duplicate webhook-id,
// webhook-timestamp, and webhook-signature headers.
func (v *WebhookVerifier) Verify(id, timestamp, signatures string, body []byte, nowUnixSecs int64) error {
	if !v.Valid() {
		return fmt.Errorf("%w: %w", ErrWebhook, webhooks.ErrInvalidSecret)
	}
	if err := v.standard.Verify(id, timestamp, signatures, body, nowUnixSecs); err != nil {
		return fmt.Errorf("%w: %w", ErrWebhook, err)
	}
	return nil
}

// VerifyAndParse authenticates raw delivery bytes before decoding the Polar
// webhook event envelope.
func (v *WebhookVerifier) VerifyAndParse(id, timestamp, signatures string, body []byte, nowUnixSecs int64) (*WebhookEvent, error) {
	if err := v.Verify(id, timestamp, signatures, body, nowUnixSecs); err != nil {
		return nil, err
	}
	return ParseWebhookEvent(body)
}

// StandardVerifier returns an independent copy of the underlying
// [webhooks.Verifier] for use with Standard Webhooks integrations.
func (v *WebhookVerifier) StandardVerifier() *webhooks.Verifier {
	if v == nil || v.standard == nil {
		return nil
	}
	return v.standard.WithToleranceSecs(v.standard.ToleranceSecs())
}

// String formats v without exposing secret key material.
func (v WebhookVerifier) String() string {
	return fmt.Sprintf("WebhookVerifier{toleranceSecs: %d}", v.standard.ToleranceSecs())
}

// GoString formats v for %#v without exposing secret key material.
func (v WebhookVerifier) GoString() string {
	return fmt.Sprintf("polar.WebhookVerifier{toleranceSecs: %d}", v.standard.ToleranceSecs())
}

// Format implements [fmt.Formatter] so every fmt verb on both WebhookVerifier
// values and *WebhookVerifier pointers omits secret key material.
func (v WebhookVerifier) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, v.GoString())
		return
	}
	_, _ = io.WriteString(f, v.String())
}

// LogValue implements [slog.LogValuer] so structured logs never record key
// bytes for either values or pointers.
func (v WebhookVerifier) LogValue() slog.Value {
	return slog.GroupValue(slog.Uint64("tolerance_secs", v.standard.ToleranceSecs()))
}

// WebhookEvent is the decoded Polar webhook envelope. Unknown event types
// preserve their raw JSON data.
type WebhookEvent struct {
	// Type is the event name reported by Polar (for example "subscription.active").
	Type string
	// Timestamp is the optional event timestamp supplied in the JSON envelope.
	Timestamp *string
	// Data holds the raw JSON payload for the event.
	Data json.RawMessage
}

// ParseWebhookEvent decodes an authenticated webhook body or trusted fixture.
//
// For untrusted HTTP bodies, authenticate first with
// [WebhookVerifier.VerifyAndParse] or the laravelpolar.VerifyWebhook middleware.
func ParseWebhookEvent(body []byte) (*WebhookEvent, error) {
	obj, err := decodeJSONObject(body)
	if err != nil {
		return nil, ErrInvalidJSON
	}
	eventType, err := decodeRequiredString(obj, "type")
	if err != nil {
		return nil, ErrInvalidJSON
	}
	timestamp, err := decodeOptionalString(obj, "timestamp")
	if err != nil {
		return nil, ErrInvalidJSON
	}
	rawData, ok := obj["data"]
	if !ok {
		return nil, ErrInvalidJSON
	}
	return &WebhookEvent{
		Type:      eventType,
		Timestamp: timestamp,
		Data:      bytes.Clone(rawData),
	}, nil
}

// IsSubscriptionEvent reports whether e belongs to the "subscription."
// namespace with a nonempty event suffix.
func (e *WebhookEvent) IsSubscriptionEvent() bool {
	if e == nil {
		return false
	}
	suffix, ok := strings.CutPrefix(e.Type, "subscription.")
	return ok && suffix != ""
}

// AsSubscription decodes subscription data from e.Data, returning
// [ErrUnexpectedEventType] for non-subscription events.
func (e *WebhookEvent) AsSubscription() (*SubscriptionData, error) {
	if !e.IsSubscriptionEvent() {
		return nil, ErrUnexpectedEventType
	}
	var data SubscriptionData
	if err := decodeStrictJSON(e.Data, &data); err != nil {
		return nil, ErrInvalidJSON
	}
	return &data, nil
}

// CustomerRef holds nested customer fields included in a subscription webhook.
type CustomerRef struct {
	// ID is the Polar customer ID.
	ID *string `json:"id"`
	// ExternalID is the customer ID used by your application.
	ExternalID *string `json:"external_id"`
	// Email is the email address reported by Polar.
	Email *string `json:"email"`
}

// UnmarshalJSON decodes a nested customer reference strictly from a JSON object.
func (c *CustomerRef) UnmarshalJSON(data []byte) error {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return ErrInvalidJSON
	}
	id, err := decodeOptionalString(obj, "id")
	if err != nil {
		return ErrInvalidJSON
	}
	externalID, err := decodeOptionalString(obj, "external_id")
	if err != nil {
		return ErrInvalidJSON
	}
	email, err := decodeOptionalString(obj, "email")
	if err != nil {
		return ErrInvalidJSON
	}
	*c = CustomerRef{
		ID:         id,
		ExternalID: externalID,
		Email:      email,
	}
	return nil
}

// SubscriptionData holds typed fields decoded from a Polar subscription
// webhook payload.
type SubscriptionData struct {
	// ID is the Polar subscription ID.
	ID string `json:"id"`
	// Status is the subscription status reported in the payload.
	Status *string `json:"status"`
	// ProductID is the Polar product ID.
	ProductID *string `json:"product_id"`
	// CustomerID is the Polar customer ID from the subscription object.
	CustomerID *string `json:"customer_id"`
	// ExternalCustomerID is your application's customer ID on the subscription.
	ExternalCustomerID *string `json:"external_customer_id"`
	// Customer holds nested customer details, when present.
	Customer *CustomerRef `json:"customer"`
	// CurrentPeriodEnd is the end of the current billing period reported by Polar.
	CurrentPeriodEnd *string `json:"current_period_end"`
	// CancelAtPeriodEnd reports whether cancellation is scheduled at period end.
	CancelAtPeriodEnd *bool `json:"cancel_at_period_end"`
	// Metadata holds raw subscription metadata JSON. Omitted metadata is
	// represented as JSON null.
	Metadata json.RawMessage `json:"metadata"`
}

// UnmarshalJSON decodes a subscription payload and enforces that id is a
// present JSON string.
func (d *SubscriptionData) UnmarshalJSON(data []byte) error {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return ErrInvalidJSON
	}
	id, err := decodeRequiredString(obj, "id")
	if err != nil {
		return ErrInvalidJSON
	}
	status, err := decodeOptionalString(obj, "status")
	if err != nil {
		return ErrInvalidJSON
	}
	productID, err := decodeOptionalString(obj, "product_id")
	if err != nil {
		return ErrInvalidJSON
	}
	customerID, err := decodeOptionalString(obj, "customer_id")
	if err != nil {
		return ErrInvalidJSON
	}
	externalCustomerID, err := decodeOptionalString(obj, "external_customer_id")
	if err != nil {
		return ErrInvalidJSON
	}
	var customer *CustomerRef
	if rawCustomer, ok := obj["customer"]; ok && !isJSONNull(rawCustomer) {
		var ref CustomerRef
		if err := json.Unmarshal(rawCustomer, &ref); err != nil {
			return ErrInvalidJSON
		}
		customer = &ref
	}
	currentPeriodEnd, err := decodeOptionalString(obj, "current_period_end")
	if err != nil {
		return ErrInvalidJSON
	}
	cancelAtPeriodEnd, err := decodeOptionalBool(obj, "cancel_at_period_end")
	if err != nil {
		return ErrInvalidJSON
	}
	metadata := json.RawMessage("null")
	if rawMeta, ok := obj["metadata"]; ok {
		metadata = bytes.Clone(rawMeta)
	}
	*d = SubscriptionData{
		ID:                 id,
		Status:             status,
		ProductID:          productID,
		CustomerID:         customerID,
		ExternalCustomerID: externalCustomerID,
		Customer:           customer,
		CurrentPeriodEnd:   currentPeriodEnd,
		CancelAtPeriodEnd:  cancelAtPeriodEnd,
		Metadata:           metadata,
	}
	return nil
}
