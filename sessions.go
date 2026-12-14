package polar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

type metadataKind uint8

const (
	metadataUnset metadataKind = iota
	metadataString
	metadataInt
	metadataBool
)

// MetadataValue is a typed JSON scalar attached to a [CreateCheckoutRequest]:
// string, signed 64-bit integer, or boolean.
type MetadataValue struct {
	kind    metadataKind
	strVal  string
	intVal  int64
	boolVal bool
}

// MetadataString creates a string [MetadataValue].
func MetadataString(v string) MetadataValue {
	return MetadataValue{kind: metadataString, strVal: v}
}

// MetadataInt creates a signed integer [MetadataValue].
func MetadataInt(v int64) MetadataValue {
	return MetadataValue{kind: metadataInt, intVal: v}
}

// MetadataBool creates a boolean [MetadataValue].
func MetadataBool(v bool) MetadataValue {
	return MetadataValue{kind: metadataBool, boolVal: v}
}

// Valid reports whether v was constructed with [MetadataString], [MetadataInt],
// or [MetadataBool].
func (v MetadataValue) Valid() bool {
	return v.kind != metadataUnset
}

// AsString returns the string value if v holds a string.
func (v MetadataValue) AsString() (string, bool) {
	if v.kind != metadataString {
		return "", false
	}
	return v.strVal, true
}

// AsInt returns the integer value if v holds an integer.
func (v MetadataValue) AsInt() (int64, bool) {
	if v.kind != metadataInt {
		return 0, false
	}
	return v.intVal, true
}

// AsBool returns the boolean value if v holds a boolean.
func (v MetadataValue) AsBool() (bool, bool) {
	if v.kind != metadataBool {
		return false, false
	}
	return v.boolVal, true
}

// MarshalJSON encodes v as a JSON string, integer, or boolean.
func (v MetadataValue) MarshalJSON() ([]byte, error) {
	switch v.kind {
	case metadataString:
		return json.Marshal(v.strVal)
	case metadataInt:
		return json.Marshal(v.intVal)
	case metadataBool:
		return json.Marshal(v.boolVal)
	default:
		return nil, &FieldError{Field: "metadata", Err: ErrInvalidRequest}
	}
}

// UnmarshalJSON decodes a JSON string, signed 64-bit integer, or boolean into v.
func (v *MetadataValue) UnmarshalJSON(data []byte) error {
	if !utf8.Valid(data) {
		return ErrInvalidJSON
	}
	trimmed := trimJSONSpace(data)
	if len(trimmed) == 0 {
		return ErrInvalidJSON
	}
	switch {
	case trimmed[0] == '"':
		if hasUnpairedSurrogateEscape(trimmed) {
			return ErrInvalidJSON
		}
		var s string
		if err := decodeStrictJSON(trimmed, &s); err != nil {
			return ErrInvalidJSON
		}
		*v = MetadataString(s)
		return nil
	case bytes.Equal(trimmed, []byte("true")) || bytes.Equal(trimmed, []byte("false")):
		var b bool
		if err := decodeStrictJSON(trimmed, &b); err != nil {
			return ErrInvalidJSON
		}
		*v = MetadataBool(b)
		return nil
	case trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9'):
		var n int64
		if err := decodeStrictJSON(trimmed, &n); err != nil {
			return ErrInvalidJSON
		}
		*v = MetadataInt(n)
		return nil
	default:
		return ErrInvalidJSON
	}
}

// CreateCheckoutRequest holds parameters for POST /v1/checkouts/.
// All With* methods return an updated copy so request templates can be reused
// safely across goroutines.
type CreateCheckoutRequest struct {
	products           []string
	externalCustomerID *string
	customerEmail      *string
	customerName       *string
	successURL         *string
	returnURL          *string
	allowDiscountCodes *bool
	discountID         *string
	metadata           map[string]MetadataValue
}

// NewCheckoutRequest creates a checkout request with an ordered list of Polar
// product IDs. Polar selects the first product initially.
func NewCheckoutRequest(products ...string) *CreateCheckoutRequest {
	return &CreateCheckoutRequest{
		products: slices.Clone(products),
	}
}

// NewSingleProductCheckoutRequest creates a checkout request for one product.
func NewSingleProductCheckoutRequest(productID string) *CreateCheckoutRequest {
	return NewCheckoutRequest(productID)
}

