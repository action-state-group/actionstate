// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testPack holds made-up rule numbers and limits: the shipped rows are a pack's.
func testPack(t *testing.T) Pack {
	t.Helper()
	row := func(id, reason, side, check string, limits map[string]int) Row {
		return Row{ID: id, Statement: id, Check: check, Reason: reason, Side: side, Rule: "0.0", Get: "get " + id, Limits: limits}
	}
	data, err := json.Marshal(Pack{Scope: "deal", Evaluator: Evaluator, ContractID: "test@0.1.0", Edition: "test", Rows: []Row{
		row("not_received", "13.1", "cardholder", "item_not_received", nil),
		row("attempt", "13.1", "cardholder", "attempt_to_resolve", nil),
		row("proof", "13.1", "merchant", "delivery_proof", nil),
		row("earlier", "10.4", "merchant", checkAuthenticatedOrEarlier,
			map[string]int{"min_prior_purchases": 2, "min_age_days": 10, "max_age_days": 20, "min_matching_identifiers": 2}),
	}})
	require.NoError(t, err)
	p, err := Load(data)
	require.NoError(t, err)
	return p
}

var paid = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func card(held map[string]State) Facts {
	return Facts{Rails: []string{"card"}, Held: held, PaidAt: paid}
}

func TestReadyOnlyWhenEveryRowOfTheReasonAndSideIsHeld(t *testing.T) {
	p := testPack(t)
	full := map[string]State{"item_not_received": Held, "attempt_to_resolve": Held}
	ready := Evaluate(p, card(full), "13.1", "cardholder")
	assert.Equal(t, Ready, ready.State)
	assert.Len(t, ready.Rows, 2)
	assert.Equal(t, ready, Evaluate(p, card(full), "13.1", "cardholder"), "the same answer twice")

	for fact := range full {
		for state, say := range map[State]string{Absent: SayNotHeld, NotOpened: SayNotOpened} {
			held := map[string]State{"item_not_received": Held, "attempt_to_resolve": Held}
			held[fact] = state
			got := Evaluate(p, card(held), "13.1", "cardholder")
			want := Missing
			if state == NotOpened {
				want = NotEvaluable // the words exist and cannot be read
			}
			assert.Equal(t, want, got.State, "%s %d", fact, state)
			for _, r := range got.Rows {
				if r.Verdict != Met {
					assert.Equal(t, say, r.Say)
					assert.Equal(t, "get "+r.ID, r.Get)
				}
			}
		}
	}
	unseen := Evaluate(p, card(map[string]State{"item_not_received": Held, "attempt_to_resolve": Unseen}), "13.1", "cardholder")
	assert.Equal(t, NotEvaluable, unseen.State)
	// The other side's rows are its own: the cardholder's facts make the merchant nothing.
	assert.Equal(t, Missing, Evaluate(p, card(full), "13.1", "merchant").State)
	assert.Equal(t, NotEvaluable, Evaluate(p, card(full), "13.3", "merchant").State, "a reason the pack has no row for")
}

func TestOnlyACardPaymentRunsTheRows(t *testing.T) {
	p := testPack(t)
	full := map[string]State{"item_not_received": Held, "attempt_to_resolve": Held}
	for _, c := range []struct {
		rails []string
		want  string
	}{
		{[]string{"card"}, Ready},
		{[]string{"card", "card"}, Ready},
		{[]string{"x402"}, DoesNotApply},
		{[]string{"x402:base-sepolia"}, DoesNotApply},
		{[]string{"usdc"}, DoesNotApply},
		{[]string{"lightning"}, DoesNotApply},
		{[]string{"bank_transfer"}, DoesNotApply},
		{[]string{"paypal"}, NotEvaluable},
		{[]string{"wire"}, DoesNotApply},
		{nil, NotEvaluable},
		{[]string{"simulated"}, NotEvaluable},
		{[]string{"test"}, NotEvaluable},
		{[]string{"card", "lightning"}, NotEvaluable},
		{[]string{"lightning", "ach"}, NotEvaluable},
		{[]string{"x402", "x402:base-sepolia"}, DoesNotApply},
	} {
		f := card(full)
		f.Rails = c.rails
		got := Evaluate(p, f, "13.1", "cardholder")
		assert.Equal(t, c.want, got.State, "%v", c.rails)
		if c.want == NotEvaluable {
			assert.Equal(t, SayNoMethod, got.Say)
		}
	}
}

