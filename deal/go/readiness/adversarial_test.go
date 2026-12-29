// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// The deals of the adversarial round that found each fault (actionstate#3420).

func earlierPurchases(identifiers ...Identifier) Facts {
	paid := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	p := Purchase{At: paid.Add(-180 * 24 * time.Hour), Described: true, SameCard: true, Identifiers: identifiers}
	return Facts{Rails: []string{"card"}, Held: map[string]State{factPurchaseDescription: Held}, PaidAt: paid, Earlier: []Purchase{p, p}}
}

func stateOf(t *testing.T, f Facts, reason, side string) string {
	t.Helper()
	pack, err := Embedded()
	require.NoError(t, err)
	return Evaluate(pack, f, reason, side).State
}

func TestEarlierPurchaseIdentifiers(t *testing.T) {
	id := func(kind, field string) Identifier {
		return Identifier{Kind: kind, Matches: true, SeenBy: "shop", Field: field, Owner: OwnerCardholder}
	}
	blank := id("device", "  ")
	blank.SeenBy = "  "
	for name, c := range map[string]struct {
		ids  []Identifier
		want string
	}{
		"a full address":              {[]Identifier{id("device", "device"), id("address", "shipping.address")}, Ready},
		"a postal code is no address": {[]Identifier{id("device", "device"), id("address", "shipping.postal_code")}, Missing},
		"one field is one identifier": {[]Identifier{id("device", "device_id"), id("account", "device_id")}, Missing},
		"a billing address":           {[]Identifier{id("device", "device"), id("address", "billing.address")}, Missing},
		"a blank source":              {[]Identifier{blank, id("account", "account")}, Missing},
		"a connection's address":      {[]Identifier{id("ip_address", "agent_connection.remote_ip"), id("account", "account")}, Missing},
		"a handset model":             {[]Identifier{id("device", "device.model"), id("account", "account")}, Missing},
	} {
		assert.Equal(t, c.want, stateOf(t, earlierPurchases(c.ids...), "10.4", "merchant"), name)
	}
}

func TestAnAnswerOnNoClaimedTermAnswersNothing(t *testing.T) {
	claim := sealed(xdealv1.RoleBuyer, "claim", &xdealv1.StatementBody{ReachedBy: "email", Statements: []xdealv1.StatementItem{{Row: "condition", Value: "not_met"}}})
	answer := func(row string) entry {
		return sealed(xdealv1.RoleSeller, "answer-"+row, &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}, Statements: []xdealv1.StatementItem{{Row: row, Value: "met"}}})
	}
	agreement := &xdealv1.AgreeBody{Role: xdealv1.RoleSeller}
	other := factsOf(agreement, nil, []entry{claim, answer("shipping")})
	assert.NotEqual(t, Held, other.Held["claim_answered"])
	assert.Contains(t, other.Notes["claim_answered"], "says nothing on this term")
	for _, entries := range [][]entry{{claim, answer("condition"), answer("shipping")}, {claim, answer("shipping"), answer("condition")}} {
		f := factsOf(agreement, nil, entries)
		assert.Equal(t, Held, f.Held["claim_answered"])
		assert.Equal(t, "as your own record states", f.Notes["claim_answered"])
	}
}

func TestOnlyACardRefundIsACredit(t *testing.T) {
	leg := func(rail string) entry {
		e := sealed(xdealv1.RoleSeller, "r", &xdealv1.SettleBody{Leg: "payer", Rail: rail, Reverses: &xdealv1.Ref{Digest: "paid"}})
		e.status, e.reference = statusSettled, "r1"
		return e
	}
	for _, rail := range []string{"", xdealv1.RailSimulated, "lightning", "ach"} {
		f := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleSeller}, nil, []entry{sellersPayment(), leg(rail)})
		assert.NotEqual(t, Held, f.Held["credit_issued"], rail)
		assert.Contains(t, f.Notes["credit_issued"], "not card", rail)
	}
}