func (r *CreateCheckoutRequest) clone() *CreateCheckoutRequest {
	if r == nil {
		return &CreateCheckoutRequest{}
	}
	cp := *r
	cp.products = slices.Clone(r.products)
	cp.externalCustomerID = cloneStringPtr(r.externalCustomerID)
	cp.customerEmail = cloneStringPtr(r.customerEmail)
	cp.customerName = cloneStringPtr(r.customerName)
	cp.successURL = cloneStringPtr(r.successURL)
	cp.returnURL = cloneStringPtr(r.returnURL)
	cp.allowDiscountCodes = cloneBoolPtr(r.allowDiscountCodes)
	cp.discountID = cloneStringPtr(r.discountID)
	if r.metadata != nil {
		cp.metadata = maps.Clone(r.metadata)
	}
	return &cp
}

// WithExternalCustomerID returns a copy with the application's customer ID set.
func (r *CreateCheckoutRequest) WithExternalCustomerID(value string) *CreateCheckoutRequest {
	cp := r.clone()
	cp.externalCustomerID = &value
	return cp
}

// WithCustomerEmail returns a copy with the prefilled customer email set.
func (r *CreateCheckoutRequest) WithCustomerEmail(value string) *CreateCheckoutRequest {
	cp := r.clone()
	cp.customerEmail = &value
	return cp
}

// WithCustomerName returns a copy with the prefilled customer name set.
func (r *CreateCheckoutRequest) WithCustomerName(value string) *CreateCheckoutRequest {
	cp := r.clone()
	cp.customerName = &value
	return cp
}

// WithSuccessURL returns a copy with the post-payment redirect URL set.
// The URL may include Polar's {CHECKOUT_ID} placeholder.
func (r *CreateCheckoutRequest) WithSuccessURL(value string) *CreateCheckoutRequest {
	cp := r.clone()
	cp.successURL = &value
	return cp
}

// WithReturnURL returns a copy with the URL for returning from checkout set.
func (r *CreateCheckoutRequest) WithReturnURL(value string) *CreateCheckoutRequest {
	cp := r.clone()
	cp.returnURL = &value
	return cp
}

// WithAllowDiscountCodes returns a copy setting whether customers can enter
// discount codes.
func (r *CreateCheckoutRequest) WithAllowDiscountCodes(value bool) *CreateCheckoutRequest {
	cp := r.clone()
	cp.allowDiscountCodes = &value
	return cp
}

// WithDiscountID returns a copy applying a discount by its Polar ID.
func (r *CreateCheckoutRequest) WithDiscountID(value string) *CreateCheckoutRequest {
	cp := r.clone()
	cp.discountID = &value
	return cp
}

// WithMetadata returns a copy with metadata key set to value, replacing any
// previous value for the same key.
func (r *CreateCheckoutRequest) WithMetadata(key string, value MetadataValue) *CreateCheckoutRequest {
	cp := r.clone()
	if cp.metadata == nil {
		cp.metadata = make(map[string]MetadataValue)
	}
	cp.metadata[key] = value
	return cp
}

// MarshalJSON encodes the checkout request in Polar's REST API JSON schema.
func (r CreateCheckoutRequest) MarshalJSON() ([]byte, error) {
	type wire struct {
		Products           []string                 `json:"products"`
		ExternalCustomerID *string                  `json:"external_customer_id,omitempty"`
		CustomerEmail      *string                  `json:"customer_email,omitempty"`
		CustomerName       *string                  `json:"customer_name,omitempty"`
		SuccessURL         *string                  `json:"success_url,omitempty"`
		ReturnURL          *string                  `json:"return_url,omitempty"`
		AllowDiscountCodes *bool                    `json:"allow_discount_codes,omitempty"`
		DiscountID         *string                  `json:"discount_id,omitempty"`
		Metadata           map[string]MetadataValue `json:"metadata,omitempty"`
	}
	products := r.products
	if products == nil {
		products = []string{}
	}
	return json.Marshal(wire{
		Products:           products,
		ExternalCustomerID: r.externalCustomerID,
		CustomerEmail:      r.customerEmail,
		CustomerName:       r.customerName,
		SuccessURL:         r.successURL,
		ReturnURL:          r.returnURL,
		AllowDiscountCodes: r.allowDiscountCodes,
		DiscountID:         r.discountID,
		Metadata:           r.metadata,
	})
}

