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
	// Recorded is that a payment of the deal is recorded as sent and none is
	// in flight, so the message says that.
	Recorded bool
	// Unsent is that a result was given for a payment that is recorded as
	// sent nowhere, so the message says neither that it was made nor not.
	Unsent bool
	// Failed is that the payments recorded as sent are recorded as failed,
	// which does not show that no money left.
	Failed bool
	// Receiving is that money received was being recorded: what is said
	// of a payment then asks whether it arrived, and never to not pay again.
	Receiving bool
	// SealedChanged, on a deal's own altered record, is that a sealed record on
	// this computer was itself changed, which stops payments on every deal.
	SealedChanged bool
	// RecordChanged is that the record named here is itself a changed sealed
	// record: only then is restoring it said to let payments go on.
	RecordChanged bool
	// Elsewhere is that the changed sealed record is none of this deal's steps':
	// DealID is then the other deal that names it, "" when no deal does (whose
	// it is cannot be told), and Kind is not set.
	Elsewhere bool
	// Total is that a running total needs the payment's amount, and Until the
	// date it leaves that total, "" when not known.
	Total bool
	Until string
}

func (e *AlteredError) Error() string {
	text := e.sentence()
	if e.Reference != "" {
		text += " Payment reference: " + e.Reference + "."
	}
	return text
}

// restoreSealed says how a hold on every payment, made by a changed sealed
// record, ends.
const restoreSealed = " To go on, restore the deal folder from your latest backup in which this record is unchanged. " +
	"Payments made after that backup are not in it, so check your bank statement before you pay again. " +
	"Payments start again once the record matches what was sealed."

func (e *AlteredError) sentence() string {
	outcome := e.outcome()
	// Money being received is no payment of the holder's to hold or repeat.
	restore := restoreSealed
	if e.Receiving {
		restore = ""
	}
	if e.Elsewhere {
		where := ""
		if e.DealID != "" {
			where = " in another deal (" + e.DealID + ")"
		}
		const stopped = " Your agent can't make payments while that is so."
		if outcome == "" {
			outcome = "This payment was not made."
		}
		return fmt.Sprintf("The contents of record %s%s no longer match what was sealed. %s%s%s", e.RecordID, where, outcome, stopped, restore)
	}
	if outcome != "" {
		first := "The contents of record %s (%s) in deal %s no longer match what was sealed."
		if e.Missing {
			first = "Record %s (%s) in deal %s is missing or can't be read on this computer."
		}
		others := ""
		if e.SealedChanged {
			others = " Until this is fixed, your agent can't pay on your other deals either."
		}
		if e.RecordChanged && !e.Missing {
			others += restore
		}
		return fmt.Sprintf(first+" %s%s", e.RecordID, e.Kind, e.DealID, outcome, others)
	}
	const changed = "The contents of record %s (%s) in deal %s no longer match what was sealed. " +
		"This can't tell you who changed it, when, or whether it was damage. "
	if e.Total {
		first := changed
		if e.Missing {
			first = "Record %s (%s) in deal %s is missing on this computer. "
		}
		until := ""
		if e.Until != "" {
			until = " until " + e.Until
		}
		stopped := "payments that count toward this total" + until
		if e.SealedChanged {
			stopped = "payments while that is so"
		}
		if e.RecordChanged && !e.Missing {
			return fmt.Sprintf(first+"This payment was not made: your running total includes that deal, and its amount can't be read. "+
				"Your agent can't make payments while that is so.%s You can still pay yourself, but this check won't cover it.", e.RecordID, e.Kind, e.DealID, restoreSealed)
		}
		return fmt.Sprintf(first+"This payment was not made: your running total includes that deal, and its amount can't be read. "+
			"Nothing can repair this record yet, so your agent can't make %s. "+
			"Keep the deal folder as it is. You can still pay yourself, but this check won't cover it.", e.RecordID, e.Kind, e.DealID, stopped)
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
	}
	if e.RecordChanged {
		others += restoreSealed
	}
	return fmt.Sprintf(changed+"Don't rely on this deal's amounts or terms here. %s", e.RecordID, e.Kind, e.DealID, others)
}

// outcome is what the message says of a payment that may have been made, ""
// where it says the payment was not made.
func (e *AlteredError) outcome() string {
	switch {
	case e.Receiving:
		return "I could not record this result. Check whether the money arrived before you record it again."
	case e.Recording:
		return "The payment may already have been made, but I could not record it here. Don't pay again. Check your bank or card first."
	case e.Recorded:
		return "A payment of this deal is recorded as sent. Don't pay again. Check your bank or card first."
	case e.Failed:
		return "A payment on this deal is recorded as failed, but the money may still have gone out. Check your bank or card before you pay again."
	case e.Unsent:
		return "No payment is recorded as sent here, and I could not record this result. Check your bank or card before you pay again."
	}
	return ""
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
	case xdealv1.TypePropose:
		return "offer"
	case "admission":
		return "admission decision"
	case "open":
		return "opening"
	case "counterparty_profile":
		return "shop details"
	}
	return "record"
}
