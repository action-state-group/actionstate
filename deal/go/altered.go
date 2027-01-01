// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// AlteredError is a sealed record the store's value no longer matches, or one
// that is missing or cannot be read with no trace of its removal
// (actionstate#4319). Its message is the sentence a person reads.
type AlteredError struct {
	// RecordID is the sealed record the value was sealed in, or the local id
	// of a step that has no record; Kind is that record in plain words.
	RecordID, Kind, DealID string
	// Missing is that nothing is there to compare with, and Seller then the
	// other side's name as the deal opened with it, "" when not known.
	Missing bool
	Seller  string
	// Recording is that the money may have left (the result of a payment
	// being recorded, or one already counted as in flight), so the message
	// does not say the payment was not made, and Reference then the payment
	// reference given with a result, which is kept nowhere else.
	Recording bool
	Reference string
	// SealedChanged, on a deal's own altered record, is that a sealed record on
	// this computer was itself changed, which stops payments on every deal.
	SealedChanged bool
	// Elsewhere is that the changed sealed record is none of this deal's steps':
	// DealID is then the other deal that names it, "" when no deal does (whose
	// it is cannot be told), and Kind is not set.
	Elsewhere bool
	// NoRepair is that the message also says nothing can repair the deal, and
	// what to do with the folder.
	NoRepair bool
	// HeldBySeller, with NoRepair, is that the deal's holder is its seller.
	HeldBySeller bool
	// AsksUntil, with NoRepair, is the date until which this deal makes a
	// payment on another deal ask the person first, "" when it does not.
	AsksUntil string
}

// CheckFirst is what the holder of a deal nothing can repair does before
// money goes to the other side again.
func CheckFirst(seller bool) string {
	if seller {
		return "Check your bank or card before you send this buyer money again."
	}
	return "Check your bank or card before you pay this seller again."
}

// noRepair ends a refusal nothing can repair. No older copy is offered, since
// going on from one signs a second history (evidencebook#2889).
func noRepair(seller bool) string {
	held := " " + CheckFirst(seller) + " " +
		"A refund, or that something agreed was not met, can't be recorded on this deal: take it up with the seller directly. "
	if seller {
		held = " " + CheckFirst(seller) + " " +
			"A refund, or that something agreed was not met, can't be recorded on this deal: take it up with the buyer directly. "
	}
	return held + "Nothing can repair this yet. Keep the folder as it is, don't put an older copy back, " +
		"and don't send it to anyone (it holds your signing keys). " +
		"Report only this message at https://github.com/action-state-group/actionstate/issues."
}

func (e *AlteredError) Error() string {
	text := e.sentence()
	if e.NoRepair {
		text += noRepair(e.HeldBySeller)
	}
	if e.Reference != "" {
		text += " Payment reference: " + e.Reference + "."
	}
	return text
}

func (e *AlteredError) sentence() string {
	if e.Elsewhere {
		where := ""
		if e.DealID != "" {
			where = " in another deal (" + e.DealID + ")"
		}
		then := "This payment was not made. Your agent can't make payments while that is so."
		if e.Recording {
			then = "The payment may already have been made, but I could not record it here. Don't pay again. Check your bank or card first."
		}
		return fmt.Sprintf("The contents of record %s%s no longer match what was sealed. %s", e.RecordID, where, then)
	}
	if e.Missing && e.Recording {
		return fmt.Sprintf("Record %s (%s) in deal %s is missing or can't be read on this computer. "+
			"The payment may already have been made, but I could not record it here. Don't pay again. Check your bank or card first.",
			e.RecordID, e.Kind, e.DealID)
	}
	if e.Missing {
		seller := e.Seller
		if seller == "" {
			seller = "the seller"
		}
		return fmt.Sprintf("Record %s (%s) in deal %s is missing or can't be read on this computer, so your agent can't check this payment against it. "+
			"This payment was not made. Before you start a new deal, check with your bank or card and with %s that this order isn't already paid or on its way.",
			e.RecordID, e.Kind, e.DealID, seller)
	}
	others := "Your other deals are not blocked by this."
	if e.SealedChanged {
		others = "Until this is fixed, your agent can't pay on your other deals either."
	} else if e.AsksUntil != "" {
		others = "Until " + e.AsksUntil + ", your agent asks you before every payment on your other deals."
	}
	return fmt.Sprintf("The contents of record %s (%s) in deal %s no longer match what was sealed. "+
		"This can't tell you who changed it, when, or whether it was damage. "+
		"Don't rely on this deal's amounts or terms here. %s", e.RecordID, e.Kind, e.DealID, others)
}

// AlteredKind is a record type or step kind in the words a person reads.
func AlteredKind(recordType string) string {
	switch recordType {
	case xdealv1.TypeIntent:
		return "intent"
	case xdealv1.TypeApproval:
		return "approval"
	case xdealv1.TypeCheck, "snapshot":
		return "check"
	case "verdict":
		return "check result"
	case xdealv1.TypeEvidence:
		return "evidence"
	case "act":
		return "payment"
	case "admission":
		return "admission decision"
	case "open":
		return "opening"
	case "counterparty_profile":
		return "shop details"
	}
	return "record"
}