func (r *CreateCheckoutRequest) validate() error {
	if r == nil || len(r.products) == 0 {
		return &FieldError{Field: "products", Err: ErrInvalidRequest}
	}
	for _, id := range r.products {
		if strings.TrimSpace(id) == "" {
			return &FieldError{Field: "products", Err: ErrInvalidRequest}
		}
	}
	if r.successURL != nil {
		replaced := strings.ReplaceAll(*r.successURL, "{CHECKOUT_ID}", "checkout-id")
		if _, _, err := parseHTTPURL(replaced, "success_url"); err != nil {
			return err
		}
	}
	if r.returnURL != nil {
		if _, _, err := parseHTTPURL(*r.returnURL, "return_url"); err != nil {
			return err
		}
	}
	for _, v := range r.metadata {
		if !v.Valid() {
			return &FieldError{Field: "metadata", Err: ErrInvalidRequest}
		}
	}
	return nil
}

// CheckoutSession is a checkout session returned by Polar.
//
// Sensitive fields (the hosted checkout URL and client secret) are stored
// behind an unexported closure accessed via [CheckoutSession.URL] and
// [CheckoutSession.ClientSecret], so direct or nested fmt formatting,
// diagnostic verbs, encoding/json serialization, and slog JSON/text handlers
// never leak them.
type CheckoutSession struct {
	// ID is the Polar checkout session ID.
	ID string `json:"id"`
	// Status is the status reported by Polar.
	Status string `json:"status"`
	// CustomerID is the Polar customer ID, when associated.
	CustomerID *string `json:"customer_id,omitempty"`
	// ExternalCustomerID is the customer ID used by your application.
	ExternalCustomerID *string `json:"external_customer_id,omitempty"`
	// SuccessURL is the configured post-payment URL.
	SuccessURL *string `json:"success_url,omitempty"`
	// ExpiresAt is the expiration timestamp returned by Polar.
	ExpiresAt *string `json:"expires_at,omitempty"`
	// Amount is the amount before discounts and taxes, in minor currency units.
	Amount *int64 `json:"amount,omitempty"`
	// Currency is the currency code reported by Polar.
	Currency    *string `json:"currency,omitempty"`
	credentials func() (string, *string)
}

// NewCheckoutSession constructs a [CheckoutSession] with redacted URL storage,
// primarily for tests and custom callers.
func NewCheckoutSession(id, status, hostedURL string) *CheckoutSession {
	return &CheckoutSession{
		ID:          id,
		Status:      status,
		credentials: func() (string, *string) { return hostedURL, nil },
	}
}

// URL returns the hosted checkout URL.
func (s *CheckoutSession) URL() string {
	if s == nil || s.credentials == nil {
		return ""
	}
	u, _ := s.credentials()
	return u
}

// ClientSecret returns the checkout client secret and reports whether Polar
// supplied one.
func (s *CheckoutSession) ClientSecret() (string, bool) {
	if s == nil || s.credentials == nil {
		return "", false
	}
	_, secret := s.credentials()
	if secret == nil {
		return "", false
	}
	return *secret, true
}

// UnmarshalJSON decodes a Polar checkout session and enforces required string
// fields (id, url, status) without duplicate JSON keys.
func (s *CheckoutSession) UnmarshalJSON(data []byte) error {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return err
	}
	id, err := decodeRequiredString(obj, "id")
	if err != nil {
		return err
	}
	u, err := decodeRequiredString(obj, "url")
	if err != nil {
		return err
	}
	status, err := decodeRequiredString(obj, "status")
	if err != nil {
		return err
	}
	clientSecret, err := decodeOptionalString(obj, "client_secret")
	if err != nil {
		return err
	}
	customerID, err := decodeOptionalString(obj, "customer_id")
	if err != nil {
		return err
	}
	externalCustomerID, err := decodeOptionalString(obj, "external_customer_id")
	if err != nil {
		return err
	}
	successURL, err := decodeOptionalString(obj, "success_url")
	if err != nil {
		return err
	}
	expiresAt, err := decodeOptionalString(obj, "expires_at")
	if err != nil {
		return err
	}
	amount, err := decodeOptionalInt64(obj, "amount")
	if err != nil {
		return err
	}
	currency, err := decodeOptionalString(obj, "currency")
	if err != nil {
		return err
	}
	storedSecret := cloneStringPtr(clientSecret)
	*s = CheckoutSession{
		ID:                 id,
		Status:             status,
		CustomerID:         customerID,
		ExternalCustomerID: externalCustomerID,
		SuccessURL:         successURL,
		ExpiresAt:          expiresAt,
		Amount:             amount,
		Currency:           currency,
		credentials:        func() (string, *string) { return u, storedSecret },
	}
	return nil
}

