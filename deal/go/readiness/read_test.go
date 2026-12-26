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
		sealed(seller, "refund", &xdealv1.SettleBody{Leg: "payer", Rail: "lightning", Reverses: &xdealv1.Ref{}}),
		sealed(seller, "ship", &xdealv1.PerformBody{Act: "delivery", Carrier: "Post", Tracking: "T1"}),
		sealed(buyer, "got", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "ship", Value: "met"}}}),
		sealed(buyer, "back", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post", Tracking: "R1"}),
		sealed(buyer, "claim", claim),
		sealed(buyer, "cancel", cancel),
		sealed(seller, "answer", answer(xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}, "")),
		sealed(seller, "accept", answer(xdealv1.StatementNames{CancelRequest: &xdealv1.Ref{Digest: "cancel"}}, "accepted")),
	})
	for _, fact := range []string{"attempt_to_resolve", "cancellation_date", "return_made", "return_details", "date_received",
		"expected_date_or_address", "claim_answered", "credit_issued", "credit_due"} {
		assert.Equal(t, Held, f.Held[fact], fact)
	}
	assert.Equal(t, []string{"card"}, f.Rails, "a refund leg's rail is not the payment's")
	assert.True(t, f.CancelReached, "the seller answered the cancel request")
	assert.Equal(t, Unseen, f.Held["delivery_proof"])
	for _, note := range f.Notes {
		for _, typed := range []string{"Post", "T1", "R1"} {
			assert.NotContains(t, note, typed, "an answer repeats nothing a side typed")
		}
	}
	assert.Equal(t, "as the seller's record states carrier and tracking; "+notByCarrier, f.Notes["delivery_proof"])
	assert.Equal(t, "as your own record states carrier and tracking; "+notByCarrier, f.Notes["return_details"])
	assert.Equal(t, "as the seller's record answers it: met", f.Notes["attempt_to_resolve"])
	assert.Equal(t, NotOpened, f.Held["item_description"])
	assert.Equal(t, Unseen, f.Held["participation_denied"])

	// The same records signed by the other side are none of those facts.
	swapped := factsOf(&xdealv1.AgreeBody{}, deliveryRows, []entry{
		sealed(seller, "pay", &xdealv1.SettleBody{Leg: "payee"}),
		sealed(buyer, "refund", &xdealv1.SettleBody{Leg: "payer", Reverses: &xdealv1.Ref{}}),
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
	assert.True(t, factsOf(&xdealv1.AgreeBody{}, nil, []entry{
		sealed(buyer, "cancel", &xdealv1.StatementBody{CancelRequest: true, Statements: notMet, ReachedBy: "email"})}).CancelReached)
	got := sealed(buyer, "cancel", &xdealv1.StatementBody{CancelRequest: true})
	got.received = true
	assert.True(t, factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleSeller}, nil, []entry{got}).CancelReached, "the seller holds the request")
	f = factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}, nil, []entry{
		sealed(buyer, "claim", &xdealv1.DisputeBody{Kind: "dispute", ReachedBy: "deal_channel"}),
	})
	assert.Equal(t, "you recorded a claim and how you sent it; no answer recorded", f.Notes["attempt_to_resolve"])
}

func TestMoneyOwedBackIsNotMoneyPaidBack(t *testing.T) {
	buyer, seller, refund := xdealv1.RoleBuyer, xdealv1.RoleSeller, &xdealv1.SettleBody{Leg: "payer", Reverses: &xdealv1.Ref{}}
	read := func(entries ...entry) Facts { return factsOf(&xdealv1.AgreeBody{}, nil, entries) }
	for _, status := range []string{"pending", "failed", ""} {
		leg := sealed(seller, "refund", refund)
		leg.status = status
		f := read(leg)
		assert.Equal(t, Held, f.Held["credit_due"], status)
		assert.Equal(t, Absent, f.Held["credit_issued"], status)
	}
	later := sealed(seller, "later", &xdealv1.SettleBody{Leg: "payer", Reverses: &xdealv1.Ref{}, Supersedes: &xdealv1.Ref{Digest: "refund"}})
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
	remedy := read(sealed(seller, "remedy", &xdealv1.SettleBody{Leg: "payer", RemedyFor: &xdealv1.RemedyFor{Row: "ship"}}))
	assert.Equal(t, Held, remedy.Held["credit_issued"])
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
	status, reference, err := legStatus([]byte(`{"record":{"settlement":{"status":"pending","payment_ref":{"value":"you are eligible"}}}}`))
	assert.Equal(t, referenceNotShown, reference, "words are not printed as a reference")
	for in, want := range map[string]string{"": "", "order-0001": "order-0001", "eligible-1": referenceNotShown, "win-2": referenceNotShown, "REFUNDABC": referenceNotShown} {
		_, got, err := legStatus([]byte(`{"record":{"settlement":{"payment_ref":{"value":"` + in + `"}}}}`))
		require.NoError(t, err)
		assert.Equal(t, want, got, in)
	}
	require.NoError(t, err)
	assert.Equal(t, "pending", status)
	_, _, err = legStatus([]byte(`{`))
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
		if c.Name != "other-terms-leg-superseding-short-payment-fails" && c.Name != "superseded-and-other-terms-passed-over" {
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
			assert.Equal(t, !slices.Contains(res.CheckedOver, e.digest), e.unread, c.Name)
			if e.unread {
				unread++
			}
		}
		assert.Positive(t, unread, c.Name)
		assert.Less(t, unread, len(entries), c.Name)
	}
	assert.Equal(t, 2, seen)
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
		e := sealed(xdealv1.RoleSeller, digest, &xdealv1.SettleBody{Leg: "payer", Reverses: &xdealv1.Ref{}})
		e.reference = reference
		return e
	}
	bare := factsOf(agreement, nil, []entry{leg("a", "")})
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
	for _, entries := range [][]entry{{leg("a", ""), leg("b", "r1")}, {leg("b", "r1"), leg("a", "")}} {
		f := factsOf(agreement, nil, entries)
		assert.Equal(t, Held, f.Held["credit_issued"])
		assert.Empty(t, f.Gets)
		assert.Contains(t, f.Notes["credit_issued"], "(reference: r1)")
	}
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
		sealed(xdealv1.RoleSeller, "answer", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}}),
	})
	assert.Equal(t, Held, f.Held["claim_answered"])
	assert.Equal(t, Absent, f.Held["attempt_to_resolve"])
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
	assert.Equal(t, "say it in a claim on this deal, with how you reached the seller", f.Gets["attempt_to_resolve"], "no key of the seller's")
}
