// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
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
	// recordID is what the other side's `seen` names.
	recordID string
	role     string
	status   string // a payment leg's settlement status, "" for any other record
	// reference is that leg's payment reference, "" when it records none an
	// answer may print.
	reference string
	// unread is a settle record the payment check does not read as one of
	// the payment's legs: replaced, refused, or of another terms leg.
	unread bool
	// amount is what the leg's Capsule states moved.
	amount money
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
	described, handedOver := false, false
	if book.Offer != nil {
		offer, err := xdealv1.VerifySent(book.Offer, nil)
		if err != nil {
			return Facts{}, err
		}
		if body, ok := offer.Record.Body.(*xdealv1.ProposeBody); ok {
			rows = body.TermsRows.Rows
			described = body.Terms.Item != ""
			handedOver = body.Terms.Place != "" || body.Terms.Handover != ""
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
	entries := []entry{{rec: first.Record, digest: first.Digest, recordID: first.RecordID, role: agreement.Role}}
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
				status, reference, amount, err := legStatus(set[id])
				if err != nil {
					return Facts{}, err
				}
				entries = append(entries, entry{rec: read.Record, digest: read.Digest, recordID: read.RecordID, role: role, status: status, reference: reference, amount: amount})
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
		// A fork's records are on no counted history, for the check too.
		onHistory := map[string]bool{}
		for _, e := range counted(entries) {
			onHistory[e.digest] = true
		}
		var kept [][]byte
		for i, leg := range legs {
			if onHistory[entries[i+1].digest] {
				kept = append(kept, leg)
			}
		}
		legs = kept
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
	// Goods are proved by where they went, not by the buyer's word.
	if handedOver && f.Notes["delivery_proof"] == buyersWord {
		f.Held["delivery_proof"] = Unseen
		delete(f.Notes, "delivery_proof")
		delete(f.Named, "delivery_proof")
	}
	// The agreed offer is signed and open here: the buyer's sealed request is
	// not needed to know what was bought.
	if described {
		for _, fact := range []string{"item_description", "purchase_description"} {
			f.Held[fact] = Held
			f.Notes[fact] = "as the agreed offer states it"
			delete(f.Why, fact)
		}
	}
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
		entries[i].unread = !slices.Contains(res.CheckedOver, entries[i].digest) &&
			!slices.Contains(res.NotChecked, entries[i].digest)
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
func legStatus(pair []byte) (status, reference string, paid money, err error) {
	var p struct {
		Record struct {
			Settlement struct {
				Status     string `json:"status"`
				Amount     money  `json:"amount"`
				PaymentRef struct {
					Value string `json:"value"`
				} `json:"payment_ref"`
			} `json:"settlement"`
		} `json:"record"`
	}
	if err := json.Unmarshal(pair, &p); err != nil {
		return "", "", money{}, fmt.Errorf("readiness: a record's pair: %w", err)
	}
	switch v := strings.TrimSpace(p.Record.Settlement.PaymentRef.Value); {
	case v == "":
	case len(v) <= 80 && printableReference.MatchString(v) && !verdictWords.MatchString(v):
		reference = v
	default:
		reference = referenceNotShown
	}
	return p.Record.Settlement.Status, reference, p.Record.Settlement.Amount, nil
}

const statusSettled = "settled"

// buyersWord is the delivery proof a service rests on.
const buyersWord = "as the buyer's record states"

// money is a settlement amount: a whole number of the asset's smallest unit.
type money struct {
	Value      string `json:"value"`
	AssetCode  string `json:"assetCode"`
	AssetScale int    `json:"assetScale"`
}

// assetCode is what a code looks like, so nothing typed as words is printed.
var assetCode = regexp.MustCompile(`^[A-Z0-9]{2,12}$`)

// String is the amount in words, "" when it cannot be said.
func (m money) String() string {
	v, ok := new(big.Int).SetString(m.Value, 10)
	if !ok || v.Sign() < 0 || m.AssetScale < 0 || m.AssetScale > 18 || !assetCode.MatchString(m.AssetCode) {
		return ""
	}
	return new(big.Rat).SetFrac(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(m.AssetScale)), nil)).FloatString(m.AssetScale) + " " + m.AssetCode
}

// nothing is an amount of zero.
func (m money) nothing() bool { return m.Value != "" && strings.Trim(m.Value, "0") == "" }