func TestTheContactUsed(t *testing.T) {
	f := func(paid time.Time, contact bool) Facts {
		return Facts{Rails: []string{"card"}, PaidAt: paid, Contact: contact, Held: map[string]State{
			"item_not_received": Held, "expected_date_or_address": Held, factPurchaseDescription: Held, checkAttempt: Held}}
	}
	before, from := contactFrom.Add(-time.Second), contactFrom
	assert.Equal(t, Ready, stateOf(t, f(before, false), "13.1", "cardholder"))
	assert.Equal(t, Missing, stateOf(t, f(from, false), "13.1", "cardholder"))
	assert.Equal(t, Ready, stateOf(t, f(from, true), "13.1", "cardholder"))
}

func TestADatedReturnIsTheDateOfTheReturn(t *testing.T) {
	f := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}, nil,
		[]entry{sealed(xdealv1.RoleBuyer, "return", &xdealv1.PerformBody{Act: "return_unused"})})
	assert.Equal(t, Held, f.Held["cancellation_date"])
	assert.Equal(t, "the date of your own return record", f.Notes["cancellation_date"])
}

// A cancel request and its answer with no contact used say what is short, and
// an unknown rail's word is not repeated.
func TestNoContactAndAnUnknownRailSayWhatIsShort(t *testing.T) {
	pack, err := Embedded()
	require.NoError(t, err)
	f := Facts{Rails: []string{"card"}, PaidAt: contactFrom, CancelReached: true, CancelRequested: true,
		CancelAttempt: "your cancel request counts as the attempt", CancelAnswer: "the seller's own record accepts it", Held: map[string]State{}}
	for _, row := range Evaluate(pack, f, "13.3", "cardholder").Rows {
		if row.ID == "r13_3_cardholder_attempt_to_resolve" {
			assert.Equal(t, NotMet, row.Verdict)
			assert.Contains(t, row.Say, "no contact used is recorded")
			assert.Contains(t, row.Say, "accepts it", "the answer is still shown")
			assert.Equal(t, contactGet, row.Get)
		}
	}
	e := sealed(xdealv1.RoleSeller, "r", &xdealv1.SettleBody{Leg: "payer", Rail: "approved", Reverses: &xdealv1.Ref{Digest: "paid"}})
	e.status, e.reference = statusSettled, "r1"
	note := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleSeller}, nil, []entry{sellersPayment(), e}).Notes["credit_issued"]
	assert.Contains(t, note, "on another rail")
	assert.NotContains(t, note, "approved")
}

// Round two: a refund counts only when it is current and reverses this
// agreement's payment, settled, in its signer's own book.
func TestARefundReversesThisPayment(t *testing.T) {
	seller, buyer := xdealv1.RoleSeller, xdealv1.RoleBuyer
	payment := func(role, digest, side, status string) entry {
		e := sealed(role, digest, &xdealv1.SettleBody{Leg: side, Rail: "card"})
		e.status = status
		return e
	}
	refund := func(role, digest, side, target string) entry {
		e := sealed(role, digest, &xdealv1.SettleBody{Leg: side, Rail: "card", Reverses: &xdealv1.Ref{Digest: target}})
		e.status, e.reference = statusSettled, "r1"
		return e
	}
	got := payment(seller, "got", xdealv1.LegPayee, statusSettled)
	other := payment(seller, "other", xdealv1.LegPayee, statusSettled)
	other.unread = true
	withdrawn := sealed(seller, "withdrawn", &xdealv1.SettleBody{Leg: "payee", Supersedes: &xdealv1.Ref{Digest: "r"}})
	withdrawn.rec.Block.Seq = 2
	read := func(entries ...entry) Facts { return factsOf(&xdealv1.AgreeBody{Role: seller}, nil, entries) }
	good := read(got, refund(seller, "r", "payer", "got"))
	assert.Equal(t, Held, good.Held["credit_due"])
	assert.Equal(t, Held, good.Held["credit_issued"])
	for name, f := range map[string]Facts{
		"no such payment":     read(got, refund(seller, "r", "payer", "nothing")),
		"a failed payment":    read(payment(seller, "got", xdealv1.LegPayee, "failed"), refund(seller, "r", "payer", "got")),
		"another agreement's": read(other, refund(seller, "r", "payer", "other")),
		"the buyer's book's":  read(payment(buyer, "pay", xdealv1.LegPayer, statusSettled), refund(seller, "r", "payer", "pay")),
		"superseded":          read(got, refund(seller, "r", "payer", "got"), withdrawn),
	} {
		assert.NotEqual(t, Held, f.Held["credit_due"], name)
		assert.NotEqual(t, Held, f.Held["credit_issued"], name)
	}
	receipt := read(payment(buyer, "pay", xdealv1.LegPayer, statusSettled), refund(buyer, "back", xdealv1.LegPayee, "pay"))
	assert.Equal(t, Held, receipt.Held["credit_issued"], "the buyer's signed receipt")
}

