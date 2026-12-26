// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// entry is one verified record of the file and the deal role that signed it
// (buyer or seller).
type entry struct {
	rec    xdealv1.Record
	digest string
	role   string
	status string // a payment leg's settlement status, "" for any other record
	// unread is a settle record the payment check does not read as one of
	// the payment's legs: replaced, refused, or of another terms leg.
	unread bool
	// received is a record of the counterparty's book that the holder
	// received.
	received bool
}

// Read verifies a deal file's sealed report with its x-deal-v1 extension
// (xdealv1.VerifyReportBundle) and reads the facts the records in it hold.
// Only what the file carries is read: a copy that leaves a record out reads
// that record's facts as not in this file.
func Read(report, ext []byte) (Facts, error) {
	if _, err := xdealv1.VerifyReportBundle(report, ext); err != nil {
		return Facts{}, err
	}
	var x xdealv1.ReportBundle
	if err := json.Unmarshal(ext, &x); err != nil {
		return Facts{}, fmt.Errorf("readiness: the extension: %w", err)
	}
	return FromBook(x.Book)
}

// FromBook reads the facts the records of a report's book hold, each verified
// as it is read. It is the reading Read does after it has checked the sealed
// report, for a holder's own unsealed snapshot.
func FromBook(book xdealv1.ReportBook) (Facts, error) {
	first, err := xdealv1.VerifyBook(book.Agreement)
	if err != nil {
		return Facts{}, err
	}
	agreement, ok := first.Record.Body.(*xdealv1.AgreeBody)
	if !ok {
		return Facts{}, fmt.Errorf("readiness: the first record is not an agreement")
	}
	other := xdealv1.RoleBuyer
	if agreement.Role == xdealv1.RoleBuyer {
		other = xdealv1.RoleSeller
	}
	roles := map[string]string{first.KeyID: agreement.Role}
	if k := agreement.CounterpartyKey.V; k != nil {
		roles[*k] = other
	}

	var rows []xdealv1.Row
	var offerDigest, offerKey string
	if book.Offer != nil {
		offer, err := xdealv1.VerifySent(book.Offer, nil)
		if err != nil {
			return Facts{}, err
		}
		if body, ok := offer.Record.Body.(*xdealv1.ProposeBody); ok {
			rows = body.TermsRows.Rows
			offerDigest, offerKey = offer.Digest, offer.KeyID
		}
	}

	pairs := []map[string]json.RawMessage{book.ReliedOn, book.Records}
	if book.Received != nil {
		pairs = append(pairs, book.Received.Records)
	}
	// The other side's other agreement books, when you hold more than one:
	// what they hold is held too.
	for _, other := range book.ReceivedOther {
		pairs = append(pairs, other.Records)
	}
	entries := []entry{{rec: first.Record, digest: first.Digest, role: agreement.Role}}
	seen := map[string]bool{first.Digest: true}
	var legs [][]byte
	for _, set := range pairs {
		for _, id := range slices.Sorted(maps.Keys(set)) {
			read, err := xdealv1.VerifyBook(set[id])
			if err != nil {
				return Facts{}, err
			}
			// A record of neither party (an adjudicator's) states no fact here.
			if role, party := roles[read.KeyID]; party && !seen[read.Digest] {
				seen[read.Digest] = true
				status, err := legStatus(set[id])
				if err != nil {
					return Facts{}, err
				}
				entries = append(entries, entry{rec: read.Record, digest: read.Digest, role: role, status: status})
				legs = append(legs, set[id])
			}
		}
	}
	// Which legs are the payment's own is the payment check's reading
	// (PROFILE section 8). Where it cannot run, every payer leg counts, so
	// two rails that disagree read as not recorded.
	if ids := xdealv1.PaymentRows(xdealv1.TermsRows{Rows: rows}); len(ids) == 1 && agreement.CounterpartyKey.V != nil {
		acceptor := first.KeyID
		if acceptor == offerKey {
			acceptor = *agreement.CounterpartyKey.V
		}
		markUnread(xdealv1.PaymentInput{Offer: book.Offer, OfferDigest: offerDigest,
			AcceptorKey: acceptor, Row: ids[0], Legs: legs}, entries)
	}
	var received []map[string]json.RawMessage
	if book.Received != nil {
		received = append(received, book.Received.Records)
	}
	for _, other := range book.ReceivedOther {
		received = append(received, other.Records)
	}
	for _, set := range received {
		for _, pair := range set {
			read, err := xdealv1.VerifyBook(pair)
			if err != nil {
				return Facts{}, err
			}
			for i := range entries {
				entries[i].received = entries[i].received || entries[i].digest == read.Digest
			}
		}
	}
	return factsOf(agreement, rows, entries), nil
}

// markUnread marks every entry the payment check did not run over, when it
// can run; a payer leg so marked is not the payment's.
func markUnread(in xdealv1.PaymentInput, entries []entry) {
	res, err := xdealv1.PaymentCheck(in)
	if err != nil {
		return
	}
	for i := range entries {
		entries[i].unread = !slices.Contains(res.CheckedOver, entries[i].digest)
	}
}

// legStatus is the settlement status a verified book pair's Capsule states.
func legStatus(pair []byte) (string, error) {
	var p struct {
		Record struct {
			Settlement struct {
				Status string `json:"status"`
			} `json:"settlement"`
		} `json:"record"`
	}
	if err := json.Unmarshal(pair, &p); err != nil {
		return "", fmt.Errorf("readiness: a record's pair: %w", err)
	}
	return p.Record.Settlement.Status, nil
}

const statusSettled = "settled"

