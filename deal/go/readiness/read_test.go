// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

func sealed(role, digest string, body xdealv1.Body) entry {
	return entry{rec: xdealv1.Record{Block: xdealv1.Block{At: "2026-12-01T00:00:00Z"}, Body: body}, digest: digest, role: role, status: "settled", reference: "r0"}
}

var deliveryRows = []xdealv1.Row{{ID: "ship", Kind: xdealv1.RowKindDelivery, Due: xdealv1.Date{At: "2026-12-05T00:00:00Z"}}}

func TestEachFactComesFromItsOwnSideAndField(t *testing.T) {
	buyer, seller := xdealv1.RoleBuyer, xdealv1.RoleSeller
	claim := &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "not_met"}}, ReachedBy: "email"}
	cancel := &xdealv1.StatementBody{CancelRequest: true}
	answer := func(names xdealv1.StatementNames, a string) *xdealv1.StatementBody {
		return &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "met"}}, Names: &names, Answer: a}
	}
	f := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer, Intent: &xdealv1.Ref{}}, deliveryRows, []entry{
		sealed(buyer, "pay", &xdealv1.SettleBody{Leg: "payer", Rail: "card"}),
		sellersPayment(),
		sealed(seller, "refund", &xdealv1.SettleBody{Leg: "payer", Rail: "lightning", Reverses: &xdealv1.Ref{Digest: "paid"}}),
		sealed(seller, "ship", &xdealv1.PerformBody{Act: "delivery", Carrier: "Post", Tracking: "T1"}),
		sealed(buyer, "got", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "met"}}}),
		sealed(buyer, "back", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post", Tracking: "R1"}),
		sealed(seller, "gotback", &xdealv1.PerformBody{Act: "return_received_unused"}),
		sealed(buyer, "claim", claim),
		sealed(buyer, "cancel", cancel),
		sealed(seller, "answer", answer(xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}, "")),
		sealed(seller, "accept", answer(xdealv1.StatementNames{CancelRequest: &xdealv1.Ref{Digest: "cancel"}}, "accepted")),
	})
	for _, fact := range []string{"attempt_to_resolve", "cancellation_date", "return_made", "return_details", "date_received",
		"expected_date_or_address", "claim_answered", "credit_due"} {
		assert.Equal(t, Held, f.Held[fact], fact)
	}
	assert.Equal(t, Absent, f.Held["credit_issued"], "a refund off the card")
	assert.Equal(t, []string{"card"}, f.Rails, "a refund leg's rail is not the payment's")
	assert.True(t, f.CancelReached, "the seller answered the cancel request")
	assert.Equal(t, Unseen, f.Held["delivery_proof"])
	for _, note := range f.Notes {
		for _, typed := range []string{"Post", "T1", "R1"} {
			assert.NotContains(t, note, typed, "an answer repeats nothing a side typed")
		}
	}
	assert.Equal(t, "the seller's record states the carrier and tracking number; "+notByCarrier, f.Notes["delivery_proof"])
	assert.Equal(t, "your own record states the carrier and tracking number; "+notByCarrier, f.Notes["return_details"])
	assert.Equal(t, "the seller's own record answers your claim: it says the term was met", f.Notes["attempt_to_resolve"])
	assert.Equal(t, NotOpened, f.Held["item_description"])
	assert.Equal(t, Unseen, f.Held["participation_denied"])

	// The same records signed by the other side are none of those facts.
	swapped := factsOf(&xdealv1.AgreeBody{}, deliveryRows, []entry{
		sealed(seller, "pay", &xdealv1.SettleBody{Leg: "payee"}),
		sealed(buyer, "refund", &xdealv1.SettleBody{Leg: "payer", Reverses: &xdealv1.Ref{Digest: "paid"}}),
		sealed(seller, "got", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "met"}}}),
		sealed(seller, "back", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post", Tracking: "R1"}),
		sealed(seller, "claim", claim),
		sealed(seller, "cancel", cancel),
	})
	for _, fact := range []string{"attempt_to_resolve", "cancellation_date", "return_made", "return_details", "date_received",
		"claim_answered", "credit_issued", "credit_due"} {
		assert.Equal(t, Absent, swapped.Held[fact], fact)
	}
	// Nothing a deal file carries holds these.
	for _, fact := range []string{"item_not_received", "problem_described", "item_description", "purchase_description"} {
		assert.Equal(t, Unseen, swapped.Held[fact], fact)
	}
	// A date the offer does not state, and a receipt with no delivery row to
	// say it on, have no place in this deal.
	bare := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}, nil, nil)
	assert.Equal(t, Unseen, bare.Held["expected_date_or_address"])
	assert.Equal(t, Unseen, bare.Held["date_received"])
	assert.Equal(t, "your own record of the day it arrived", bare.Gets["date_received"])
	// Only a cancelled order may never have arrived (13.7).
	pack, err := Embedded()
	require.NoError(t, err)
	bare.Rails = []string{"card"}
	for reason, want := range map[string]string{"13.3": "your own record of the day it arrived", "13.7": "your own record of the day it arrived, " + neverArrived} {
		var gets []string
		for _, r := range Evaluate(pack, bare, reason, "cardholder").Rows {
			if strings.HasPrefix(r.Get, "your own record of the day") {
				gets = append(gets, r.Get)
			}
		}
		assert.Equal(t, []string{want}, gets, reason)
	}
	assert.Contains(t, bare.Why["expected_date_or_address"], "states no delivery date or address")
	assert.Contains(t, bare.Why["purchase_description"], "seals no request of yours")
	sealedRequest := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer, Intent: &xdealv1.Ref{}}, nil, nil)
	sealedRequest.Rails = []string{"card"}
	pack13, err := Embedded()
	require.NoError(t, err)
	var says []string
	for _, r := range Evaluate(pack13, sealedRequest, "13.1", "cardholder").Rows {
		says = append(says, r.Say)
	}
	assert.Contains(t, says, SayNotOpened)
	assert.Equal(t, Unseen, bare.Held["credit_due"], "no key names the seller")
	key := strings.Repeat("ab", 32)
	named := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer, CounterpartyKey: xdealv1.Some(key)}, nil, nil)
	assert.Equal(t, Absent, named.Held["credit_due"])
}