func TestABlankReferenceIsNone(t *testing.T) {
	_, reference, _, err := legStatus([]byte(`{"record":{"settlement":{"status":"settled","payment_ref":{"value":"   "}}}}`))
	require.NoError(t, err)
	assert.Empty(t, reference)
}

// Round two, claims and returns.
func TestEveryClaimedTermAndDeliveryNeedsItsOwnRecord(t *testing.T) {
	rows := []xdealv1.Row{
		{ID: "monitor", Kind: xdealv1.RowKindDelivery, OwedBy: xdealv1.RoleSeller},
		{ID: "stand", Kind: xdealv1.RowKindDelivery, OwedBy: xdealv1.RoleSeller},
		{ID: "screen", Kind: xdealv1.RowKindCondition},
	}
	claim := sealed(xdealv1.RoleBuyer, "claim", &xdealv1.StatementBody{ReachedBy: "email", Statements: []xdealv1.StatementItem{{Row: "monitor", Value: "not_met"}, {Row: "screen", Value: "not_met"}}})
	stand := sealed(xdealv1.RoleBuyer, "got", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "stand", Value: "met"}}})
	answer := sealed(xdealv1.RoleSeller, "answer", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}}, Statements: []xdealv1.StatementItem{{Row: "screen", Value: "met"}}})
	f := factsOf(&xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}, rows, []entry{claim, stand, answer})
	assert.NotEqual(t, Held, f.Held["claim_answered"])
	assert.NotEqual(t, Held, f.Held["date_received"])
}