// partOf is whether m is less than of, in the same asset.
func (m money) partOf(of money) bool {
	a, ok := new(big.Int).SetString(m.Value, 10)
	b, also := new(big.Int).SetString(of.Value, 10)
	return ok && also && m.AssetCode == of.AssetCode && m.AssetScale == of.AssetScale && a.Cmp(b) < 0
}

const creditDueGet = "the seller's record of the refund. If the seller only confirms in writing that money is owed back, keep that for the bank: this check cannot read it."

const referenceGet = "the refund's reference from your payment provider, kept with this file: the record cannot take it now."

const claimGet = "record your claim on this deal with how you will send it (`capsulectl deal statement --statement ROW=not_met --reached-by CHANNEL`)"

// keepSentGet is what a person can do about a claim the file only says they
// would send (actionstate#3570).
const keepSentGet = "Keep the email or message you sent: this file cannot hold it yet."

// factsOf is the field table Sherlock accepted (actionstate#3420,
// issuecomment-8084475558): where it is not plain, a fact is not held.
// reachedBySeller reports whether the file shows the seller held a buyer's
// deal-book record: the holder received it (the seller's view), or a seller
// record's `seen` names it or a later record of the buyer's book (PROFILE
// section 6: `seen` is the last of the counted prefix its author holds).
func reachedBySeller(entries []entry) func(entry) bool {
	seq := map[string]int64{}
	for _, e := range entries {
		if e.role == xdealv1.RoleBuyer && e.recordID != "" {
			seq[e.recordID] = e.rec.Block.Seq
		}
	}
	through := int64(0)
	for _, e := range entries {
		if v := e.rec.Block.Seen.V; e.role == xdealv1.RoleSeller && v != nil {
			through = max(through, seq[*v])
		}
	}
	return func(e entry) bool {
		return e.received || e.rec.Block.Seq > 0 && e.rec.Block.Seq <= through
	}
}