func TestAClaimNobodyWasReachedWithIsNotAnAttempt(t *testing.T) {
	buyer, seller := xdealv1.RoleBuyer, xdealv1.RoleSeller
	f := factsOf(&xdealv1.AgreeBody{}, nil, []entry{
		sealed(buyer, "claim", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "not_met"}}}),
		sealed(seller, "cancel-answer", &xdealv1.StatementBody{
			Names: &xdealv1.StatementNames{CancelRequest: &xdealv1.Ref{Digest: "nobody's"}}, Answer: "accepted"}),
	})
	assert.Equal(t, Absent, f.Held["attempt_to_resolve"])
	assert.Equal(t, Absent, f.Held["credit_due"], "an answer to a request the file does not hold")
	assert.False(t, factsOf(&xdealv1.AgreeBody{}, nil, []entry{sealed(buyer, "cancel", &xdealv1.StatementBody{CancelRequest: true})}).CancelReached,
		"a request with no sign it reached the seller")
	notMet := []xdealv1.StatementItem{{Row: "ship", Value: "not_met"}}
	assert.False(t, factsOf(&xdealv1.AgreeBody{}, nil, []entry{
		sealed(buyer, "cancel", &xdealv1.StatementBody{CancelRequest: true, Statements: notMet, ReachedBy: "email"})}).CancelReached,
		"a way of sending is a plan")
	got := sealed(buyer, "cancel", &xdealv1.StatementBody{CancelRequest: true})
	got.received = true
	assert.True(t, factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleSeller}, nil, []entry{got}).CancelReached, "the seller holds the request")
	f = factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}, nil, []entry{
		sealed(buyer, "claim", &xdealv1.DisputeBody{Kind: "dispute", ReachedBy: "deal_channel"}),
	})
	assert.Equal(t, "you recorded a claim and the way you said you would send it; no answer from the seller recorded", f.Notes["attempt_to_resolve"])
}

