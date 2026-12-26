// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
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
	// reference is that leg's payment reference, "" when it records none an
	// answer may print.
	reference string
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
				status, reference, err := legStatus(set[id])
				if err != nil {
					return Facts{}, err
				}
				entries = append(entries, entry{rec: read.Record, digest: read.Digest, role: role, status: status, reference: reference})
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
	f := factsOf(agreement, rows, entries)
	// Some copies leave the offer out: its terms are then unknown, not empty.
	if offerDigest == "" {
		if f.Held["expected_date_or_address"] != Held {
			f.Why["expected_date_or_address"] = "this copy does not carry the agreed offer, so its delivery date or address cannot be read"
		}
		if f.Held["date_received"] == Unseen {
			f.Notes["date_received"] = "this copy does not carry the agreed offer, so its delivery row cannot be read"
		}
	}
	return f, nil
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

// printableReference is what a rail's reference looks like: one token with a
// digit in it, so nothing a side typed as words is printed back.
var printableReference = regexp.MustCompile(`^[A-Za-z0-9._:#/-]*[0-9][A-Za-z0-9._:#/-]*$`)

// verdictWords never appear in an answer, inside a reference neither.
var verdictWords = regexp.MustCompile(`(?i)compliant|compliance|valid|eligib|win|likely|approved|verified|dispute`)

// referenceNotShown stands for a reference a leg records and an answer does
// not repeat.
const referenceNotShown = "-"

// legStatus is the settlement status and payment reference a verified book
// pair's Capsule states.
func legStatus(pair []byte) (status, reference string, err error) {
	var p struct {
		Record struct {
			Settlement struct {
				Status     string `json:"status"`
				PaymentRef struct {
					Value string `json:"value"`
				} `json:"payment_ref"`
			} `json:"settlement"`
		} `json:"record"`
	}
	if err := json.Unmarshal(pair, &p); err != nil {
		return "", "", fmt.Errorf("readiness: a record's pair: %w", err)
	}
	switch v := p.Record.Settlement.PaymentRef.Value; {
	case v == "":
	case len(v) <= 80 && printableReference.MatchString(v) && !verdictWords.MatchString(v):
		reference = v
	default:
		reference = referenceNotShown
	}
	return p.Record.Settlement.Status, reference, nil
}

const statusSettled = "settled"

const referenceGet = "the refund's reference from your payment provider, and record it."