func TestAuthenticationOrEarlierPurchases(t *testing.T) {
	p := testPack(t)
	ids := func(owner string) []Identifier {
		return []Identifier{
			{Kind: "device", Matches: true, SeenBy: "shop", Field: "device", Owner: owner},
			{Kind: "address", Matches: true, SeenBy: "shop", Field: "shipping.address", Owner: owner},
		}
	}
	at := func(daysBefore int) Purchase {
		return Purchase{At: paid.Add(-days(daysBefore)), Described: true, SameCard: true, Identifiers: ids(OwnerCardholder)}
	}
	eval := func(auth string, earlier ...Purchase) Answer {
		f := card(map[string]State{"purchase_description": Held})
		f.Authentication, f.Earlier = auth, earlier
		return Evaluate(p, f, "10.4", "merchant")
	}
	assert.Equal(t, Ready, eval("authenticated").State)
	assert.Equal(t, Ready, eval("", at(10), at(20)).State, "both ends of the window")
	disputed := at(15)
	disputed.Disputed = true
	host := at(15)
	host.Identifiers = ids(OwnerAgentHost)
	unstated := at(15)
	unstated.Identifiers = ids("")
	oneKind := at(15)
	oneKind.Identifiers = oneKind.Identifiers[:1]
	undescribed, otherCard, twoDeviceForms := at(15), at(15), at(15)
	undescribed.Described = false
	otherCard.SameCard = false
	twoDeviceForms.Identifiers = []Identifier{twoDeviceForms.Identifiers[0], twoDeviceForms.Identifiers[0]}
	twoDeviceForms.Identifiers[1].Kind = "device_fingerprint"
	for name, second := range map[string]Purchase{
		"too young": at(9), "too old": at(21), "disputed": disputed, "the agent host's": host,
		"nobody's": unstated, "one identifier": oneKind, "no description": undescribed,
		"another card": otherCard, "a device id and its fingerprint": twoDeviceForms,
	} {
		got := eval("", at(15), second)
		assert.Equal(t, Missing, got.State, name)
		assert.Contains(t, got.Rows[0].Say, SayNoAuth, name)
	}
	assert.NotContains(t, eval("attempted", at(15)).Rows[0].Say, SayNoAuth)

	bare := card(nil)
	bare.Earlier = []Purchase{at(10), at(20)}
	got := Evaluate(p, bare, "10.4", "merchant")
	assert.Equal(t, Missing, got.State, "this purchase is not described")
	bare = card(map[string]State{"purchase_description": NotOpened})
	bare.Earlier = []Purchase{at(10), at(20)}
	got = Evaluate(p, bare, "10.4", "merchant")
	assert.Equal(t, NotEvaluable, got.State, "described, and the file does not open it")
	assert.Contains(t, got.Rows[0].Say, SayNotOpened)

	p.Rows[3].Limits = nil
	assert.Equal(t, NotEvaluable, eval("", at(15), at(16)).State, "no number is written in code")
}

func TestAnAnswerNeverSaysComplianceOrAWinner(t *testing.T) {
	p := testPack(t)
	for _, f := range []Facts{card(nil), {}, {Rails: []string{"lightning"}}} {
		out, err := json.Marshal(Evaluate(p, f, "13.1", "cardholder"))
		require.NoError(t, err)
		for _, word := range []string{"compliant", "compliance", "win"} {
			assert.NotContains(t, strings.ToLower(string(out)), word)
		}
	}
}

func TestLoadRefusesWhatCannotBeAnsweredFrom(t *testing.T) {
	for _, bad := range []string{
		`{`,
		`{"scope":"deal","evaluator":"transaction","rulebook_edition":"e","rows":[{"id":"a"}]}`,
		`{"scope":"deal","evaluator":"dispute_readiness","rows":[{"id":"a","check":"c","rule":"r","get":"g"}]}`,
		`{"scope":"deal","evaluator":"dispute_readiness","rulebook_edition":"e","rows":[{"id":"a","check":"c","rule":"r"}]}`,
	} {
		_, err := Load([]byte(bad))
		assert.Error(t, err, bad)
	}
}

func TestARowSaysWhatTheFileNotesBesideItsVerdict(t *testing.T) {
	p := testPack(t)
	f := card(map[string]State{"attempt_to_resolve": Held, "item_not_received": Unseen})
	f.Notes = map[string]string{"attempt_to_resolve": "no answer recorded"}
	f.Contact = true
	got := Evaluate(p, f, "13.1", "cardholder")
	assert.Equal(t, SayUnseen, got.Rows[0].Say)
	assert.Equal(t, "get not_received", got.Rows[0].Get, "what to keep")
	assert.Equal(t, "no answer recorded", got.Rows[1].Say)
}