func TestMoneyOwedBackIsNotMoneyPaidBack(t *testing.T) {
	buyer, seller, refund := xdealv1.RoleBuyer, xdealv1.RoleSeller, &xdealv1.SettleBody{Leg: "payer", Rail: "card", Reverses: &xdealv1.Ref{Digest: "paid"}}
	read := func(entries ...entry) Facts {
		return factsOf(&xdealv1.AgreeBody{}, nil, append([]entry{sellersPayment()}, entries...))
	}
	for _, status := range []string{"pending", "failed", ""} {
		leg := sealed(seller, "refund", refund)
		leg.status = status
		f := read(leg)
		assert.Equal(t, Held, f.Held["credit_due"], status)
		assert.Equal(t, Absent, f.Held["credit_issued"], status)
	}
	later := sealed(seller, "later", &xdealv1.SettleBody{Leg: "payer", Rail: "card", Reverses: &xdealv1.Ref{Digest: "paid"}, Supersedes: &xdealv1.Ref{Digest: "refund"}})
	later.status, later.rec.Block.Seq = "failed", 2
	assert.Equal(t, Absent, read(sealed(seller, "refund", refund), later).Held["credit_issued"], "a superseded leg")
	other := later
	other.role = xdealv1.RoleBuyer
	assert.Equal(t, Held, read(sealed(seller, "refund", refund), other).Held["credit_issued"], "another side replaces nothing")
	received := read(sealed(seller, "got", &xdealv1.SettleBody{Leg: "payee", RemedyFor: &xdealv1.RemedyFor{Row: "ship"}}))
	assert.Equal(t, Absent, received.Held["credit_due"], "a leg the seller received on")
	paidAgain := sealed(buyer, "again", &xdealv1.SettleBody{Leg: "payer", Rail: "lightning", Supersedes: &xdealv1.Ref{Digest: "pay"}})
	paidAgain.rec.Block.Seq = 2
	paid := sealed(buyer, "pay", &xdealv1.SettleBody{Leg: "payer", Rail: "card"})
	paid.unread = true
	assert.Equal(t, []string{"lightning"}, read(paid, paidAgain).Rails)
	// A refund naming the payment in supersedes replaces no payment leg.
	undo := sealed(buyer, "undo", &xdealv1.SettleBody{Leg: "payer", Reverses: &xdealv1.Ref{Digest: "pay"}, Supersedes: &xdealv1.Ref{Digest: "pay"}})
	undo.rec.Block.Seq = 2
	assert.Equal(t, []string{"card"}, read(sealed(buyer, "pay", &xdealv1.SettleBody{Leg: "payer", Rail: "card"}), undo).Rails)
	returned := factsOf(&xdealv1.AgreeBody{}, deliveryRows, []entry{sealed(buyer, "back",
		&xdealv1.PerformBody{Act: "return_unused", Statements: []xdealv1.StatementItem{{Row: "ship", Value: "met"}}})})
	assert.Equal(t, Held, returned.Held["return_made"])
	assert.Equal(t, Held, returned.Held["date_received"])
	remedy := read(sealed(seller, "remedy", &xdealv1.SettleBody{Leg: "payer", Rail: "card", RemedyFor: &xdealv1.RemedyFor{Row: "ship"}}))
	assert.Equal(t, Held, remedy.Held["credit_due"])
	assert.Equal(t, Absent, remedy.Held["credit_issued"], "a remedy that reverses no payment is no refund of it")
	assert.Empty(t, remedy.Rails, "a remedy's rail is not the payment's")
	// What states no money owed back: a seller's receipt of a return, a perform remedy, an answer.
	f := read(
		sealed(seller, "receipt", &xdealv1.PerformBody{Act: "return_received_unused"}),
		sealed(seller, "resend", &xdealv1.PerformBody{Act: "delivery", RemedyFor: &xdealv1.RemedyFor{Row: "ship"}}),
		sealed(seller, "answer", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "not_met", Remedy: "refund"}}}),
	)
	assert.Equal(t, Absent, f.Held["credit_due"])
}

func TestReadTakesALegsStatusFromItsCapsule(t *testing.T) {
	status, reference, _, err := legStatus([]byte(`{"record":{"settlement":{"status":"pending","payment_ref":{"value":"you are eligible"}}}}`))
	assert.Equal(t, referenceNotShown, reference, "words are not printed as a reference")
	for in, want := range map[string]string{"": "", "order-0001": "order-0001", "eligible-1": referenceNotShown, "win-2": referenceNotShown, "REFUNDABC": referenceNotShown} {
		_, got, _, err := legStatus([]byte(`{"record":{"settlement":{"payment_ref":{"value":"` + in + `"}}}}`))
		require.NoError(t, err)
		assert.Equal(t, want, got, in)
	}
	require.NoError(t, err)
	assert.Equal(t, "pending", status)
	_, _, _, err = legStatus([]byte(`{`))
	assert.Error(t, err)
}

