package polar

import (
	"encoding/json"
	"maps"
	"slices"
)

// SubscriptionStatus represents a Polar subscription status while preserving
// any unknown or future status strings sent by Polar.
type SubscriptionStatus string

const (
	// StatusIncomplete indicates the subscription is awaiting activation.
	StatusIncomplete SubscriptionStatus = "incomplete"
	// StatusIncompleteExpired indicates the subscription expired before activation.
	StatusIncompleteExpired SubscriptionStatus = "incomplete_expired"
	// StatusTrialing indicates the subscription is in its trial period.
	StatusTrialing SubscriptionStatus = "trialing"
	// StatusActive indicates the subscription is active.
	StatusActive SubscriptionStatus = "active"
	// StatusPastDue indicates the subscription has an overdue payment.
	StatusPastDue SubscriptionStatus = "past_due"
	// StatusCanceled indicates the subscription was canceled.
	StatusCanceled SubscriptionStatus = "canceled"
	// StatusUnpaid indicates the subscription is unpaid.
	StatusUnpaid SubscriptionStatus = "unpaid"
	// StatusPaused indicates the subscription is paused.
	StatusPaused SubscriptionStatus = "paused"
	// StatusRevoked indicates the subscription was revoked.
	StatusRevoked SubscriptionStatus = "revoked"
)

// String returns the raw Polar status string.
func (s SubscriptionStatus) String() string {
	return string(s)
}

// IsInactive reports whether tier mapping uses the configured inactive tier for
// this status (revoked, paused, incomplete_expired, or unpaid).
func (s SubscriptionStatus) IsInactive() bool {
	switch s {
	case StatusRevoked, StatusPaused, StatusIncompleteExpired, StatusUnpaid:
		return true
	default:
		return false
	}
}

var defaultMetadataCustomerKeys = []string{"user_id", "userId"}

// ProductTierMap configures product-to-tier mapping and external customer ID
// extraction for [ProductTierMap.NormalizeSubscription].
//
// All builder methods return an updated copy so maps can be safely shared
// across goroutines. A zero-value ProductTierMap has no product mappings or
// fallback tiers and uses the default metadata customer keys ("user_id",
// "userId").
type ProductTierMap struct {
	products             map[string]string
	defaultTier          *string
	inactiveTier         *string
	metadataCustomerKeys []string
	customMetadataKeys   bool
}

// NewProductTierMap creates an empty [ProductTierMap] with default metadata
// lookup keys ("user_id", "userId").
func NewProductTierMap() *ProductTierMap {
	return &ProductTierMap{}
}

func (m *ProductTierMap) clone() *ProductTierMap {
	if m == nil {
		return &ProductTierMap{}
	}
	cp := &ProductTierMap{
		defaultTier:        cloneStringPtr(m.defaultTier),
		inactiveTier:       cloneStringPtr(m.inactiveTier),
		customMetadataKeys: m.customMetadataKeys,
	}
	if m.products != nil {
		cp.products = maps.Clone(m.products)
	}
	if m.customMetadataKeys {
		cp.metadataCustomerKeys = slices.Clone(m.metadataCustomerKeys)
	}
	return cp
}

// MapProduct returns a copy associating productID with tier, replacing any
// previous mapping for productID.
func (m *ProductTierMap) MapProduct(productID, tier string) *ProductTierMap {
	cp := m.clone()
	if cp.products == nil {
		cp.products = make(map[string]string)
	}
	cp.products[productID] = tier
	return cp
}

// WithDefaultTier returns a copy setting the fallback tier used for
// non-inactive subscriptions whose product has no explicit mapping.
func (m *ProductTierMap) WithDefaultTier(tier string) *ProductTierMap {
	cp := m.clone()
	cp.defaultTier = &tier
	return cp
}

// WithInactiveTier returns a copy setting the tier used for revoked, paused,
// unpaid, and expired incomplete subscriptions.
func (m *ProductTierMap) WithInactiveTier(tier string) *ProductTierMap {
	cp := m.clone()
	cp.inactiveTier = &tier
	return cp
}

// WithMetadataCustomerKeys returns a copy replacing the ordered metadata keys
// consulted when neither customer.external_id nor external_customer_id is set.
// Passing no keys disables metadata fallback lookup.
func (m *ProductTierMap) WithMetadataCustomerKeys(keys ...string) *ProductTierMap {
	cp := m.clone()
	cp.customMetadataKeys = true
	cp.metadataCustomerKeys = slices.Clone(keys)
	return cp
}