// RedirectURL validates and returns the hosted checkout URL as an HTTPS URL
// free of userinfo, control characters, whitespace, and backslashes.
func (s *CheckoutSession) RedirectURL() (string, error) {
	if s == nil {
		return "", &FieldError{Field: "url", Err: ErrInvalidURL}
	}
	return parseHTTPSRedirectURL(s.URL(), "url")
}

// String formats s without exposing sensitive fields.
func (s CheckoutSession) String() string {
	return fmt.Sprintf("CheckoutSession{id: %q, status: %q}", s.ID, s.Status)
}

// GoString formats s for %#v without exposing sensitive fields.
func (s CheckoutSession) GoString() string {
	return fmt.Sprintf("polar.CheckoutSession{ID: %q, Status: %q}", s.ID, s.Status)
}

// Format implements [fmt.Formatter] so every fmt verb on both CheckoutSession
// values and *CheckoutSession pointers omits URL and ClientSecret.
func (s CheckoutSession) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, s.GoString())
		return
	}
	_, _ = io.WriteString(f, s.String())
}

// LogValue implements [slog.LogValuer] so structured logs never record URL or
// ClientSecret for either values or pointers.
func (s CheckoutSession) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("id", s.ID),
		slog.String("status", s.Status),
	)
}

type customerIdentifierKind uint8

const (
	customerIDUnset customerIdentifierKind = iota
	customerIDPolar
	customerIDExternal
)

// CreateCustomerSessionRequest holds parameters for POST /v1/customer-sessions/.
// All With* methods return an updated copy safe for concurrent reuse.
type CreateCustomerSessionRequest struct {
	kind      customerIdentifierKind
	id        string
	returnURL *string
}

// NewCustomerSessionRequestForCustomerID creates a portal session request
// identifying the customer by their Polar customer ID.
func NewCustomerSessionRequestForCustomerID(id string) *CreateCustomerSessionRequest {
	return &CreateCustomerSessionRequest{
		kind: customerIDPolar,
		id:   id,
	}
}

// NewCustomerSessionRequestForExternalCustomerID creates a portal session
// request identifying the customer by your application's customer ID.
func NewCustomerSessionRequestForExternalCustomerID(id string) *CreateCustomerSessionRequest {
	return &CreateCustomerSessionRequest{
		kind: customerIDExternal,
		id:   id,
	}
}

// WithReturnURL returns a copy with the URL for returning from the customer
// portal set.
func (r *CreateCustomerSessionRequest) WithReturnURL(rawURL string) *CreateCustomerSessionRequest {
	if r == nil {
		return &CreateCustomerSessionRequest{returnURL: &rawURL}
	}
	cp := *r
	cp.returnURL = &rawURL
	return &cp
}

// MarshalJSON encodes the customer session request in Polar's REST API JSON schema.
func (r CreateCustomerSessionRequest) MarshalJSON() ([]byte, error) {
	switch r.kind {
	case customerIDPolar:
		type wire struct {
			CustomerID string  `json:"customer_id"`
			ReturnURL  *string `json:"return_url,omitempty"`
		}
		return json.Marshal(wire{CustomerID: r.id, ReturnURL: r.returnURL})
	case customerIDExternal:
		type wire struct {
			ExternalCustomerID string  `json:"external_customer_id"`
			ReturnURL          *string `json:"return_url,omitempty"`
		}
		return json.Marshal(wire{ExternalCustomerID: r.id, ReturnURL: r.returnURL})
	default:
		return nil, &FieldError{Field: "customer_id", Err: ErrInvalidRequest}
	}
}

func (r *CreateCustomerSessionRequest) validate() error {
	if r == nil {
		return &FieldError{Field: "customer_id", Err: ErrInvalidRequest}
	}
	var field string
	switch r.kind {
	case customerIDPolar:
		field = "customer_id"
	case customerIDExternal:
		field = "external_customer_id"
	default:
		return &FieldError{Field: "customer_id", Err: ErrInvalidRequest}
	}
	if strings.TrimSpace(r.id) == "" {
		return &FieldError{Field: field, Err: ErrInvalidRequest}
	}
	if r.returnURL != nil {
		if _, _, err := parseHTTPURL(*r.returnURL, "return_url"); err != nil {
			return err
		}
	}
	return nil
}