func TestReadVerifiesTheFileAndReadsOnlyWhatItCarries(t *testing.T) {
	var vectors struct {
		Cases []struct {
			Name      string          `json:"name"`
			Report    string          `json:"report"` // hex
			Extension json.RawMessage `json:"extension"`
		} `json:"cases"`
	}
	data, err := os.ReadFile("../../../testdata/deal-v1/report-bundle/vectors.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &vectors))
	read := map[string]bool{}
	for _, c := range vectors.Cases {
		report, err := hex.DecodeString(c.Report)
		require.NoError(t, err, c.Name)
		f, err := Read(report, c.Extension)
		_, verified := xdealv1.VerifyReportBundle(report, c.Extension)
		if verified != nil {
			assert.Error(t, err, c.Name)
			continue
		}
		require.NoError(t, err, c.Name)
		again, err := Read(report, c.Extension)
		require.NoError(t, err, c.Name)
		assert.Equal(t, f, again, c.Name)
		assert.Equal(t, Unseen, f.Held["participation_denied"], c.Name)
		assert.Equal(t, Unseen, f.Held["delivery_proof"], c.Name)
		if c.Name == "adjudicator-copy" {
			assert.Contains(t, f.Why["expected_date_or_address"], "does not carry the agreed offer")
			for _, note := range f.Notes {
				assert.NotContains(t, note, "has no delivery row")
			}
		}
		read[c.Name] = true
	}
	assert.True(t, read["keep-copy"])
}

// The payment check vectors' own offer and legs: a leg of another terms leg,
// a superseded one and a refused one are not the payment's.
func TestOnlyTheLegsThePaymentCheckReadsAreThePayments(t *testing.T) {
	var vectors struct {
		Payment []struct {
			Name  string `json:"name"`
			Input struct {
				Offer       json.RawMessage   `json:"offer"`
				OfferDigest string            `json:"offer_digest"`
				AcceptorKey string            `json:"acceptor_key"`
				Row         string            `json:"row"`
				Legs        []json.RawMessage `json:"legs"`
			} `json:"input"`
		} `json:"payment"`
	}
	data, err := os.ReadFile("../../../testdata/deal-v1/payment/vectors.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &vectors))
	seen := 0
	for _, c := range vectors.Payment {
		if !slices.Contains([]string{"other-terms-leg-superseding-short-payment-fails", "superseded-and-other-terms-passed-over",
			"refund-cites-offer", "refund-under-its-own-terms"}, c.Name) {
			continue
		}
		seen++
		in := xdealv1.PaymentInput{Offer: c.Input.Offer, OfferDigest: c.Input.OfferDigest, AcceptorKey: c.Input.AcceptorKey, Row: c.Input.Row}
		var entries []entry
		for _, leg := range c.Input.Legs {
			in.Legs = append(in.Legs, leg)
			read, err := xdealv1.VerifyBook(leg)
			require.NoError(t, err)
			entries = append(entries, entry{rec: read.Record, digest: read.Digest})
		}
		res, err := xdealv1.PaymentCheck(in)
		require.NoError(t, err)
		markUnread(in, entries)
		unread := 0
		for _, e := range entries {
			assert.Equal(t, !slices.Contains(res.CheckedOver, e.digest) && !slices.Contains(res.NotChecked, e.digest), e.unread, c.Name)
			if e.unread {
				unread++
			}
		}
		if c.Name != "refund-cites-offer" {
			assert.Positive(t, unread, c.Name)
		}
		assert.Less(t, unread, len(entries), c.Name)
	}
	assert.Equal(t, 4, seen)
}

// What the other side's other agreement book holds is read like any record.
func TestTheOtherSidesSecondBookIsRead(t *testing.T) {
	var vectors struct {
		Cases []struct {
			Extension json.RawMessage `json:"extension"`
		} `json:"cases"`
	}
	data, err := os.ReadFile("../../../testdata/deal-v1/report-bundle/vectors.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &vectors))
	moved := 0
	for _, c := range vectors.Cases {
		var x xdealv1.ReportBundle
		if json.Unmarshal(c.Extension, &x) != nil {
			continue // a vector refused for its shape
		}
		book := x.Book
		want, err := FromBook(book)
		if err != nil || len(book.ReliedOn) == 0 {
			continue
		}
		bare := book
		bare.ReliedOn = map[string]json.RawMessage{}
		without, err := FromBook(bare)
		require.NoError(t, err)
		bare.ReceivedOther = []xdealv1.ReportReceived{{Records: book.ReliedOn}}
		got, err := FromBook(bare)
		require.NoError(t, err)
		assert.Equal(t, want.Held, got.Held)
		assert.Equal(t, want.Rails, got.Rails)
		assert.Equal(t, want.PaidAt, got.PaidAt)
		if !reflect.DeepEqual(want, without) {
			moved++
		}
	}
	assert.Positive(t, moved, "no vector's records state a fact, so this shows nothing")
}

// A settled refund with no reference is missing, and says how to make it
// whole; one with a reference, then or later, is held.
func TestASettledRefundNeedsItsReference(t *testing.T) {
	agreement := &xdealv1.AgreeBody{Role: xdealv1.RoleSeller}
	leg := func(digest, reference string) entry {
		e := sealed(xdealv1.RoleSeller, digest, &xdealv1.SettleBody{Leg: "payer", Rail: "card", Reverses: &xdealv1.Ref{Digest: "paid"}})
		e.reference = reference
		return e
	}
	bare := factsOf(agreement, nil, []entry{sellersPayment(), leg("a", "")})
	assert.Equal(t, Absent, bare.Held["credit_issued"])
	assert.Equal(t, "your own record says it settled, with no payment reference, so nothing shows the refund itself", bare.Notes["credit_issued"])
	assert.Equal(t, referenceGet, bare.Gets["credit_issued"])
	bare.Rails = []string{"card"}
	pack, err := Embedded()
	require.NoError(t, err)
	got := Evaluate(pack, bare, "13.6", "merchant")
	assert.Equal(t, Missing, got.State)
	assert.Equal(t, referenceGet, got.Rows[0].Get)
	assert.Equal(t, bare.Notes["credit_issued"], got.Rows[0].Say)
	for _, entries := range [][]entry{{sellersPayment(), leg("a", ""), leg("b", "r1")}, {sellersPayment(), leg("b", "r1"), leg("a", "")}} {
		f := factsOf(agreement, nil, entries)
		assert.Equal(t, Held, f.Held["credit_issued"])
		assert.Empty(t, f.Gets)
		assert.Contains(t, f.Notes["credit_issued"], "(reference: r1)")
	}
}

// A refund on the simulated rail moved no money: the credit is owed, not
// shown as paid, whatever its reference. A refund on a real rail beside it
// holds, in either order.
func TestASimulatedRefundIsNoCredit(t *testing.T) {
	agreement := &xdealv1.AgreeBody{Role: xdealv1.RoleSeller}
	leg := func(digest, rail string) entry {
		return sealed(xdealv1.RoleSeller, digest, &xdealv1.SettleBody{Leg: "payer", Rail: rail, Reverses: &xdealv1.Ref{Digest: "paid"}})
	}
	only := factsOf(agreement, nil, []entry{sellersPayment(), leg("a", xdealv1.RailSimulated)})
	assert.Equal(t, Held, only.Held["credit_due"])
	assert.Equal(t, Absent, only.Held["credit_issued"])
	assert.Equal(t, "your own record says it settled on the simulated rail, not card, so nothing shows a refund to the card; if you refunded another way, keep that proof outside the record", only.Notes["credit_issued"])
	for _, entries := range [][]entry{{sellersPayment(), leg("a", xdealv1.RailSimulated), leg("b", "card")}, {sellersPayment(), leg("b", "card"), leg("a", xdealv1.RailSimulated)}} {
		f := factsOf(agreement, nil, entries)
		assert.Equal(t, Held, f.Held["credit_issued"])
		assert.Contains(t, f.Notes["credit_issued"], "record that it settled")
	}
}

// A real refund with no reference says so, whatever a simulated one beside
// it says; a simulated payment sets no payment time.
func TestASimulatedLegHidesNothingAndPaysNothing(t *testing.T) {
	agreement := &xdealv1.AgreeBody{Role: xdealv1.RoleSeller}
	leg := func(digest, rail, reference string) entry {
		e := sealed(xdealv1.RoleSeller, digest, &xdealv1.SettleBody{Leg: "payer", Rail: rail, Reverses: &xdealv1.Ref{Digest: "paid"}})
		e.reference = reference
		return e
	}
	real, simulated := leg("a", "card", ""), leg("b", xdealv1.RailSimulated, "r1")
	for _, entries := range [][]entry{{sellersPayment(), real, simulated}, {sellersPayment(), simulated, real}} {
		f := factsOf(agreement, nil, entries)
		assert.Equal(t, referenceGet, f.Gets["credit_issued"])
		assert.Contains(t, f.Notes["credit_issued"], "no payment reference")
	}
	paid := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}, nil,
		[]entry{sealed(xdealv1.RoleBuyer, "pay", &xdealv1.SettleBody{Leg: "payer", Rail: xdealv1.RailSimulated})})
	assert.True(t, paid.PaidAt.IsZero())
	assert.Equal(t, []string{xdealv1.RailSimulated}, paid.Rails)
}

// 13.7 takes either day: the one it arrived, or the one the offer says it was
// due. Neither is not enough.
func TestACancelledOrderTakesTheExpectedOrTheReceivedDay(t *testing.T) {
	pack, err := Embedded()
	require.NoError(t, err)
	agreement := &xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}
	undated := []xdealv1.Row{{ID: "ship", Kind: xdealv1.RowKindDelivery}}
	got := sealed(xdealv1.RoleBuyer, "got", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "met"}}})
	row := func(f Facts) RowAnswer {
		f.Rails = []string{"card"}
		for _, r := range Evaluate(pack, f, "13.7", "cardholder").Rows {
			if r.ID == "r13_7_cardholder_date_received" {
				return r
			}
		}
		t.Fatal("no date row")
		return RowAnswer{}
	}
	expected := row(factsOf(agreement, deliveryRows, nil))
	assert.Equal(t, Met, expected.Verdict)
	assert.Equal(t, SayExpectedDate, expected.Say)
	received := row(factsOf(agreement, undated, []entry{got}))
	assert.Equal(t, Met, received.Verdict)
	assert.Equal(t, "as your own record states", received.Say)
	assert.NotEqual(t, Met, row(factsOf(agreement, undated, nil)).Verdict)
	relative := []xdealv1.Row{{ID: "ship", Kind: xdealv1.RowKindDelivery, Due: xdealv1.Date{After: "shipment"}}}
	assert.NotEqual(t, Met, row(factsOf(agreement, relative, nil)).Verdict, "nothing shipped, so no day yet")
	span := factsOf(agreement, relative, nil)
	assert.Equal(t, Unseen, span.Held["expected_date_or_address"])
	assert.Contains(t, span.Why["expected_date_or_address"], "states the date as a time after an event")
}

