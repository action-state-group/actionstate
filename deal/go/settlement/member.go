package settlement

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"strconv"
)

// LegMember is a settlement member (§4) with its members typed: what the
// builders here fill, and what Built.Typed reads from a Built's Member. An
// optional member a leg does not carry is nil; one it carries empty is not.
type LegMember struct {
	Version    string          `json:"version"`
	Leg        string          `json:"leg"`
	SealerRole string          `json:"sealer_role"`
	TermsRef   *string         `json:"terms_ref,omitzero"`
	ObservedAt *string         `json:"observed_at,omitzero"`
	Status     *string         `json:"status,omitzero"`
	Amount     *LegAmount      `json:"amount,omitzero"`
	Received   *LegAmount      `json:"received,omitzero"`
	ReceiveFee *LegAmount      `json:"receive_fee,omitzero"`
	RoutingFee *LegAmount      `json:"routing_fee,omitzero"`
	PaymentRef *LegPaymentRef  `json:"payment_ref,omitzero"`
	Delivery   *LegDelivery    `json:"delivery,omitzero"`
	Deliver    *LegDeliverable `json:"deliverable,omitzero"`
	ValidUntil *string         `json:"valid_until,omitzero"`
	Wrapped    []LegWrapped    `json:"wrapped,omitzero"`
}

// LegAmount is an exact amount (§6) as a leg writes it.
type LegAmount struct {
	Value      string `json:"value"`
	AssetCode  string `json:"assetCode"`
	AssetScale int    `json:"assetScale"`
}

// LegPaymentRef is a payment_ref: the type and value every one has, and the
// qualifiers of its type, which are members of the same object. Qualifiers
// are the string ones, Other any other JSON value (an unregistered type's).
type LegPaymentRef struct {
	Type       string
	Value      string
	Qualifiers map[string]string
	Other      map[string]json.RawMessage
}

// MarshalJSON is the reference as one object.
func (r LegPaymentRef) MarshalJSON() ([]byte, error) {
	members := map[string]json.RawMessage{}
	for name, value := range r.Other {
		members[name] = value
	}
	strings := map[string]string{"type": r.Type, "value": r.Value}
	for name, value := range r.Qualifiers {
		strings[name] = value
	}
	for name, value := range strings {
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		members[name] = raw
	}
	return json.Marshal(members)
}

// UnmarshalJSON reads the object; a member other than type and value, by
// their exact names, is a qualifier.
func (r *LegPaymentRef) UnmarshalJSON(data []byte) error {
	var members map[string]json.RawMessage
	if err := jsonv2.Unmarshal(data, &members); err != nil {
		return err
	}
	out := LegPaymentRef{}
	for name, raw := range members {
		if len(raw) == 0 || raw[0] != '"' {
			if name == "type" || name == "value" {
				return fmt.Errorf("payment_ref %s is not a string", name)
			}
			if out.Other == nil {
				out.Other = map[string]json.RawMessage{}
			}
			out.Other[name] = raw
			continue
		}
		var text string
		if err := jsonv2.Unmarshal(raw, &text); err != nil {
			return err
		}
		switch name {
		case "type":
			out.Type = text
		case "value":
			out.Value = text
		default:
			if out.Qualifiers == nil {
				out.Qualifiers = map[string]string{}
			}
			out.Qualifiers[name] = text
		}
	}
	*r = out
	return nil
}

// LegDelivery is a delivered leg's delivery (§5.4).
type LegDelivery struct {
	Direction      string  `json:"direction"`
	ContentDigest  *string `json:"content_digest,omitzero"`
	Carrier        *string `json:"carrier,omitzero"`
	Status         *string `json:"status,omitzero"`
	ShippedAt      *string `json:"shipped_at,omitzero"`
	DeliveredAt    *string `json:"delivered_at,omitzero"`
	TrackingDigest *string `json:"tracking_digest,omitzero"`
	AddressDigest  *string `json:"address_digest,omitzero"`
}

// LegDeliverable is a terms leg's deliverable (§5.1).
type LegDeliverable struct {
	ContentDigest     *string `json:"content_digest,omitzero"`
	DescriptionDigest *string `json:"description_digest,omitzero"`
}

// LegWrapped binds a wrapped object by digest.
type LegWrapped struct {
	Type      string  `json:"type"`
	DigestAlg string  `json:"digest_alg"`
	Digest    string  `json:"digest"`
	Content   *string `json:"content,omitzero"`
}

// present is a pointer to value, nil for none.
func present(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// Typed is the member JSON writes, read into LegMember. A member LegMember has
// no place for, under that exact name, is refused, and so are two members
// whose names JSON writes alike: none is dropped.
func (b Built) Typed() (LegMember, error) {
	raw, err := b.JSON()
	if err != nil {
		return LegMember{}, err
	}
	var m LegMember
	return m, jsonv2.Unmarshal(raw, &m, jsonv2.RejectUnknownMembers(true))
}

// publish makes m the leg's Member, the JSON object the verifier and
// NeverEnters read: maps and lists only, every string and member name as m
// holds it, numbers as json.Number. It refuses the leg if it would not verify.
func (b Built) publish(m LegMember) (Built, error) {
	member := map[string]any{"version": m.Version, "leg": m.Leg, "sealer_role": m.SealerRole}
	text := func(into map[string]any, name string, value *string) { //nolint:antislop // it writes into the objects of Built.Member, the exported map form of LegMember
		if value != nil {
			into[name] = *value
		}
	}
	text(member, "terms_ref", m.TermsRef)
	text(member, "observed_at", m.ObservedAt)
	text(member, "status", m.Status)
	text(member, "valid_until", m.ValidUntil)
	for name, amount := range map[string]*LegAmount{"amount": m.Amount, "received": m.Received, "receive_fee": m.ReceiveFee, "routing_fee": m.RoutingFee} {
		if amount != nil {
			member[name] = map[string]any{"value": amount.Value, "assetCode": amount.AssetCode, "assetScale": json.Number(strconv.Itoa(amount.AssetScale))}
		}
	}
	if r := m.PaymentRef; r != nil {
		ref := map[string]any{"type": r.Type, "value": r.Value}
		for name, value := range r.Qualifiers {
			ref[name] = value
		}
		member["payment_ref"] = ref
	}
	if d := m.Delivery; d != nil {
		delivery := map[string]any{"direction": d.Direction}
		text(delivery, "content_digest", d.ContentDigest)
		text(delivery, "carrier", d.Carrier)
		text(delivery, "status", d.Status)
		text(delivery, "shipped_at", d.ShippedAt)
		text(delivery, "delivered_at", d.DeliveredAt)
		text(delivery, "tracking_digest", d.TrackingDigest)
		text(delivery, "address_digest", d.AddressDigest)
		member["delivery"] = delivery
	}
	if d := m.Deliver; d != nil {
		deliverable := map[string]any{}
		text(deliverable, "content_digest", d.ContentDigest)
		text(deliverable, "description_digest", d.DescriptionDigest)
		member["deliverable"] = deliverable
	}
	if m.Wrapped != nil {
		wrapped := make([]any, len(m.Wrapped))
		for i, w := range m.Wrapped {
			entry := map[string]any{"type": w.Type, "digest_alg": w.DigestAlg, "digest": w.Digest}
			text(entry, "content", w.Content)
			wrapped[i] = entry
		}
		member["wrapped"] = wrapped
	}
	b.Member = member
	return b, b.check()
}
