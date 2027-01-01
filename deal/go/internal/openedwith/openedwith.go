// SPDX-License-Identifier: Apache-2.0

// Package openedwith is what a deal was opened with (actionstate#4320), as
// the x-deal-v1 records and keep copies carry it. It is internal: the module
// reads and writes these members, and adds no name to its library.
package openedwith

// With is the four values a deal was opened with (PROFILE §5): its type, its
// channel, its way to pay (rail) and whether that is refundable. Each is
// committed under a nonce of its own, so one can be opened without the
// others, and each says whose word it is. All four are always there: a value
// nobody gave is committed as NotKnown, and looks like any other.
type With struct {
	DealType   Value `json:"deal_type"`
	Channel    Value `json:"channel"`
	Rail       Value `json:"rail"`
	Refundable Value `json:"refundable"`
}

// Value is one value of With: the sha256-jcs-nonce256 commitment of its
// text, and whose word the text is, the agent of the intent's party_role as
// it read it. It is never the counterparty's word or a verified one.
type Value struct {
	Commitment string `json:"commitment"`
	SaidBy     string `json:"said_by"`
}

// Texts are the openings of With's commitments, each of the library's
// opening type.
type Texts[O any] struct {
	DealType   *O `json:"deal_type,omitempty"`
	Channel    *O `json:"channel,omitempty"`
	Rail       *O `json:"rail,omitempty"`
	Refundable *O `json:"refundable,omitempty"`
}

// The values of Value.SaidBy.
const (
	SaidByBuyerAgent  = "buyer_agent"
	SaidBySellerAgent = "seller_agent"
)

// NotKnown is the committed text of a value nobody gave: never yes, no or a
// default. RefundableYes and RefundableNo are refundable's other texts.
const (
	NotKnown      = "not known"
	RefundableYes = "yes"
	RefundableNo  = "no"
)