// A claim can be answered whether or not its sending is recorded; only a
// recorded sending is an attempt. A return sealed without its carrier takes
// none later.
func TestAnAnsweredClaimAndAReturnWithoutItsCarrier(t *testing.T) {
	notMet := []xdealv1.StatementItem{{Row: "ship", Value: "not_met"}}
	f := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleSeller}, nil, []entry{
		sealed(xdealv1.RoleBuyer, "claim", &xdealv1.StatementBody{Statements: notMet}),
		sealed(xdealv1.RoleSeller, "answer", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}, Statements: notMet}),
	})
	assert.Equal(t, Held, f.Held["claim_answered"])
	assert.Equal(t, Held, f.Held["attempt_to_resolve"], "the seller's answer is a sign they got it")
	f = factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}, nil, []entry{
		sealed(xdealv1.RoleBuyer, "back", &xdealv1.PerformBody{Act: "return_unused"}),
	})
	assert.Equal(t, Unseen, f.Held["return_details"])
	f.Rails = []string{"card"}
	pack, err := Embedded()
	require.NoError(t, err)
	for _, reason := range []string{"13.3", "13.7"} {
		found := false
		for _, r := range Evaluate(pack, f, reason, "cardholder").Rows {
			if strings.HasSuffix(r.ID, "_return_details") {
				found = true
				assert.Equal(t, NotEvaluable, r.Verdict)
				assert.Contains(t, r.Say, "recorded without them")
				assert.Equal(t, "the carrier, the tracking number and the day the seller received the return", r.Get)
			}
		}
		assert.True(t, found, reason)
	}
	assert.Equal(t, claimGet, f.Gets["attempt_to_resolve"], "no key of the seller's")
}

