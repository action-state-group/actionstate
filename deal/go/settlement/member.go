package settlement

import (
	"bytes"
	"encoding/json"
)

// LegMember is a settlement member (§4) with its members typed: what the
// builders here fill, and what Built.Typed reads from a Built's Member. A
// member a leg does not carry is nil.
type LegMember struct {
	Version    string          `json:"version"`
	Leg        string          `json:"leg"`
	SealerRole string          `json:"sealer_role"`
	TermsRef   *string         `json:"terms_ref,omitempty"`
	ObservedAt *string         `json:"observed_at,omitempty"`
	Status     *string         `json:"status,omitempty"`
	Amount     *LegAmount      `json:"amount,omitempty"`
	Received   *LegAmount      `json:"received,omitempty"`
	ReceiveFee *LegAmount      `json:"receive_fee,omitempty"`
	RoutingFee *LegAmount      `json:"routing_fee,omitempty"`
	PaymentRef *LegPaymentRef  `json:"payment_ref,omitempty"`
	Delivery   *LegDelivery    `json:"delivery,omitempty"`
	Deliver    *LegDeliverable `json:"deliverable,omitempty"`
	ValidUntil *string         `json:"valid_until,omitempty"`
	Wrapped    []LegWrapped    `json:"wrapped,omitempty"`
}

// LegAmount is an exact amount (§6) as a leg writes it.
type LegAmount struct {
	Value      string `json:"value"`
	AssetCode  string `json:"assetCode"`
	AssetScale int    `json:"assetScale"`
}

// LegPaymentRef is a payment_ref: the type and value every one has, and the
// qualifiers of its type, which are members of the same object.
type LegPaymentRef struct {
	Type       string
	Value      string
	Qualifiers map[string]json.RawMessage
}

// MarshalJSON is the reference as one object.
func (r LegPaymentRef) MarshalJSON() ([]byte, error) {
	members := map[string]json.RawMessage{}
	for name, value := range r.Qualifiers {
		members[name] = value
	}
	for name, value := range map[string]string{"type": r.Type, "value": r.Value} {
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		members[name] = raw
	}
	return json.Marshal(members)
}

// UnmarshalJSON reads the object; a member other than type and value is a
// qualifier.
func (r *LegPaymentRef) UnmarshalJSON(data []byte) error {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return err
	}
	var head struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	delete(members, "type")
	delete(members, "value")
	*r = LegPaymentRef{Type: head.Type, Value: head.Value}
	if len(members) > 0 {
		r.Qualifiers = members
	}
	return nil
}

// LegDelivery is a delivered leg's delivery (§5.4).
type LegDelivery struct {
	Direction      string `json:"direction"`
	ContentDigest  string `json:"content_digest,omitempty"`
	Carrier        string `json:"carrier,omitempty"`
	Status         string `json:"status,omitempty"`
	ShippedAt      string `json:"shipped_at,omitempty"`
	DeliveredAt    string `json:"delivered_at,omitempty"`
	TrackingDigest string `json:"tracking_digest,omitempty"`
	AddressDigest  string `json:"address_digest,omitempty"`
}

// LegDeliverable is a terms leg's deliverable (§5.1).
type LegDeliverable struct {
	ContentDigest     string `json:"content_digest,omitempty"`
	DescriptionDigest string `json:"description_digest,omitempty"`
}

// LegWrapped binds a wrapped object by digest.
type LegWrapped struct {
	Type      string  `json:"type"`
	DigestAlg string  `json:"digest_alg"`
	Digest    string  `json:"digest"`
	Content   *string `json:"content,omitempty"`
}

// Typed is Member read into LegMember. A member LegMember has no place for is
// refused: none is dropped.
func (b Built) Typed() (LegMember, error) {
	raw, err := json.Marshal(b.Member)
	if err != nil {
		return LegMember{}, err
	}
	var m LegMember
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return m, decoder.Decode(&m)
}

// publish makes m the leg's Member, the JSON object the verifier and
// NeverEnters read (numbers kept as written, and no Go type of this package in
// it), and refuses the leg if it would not verify.
func (b Built) publish(m LegMember) (Built, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return Built{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&b.Member); err != nil {
		return Built{}, err
	}
	return b, b.check()
}