func TestTheSellersReceiptOfAReturnAndADayCountedFromPayment(t *testing.T) {
	back := sealed(xdealv1.RoleBuyer, "back", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post", Tracking: "R1"})
	got := sealed(xdealv1.RoleSeller, "got", &xdealv1.PerformBody{Act: "return_received_unused"})
	agreement := &xdealv1.AgreeBody{Role: xdealv1.RoleBuyer}
	assert.NotEqual(t, Held, factsOf(agreement, nil, []entry{back}).Held["return_details"])
	assert.Equal(t, Held, factsOf(agreement, nil, []entry{back, got}).Held["return_details"])
	assert.Equal(t, Held, factsOf(agreement, nil, []entry{got}).Held["return_made"])
	rows := []xdealv1.Row{
		{ID: "ship", Kind: xdealv1.RowKindDelivery, OwedBy: xdealv1.RoleSeller, Due: xdealv1.Date{After: "paid"}},
		{ID: "trade_in", Kind: xdealv1.RowKindDelivery, OwedBy: xdealv1.RoleBuyer, Due: xdealv1.Date{At: "2026-12-06T12:00:00Z"}},
	}
	assert.NotEqual(t, Held, factsOf(agreement, rows, nil).Held["expected_date_or_address"])
	pay := sealed(xdealv1.RoleBuyer, "pay", &xdealv1.SettleBody{Leg: "payer", Rail: "card"})
	pay.rec.Block.At = "2026-12-02T12:00:00Z"
	assert.Equal(t, Held, factsOf(agreement, rows, []entry{pay}).Held["expected_date_or_address"])
}

// A claim about who may read the records asks the seller nothing about the
// goods.
func TestAClaimOnASharingTermIsNoAttempt(t *testing.T) {
	rows := []xdealv1.Row{{ID: "share", Kind: xdealv1.RowKindSharing}, {ID: "ship", Kind: xdealv1.RowKindDelivery}}
	claim := func(row string) entry {
		e := sealed(xdealv1.RoleBuyer, "claim", &xdealv1.StatementBody{ReachedBy: "email", Statements: []xdealv1.StatementItem{{Row: row, Value: "not_met"}}})
		e.received = true
		return e
	}
	agreement := &xdealv1.AgreeBody{Role: xdealv1.RoleSeller}
	assert.NotEqual(t, Held, factsOf(agreement, rows, []entry{claim("share")}).Held["attempt_to_resolve"])
	assert.Equal(t, Held, factsOf(agreement, rows, []entry{claim("ship")}).Held["attempt_to_resolve"])
	dispute := sealed(xdealv1.RoleBuyer, "dispute", &xdealv1.DisputeBody{Kind: "dispute", Row: "share", ReachedBy: "email"})
	dispute.received = true
	answer := sealed(xdealv1.RoleSeller, "answer", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Dispute: &xdealv1.Ref{Digest: "dispute"}}})
	f := factsOf(agreement, rows, []entry{dispute, answer})
	assert.NotEqual(t, Held, f.Held["attempt_to_resolve"])
	assert.NotEqual(t, Held, f.Held["claim_answered"])
	// A claim on both terms is still a claim on the goods.
	both := claim("share")
	body := both.rec.Body.(*xdealv1.StatementBody)
	body.Statements = append(body.Statements, xdealv1.StatementItem{Row: "ship", Value: "not_met"})
	assert.Equal(t, Held, factsOf(agreement, rows, []entry{both}).Held["attempt_to_resolve"])
	// Only an answer on the term about the goods answers it.
	for want, row := range map[State]string{Absent: "share", Held: "ship"} {
		reply := sealed(xdealv1.RoleSeller, "reply", &xdealv1.StatementBody{Names: &xdealv1.StatementNames{Claim: &xdealv1.Ref{Digest: "claim"}},
			Statements: []xdealv1.StatementItem{{Row: row, Value: "met"}}})
		assert.Equal(t, want, factsOf(agreement, rows, []entry{both, reply}).Held["claim_answered"], row)
	}
}