// A first step already in the file is not asked for again.
func TestAGetAsksOnlyForWhatIsStillMissing(t *testing.T) {
	agreement := func(role string) *xdealv1.AgreeBody {
		return &xdealv1.AgreeBody{Role: role, CounterpartyKey: xdealv1.Some("k")}
	}
	claim := sealed(xdealv1.RoleBuyer, "claim", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "not_met"}}})
	cancel := sealed(xdealv1.RoleBuyer, "cancel", &xdealv1.StatementBody{CancelRequest: true})
	refusal := sealed(xdealv1.RoleSeller, "no", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{CancelRequest: &xdealv1.Ref{Digest: "cancel"}}, Answer: "refused"})

	f := factsOf(agreement(xdealv1.RoleBuyer), nil, []entry{claim})
	assert.Contains(t, f.Gets["attempt_to_resolve"], "record the claim again")

	f = factsOf(agreement(xdealv1.RoleBuyer), nil, []entry{cancel})
	assert.True(t, f.CancelRequested)
	assert.NotEqual(t, Held, f.Held["credit_due"], "a request alone")

	f = factsOf(agreement(xdealv1.RoleBuyer), nil, []entry{cancel, refusal})
	assert.Equal(t, "the seller refused your cancel request", f.Notes["credit_due"])
	assert.NotEqual(t, Held, f.Held["credit_due"])

	yes := sealed(xdealv1.RoleSeller, "yes", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{CancelRequest: &xdealv1.Ref{Digest: "cancel"}}, Answer: "accepted"})
	for _, order := range [][]entry{{cancel, yes, refusal}, {cancel, refusal, yes}} {
		f = factsOf(agreement(xdealv1.RoleBuyer), nil, order)
		assert.NotEqual(t, Held, f.Held["credit_due"])
		assert.Equal(t, "the file holds both an accepted and a refused answer from the seller", f.Notes["credit_due"])
		assert.Equal(t, "the file holds both an accepted and a refused answer from the seller", f.CancelAnswer)
		assert.Equal(t, creditDueGet, f.Gets["credit_due"])
	}

	// The attempt row says only what the file holds, a sentence each.
	pack, err := Embedded()
	require.NoError(t, err)
	item := func(row, value string) xdealv1.StatementItem { return xdealv1.StatementItem{Row: row, Value: value} }
	sent := sealed(xdealv1.RoleBuyer, "claim", &xdealv1.StatementBody{ReachedBy: "email",
		Statements: []xdealv1.StatementItem{item("ship", "not_met"), item("fit", "not_met"), item("pack", "not_met")}})
	answer := func(digest string, items ...xdealv1.StatementItem) entry {
		return sealed(xdealv1.RoleSeller, digest, &xdealv1.StatementBody{Statements: items,
			Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}})
	}
	reply := func(values ...string) entry {
		var items []xdealv1.StatementItem
		for i, v := range values {
			items = append(items, item([]string{"ship", "fit", "pack"}[i], v))
		}
		return answer("reply", items...)
	}
	claimOf := func(digest string, rows ...string) entry {
		body := &xdealv1.StatementBody{ReachedBy: "email"}
		for _, row := range rows {
			body.Statements = append(body.Statements, item(row, "not_met"))
		}
		return sealed(xdealv1.RoleBuyer, digest, body)
	}
	answerTo := func(claim, digest string, items ...xdealv1.StatementItem) entry {
		return sealed(xdealv1.RoleSeller, digest, &xdealv1.StatementBody{Statements: items,
			Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: claim}}})
	}
	const cancelled = "your cancel request counts as the attempt; the seller's own record "
	const answered = "the seller's own record answers your claim: "
	for _, c := range []struct {
		entries []entry
		say     string
	}{
		{[]entry{cancel, yes}, cancelled + "accepts it"},
		{[]entry{cancel, refusal}, cancelled + "refuses it"},
		{[]entry{sent, reply("met")}, answered + "it says some of the terms were met; it does not answer the rest"},
		{[]entry{sent, reply("met", "met", "met")}, answered + "it says the terms were met"},
		{[]entry{sent, reply("not_met", "not_met", "not_met")}, answered + "it says the terms were not met"},
		{[]entry{sent, reply("cannot_tell", "cannot_tell", "cannot_tell")}, answered + "it says it cannot tell whether the terms were met"},
		{[]entry{sent, reply("met", "not_met", "cannot_tell")}, answered + "it says some of the terms were met, some were not, and it cannot tell for others"},
		{[]entry{sent, answer("one", item("ship", "met")), answer("two", item("ship", "not_met"))}, answered + "it holds different answers on the same term"},
		{[]entry{sent, answer("other", item("paid", "met"))}, "the seller's own record answers your claim, but says nothing on these terms"},
		{[]entry{sent, cancel, yes, reply("met", "met", "met")}, cancelled + "accepts it. The seller's own record answers your claim: it says the terms were met"},
		{[]entry{sent, cancel, yes}, cancelled + "accepts it"},
		{[]entry{sent, reply("cannot_tell")}, answered + "it says it cannot tell whether some of the terms were met; it does not answer the rest"},
		{[]entry{claimOf("a", "ship"), claimOf("b", "fit"), answerTo("a", "x", item("ship", "met")),
			answerTo("b", "y", item("paid", "met"))}, answered + "it holds different answers to different claims"},
		// The other claim is named when only one is answered.
		{[]entry{claimOf("a", "ship"), claimOf("b", "fit"), answerTo("a", "x", item("ship", "met"))},
			answered + "it says the term was met; another claim of yours has no answer in this file"},
		// Claims of one term and of two, each answered met, read as one.
		{[]entry{claimOf("a", "ship"), claimOf("b", "fit", "pack"), answerTo("a", "x", item("ship", "met")),
			answerTo("b", "y", item("fit", "met"), item("pack", "met"))}, answered + "it says the terms were met"},
		{[]entry{claimOf("a", "ship"), claimOf("b", "fit"), answerTo("a", "x", item("ship", "met")),
			answerTo("b", "y", item("fit", "not_met"))}, answered + "it holds different answers to different claims"},
		// Both kinds of difference held: one term's comes first.
		{[]entry{claimOf("a", "ship"), claimOf("b", "fit"), claimOf("c", "pack"), answerTo("a", "x", item("ship", "met")),
			answerTo("a", "w", item("ship", "not_met")), answerTo("b", "y", item("fit", "met")),
			answerTo("c", "z", item("pack", "not_met"))}, answered + "it holds different answers on the same term"},
	} {
		facts := factsOf(agreement(xdealv1.RoleBuyer), nil, c.entries)
		facts.Rails = []string{"card"}
		for _, row := range Evaluate(pack, facts, "13.7", "cardholder").Rows {
			if strings.HasSuffix(row.ID, "_attempt_to_resolve") {
				assert.Equal(t, c.say, row.Say)
				assert.True(t, row.Named)
			}
		}
	}

	f = factsOf(agreement(xdealv1.RoleSeller), nil, []entry{claim})
	assert.Equal(t, "your answer to it (`capsulectl deal statement --answer DIGEST --statement ROW=VALUE`)", f.Gets["claim_answered"])
}