func factsOf(agreement *xdealv1.AgreeBody, rows []xdealv1.Row, entries []entry) Facts {
	f := Facts{Held: map[string]State{}, Notes: map[string]string{}, Gets: map[string]string{}, Why: map[string]string{}, Named: map[string]bool{}}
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
	// A sharing term is about who may read the records, not about the goods:
	// a claim on it is no claim the seller is asked to resolve.
	access := map[string]bool{}
	for _, r := range rows {
		if r.Kind == xdealv1.RowKindSharing {
			access[r.ID] = true
		}
	}
	unmet := func(s xdealv1.StatementItem) bool { return notMet(s) && !access[s.Row] }
	afterEvent := false // a due date stated as a time after an event
	for _, r := range rows {
		if r.Kind != xdealv1.RowKindDelivery {
			continue
		}
		delivery[r.ID] = true
		// A date the buyer owes by says nothing of when the goods were due.
		if r.OwedBy == xdealv1.RoleBuyer {
			continue
		}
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
	entries = counted(entries)
	replaced := supersededLegs(entries)
	// Only a payment leg replaces a payment leg (PROFILE section 8).
	repaid := supersededLegs(slices.DeleteFunc(slices.Clone(entries), func(e entry) bool {
		b, ok := e.rec.Body.(*xdealv1.SettleBody)
		return ok && (b.Reverses != nil || b.RemedyFor != nil)
	}))
	paid := paidLegs(entries, repaid)
	claims := map[string]bool{}
	got := map[string]bool{}
	seen := reachedBySeller(entries)
	// A record of the buyer's in a file the seller made reached the seller.
	reached := func(e entry) bool {
		return seen(e) || agreement.Role == xdealv1.RoleSeller && e.role == xdealv1.RoleBuyer && e.recordID != ""
	}
	// asked are the claims that can be answered, sent or not.
	asked := map[string]bool{} // a claim's or a dispute's digest
	cancels := map[string]bool{}
	// disputed are the rows each claim or dispute says were not met; said is
	// what the answers to each sent one state about them, by row.
	disputed := map[string]map[string]bool{}
	said := map[string]map[string]map[string]bool{} // claim, row, value
	answered := map[string]bool{}
	refused, accepted := false, false // the seller's answers to a cancel request
	dated := func(e entry) {
		f.Held["cancellation_date"] = Held
		f.Notes["cancellation_date"] = "the date of " + whose(e.role) + " cancel request"
		f.Named["cancellation_date"] = true
		delete(f.Gets, "cancellation_date")
	}
	received := false               // the seller recorded receiving a return
	arrived := map[string]bool{}    // delivery rows a record says were met
	metAt := map[string]time.Time{} // and when the buyer's record says so
	for _, e := range entries {
		buyer := e.role == xdealv1.RoleBuyer
		switch b := e.rec.Body.(type) {
		case *xdealv1.SettleBody:
			// Money going back: a leg the seller pays, a refund or a remedy,
			// says it is owed. A refund counts only while it is current and
			// names this agreement's payment, settled, in its signer's own
			// book. It is paid when the seller's refund, or the buyer's
			// signed receipt of it, has settled.
			returns := b.Reverses != nil && paid[b.Reverses.Digest] == e.role
			owes := !buyer && b.Leg == xdealv1.LegPayer && (returns || b.Reverses == nil && b.RemedyFor != nil)
			receipt := buyer && b.Leg == xdealv1.LegPayee && returns
			if (owes || receipt) && !replaced[e.digest] && !e.unread {
				if owes {
					f.Held["credit_due"] = Held
					f.Notes["credit_due"] = "as " + whose(e.role) + " record states"
				}
				if e.status == statusSettled && returns {
					// A bank finds a credit by its reference: a settled leg
					// with none is the side's word alone.
					switch {
					case e.amount.nothing():
						if f.Held["credit_issued"] != Held && f.Gets["credit_issued"] != referenceGet {
							f.Notes["credit_issued"] = whose(e.role) + " record is of a refund of nothing"
						}
					case b.Rail != railCard:
						// Only money sent back to the card is a credit on it.
						// What a card refund lacks says more.
						if f.Held["credit_issued"] != Held && f.Gets["credit_issued"] != referenceGet {
							on := "names no rail"
							if b.Rail != "" {
								// A rail is a token a writer chose: only the known
								// ones are repeated.
								on = "says it settled on another rail"
								name, _, _ := strings.Cut(b.Rail, ":")
								if name == xdealv1.RailSimulated || slices.Contains(otherRails, name) {
									on = "says it settled on the " + name + " rail"
								}
							}
							f.Notes["credit_issued"] = whose(e.role) + " record " + on + ", not card, so nothing shows a refund to the card; if you refunded another way, keep that proof outside the record"
						}
					case e.reference == "" && f.Held["credit_issued"] != Held:
						f.Notes["credit_issued"] = whose(e.role) + " record says it settled, with no payment reference, so nothing shows the refund itself"
						f.Gets["credit_issued"] = referenceGet
					case e.reference == "":
					default:
						reference := "(reference: " + e.reference + ")"
						if e.reference == referenceNotShown {
							reference = "with a payment reference that is not repeated here"
						}
						// A part refund is a credit: both amounts are said.
						if i := slices.IndexFunc(entries, func(p entry) bool { return p.digest == b.Reverses.Digest }); i >= 0 && e.amount.partOf(entries[i].amount) && e.amount.String() != "" {
							reference += ", for " + e.amount.String() + " of a payment of " + entries[i].amount.String()
						}
						f.Held["credit_issued"] = Held
						f.Notes["credit_issued"] = "as " + whose(e.role) + " record that it settled " + reference
						delete(f.Gets, "credit_issued")
					}
				}
			}
			if buyer {
				markMet(arrived, metAt, e.rec.Block.At, b.Statements, delivery)
			}
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
				f.Notes["date_received"] = "as " + whose(e.role) + " record states"
			}
			if b.Reverses != nil {
				continue
			}
			if buyer && b.Leg == xdealv1.LegPayer && b.RemedyFor == nil && !e.unread {
				if b.Rail != "" && e.status == statusSettled && !repaid[e.digest] {
					f.Rails = append(f.Rails, b.Rail)
				}
				if at, err := time.Parse(time.RFC3339, e.rec.Block.At); err == nil && f.PaidAt.IsZero() && b.Rail != xdealv1.RailSimulated && e.status == statusSettled && !repaid[e.digest] {
					f.PaidAt = at
				}
			}
		case *xdealv1.PerformBody:
			// A return may state the delivery row too.
			if buyer {
				markMet(arrived, metAt, e.rec.Block.At, b.Statements, delivery)
			}
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
				f.Notes["date_received"] = "as " + whose(e.role) + " record states"
			}
			// The seller's own receipt shows the return was made, and its day.
			if !buyer && (b.Act == "return_received_used" || b.Act == "return_received_unused") {
				received = true
				f.Held["return_made"] = Held
				if f.Notes["return_made"] == "" {
					f.Notes["return_made"] = "as " + whose(e.role) + " record of receiving it states"
				}
			}
			switch {
			case buyer && (b.Act == "return_used" || b.Act == "return_unused"):
				f.Held["return_made"] = Held
				f.Notes["return_made"] = "as " + whose(e.role) + " record states"
				// The row asks the day of the cancellation or the return;
				// a cancel request says it first.
				if !f.Named["cancellation_date"] {
					f.Held["cancellation_date"] = Held
					f.Notes["cancellation_date"] = "the date of " + whose(e.role) + " return record"
				}
				if b.Carrier != "" && b.Tracking != "" {
					f.Held["return_details"] = Held
					f.Notes["return_details"] = whose(e.role) + " record states the carrier and tracking number; " + notByCarrier
					f.Named["return_details"] = true
				}
			case !buyer && b.Carrier != "" && b.Tracking != "":
				f.Notes["delivery_proof"] = whose(e.role) + " record states the carrier and tracking number; " + notByCarrier
				f.Named["delivery_proof"] = true
			}
		case *xdealv1.StatementBody:
			if buyer {
				markMet(arrived, metAt, e.rec.Block.At, b.Statements, delivery)
			}
			if buyer && metAny(b.Statements, delivery) {
				f.Held["date_received"] = Held
				f.Notes["date_received"] = "as " + whose(e.role) + " record states"
			}
			if buyer && b.CancelRequest {
				cancels[e.digest] = true
				f.Contact = f.Contact || b.ReachedBy != "" && reached(e)
				// Reached: the request says how it got there, or it is
				// among the records the seller says it received.
				// A way of sending is a plan, never a sign it arrived.
				if reached(e) {
					f.CancelReached = true
					dated(e)
				}
			}
			if buyer && b.Names == nil && slices.ContainsFunc(b.Statements, unmet) {
				asked[e.digest] = true
				disputed[e.digest] = map[string]bool{}
				for _, item := range b.Statements {
					if unmet(item) {
						disputed[e.digest][item.Row] = true
					}
				}
				if b.ReachedBy != "" {
					claims[e.digest] = true
				}
				if reached(e) {
					got[e.digest] = true
				}
			}
		case *xdealv1.DisputeBody:
			if buyer && b.Kind == "dispute" && !access[b.Row] {
				asked[e.digest] = true
				disputed[e.digest] = map[string]bool{b.Row: true}
				if b.ReachedBy != "" {
					claims[e.digest] = true
				}
				if reached(e) {
					got[e.digest] = true
				}
			}
		}
	}
	// The seller's answer is a sign too.
	for _, e := range entries {
		if b, ok := e.rec.Body.(*xdealv1.StatementBody); ok && e.role == xdealv1.RoleSeller && b.Names != nil {
			for _, ref := range []*xdealv1.Ref{b.Names.Claim, b.Names.Dispute} {
				if ref != nil && asked[ref.Digest] {
					got[ref.Digest] = true
				}
			}
		}
	}
	// The attempt is held only on a sign the seller got the claim. A way of
	// sending alone is the person's word and leaves it missing.
	if len(got) > 0 {
		f.Held["attempt_to_resolve"] = Held
	}
	for claim := range got {
		f.Contact = f.Contact || claims[claim]
	}
	if len(got) > 0 || len(claims) > 0 {
		f.ClaimUnanswered = true
		sent := false
		for claim := range claims {
			sent = sent || len(got) == 0 || got[claim]
		}
		// What a side records about sending is its own statement, never that
		// the other was reached.
		mine, theirs := "you recorded a claim", "the buyer recorded a claim"
		if sent {
			mine += " and the way you said you would send it"
			theirs += " and the way they said they would send it"
		}
		f.Notes["attempt_to_resolve"] = theirs + "; you recorded no answer"
		if agreement.Role == xdealv1.RoleBuyer {
			f.Notes["attempt_to_resolve"] = mine + "; no answer from the seller recorded"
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
				answered[ref.Digest] = true
				if slices.ContainsFunc(b.Statements, func(item xdealv1.StatementItem) bool { return disputed[ref.Digest][item.Row] }) {
					f.Held["claim_answered"] = Held
					f.Notes["claim_answered"] = "as " + whose(e.role) + " record states"
				}
				{
					f.ClaimUnanswered = false
					// A claim answered only on other rows is still read, as
					// answered on none of its own.
					if said[ref.Digest] == nil {
						said[ref.Digest] = map[string]map[string]bool{}
					}
					// A statement on another row answers nothing claimed.
					for _, item := range b.Statements {
						if !disputed[ref.Digest][item.Row] {
							continue
						}
						if said[ref.Digest][item.Row] == nil {
							said[ref.Digest][item.Row] = map[string]bool{}
						}
						said[ref.Digest][item.Row][item.Value] = true
					}
					answer := "the seller's own record answers your claim"
					if agreement.Role == xdealv1.RoleSeller {
						answer = "your own record answers the buyer's claim"
					}
					if words := saidOfClaims(said, disputed); words != "" {
						answer += ": " + words
					} else if len(disputed[ref.Digest]) > 1 {
						answer += ", but says nothing on these terms"
					} else {
						answer += ", but says nothing on this term"
					}
					f.Notes["attempt_to_resolve"] = answer
					f.Named["attempt_to_resolve"] = true
					if f.Held["claim_answered"] != Held {
						f.Notes["claim_answered"] = answer
					}
				}
			}
		}
		if ref := b.Names.CancelRequest; ref != nil && cancels[ref.Digest] {
			f.CancelReached = true
			if i := slices.IndexFunc(entries, func(c entry) bool { return c.digest == ref.Digest }); i >= 0 {
				dated(entries[i])
			}
		}
		// A refund chosen as a remedy is not read: a remedy is an id the
		// offer names freely, so it does not say "refund".
		if ref := b.Names.CancelRequest; ref != nil && cancels[ref.Digest] {
			// Both answers may be held: each is kept, in no order.
			accepted = accepted || b.Answer == "accepted"
			refused = refused || b.Answer == "refused"
		}
	}
	if len(cancels) > 0 && !f.CancelReached && f.Held["cancellation_date"] != Held {
		f.Notes["cancellation_date"] = "your cancel request is in your file and nothing shows the seller got it"
		if agreement.Role == xdealv1.RoleSeller {
			f.Notes["cancellation_date"] = "a cancel request is in your file and nothing shows you got it"
		}
		f.Gets["cancellation_date"] = answerGet + ". " + keepSentGet
	}
	// A return tied to one term does not return what a claim names on another.
	// With two returns, the details row needs each.
	claimedRows := map[string]bool{}
	for _, terms := range disputed {
		maps.Copy(claimedRows, terms)
	}
	tied, elsewhere, bare := 0, 0, false
	returns := 0
	for _, e := range entries {
		if b, ok := e.rec.Body.(*xdealv1.PerformBody); ok && e.role == xdealv1.RoleBuyer && strings.HasPrefix(b.Act, "return_") {
			returns++
			bare = bare || b.Carrier == "" || b.Tracking == ""
			if b.RemedyFor != nil {
				tied++
				if !claimedRows[b.RemedyFor.Row] {
					elsewhere++
				}
			}
		}
	}
	if len(claimedRows) > 0 && tied > 0 && tied == elsewhere {
		delete(f.Held, "return_made")
		delete(f.Held, "return_details")
		delete(f.Notes, "return_details")
		f.Notes["return_made"] = "the return recorded is for another term than your claim names"
		if !f.Named["cancellation_date"] {
			delete(f.Held, "cancellation_date")
			f.Notes["cancellation_date"] = f.Notes["return_made"]
		}
	}
	if bare && f.Held["return_details"] == Held {
		delete(f.Held, "return_details")
		f.Named["return_details"] = true
		f.Notes["return_details"] = "a return is recorded without its carrier and tracking number"
		f.Gets["return_details"] = "the carrier and tracking number of each return"
	}
	if returns > 1 && !eachReceived(entries) && f.Held["return_details"] == Held {
		delete(f.Held, "return_details")
		f.Named["return_details"] = true
		f.Notes["return_details"] = "not every return has the seller's record of receiving it"
		f.Gets["return_details"] = "the seller's record of receiving each return"
	}
	// The buyer's own word that every delivery was done by its agreed time.
	onTime := 0
	for _, r := range rows {
		if r.Kind != xdealv1.RowKindDelivery || r.OwedBy == xdealv1.RoleBuyer {
			continue
		}
		due, err := time.Parse(time.RFC3339, r.Due.At)
		if r.Due.After == "paid" && !f.PaidAt.IsZero() {
			due, err = f.PaidAt, nil
			if r.Due.Seconds != nil {
				due = due.Add(time.Duration(*r.Due.Seconds) * time.Second)
			}
		}
		at, said := metAt[r.ID]
		if err != nil || !said || at.After(due) {
			onTime = -1
			break
		}
		onTime++
	}
	// A shipment is proved by where it went, not by the buyer's word.
	shipped := slices.ContainsFunc(entries, func(e entry) bool {
		b, ok := e.rec.Body.(*xdealv1.PerformBody)
		return ok && e.role == xdealv1.RoleSeller && b.Carrier != ""
	})
	if onTime > 0 && !shipped {
		f.Held["delivery_proof"] = Held
		f.Notes["delivery_proof"] = buyersWord
		f.Named["delivery_proof"] = true
	}
	// Every claimed term needs an answer.
	for claim := range asked {
		if !claims[claim] && !got[claim] {
			continue
		}
		for row := range disputed[claim] {
			if len(said[claim][row]) == 0 && f.Held["claim_answered"] == Held {
				delete(f.Held, "claim_answered")
				f.Notes["claim_answered"] = "a term the buyer's claim names has no answer"
			}
		}
	}
	// A receipt of one delivery does not cover another the claim names.
	named := map[string]bool{}
	claimed := false
	for _, terms := range disputed {
		for row := range terms {
			claimed = true
			if delivery[row] {
				named[row] = true
			}
		}
	}
	if f.Held["date_received"] == Held {
		for row := range named {
			if !arrived[row] {
				delete(f.Held, "date_received")
				f.Notes["date_received"] = "no record says when the delivery your claim names arrived"
			}
		}
	}
	if claimed && len(named) == 0 && len(delivery) > 1 && len(arrived) < len(delivery) {
		f.Held["date_received"] = Unseen
		f.Notes["date_received"] = "the file does not tie the claim to one of the deliveries"
	}
	// A day counted from the payment is known once the payment is.
	for _, r := range rows {
		if r.Kind == xdealv1.RowKindDelivery && r.OwedBy != xdealv1.RoleBuyer && r.Due.After == "paid" && !f.PaidAt.IsZero() {
			f.ExpectedDate = true
			f.Held["expected_date_or_address"] = Held
			f.Notes["expected_date_or_address"] = "as the agreed offer states it, counted from the payment"
		}
	}
	// The return row's details are whole with the day the seller got it.
	if f.Held["return_details"] == Held && !received {
		delete(f.Held, "return_details")
		f.Notes["return_details"] += "; no record of the seller's says when they received it"
		f.Gets["return_details"] = "the seller's record of receiving the return, on the day they got it"
	}
	// A claim with no answer is not covered by another claim's answer.
	for claim := range asked {
		if !claims[claim] && !got[claim] {
			continue
		}
		if len(answered) > 0 && !answered[claim] && f.Named["attempt_to_resolve"] {
			other := "another claim of yours has no answer in this file"
			if agreement.Role == xdealv1.RoleSeller {
				other = "another claim of the buyer's has no answer in this file"
			}
			f.Notes["attempt_to_resolve"] += "; " + other
			break
		}
	}
	buyersRequest, record := "your cancel request", "the seller's own record"
	if agreement.Role == xdealv1.RoleSeller {
		buyersRequest, record = "the buyer's cancel request", "your own record"
	}
	f.CancelAttempt = buyersRequest + " counts as the attempt"
	switch {
	case accepted && refused:
		answerer := "the seller"
		if agreement.Role == xdealv1.RoleSeller {
			answerer = "you"
		}
		f.CancelAnswer = "the file holds both an accepted and a refused answer from " + answerer
	case accepted:
		f.CancelAnswer = record + " accepts it"
	case refused:
		f.CancelAnswer = record + " refuses it"
	}
	// An acceptance says the cancellation was agreed, not that a credit is
	// due: credit_due stays as it is, and the row says what was answered.
	if f.Held["credit_due"] != Held && (accepted || refused) {
		buyers := agreement.Role == xdealv1.RoleBuyer
		switch {
		case accepted && refused && buyers:
			f.Notes["credit_due"] = "the file holds both an accepted and a refused answer from the seller"
		case accepted && refused:
			f.Notes["credit_due"] = "the file holds both an accepted and a refused answer from you"
		case accepted && buyers:
			f.Notes["credit_due"] = "the seller accepted your cancel request"
		case accepted:
			f.Notes["credit_due"] = "you accepted the buyer's cancel request"
		case buyers:
			f.Notes["credit_due"] = "the seller refused your cancel request"
		default:
			f.Notes["credit_due"] = "you refused the buyer's cancel request"
		}
		f.Gets["credit_due"] = creditDueGet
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
	if f.Held["return_made"] == Held && f.Held["return_details"] != Held && !f.Named["return_details"] {
		f.Held["return_details"] = Unseen
		f.Notes["return_details"] = "the return is recorded without them, and nothing can add them to it"
		f.Gets["return_details"] = "the carrier, the tracking number and the day the seller received the return"
	}
	// Without a key of the seller's, no answer of theirs can arrive.
	if agreement.Role == xdealv1.RoleBuyer && agreement.CounterpartyKey.V == nil && f.Held["attempt_to_resolve"] != Held {
		f.Gets["attempt_to_resolve"] = claimGet
		if len(claims) > 0 {
			f.Gets["attempt_to_resolve"] = keepSentGet
		}
	}
	// A first step already in the file is not asked for again.
	switch {
	case agreement.Role == xdealv1.RoleSeller:
		if len(asked) > 0 && f.Held["claim_answered"] != Held {
			if f.Notes["claim_answered"] == "" {
				f.Notes["claim_answered"] = "the buyer's claim is in your file"
			}
			f.Gets["claim_answered"] = "your answer to it (`capsulectl deal statement --answer DIGEST --statement ROW=VALUE`)"
		}
	case agreement.CounterpartyKey.V != nil:
		if len(claims) > 0 && f.Held["attempt_to_resolve"] != Held {
			f.Gets["attempt_to_resolve"] = "Add the seller's answer when you have it. " + keepSentGet
		}
		if len(asked) > 0 && len(claims) == 0 && f.Held["attempt_to_resolve"] != Held {
			f.Notes["attempt_to_resolve"] = "your claim in this file does not say how you sent it"
			f.Gets["attempt_to_resolve"] = "record the claim again with how you will send it (`capsulectl deal statement --statement ROW=not_met --reached-by CHANNEL --out FILE`), and send the seller the file it writes"
		}
		f.CancelRequested = len(cancels) > 0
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
		f.Notes["date_received"] = "the agreed offer has no delivery row, and nothing can add one after agreement"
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

// paidLegs are the legs of this agreement's payment that settled and that
// nothing supersedes, each with the side whose book holds it. A leg the
// payment check did not run over is another agreement's or none.
func paidLegs(entries []entry, replaced map[string]bool) map[string]string {
	out := map[string]string{}
	for _, e := range entries {
		b, ok := e.rec.Body.(*xdealv1.SettleBody)
		if ok && b.Reverses == nil && b.RemedyFor == nil && e.status == statusSettled && !replaced[e.digest] && !e.unread {
			out[e.digest] = e.role
		}
	}
	return out
}

// counted drops the records of a fork: two of one side's that follow the
// same record, and what follows either. Neither is on a counted history.
func counted(entries []entry) []entry {
	next := map[[2]string]map[string]bool{}
	for _, e := range entries {
		if prev := e.rec.Block.Prev; prev != nil {
			key := [2]string{e.role, prev.Digest}
			if next[key] == nil {
				next[key] = map[string]bool{}
			}
			next[key][e.digest] = true
		}
	}
	forked := map[string]bool{}
	for _, digests := range next {
		if len(digests) > 1 {
			maps.Copy(forked, digests)
		}
	}
	for grew := true; grew; {
		grew = false
		for _, e := range entries {
			if prev := e.rec.Block.Prev; prev != nil && forked[prev.Digest] && !forked[e.digest] {
				forked[e.digest], grew = true, true
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(entries), func(e entry) bool { return forked[e.digest] })
}

// eachReceived is whether every return of the buyer's is paired with a
// receipt of the seller's: whichever was recorded second names the other in
// `answers` (PROFILE section 5, "A return").
func eachReceived(entries []entry) bool {
	receipts := map[string]*xdealv1.PerformBody{}
	for _, e := range entries {
		if b, ok := e.rec.Body.(*xdealv1.PerformBody); ok && e.role == xdealv1.RoleSeller && strings.HasPrefix(b.Act, "return_received_") {
			receipts[e.recordID] = b
		}
	}
	// A record pairs with the one it names when that one names nothing, and
	// each pairs once.
	used := map[string]bool{}
	for _, e := range entries {
		b, ok := e.rec.Body.(*xdealv1.PerformBody)
		if !ok || e.role != xdealv1.RoleBuyer || !strings.HasPrefix(b.Act, "return_") {
			continue
		}
		paired := ""
		if receipt := receipts[b.Answers]; b.Answers != "" && receipt != nil && receipt.Answers == "" && !used[b.Answers] {
			paired = b.Answers
		}
		for id, receipt := range receipts {
			if paired == "" && b.Answers == "" && e.recordID != "" && receipt.Answers == e.recordID && !used[id] {
				paired = id
			}
		}
		if paired == "" {
			return false
		}
		used[paired] = true
	}
	return true
}

// markMet adds the delivery rows a record says were met, each with the
// first time one says so.
func markMet(arrived map[string]bool, metAt map[string]time.Time, sealed string, statements []xdealv1.StatementItem, delivery map[string]bool) {
	at, err := time.Parse(time.RFC3339, sealed)
	for _, item := range statements {
		if !delivery[item.Row] || item.Value != "met" {
			continue
		}
		arrived[item.Row] = true
		if first, ok := metAt[item.Row]; err == nil && (!ok || at.Before(first)) {
			metAt[item.Row] = at
		}
	}
}

// saidOfClaims says in words what the answers state about the terms
// claimed, "" when they state nothing about them. Each claim is read apart,
// and claims whose answers state different things are not merged.
func saidOfClaims(said map[string]map[string]map[string]bool, disputed map[string]map[string]bool) string {
	var first map[string]bool
	plural, differ := false, false
	for _, rows := range said {
		for _, row := range rows {
			if len(row) > 1 {
				return "it holds different answers on the same term"
			}
		}
	}
	for claim, rows := range said {
		states := map[string]bool{}
		for _, row := range rows {
			maps.Copy(states, row)
		}
		// A claim answered in part never reads as answered in whole.
		if len(rows) < len(disputed[claim]) {
			states[unanswered] = true
		}
		differ = differ || first != nil && !maps.Equal(first, states)
		first = states
		plural = plural || len(disputed[claim]) > 1
	}
	if differ {
		return "it holds different answers to different claims"
	}
	if len(first) == 1 {
		for _, w := range []struct{ value, one, all string }{
			{"met", "it says the term was met", "it says the terms were met"},
			{"not_met", "it says the term was not met", "it says the terms were not met"},
			{"cannot_tell", "it says it cannot tell whether the term was met", "it says it cannot tell whether the terms were met"},
		} {
			if first[w.value] && plural {
				return w.all
			}
			if first[w.value] {
				return w.one
			}
		}
	}
	return mixedWords(first)
}

// mixedWords says what answers that differ between terms state, "" when
// they state nothing.
func mixedWords(states map[string]bool) string {
	var said []string
	if states["met"] {
		said = append(said, "some of the terms were met")
	}
	switch {
	case states["not_met"] && len(said) > 0:
		said = append(said, "some were not")
	case states["not_met"]:
		said = append(said, "some of the terms were not met")
	}
	switch {
	case states["cannot_tell"] && len(said) > 0:
		said = append(said, "it cannot tell for others")
	case states["cannot_tell"]:
		said = append(said, "it cannot tell whether some of the terms were met")
	}
	if len(said) == 0 {
		return ""
	}
	words := "it says " + said[0]
	switch last := len(said) - 1; {
	case last == 1:
		words += " and " + said[1]
	case last > 1:
		words += ", " + strings.Join(said[1:last], ", ") + ", and " + said[last]
	}
	// A claim answered in part never reads as answered in whole.
	if states[unanswered] {
		words += "; it does not answer the rest"
	}
	return words
}

// unanswered marks a claimed term no answer states.
const unanswered = "unanswered"

// A side's typed carrier and tracking are not repeated: they are whatever that
// side wrote, and an answer prints none of it.
const notByCarrier = "not confirmed by the carrier"

func notMet(s xdealv1.StatementItem) bool { return s.Value == "not_met" }

func metAny(items []xdealv1.StatementItem, rows map[string]bool) bool {
	return slices.ContainsFunc(items, func(s xdealv1.StatementItem) bool { return s.Value == "met" && rows[s.Row] })
}