// CustomerSession is a customer portal session returned by Polar.
//
// Sensitive fields (the session token and pre-authenticated portal URL) are
// stored behind an unexported closure accessed via [CustomerSession.Token] and
// [CustomerSession.CustomerPortalURL], so direct or nested fmt formatting,
// diagnostic verbs, encoding/json serialization, and slog JSON/text handlers
// never leak them.
type CustomerSession struct {
	// ID is the Polar customer session ID.
	ID string `json:"id"`
	// ExpiresAt is the expiration timestamp returned by Polar.
	ExpiresAt *string `json:"expires_at,omitempty"`
	// CustomerID is the Polar customer ID.
	CustomerID  string `json:"customer_id"`
	credentials func() (string, string)
}

// NewCustomerSession constructs a [CustomerSession] with redacted credential
// storage, primarily for tests and custom callers.
func NewCustomerSession(id, customerID, token, customerPortalURL string) *CustomerSession {
	return &CustomerSession{
		ID:          id,
		CustomerID:  customerID,
		credentials: func() (string, string) { return token, customerPortalURL },
	}
}

// Token returns the customer portal session authentication token.
func (s *CustomerSession) Token() string {
	if s == nil || s.credentials == nil {
		return ""
	}
	token, _ := s.credentials()
	return token
}

// CustomerPortalURL returns the pre-authenticated customer portal URL.
func (s *CustomerSession) CustomerPortalURL() string {
	if s == nil || s.credentials == nil {
		return ""
	}
	_, portalURL := s.credentials()
	return portalURL
}

// UnmarshalJSON decodes a Polar customer session and enforces required string
// fields (id, token, customer_portal_url, customer_id) without duplicate JSON keys.
func (s *CustomerSession) UnmarshalJSON(data []byte) error {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return err
	}
	id, err := decodeRequiredString(obj, "id")
	if err != nil {
		return err
	}
	token, err := decodeRequiredString(obj, "token")
	if err != nil {
		return err
	}
	portalURL, err := decodeRequiredString(obj, "customer_portal_url")
	if err != nil {
		return err
	}
	customerID, err := decodeRequiredString(obj, "customer_id")
	if err != nil {
		return err
	}
	expiresAt, err := decodeOptionalString(obj, "expires_at")
	if err != nil {
		return err
	}
	*s = CustomerSession{
		ID:          id,
		ExpiresAt:   expiresAt,
		CustomerID:  customerID,
		credentials: func() (string, string) { return token, portalURL },
	}
	return nil
}

// RedirectURL validates and returns the customer portal URL as an HTTPS URL
// free of userinfo, control characters, whitespace, and backslashes.
func (s *CustomerSession) RedirectURL() (string, error) {
	if s == nil {
		return "", &FieldError{Field: "customer_portal_url", Err: ErrInvalidURL}
	}
	return parseHTTPSRedirectURL(s.CustomerPortalURL(), "customer_portal_url")
}

// String formats s without exposing sensitive token or portal URL fields.
func (s CustomerSession) String() string {
	if s.ExpiresAt == nil {
		return fmt.Sprintf("CustomerSession{id: %q, expiresAt: nil}", s.ID)
	}
	return fmt.Sprintf("CustomerSession{id: %q, expiresAt: %q}", s.ID, *s.ExpiresAt)
}

// GoString formats s for %#v without exposing sensitive token or portal URL
// fields.
func (s CustomerSession) GoString() string {
	if s.ExpiresAt == nil {
		return fmt.Sprintf("polar.CustomerSession{ID: %q, ExpiresAt: nil}", s.ID)
	}
	return fmt.Sprintf("polar.CustomerSession{ID: %q, ExpiresAt: %q}", s.ID, *s.ExpiresAt)
}

// Format implements [fmt.Formatter] so every fmt verb on both CustomerSession
// values and *CustomerSession pointers omits Token and CustomerPortalURL.
func (s CustomerSession) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, s.GoString())
		return
	}
	_, _ = io.WriteString(f, s.String())
}

// LogValue implements [slog.LogValuer] so structured logs never record Token or
// CustomerPortalURL for either values or pointers.
func (s CustomerSession) LogValue() slog.Value {
	if s.ExpiresAt == nil {
		return slog.GroupValue(slog.String("id", s.ID))
	}
	return slog.GroupValue(
		slog.String("id", s.ID),
		slog.String("expires_at", *s.ExpiresAt),
	)
}

func cloneStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