// A claim or dispute is an attempt only on a sign the seller got it
// (actionstate#3570); with a way of sending alone it is the person's word.
func TestAClaimIsAnAttemptOnlyOnASignTheSellerGotIt(t *testing.T) {
	buyer, seller := xdealv1.RoleBuyer, xdealv1.RoleSeller
	agreed := &xdealv1.AgreeBody{Role: buyer, CounterpartyKey: xdealv1.Some(strings.Repeat("ab", 32))}
	notMet := []xdealv1.StatementItem{{Row: "ship", Value: "not_met"}}
	at := func(e entry, id string, seq int64) entry {
		e.recordID, e.rec.Block.Seq = id, seq
		return e
	}
	seen := func(id string) entry {
		e := sealed(seller, "later", &xdealv1.StatementBody{})
		e.rec.Block.Seen = xdealv1.Some(id)
		return e
	}
	const wordOnly = "Add the seller's answer when you have it. " + keepSentGet
	for name, body := range map[string]xdealv1.Body{
		"claim":   &xdealv1.StatementBody{Statements: notMet, ReachedBy: "email"},
		"dispute": &xdealv1.DisputeBody{Kind: "dispute", ReachedBy: "email"},
	} {
		claim := at(sealed(buyer, "claim", body), "c", 3)
		later := at(sealed(buyer, "later", &xdealv1.PerformBody{}), "l", 4)
		earlier := at(sealed(buyer, "earlier", &xdealv1.PerformBody{}), "e", 2)

		f := factsOf(agreed, nil, []entry{claim})
		assert.Equal(t, Absent, f.Held["attempt_to_resolve"], name)
		assert.Equal(t, "you recorded a claim and the way you said you would send it; no answer from the seller recorded", f.Notes["attempt_to_resolve"], name)
		assert.Equal(t, wordOnly, f.Gets["attempt_to_resolve"], name)

		noKey := factsOf(&xdealv1.AgreeBody{Role: buyer}, nil, []entry{claim})
		assert.Equal(t, keepSentGet, noKey.Gets["attempt_to_resolve"], "%s: no answer can arrive", name)

		for sign, entries := range map[string][]entry{
			"seen names it":          {claim, seen("c")},
			"seen names a later one": {claim, later, seen("l")},
			"the holder received it": {func() entry { e := claim; e.received = true; return e }()},
			"the seller answered it": {claim, sealed(seller, "answer", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}})},
		} {
			assert.Equal(t, Held, factsOf(agreed, nil, entries).Held["attempt_to_resolve"], "%s: %s", name, sign)
		}
		for sign, entries := range map[string][]entry{
			"seen names an earlier one": {claim, earlier, seen("e")},
			"seen names another record": {claim, seen("unknown")},
		} {
			assert.Equal(t, Absent, factsOf(agreed, nil, entries).Held["attempt_to_resolve"], "%s: %s", name, sign)
		}
	}
	// An answer is a sign even where the claim names no way of sending.
	bare := sealed(buyer, "claim", &xdealv1.StatementBody{Statements: notMet})
	f := factsOf(agreed, nil, []entry{bare, sealed(seller, "answer", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}})})
	assert.Equal(t, Held, f.Held["attempt_to_resolve"])
	assert.Empty(t, f.Gets["attempt_to_resolve"])

	// A cancel request counts for 13.3 and 13.7 only once the seller has it,
	// and never shows a credit is due (13.6).
	cancel := at(sealed(buyer, "cancel", &xdealv1.StatementBody{CancelRequest: true, ReachedBy: "email"}), "x", 3)
	pack, err := Embedded()
	require.NoError(t, err)
	for _, got := range []bool{false, true} {
		entries := []entry{cancel}
		if got {
			entries = append(entries, seen("x"))
		}
		facts := factsOf(agreed, nil, entries)
		facts.Rails = []string{"card"}
		assert.Equal(t, got, facts.CancelReached)
		rows := 0
		for _, reason := range []string{"13.3", "13.7", "13.6"} {
			for _, r := range Evaluate(pack, facts, reason, "cardholder").Rows {
				if !strings.HasSuffix(r.ID, "_attempt_to_resolve") {
					continue
				}
				rows++
				require.NotEqual(t, "13.6", reason)
				if got {
					assert.Contains(t, r.Say, "your cancel request counts as the attempt", reason)
				} else {
					assert.Contains(t, r.Say, "your cancel request is in your file", reason)
					assert.Contains(t, r.Get, keepSentGet, reason)
				}
			}
		}
		assert.Equal(t, 2, rows, "13.3 and 13.7 ask the attempt")
		assert.NotEqual(t, Held, facts.Held["credit_due"])
	}
}

// sellersPayment is the seller's own leg of the payment a refund reverses.
func sellersPayment() entry {
	e := sealed(xdealv1.RoleSeller, "paid", &xdealv1.SettleBody{Leg: "payee", Rail: "card"})
	e.status = statusSettled
	return e
}