// TierForProduct looks up the tier explicitly associated with productID.
func (m *ProductTierMap) TierForProduct(productID string) (string, bool) {
	if m == nil || m.products == nil {
		return "", false
	}
	tier, ok := m.products[productID]
	return tier, ok
}

func (m *ProductTierMap) effectiveMetadataKeys() []string {
	if m == nil || !m.customMetadataKeys {
		return defaultMetadataCustomerKeys
	}
	return m.metadataCustomerKeys
}

// NormalizedSubscriptionSync holds subscription state resolved from an
// authenticated Polar webhook event and ready to apply to application records.
type NormalizedSubscriptionSync struct {
	// ExternalID is the Polar subscription ID.
	ExternalID string
	// CustomerID is the Polar customer ID.
	CustomerID *string
	// ExternalCustomerID is your application's customer ID.
	ExternalCustomerID *string
	// ProductID is the Polar product ID.
	ProductID *string
	// Status is the resolved subscription status.
	Status SubscriptionStatus
	// Tier is the tier selected by the configured product mapping and fallbacks.
	Tier *string
	// CurrentPeriodEnd is the end of the current billing period reported by Polar.
	CurrentPeriodEnd *string
	// CancelAtPeriodEnd reports whether the subscription cancels at period end.
	CancelAtPeriodEnd bool
}

// NormalizeSubscription resolves status, customer identifiers, and tier from an
// authenticated subscription [WebhookEvent].
func (m *ProductTierMap) NormalizeSubscription(event *WebhookEvent) (*NormalizedSubscriptionSync, error) {
	data, err := event.AsSubscription()
	if err != nil {
		return nil, err
	}

	var status SubscriptionStatus
	switch event.Type {
	case "subscription.revoked":
		status = StatusRevoked
	case "subscription.paused":
		status = StatusPaused
	case "subscription.canceled":
		status = StatusCanceled
	case "subscription.active":
		status = StatusActive
	case "subscription.resumed":
		switch {
		case data.Status != nil && *data.Status == "trialing":
			status = StatusTrialing
		case data.Status != nil && *data.Status != "paused" && *data.Status != "":
			status = SubscriptionStatus(*data.Status)
		default:
			status = StatusActive
		}
	default:
		if data.Status != nil {
			status = SubscriptionStatus(*data.Status)
		}
	}

	var tier *string
	if status.IsInactive() {
		if m != nil {
			tier = cloneStringPtr(m.inactiveTier)
		}
	} else {
		if data.ProductID != nil {
			if mapped, ok := m.TierForProduct(*data.ProductID); ok {
				tier = &mapped
			}
		}
		if tier == nil && m != nil {
			tier = cloneStringPtr(m.defaultTier)
		}
	}

	customerID := cloneStringPtr(data.CustomerID)
	if customerID == nil && data.Customer != nil {
		customerID = cloneStringPtr(data.Customer.ID)
	}

	var externalCustomerID *string
	if data.Customer != nil && data.Customer.ExternalID != nil {
		externalCustomerID = cloneStringPtr(data.Customer.ExternalID)
	} else if data.ExternalCustomerID != nil {
		externalCustomerID = cloneStringPtr(data.ExternalCustomerID)
	} else {
		externalCustomerID = extractMetadataCustomerID(data.Metadata, m.effectiveMetadataKeys())
	}

	cancelAtPeriodEnd := false
	if data.CancelAtPeriodEnd != nil {
		cancelAtPeriodEnd = *data.CancelAtPeriodEnd
	}

	return &NormalizedSubscriptionSync{
		ExternalID:         data.ID,
		CustomerID:         customerID,
		ExternalCustomerID: externalCustomerID,
		ProductID:          cloneStringPtr(data.ProductID),
		Status:             status,
		Tier:               tier,
		CurrentPeriodEnd:   cloneStringPtr(data.CurrentPeriodEnd),
		CancelAtPeriodEnd:  cancelAtPeriodEnd,
	}, nil
}

func extractMetadataCustomerID(metadata json.RawMessage, keys []string) *string {
	if len(metadata) == 0 || len(keys) == 0 {
		return nil
	}
	obj, err := decodeJSONObject(metadata)
	if err != nil {
		return nil
	}
	for _, key := range keys {
		s, err := decodeRequiredString(obj, key)
		if err == nil && s != "" {
			return &s
		}
	}
	return nil
}