// Round three.
func TestRoundThree(t *testing.T) {
	buyer, seller := xdealv1.RoleBuyer, xdealv1.RoleSeller
	// A fork's records state nothing, nor what follows them.
	at := func(digest, prev string) entry {
		e := sealed(seller, digest, &xdealv1.PerformBody{Act: "delivery"})
		if prev != "" {
			e.rec.Block.Prev = &xdealv1.Ref{Digest: prev}
		}
		return e
	}
	var digests []string
	for _, e := range counted([]entry{at("a", ""), at("b", "a"), at("c", "a"), at("d", "c"), at("e", "")}) {
		digests = append(digests, e.digest)
	}
	assert.Equal(t, []string{"a", "e"}, digests)

	// The method is the settled payment's, not a failed attempt's.
	failed := sealed(buyer, "try", &xdealv1.SettleBody{Leg: "payer", Rail: "card"})
	failed.status = "failed"
	retry := sealed(buyer, "retry", &xdealv1.SettleBody{Leg: "payer"})
	assert.Empty(t, factsOf(&xdealv1.AgreeBody{Role: buyer}, nil, []entry{failed, retry}).Rails)

	// A refund of nothing is none; a part refund says both amounts.
	usd := func(v string) money { return money{Value: v, AssetCode: "USD", AssetScale: 2} }
	got := sellersPayment()
	got.amount = usd("8000")
	refund := func(v string) entry {
		e := sealed(seller, "r", &xdealv1.SettleBody{Leg: "payer", Rail: "card", Reverses: &xdealv1.Ref{Digest: "paid"}})
		e.reference, e.amount = "r1", usd(v)
		return e
	}
	agreement := &xdealv1.AgreeBody{Role: seller}
	assert.NotEqual(t, Held, factsOf(agreement, nil, []entry{got, refund("0")}).Held["credit_issued"])
	assert.Contains(t, factsOf(agreement, nil, []entry{got, refund("1000")}).Notes["credit_issued"], "10.00 USD of a payment of 80.00 USD")

	// A delivery statement counts on a refund leg too.
	rows := []xdealv1.Row{{ID: "ship", Kind: xdealv1.RowKindDelivery, OwedBy: seller, Due: xdealv1.Date{At: "2026-12-08T20:00:00Z"}}}
	credit := sealed(buyer, "credit", &xdealv1.SettleBody{Leg: "payee", Reverses: &xdealv1.Ref{Digest: "pay"}, Statements: []xdealv1.StatementItem{{Row: "ship", Value: "met"}}})
	credit.rec.Block.At = "2026-12-05T16:00:00Z"
	f := factsOf(&xdealv1.AgreeBody{Role: buyer}, rows, []entry{credit})
	assert.Equal(t, Held, f.Held["date_received"])
	assert.Equal(t, Held, f.Held["delivery_proof"])

	// A cancel request the seller never got dates nothing.
	cancel := sealed(buyer, "cancel", &xdealv1.StatementBody{CancelRequest: true})
	assert.NotEqual(t, Held, factsOf(&xdealv1.AgreeBody{Role: buyer}, nil, []entry{cancel}).Held["cancellation_date"])

	// A return of the case does not return the lens; two returns need both details.
	claim := sealed(buyer, "claim", &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "lens", Value: "not_met"}}})
	caseBack := sealed(buyer, "back", &xdealv1.PerformBody{Act: "return_unused", RemedyFor: &xdealv1.RemedyFor{Row: "case"}})
	assert.NotEqual(t, Held, factsOf(&xdealv1.AgreeBody{Role: buyer}, nil, []entry{claim, caseBack}).Held["return_made"])
	one := sealed(buyer, "one", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post", Tracking: "P1"})
	two := sealed(buyer, "two", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post"})
	both := sealed(seller, "got", &xdealv1.PerformBody{Act: "return_received_unused"})
	assert.NotEqual(t, Held, factsOf(&xdealv1.AgreeBody{Role: buyer}, nil, []entry{one, two, both}).Held["return_details"])
	two = sealed(buyer, "two", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post", Tracking: "P2"})
	one.recordID, two.recordID = "rec-1", "rec-2"
	receipt := func(digest, answers string) entry {
		e := sealed(seller, digest, &xdealv1.PerformBody{Act: "return_received_unused", Answers: answers})
		e.recordID = "rec-" + digest
		return e
	}
	for want, second := range map[State]string{Absent: "rec-1", Held: "rec-2"} {
		f := factsOf(&xdealv1.AgreeBody{Role: buyer}, nil, []entry{one, two, receipt("g1", "rec-1"), receipt("g2", second)})
		assert.Equal(t, want, f.Held["return_details"], second)
	}
	// One receipt is not two returns'.
	two = sealed(buyer, "two", &xdealv1.PerformBody{Act: "return_unused", Carrier: "Post", Tracking: "P2", Answers: "rec-g1"})
	two.recordID = "rec-2"
	f = factsOf(&xdealv1.AgreeBody{Role: buyer}, nil, []entry{one, two, receipt("g1", "rec-1")})
	assert.NotEqual(t, Held, f.Held["return_details"])
}