// factsOf is the field table Sherlock accepted (actionstate#3420,
// issuecomment-8084475558): where it is not plain, a fact is not held.
func factsOf(agreement *xdealv1.AgreeBody, rows []xdealv1.Row, entries []entry) Facts {
	f := Facts{Held: map[string]State{}, Notes: map[string]string{}, Gets: map[string]string{}, Why: map[string]string{}}
	// Nothing a deal file carries can hold these today: each is a gap in the
	// format (a statement says a row and met or not, no words; a carrier's
	// confirmation and an authentication result have no record). The two
	// descriptions are sealed words when the agreement commits the request.
	for _, fact := range []string{"matched_description", "limited_policy_shown", "policy_not_followed", "participation_denied",
		"item_not_received", "problem_described", "item_description", "purchase_description", "delivery_proof",
		"authenticated_or_earlier_purchases"} {
		f.Held[fact] = Unseen
	}
	// The buyer's request is committed by the agreement, never opened here.
	for _, fact := range []string{"item_description", "purchase_description"} {
		if agreement.Intent != nil {
			f.Held[fact] = NotOpened
		} else {
			f.Why[fact] = "your agreement seals no request of yours, and nothing can add one after agreement"
		}
	}
	delivery := map[string]bool{}
	afterEvent := false // a due date stated as a time after an event
	for _, r := range rows {
		if r.Kind != xdealv1.RowKindDelivery {
			continue
		}
		delivery[r.ID] = true
		afterEvent = afterEvent || r.Due.After != ""
		if r.Due.At != "" {
			f.ExpectedDate = true
			f.Held["expected_date_or_address"] = Held
			f.Notes["expected_date_or_address"] = "as the agreed offer states it"
		}
	}
	// whose names a side as the holder reads it.
	whose := func(role string) string {
		switch role {
		case agreement.Role:
			return "your own"
		case xdealv1.RoleSeller:
			return "the seller's"
		}
		return "the buyer's"
	}
	replaced := supersededLegs(entries)
	claims := map[string]bool{}
	// asked are the claims that can be answered, sent or not.
	asked := map[string]bool{} // a claim's or a dispute's digest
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
				f.Notes["credit_due"] = "as " + whose(e.role) + " record states"
				if e.status == statusSettled && !replaced[e.digest] {
					// A bank finds a credit by its reference: a settled leg
					// with none is the side's word alone.
					switch {
					case e.reference == "" && f.Held["credit_issued"] != Held:
						f.Notes["credit_issued"] = whose(e.role) + " record says it settled, with no payment reference, so nothing shows the refund itself"
						f.Gets["credit_issued"] = referenceGet
					case e.reference == "":
					default:
						reference := "(reference: " + e.reference + ")"
						if e.reference == referenceNotShown {
							reference = "with a payment reference that is not repeated here"
						}
						f.Held["credit_issued"] = Held
						f.Notes["credit_issued"] = "as " + whose(e.role) + " record that it settled " + reference
						delete(f.Gets, "credit_issued")
					}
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
				f.Notes["date_received"] = "as " + whose(e.role) + " record states"
			}
		case *xdealv1.PerformBody:
			// A return may state the delivery row too.
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
				f.Notes["date_received"] = "as " + whose(e.role) + " record states"
			}
			switch {
			case buyer && (b.Act == "return_used" || b.Act == "return_unused"):
				f.Held["return_made"] = Held
				f.Notes["return_made"] = "as " + whose(e.role) + " record states"
				if b.Carrier != "" && b.Tracking != "" {
					f.Held["return_details"] = Held
					f.Notes["return_details"] = "as " + whose(e.role) + " record states carrier and tracking; " + notByCarrier
				}
			case !buyer && b.Carrier != "" && b.Tracking != "":
				f.Notes["delivery_proof"] = "as " + whose(e.role) + " record states carrier and tracking; " + notByCarrier
			}
		case *xdealv1.StatementBody:
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
				f.Notes["date_received"] = "as " + whose(e.role) + " record states"
			}
			if buyer && b.CancelRequest {
				f.Held["cancellation_date"] = Held
				f.Notes["cancellation_date"] = "as " + whose(e.role) + " request is dated"
				cancels[e.digest] = true
				// Reached: the request says how it got there, or it is
				// among the records the seller says it received.
				if b.ReachedBy != "" || e.received {
					f.CancelReached = true
				}
			}
			if buyer && b.Names == nil && slices.ContainsFunc(b.Statements, notMet) {
				asked[e.digest] = true
				if b.ReachedBy != "" {
					claims[e.digest] = true
				}
			}
		case *xdealv1.DisputeBody:
			if buyer && b.Kind == "dispute" {
				asked[e.digest] = true
				if b.ReachedBy != "" {
					claims[e.digest] = true
				}
			}
		}
	}
	if len(claims) > 0 {
		f.Held["attempt_to_resolve"] = Held
		// What a side records about reaching the other is its own statement,
		// never that the other was reached.
		f.Notes["attempt_to_resolve"] = "the buyer recorded a claim and how they sent it; no answer recorded"
		if agreement.Role == xdealv1.RoleBuyer {
			f.Notes["attempt_to_resolve"] = "you recorded a claim and how you sent it; no answer recorded"
		}
	}
	// The seller's answers, after every claim and request is known.
	for _, e := range entries {
		b, ok := e.rec.Body.(*xdealv1.StatementBody)
		if !ok || e.role != xdealv1.RoleSeller || b.Names == nil {
			continue
		}
		for _, ref := range []*xdealv1.Ref{b.Names.Claim, b.Names.Dispute} {
			if ref != nil && asked[ref.Digest] {
				f.Held["claim_answered"] = Held
				f.Notes["claim_answered"] = "as " + whose(e.role) + " record states"
				var values []string
				for _, s := range b.Statements {
					values = append(values, s.Value)
				}
				// The attempt counts only a claim whose sending is recorded.
				if claims[ref.Digest] {
					f.Notes["attempt_to_resolve"] = "as " + whose(e.role) + " record answers it: " + strings.Join(values, ", ")
				}
			}
		}
		if ref := b.Names.CancelRequest; ref != nil && cancels[ref.Digest] {
			f.CancelReached = true
		}
		// A refund chosen as a remedy is not read: a remedy is an id the
		// offer names freely, so it does not say "refund".
		if ref := b.Names.CancelRequest; ref != nil && cancels[ref.Digest] && b.Answer == "accepted" {
			f.Held["credit_due"] = Held
			f.Notes["credit_due"] = "as " + whose(e.role) + " record states"
		}
	}
	// A record from the seller is read only under the key the agreement
	// names: without one, nothing they say can reach this deal.
	if agreement.Role == xdealv1.RoleBuyer && agreement.CounterpartyKey.V == nil && f.Held["credit_due"] != Held {
		f.Held["credit_due"] = Unseen
		f.Notes["credit_due"] = "this deal names no key of the seller's, so no record of theirs can be added"
		f.Gets["credit_due"] = "the seller's signed word that money is owed back"
	}
	// What is added to a sealed record is another record: a return without its
	// carrier cannot take one.
	if f.Held["return_made"] == Held && f.Held["return_details"] != Held {
		f.Held["return_details"] = Unseen
		f.Notes["return_details"] = "the return is recorded without them, and nothing can add them to it"
		f.Gets["return_details"] = "the carrier, the tracking number and the day the seller received the return"
	}
	// Without a key of the seller's, no answer of theirs can arrive.
	if agreement.Role == xdealv1.RoleBuyer && agreement.CounterpartyKey.V == nil && f.Held["attempt_to_resolve"] != Held {
		f.Gets["attempt_to_resolve"] = "say it in a claim on this deal, with how you reached the seller"
	}
	// The offer is what both sides signed: a date or address it does not
	// state cannot be added to this deal.
	if f.Held["expected_date_or_address"] != Held {
		f.Why["expected_date_or_address"] = "the agreed offer states no delivery date or address, and nothing can add one after agreement"
		if afterEvent {
			f.Why["expected_date_or_address"] = "the agreed offer states the date as a time after an event, and this check does not work that out yet"
		}
		f.Held["expected_date_or_address"] = Unseen
	}
	// A receipt is a statement on a delivery row: an offer without one has
	// nowhere to hold the day.
	if agreement.Role == xdealv1.RoleBuyer && len(delivery) == 0 && f.Held["date_received"] != Held {
		f.Held["date_received"] = Unseen
		f.Notes["date_received"] = "this record has no field for it yet: the offer has no delivery row"
		f.Gets["date_received"] = "your own record of the day it arrived"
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

// A side's typed carrier and tracking are not repeated: they are whatever that
// side wrote, and an answer prints none of it.
const notByCarrier = "not confirmed by the carrier"

func notMet(s xdealv1.StatementItem) bool { return s.Value == "not_met" }

func metAny(items []xdealv1.StatementItem, rows map[string]bool) bool {
	return slices.ContainsFunc(items, func(s xdealv1.StatementItem) bool { return s.Value == "met" && rows[s.Row] })
}
