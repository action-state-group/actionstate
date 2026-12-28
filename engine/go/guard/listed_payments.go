package guard

import (
	"encoding/json"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// listedPayment is one payment the buyer owes under the offer on the check.
type listedPayment struct {
	amount   int64
	currency string
}

// withOffer is a with the buyer's payment rows of the check input's offer
// (dedupe/1.2.0, actionstate#3898). The offer counts only when its digest is
// its record's and the record is of a's deal; any other is as none.
func withOffer(a Action, raw json.RawMessage) Action {
	var offer struct {
		Digest string          `json:"digest"`
		Record json.RawMessage `json:"record"`
	}
	if isJSONNull(raw) || json.Unmarshal(raw, &offer) != nil {
		return a
	}
	v, err := canon.FromJSON(offer.Record)
	if err != nil {
		return a
	}
	if digest, err := canon.Digest(v); err != nil || digest != offer.Digest {
		return a
	}
	var record struct {
		Block struct {
			DealID string `json:"deal_id"`
		} `json:"x-deal-v1"`
		Body struct {
			TermsRows struct {
				Rows []struct {
					OwedBy string          `json:"owed_by"`
					Owed   json.RawMessage `json:"owed"`
				} `json:"rows"`
			} `json:"terms_rows"`
		} `json:"body"`
	}
	if json.Unmarshal(offer.Record, &record) != nil || a.DealID == nil || record.Block.DealID != *a.DealID {
		return a
	}
	for _, r := range record.Body.TermsRows.Rows {
		// owed may be any object: one that is no payment is left out on its
		// own, never the offer with it.
		var owed struct {
			AmountMinor *int64 `json:"amount_minor"`
			Currency    string `json:"currency"`
		}
		if r.OwedBy == "buyer" && json.Unmarshal(r.Owed, &owed) == nil && owed.AmountMinor != nil && owed.Currency != "" {
			a.listed = append(a.listed, listedPayment{*owed.AmountMinor, owed.Currency})
		}
	}
	return a
}

// listedTwice reports whether the offer lists the buyer's payment of this
// amount and currency two or more times.
func (a Action) listedTwice(amount int64) bool {
	n := 0
	for _, p := range a.listed {
		if p.amount == amount && p.currency == stated(a.Currency) {
			n++
		}
	}
	return n > 1
}