// factsOf is the field table Sherlock accepted (actionstate#3420,
// issuecomment-8084475558): where it is not plain, a fact is not held.
func factsOf(agreement *xdealv1.AgreeBody, rows []xdealv1.Row, entries []entry) Facts {
	f := Facts{Held: map[string]State{}, Notes: map[string]string{}}
	// No field says these yet: each is a gap in the format.
	for _, fact := range []string{"matched_description", "limited_policy_shown", "policy_not_followed", "participation_denied"} {
		f.Held[fact] = Unseen
	}
	// The buyer's request is committed by the agreement, never opened here.
	if agreement.Intent != nil {
		f.Held["item_description"], f.Held["purchase_description"] = NotOpened, NotOpened
	}
	delivery := map[string]bool{}
	for _, r := range rows {
		if r.Kind != xdealv1.RowKindDelivery {
			continue
		}
		delivery[r.ID] = true
		if r.Due.At != "" || r.Due.After != "" {
			f.Held["expected_date_or_address"] = Held
		}
	}
	replaced := supersededLegs(entries)
	claims := map[string]bool{} // a claim's or a dispute's digest
	cancels := map[string]bool{}
	for _, e := range entries {
		buyer := e.role == xdealv1.RoleBuyer
		switch b := e.rec.Body.(type) {
		case *xdealv1.SettleBody:
			// Money going back that the seller signed, a refund or a remedy
			// paid: a leg the seller pays. Any such leg says it is owed;
			// only a settled one that nothing supersedes says it was paid.
			if !buyer && b.Leg == xdealv1.LegPayer && (b.Reverses != nil || b.RemedyFor != nil) {
				f.Held["credit_due"] = Held
				if e.status == statusSettled && !replaced[e.digest] {
					f.Held["credit_issued"] = Held
				}
			}
			if b.Reverses != nil {
				continue
			}
			if buyer && b.Leg == xdealv1.LegPayer && b.RemedyFor == nil && !e.unread {
				if b.Rail != "" {
					f.Rails = append(f.Rails, b.Rail)
				}
				if at, err := time.Parse(time.RFC3339, e.rec.Block.At); err == nil && f.PaidAt.IsZero() {
					f.PaidAt = at
				}
			}
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
			}
		case *xdealv1.PerformBody:
			// A return may state the delivery row too.
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
			}
			switch {
			case buyer && (b.Act == "return_used" || b.Act == "return_unused"):
				f.Held["return_made"] = Held
				if b.Carrier != "" && b.Tracking != "" {
					f.Held["return_details"] = Held
					f.Notes["return_details"] = buyerShipment
				}
			case !buyer && b.Carrier != "" && b.Tracking != "":
				f.Notes["delivery_proof"] = sellerShipment
			}
		case *xdealv1.StatementBody:
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
			}
			if buyer && b.CancelRequest {
				f.Held["cancellation_date"] = Held
				cancels[e.digest] = true
				// Reached: the request says how it got there, or it is
				// among the records the seller says it received.
				if b.ReachedBy != "" || e.received {
					f.CancelReached = true
				}
			}
			if buyer && b.Names == nil && b.ReachedBy != "" && slices.ContainsFunc(b.Statements, notMet) {
				claims[e.digest] = true
			}
		case *xdealv1.DisputeBody:
			if buyer && b.Kind == "dispute" && b.ReachedBy != "" {
				claims[e.digest] = true
			}
		}
	}
	if len(claims) > 0 {
		f.Held["attempt_to_resolve"] = Held
		f.Notes["attempt_to_resolve"] = "no answer recorded"
	}
	// The seller's answers, after every claim and request is known.
	for _, e := range entries {
		b, ok := e.rec.Body.(*xdealv1.StatementBody)
		if !ok || e.role != xdealv1.RoleSeller || b.Names == nil {
			continue
		}
		for _, ref := range []*xdealv1.Ref{b.Names.Claim, b.Names.Dispute} {
			if ref != nil && claims[ref.Digest] {
				f.Held["claim_answered"] = Held
				var values []string
				for _, s := range b.Statements {
					values = append(values, s.Value)
				}
				f.Notes["attempt_to_resolve"] = "the seller answered: " + strings.Join(values, ", ")
			}
		}
		if ref := b.Names.CancelRequest; ref != nil && cancels[ref.Digest] {
			f.CancelReached = true
		}
		// A refund chosen as a remedy is not read: a remedy is an id the
		// offer names freely, so it does not say "refund".
		if ref := b.Names.CancelRequest; ref != nil && cancels[ref.Digest] && b.Answer == "accepted" {
			f.Held["credit_due"] = Held
		}
	}
	return f
}

// supersededLegs are the records a later settle record of the same side
// supersedes, as they count against a refund or remedy leg (PROFILE section
// 8): another side's record replaces nothing.
func supersededLegs(entries []entry) map[string]bool {
	out := map[string]bool{}
	for _, later := range entries {
		b, ok := later.rec.Body.(*xdealv1.SettleBody)
		if !ok || b.Supersedes == nil {
			continue
		}
		for _, e := range entries {
			if e.digest == b.Supersedes.Digest && e.role == later.role && e.rec.Block.Seq < later.rec.Block.Seq {
				out[e.digest] = true
			}
		}
	}
	return out
}

// What a side states about a shipment. The words and numbers it typed are not
// repeated: they are whatever that side wrote, and an answer prints none of it.
const (
	buyerShipment  = "the buyer states carrier and tracking; not confirmed by the carrier"
	sellerShipment = "the seller states carrier and tracking; not confirmed by the carrier"
)

func notMet(s xdealv1.StatementItem) bool { return s.Value == "not_met" }

func metAny(items []xdealv1.StatementItem, rows map[string]bool) bool {
	return slices.ContainsFunc(items, func(s xdealv1.StatementItem) bool { return s.Value == "met" && rows[s.Row] })
}
