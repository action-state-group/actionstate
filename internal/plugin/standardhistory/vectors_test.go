// SPDX-License-Identifier: Apache-2.0

package standardhistory_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/internal/plugin/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every case of vectors/standard-history-v0 runs from its inputs alone and
// is compared with the case's whole expected block, as
// deal/python/tests/test_standard_history_v0_vectors.py compares the Python
// reference. Every fully checked standard card is also rebuilt by DeriveAs.
// vectors.json holds the standard_history/1 cases, vectors-2.json the
// standard_history/2 ones, vectors-3.json the standard_history/3 ones (SH §11)
// vectors-4.json the standard_history/4 ones (SH §12), vectors-6.json the
// standard_history/6 ones (SH §15), vectors-7.json the standard_history/7 ones (SH §16), vectors-8.json the standard_history/8 ones
// (SH §16), vectors-9.json the standard_history/9 ones (SH §18) and vectors-5.json the standard_history/5 ones (SH §14), each naming
// the token it is checked under.

type vectorCase struct {
	ID     string `json:"id"`
	Inputs struct {
		Card   json.RawMessage         `json:"card"`
		Policy *standardhistory.Policy `json:"policy"`
		AsOf   *standardhistory.AsOf   `json:"as_of"`
		Deals  []standardhistory.Deal  `json:"deals"`
		// Derivation is the token the card is checked under; empty is /1.
		Derivation string `json:"derivation"`
		// SettlementReports are the /9 settlements whose reports are handed over (SH §18.4).
		SettlementReports []string `json:"settlement_reports"`
	} `json:"inputs"`
	Expected struct {
		Properties map[string]string `json:"properties"`
		Standard   bool              `json:"standard"`
		Fails      []string          `json:"fails"`
	} `json:"expected"`
}

func (tc vectorCase) derivation() string {
	if tc.Inputs.Derivation == "" {
		return standardhistory.Derivation
	}
	return tc.Inputs.Derivation
}

type corpus struct {
	Spec       string       `json:"spec"`
	Derivation string       `json:"derivation"`
	Properties []string     `json:"properties"`
	Count      int          `json:"count"`
	Cases      []vectorCase `json:"cases"`
}

func load(t *testing.T) corpus {
	t.Helper()
	return loadFile(t, "vectors.json")
}

func loadFile(t *testing.T, name string) corpus {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "standard-history-v0", name))
	require.NoError(t, err)
	var c corpus
	require.NoError(t, json.Unmarshal(data, &c))
	require.Len(t, c.Cases, c.Count)
	return c
}

func TestCorpusHeader(t *testing.T) {
	for _, c := range []corpus{load(t), loadFile(t, "vectors-2.json"), loadFile(t, "vectors-3.json"),
		loadFile(t, "vectors-4.json"), loadFile(t, "vectors-5.json"), loadFile(t, "vectors-6.json"), loadFile(t, "vectors-7.json"),
		loadFile(t, "vectors-8.json"), loadFile(t, "vectors-9.json")} {
		assert.Equal(t, "spec/standard-history-v0.md", c.Spec)
		assert.Equal(t, standardhistory.Properties, c.Properties)
	}
	assert.Equal(t, standardhistory.Derivation2, loadFile(t, "vectors-2.json").Derivation)
	assert.Equal(t, standardhistory.Derivation3, loadFile(t, "vectors-3.json").Derivation)
	assert.Equal(t, standardhistory.Derivation4, loadFile(t, "vectors-4.json").Derivation)
	assert.Equal(t, standardhistory.Derivation5, loadFile(t, "vectors-5.json").Derivation)
	assert.Equal(t, standardhistory.Derivation6, loadFile(t, "vectors-6.json").Derivation)
	assert.Equal(t, standardhistory.Derivation7, loadFile(t, "vectors-7.json").Derivation)
	assert.Equal(t, standardhistory.Derivation8, loadFile(t, "vectors-8.json").Derivation)
	assert.Equal(t, standardhistory.Derivation9, loadFile(t, "vectors-9.json").Derivation)
}

func TestVectors(t *testing.T) {
	all := append(load(t).Cases, loadFile(t, "vectors-2.json").Cases...)
	all = append(all, loadFile(t, "vectors-3.json").Cases...)
	all = append(all, loadFile(t, "vectors-4.json").Cases...)
	all = append(all, loadFile(t, "vectors-5.json").Cases...)
	all = append(all, loadFile(t, "vectors-6.json").Cases...)
	all = append(all, loadFile(t, "vectors-7.json").Cases...)
	all = append(all, loadFile(t, "vectors-8.json").Cases...)
	all = append(all, loadFile(t, "vectors-9.json").Cases...)
	for _, tc := range all {
		t.Run(tc.ID, func(t *testing.T) {
			got, err := standardhistory.CheckAs(tc.derivation(), tc.Inputs.Card, tc.Inputs.Policy, tc.Inputs.AsOf,
				tc.Inputs.Deals, standardhistory.SettlementReports(tc.Inputs.SettlementReports...))
			require.NoError(t, err)
			assert.Equal(t, tc.Expected.Properties, got)
			assert.Equal(t, tc.Expected.Standard, standardhistory.IsStandard(got))
			var fails []string
			for _, k := range standardhistory.Properties {
				if got[k] == standardhistory.Fail {
					fails = append(fails, k)
				}
			}
			if len(tc.Expected.Fails) == 0 {
				assert.Empty(t, fails)
			} else {
				assert.Equal(t, tc.Expected.Fails, fails)
			}
			if !tc.Expected.Standard || tc.Inputs.Policy == nil || tc.Inputs.AsOf == nil || tc.Inputs.Deals == nil {
				return
			}
			var card map[string]any
			require.NoError(t, json.Unmarshal(tc.Inputs.Card, &card))
			var opts []standardhistory.Option
			if _, business := card["holder_business"]; business {
				opts = append(opts, standardhistory.DeclaredBusiness())
			}
			derived, err := standardhistory.DeriveAs(tc.derivation(), card["holder_kind"].(string),
				card["controller_class"].(string), *tc.Inputs.AsOf, *tc.Inputs.Policy, tc.Inputs.Deals, opts...)
			require.NoError(t, err)
			assert.JSONEq(t, string(tc.Inputs.Card), string(derived))
		})
	}
}

func baseCase(t *testing.T) vectorCase {
	t.Helper()
	return load(t).Cases[0]
}

func TestCountsIntegralReadsTheValue(t *testing.T) {
	tc := baseCase(t)
	var card map[string]any
	require.NoError(t, json.Unmarshal(tc.Inputs.Card, &card))
	for value, want := range map[string]string{
		"3.0": standardhistory.Pass, "9007199254740992": standardhistory.Fail, "-1": standardhistory.Fail,
		"1e400": standardhistory.Fail,
	} {
		card["outcomes"].(map[string]any)["held"] = json.RawMessage(value)
		octets, err := json.Marshal(card)
		require.NoError(t, err)
		got, err := standardhistory.Check(octets, nil, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, want, got["counts_integral"], value)
	}
}

func TestIsStandardNeedsEveryProperty(t *testing.T) {
	p := map[string]string{}
	for k, v := range baseCase(t).Expected.Properties {
		p[k] = v
	}
	p["counts_recompute"] = "INCONCLUSIVE"
	assert.False(t, standardhistory.IsStandard(p))
	delete(p, "counts_recompute")
	assert.False(t, standardhistory.IsStandard(p))
}

func TestCardFormRejectsABooleanCount(t *testing.T) {
	tc := baseCase(t)
	var card map[string]any
	require.NoError(t, json.Unmarshal(tc.Inputs.Card, &card))
	card["roles"].(map[string]any)["bought"] = true
	octets, err := json.Marshal(card)
	require.NoError(t, err)
	got, err := standardhistory.Check(octets, nil, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, standardhistory.Fail, got["card_form"])
}

func TestMalformedInputIsAnError(t *testing.T) {
	tc := baseCase(t)
	deals := append([]standardhistory.Deal(nil), tc.Inputs.Deals...)
	unknown := "a_shop"
	deals[0].CounterpartyClass = &unknown
	_, err := standardhistory.Check(tc.Inputs.Card, tc.Inputs.Policy, tc.Inputs.AsOf, deals)
	require.Error(t, err)

	var d standardhistory.Deal
	require.Error(t, json.Unmarshal([]byte(`{"deal":"d","counterparty_class":null}`), &d))
	require.Error(t, json.Unmarshal([]byte(`{"months":0}`), new(standardhistory.Window)))
	require.Error(t, json.Unmarshal([]byte(`{"deal":"d","amount":{"value":"1","assetCode":"USD","assetScale":"2"}}`), &d))
	require.Error(t, json.Unmarshal([]byte(`{"deal":"d","amount":{"value":"1","assetCode":"USD","assetScale":2.0}}`), &d))
	// -0 is the integer 0, as Python's json reads it.
	require.NoError(t, json.Unmarshal([]byte(`{"deal":"d","amount":{"value":"1","assetCode":"USD","assetScale":-0}}`), &d))
	assert.Equal(t, 0, d.Amount.AssetScale)
}

// A Deal built in code, not decoded, is counted by its CounterpartyClass
// alone: a shop purchase set in a struct literal is not counted.
func TestDealBuiltInCode(t *testing.T) {
	shop := "shop_preauth"
	deal := standardhistory.Deal{Deal: "d", AgreedAt: "2026-10-01T00:00:00Z", CounterpartyClass: &shop,
		Role: "bought", Amount: standardhistory.Amount{Value: "500", AssetCode: "USD", AssetScale: 2},
		Outcome: "held", Happened: "receipt_only", Disputes: []standardhistory.Dispute{}}
	asOf := standardhistory.AsOf{Anchor: strings.Repeat("a", 64), AnchorTime: "2026-10-28T00:00:00Z",
		FirstCheckpointTime: "2026-01-01T00:00:00Z"}
	policy := standardhistory.Policy{Digest: strings.Repeat("b", 64), Window: standardhistory.Window{Months: 3}}
	octets, err := standardhistory.Derive("person", "person_declared", asOf, policy, []standardhistory.Deal{deal})
	require.NoError(t, err)
	var card map[string]any
	require.NoError(t, json.Unmarshal(octets, &card))
	assert.Equal(t, map[string]any{"of": 1.0, "counted": 0.0, "not_counted": 1.0}, card["in_window"])

	// A card of JSON null has no numbers, as in Python; octets that are not
	// JSON fail it.
	got, err := standardhistory.Check([]byte("null"), nil, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, standardhistory.Pass, got["counts_integral"])
	got, err = standardhistory.Check([]byte("{"), nil, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, standardhistory.Fail, got["counts_integral"])
}

// SH §3, §5.2: a standard_history/1 deal entry needs an amount, so a /1 card
// over an unpriced deal cannot be built or recomputed; the same entries build
// the /2 card.
func TestV1CannotCountAnUnpricedDeal(t *testing.T) {
	var tc vectorCase
	for _, c := range loadFile(t, "vectors-2.json").Cases {
		if c.ID == "unpriced-counted" {
			tc = c
		}
	}
	require.Equal(t, "unpriced-counted", tc.ID)
	_, err := standardhistory.Derive("person", "person_declared", *tc.Inputs.AsOf, *tc.Inputs.Policy, tc.Inputs.Deals)
	require.Error(t, err)
	_, err = standardhistory.Check(baseCase(t).Inputs.Card, tc.Inputs.Policy, tc.Inputs.AsOf, tc.Inputs.Deals)
	require.Error(t, err)
	_, err = standardhistory.DeriveAs(standardhistory.Derivation2, "person", "person_declared", *tc.Inputs.AsOf,
		*tc.Inputs.Policy, tc.Inputs.Deals)
	require.NoError(t, err)
}

func TestUnpricedDealDecoding(t *testing.T) {
	var d standardhistory.Deal
	require.NoError(t, json.Unmarshal([]byte(`{"deal":"d"}`), &d))
	assert.True(t, d.Unpriced)
	require.Error(t, json.Unmarshal([]byte(`{"deal":"d","amount":null}`), &d))
	require.Error(t, json.Unmarshal([]byte(`{"deal":"d","amount":"500"}`), &d))
	require.NoError(t, json.Unmarshal([]byte(`{"deal":"d","amount":{"value":"1","assetCode":"USD","assetScale":2}}`), &d))
	assert.False(t, d.Unpriced)

	// Every deal entry of the vectors reads back as itself after a round
	// trip, an Unpriced one without an amount.
	for _, tc := range loadFile(t, "vectors-2.json").Cases {
		for _, deal := range tc.Inputs.Deals {
			octets, err := json.Marshal(deal)
			require.NoError(t, err)
			assert.Equal(t, deal.Unpriced, !strings.Contains(string(octets), `"amount"`), string(octets))
			var back standardhistory.Deal
			require.NoError(t, json.Unmarshal(octets, &back))
			assert.Equal(t, deal, back)
		}
	}
}

func TestUnknownTokenIsAnError(t *testing.T) {
	_, err := standardhistory.CheckAs("standard_history/10", baseCase(t).Inputs.Card, nil, nil, nil)
	require.Error(t, err)
	_, err = standardhistory.DeriveAs("standard_history/10", "person", "person_declared", standardhistory.AsOf{},
		standardhistory.Policy{}, nil)
	require.Error(t, err)
}

func v3Case(t *testing.T, id string) vectorCase {
	t.Helper()
	for _, c := range loadFile(t, "vectors-3.json").Cases {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no case %s", id)
	return vectorCase{}
}

// SH §11.3, §11.4: every pair of well-formed row results has exactly one
// outcome, and only a did_not_hold deal has a detail.
func TestV3OutcomesCoverEveryRowResult(t *testing.T) {
	var results []standardhistory.Row
	for _, s := range []string{"not_reached", "not_due", "no_statement", "in_disagreement", "in_dispute"} {
		results = append(results, standardhistory.Row{Status: s})
	}
	for _, v := range []string{"met", "not_met"} {
		results = append(results, standardhistory.Row{Status: "waiting", Value: v})
	}
	for _, s := range []string{"uncontested", "agreed_so_far", "agreed"} {
		results = append(results, standardhistory.Row{Status: s, Value: "met"},
			standardhistory.Row{Status: s, Value: "not_met", Remedy: "none"},
			standardhistory.Row{Status: s, Value: "not_met", Remedy: "made"})
	}
	for _, v := range []string{"met", "not_met"} {
		for _, r := range []string{"none", "due", "made", "not_honoured"} {
			results = append(results, standardhistory.Row{Status: "ruled", Value: v, Remedy: r})
		}
	}
	var rows []standardhistory.Row
	for _, o := range []string{"holder", "counterparty"} {
		for _, r := range results {
			r.OwedBy = o
			rows = append(rows, r)
		}
	}
	for _, a := range rows {
		for _, b := range rows {
			outcome, detail := standardhistory.Outcome([]standardhistory.Row{a, b})
			assert.Contains(t, []string{"held", "did_not_hold", "undecided"}, outcome)
			if outcome == "did_not_hold" {
				assert.Contains(t, []string{"", "remedied", "not_honoured"}, detail)
			} else {
				assert.Empty(t, detail)
			}
		}
	}
}

// SH §11.3: only rows the holder owed make a deal did_not_hold, and a
// not_reached row makes it undecided unless did_not_hold applies.
func TestV3OutcomeRules(t *testing.T) {
	holder := func(status, value, remedy string) standardhistory.Row {
		return standardhistory.Row{OwedBy: "holder", Status: status, Value: value, Remedy: remedy}
	}
	other := func(status, value, remedy string) standardhistory.Row {
		return standardhistory.Row{OwedBy: "counterparty", Status: status, Value: value, Remedy: remedy}
	}
	for _, c := range []struct {
		rows    []standardhistory.Row
		outcome string
	}{
		{[]standardhistory.Row{other("uncontested", "not_met", "none")}, "held"},
		{[]standardhistory.Row{other("ruled", "not_met", "not_honoured"), holder("agreed", "met", "")}, "held"},
		{[]standardhistory.Row{other("agreed_so_far", "not_met", "none")}, "undecided"},
		{[]standardhistory.Row{other("waiting", "not_met", "")}, "undecided"},
		{[]standardhistory.Row{holder("agreed", "met", ""), other("not_reached", "", "")}, "undecided"},
		{[]standardhistory.Row{holder("agreed", "not_met", "none"), other("not_reached", "", "")}, "did_not_hold"},
		{[]standardhistory.Row{holder("ruled", "not_met", "not_honoured"), other("in_dispute", "", "")}, "did_not_hold"},
		{[]standardhistory.Row{holder("agreed", "not_met", "none"), other("in_dispute", "", "")}, "did_not_hold"},
		{[]standardhistory.Row{holder("agreed_so_far", "not_met", "none"), other("in_dispute", "", "")}, "undecided"},
		{[]standardhistory.Row{holder("agreed_so_far", "not_met", "none"), other("not_due", "", "")}, "did_not_hold"},
		{[]standardhistory.Row{holder("agreed", "not_met", "none"), other("not_due", "", "")}, "did_not_hold"},
		{[]standardhistory.Row{holder("agreed_so_far", "met", ""), other("agreed", "met", "")}, "undecided"},
	} {
		outcome, _ := standardhistory.Outcome(c.rows)
		assert.Equal(t, c.outcome, outcome, c.rows)
	}
}

// A /3 as_of input without its anchor time is malformed input, never an
// as_of FAIL.
func TestV3AsOfWithoutAnchorTimeIsAnError(t *testing.T) {
	tc := v3Case(t, "outcomes-without-shelf")
	asOf := *tc.Inputs.AsOf
	asOf.AnchorTime = ""
	_, err := standardhistory.CheckAs(standardhistory.Derivation3, tc.Inputs.Card, nil, &asOf, nil)
	require.Error(t, err)
}

// SH §11.4: a did_not_hold deal is remedied only when every unmet row the
// holder owed has its remedy made, and a ruling not honoured comes first,
// whatever the order of the rows.
func TestV3Remedied(t *testing.T) {
	for _, c := range []struct {
		remedies [2]string
		detail   string
	}{{[2]string{"none", "made"}, ""}, {[2]string{"due", "made"}, ""},
		{[2]string{"made", "made"}, "remedied"}, {[2]string{"made", "not_honoured"}, "not_honoured"},
		{[2]string{"none", "not_honoured"}, "not_honoured"}, {[2]string{"due", "not_honoured"}, "not_honoured"}} {
		a := standardhistory.Row{OwedBy: "holder", Status: "ruled", Value: "not_met", Remedy: c.remedies[0]}
		b := standardhistory.Row{OwedBy: "holder", Status: "ruled", Value: "not_met", Remedy: c.remedies[1]}
		refund := standardhistory.Row{OwedBy: "holder", Status: "agreed", Value: "not_met", Remedy: "made"}
		for _, rows := range [][]standardhistory.Row{{a, b}, {b, a}, {refund, a, b}} {
			outcome, detail := standardhistory.Outcome(rows)
			assert.Equal(t, "did_not_hold", outcome)
			assert.Equal(t, c.detail, detail, c.remedies)
		}
	}
}

// A /1 or /2 entry reads as it always has: members that only /3 reads do not
// stop it, whatever their values.
func TestV3MembersDoNotChangeV1Decoding(t *testing.T) {
	tc := baseCase(t)
	octets, err := json.Marshal(tc.Inputs.Deals[0])
	require.NoError(t, err)
	var entry map[string]any
	require.NoError(t, json.Unmarshal(octets, &entry))
	entry["left_out"] = nil
	entry["rows"] = "opaque"
	octets, err = json.Marshal(entry)
	require.NoError(t, err)
	var d standardhistory.Deal
	require.NoError(t, json.Unmarshal(octets, &d))
	deals := append([]standardhistory.Deal{d}, tc.Inputs.Deals[1:]...)
	got, err := standardhistory.Check(tc.Inputs.Card, tc.Inputs.Policy, tc.Inputs.AsOf, deals)
	require.NoError(t, err)
	assert.Equal(t, tc.Expected.Properties, got)
}

// SH §11.1: a deal with no new fact changes outcome when the anchor moves.
func TestV3QuietDealMovesOutcome(t *testing.T) {
	a := v3Case(t, "outcomes-from-rows").Inputs.Deals
	b := v3Case(t, "quiet-deals-later-anchor").Inputs.Deals
	require.Len(t, b, len(a))
	moved := map[string][2]string{}
	for i := range a {
		la, _ := standardhistory.Outcome(a[i].Rows)
		lb, _ := standardhistory.Outcome(b[i].Rows)
		if la != lb {
			moved[a[i].Deal] = [2]string{la, lb}
		}
	}
	assert.Equal(t, map[string][2]string{"deal-314": {"undecided", "held"}}, moved)
}

func TestMalformedV3DealEntryIsAnError(t *testing.T) {
	tc := v3Case(t, "outcomes-from-rows")
	for _, change := range []string{
		`{"outcome":"held"}`,
		`{"rows":[]}`,
		`{"rows":null}`,
		`{"rows":[{"owed_by":"holder","status":"agreed"}]}`,
		`{"rows":[{"owed_by":"holder","status":"not_due","value":"met"}]}`,
		`{"rows":[{"owed_by":"holder","status":"ruled","value":"met"}]}`,
		`{"rows":[{"owed_by":"seller","status":"not_due"}]}`,
		`{"left_out":"late"}`,
		`{"rows":[{"owed_by":"holder","status":"agreed","value":"not_met"}]}`,
		`{"rows":[{"owed_by":"holder","status":"agreed","value":"not_met","remedy":"due"}]}`,
		`{"rows":[{"owed_by":"holder","status":"not_due","local":false}]}`,
		`{"rows":[{"owed_by":"holder","status":"not_due","value":""}]}`,
		`{"rows":[{"owed_by":"holder","status":"agreed","value":"met","remedy":""}]}`,
		`{"outcome":""}`,
	} {
		octets, err := json.Marshal(tc.Inputs.Deals[0])
		require.NoError(t, err)
		var entry map[string]any
		require.NoError(t, json.Unmarshal(octets, &entry))
		var patch map[string]any
		require.NoError(t, json.Unmarshal([]byte(change), &patch))
		for k, v := range patch {
			entry[k] = v
		}
		octets, err = json.Marshal(entry)
		require.NoError(t, err)
		var d standardhistory.Deal
		if json.Unmarshal(octets, &d) != nil {
			continue // refused while decoding
		}
		deals := append([]standardhistory.Deal{d}, tc.Inputs.Deals[1:]...)
		_, err = standardhistory.CheckAs(standardhistory.Derivation3, tc.Inputs.Card, tc.Inputs.Policy, tc.Inputs.AsOf,
			deals)
		assert.Error(t, err, change)
	}
}

// TestV4RefusesLeftOut: a standard_history/4 deal entry has no left_out and
// carries no_witness_time only as true (SH §12); no_witness_time is not a /3
// member, and left_out is.
func TestV4RefusesLeftOut(t *testing.T) {
	var tc vectorCase
	for _, c := range loadFile(t, "vectors-4.json").Cases {
		if c.ID == "no-witness-time-counted" {
			tc = c
		}
	}
	require.Equal(t, "no-witness-time-counted", tc.ID)
	deals := slices.Clone(tc.Inputs.Deals)
	reason := "no_witness_time"
	deals[0].LeftOut = &reason
	_, err := standardhistory.CheckAs(standardhistory.Derivation4, tc.Inputs.Card, tc.Inputs.Policy, tc.Inputs.AsOf,
		deals)
	require.Error(t, err)
	_, err = standardhistory.CheckAs(standardhistory.Derivation3, tc.Inputs.Card, nil, tc.Inputs.AsOf, deals)
	require.NoError(t, err)

	for _, bad := range []string{"false", `"true"`, "null"} {
		var d standardhistory.Deal
		entry := `{"deal":"d","agreed_at":"2026-10-01T00:00:00Z","role":"provided","happened":"no_record",` +
			`"rows":[{"owed_by":"holder","status":"not_due"}],"disputes":[],"no_witness_time":` + bad + `}`
		require.NoError(t, json.Unmarshal([]byte(entry), &d))
		_, err = standardhistory.CheckAs(standardhistory.Derivation4, tc.Inputs.Card, nil, tc.Inputs.AsOf,
			append(slices.Clone(tc.Inputs.Deals), d))
		assert.Error(t, err, bad)
	}

	v3 := v3Case(t, "outcomes-from-rows")
	flagged := slices.Clone(v3.Inputs.Deals)
	flagged[0].NoWitnessTime = true
	_, err = standardhistory.CheckAs(standardhistory.Derivation3, v3.Inputs.Card, nil, v3.Inputs.AsOf, flagged)
	require.Error(t, err)
}

// TestV5CountsShopPurchases: the same shelf counted under standard_history/4
// leaves the shop purchases out, and under /5 counts them, their raised and
// received disputes with them, in shop_preauth (SH §14). A /5 entry, like a
// /4 one, refuses left_out.
func TestV5CountsShopPurchases(t *testing.T) {
	var tc vectorCase
	for _, c := range loadFile(t, "vectors-5.json").Cases {
		if c.ID == "shop-purchases-counted" {
			tc = c
		}
	}
	require.Equal(t, "shop-purchases-counted", tc.ID)
	card := func(derivation string) map[string]any {
		t.Helper()
		octets, err := standardhistory.DeriveAs(derivation, "person", "person_declared", *tc.Inputs.AsOf,
			*tc.Inputs.Policy, tc.Inputs.Deals)
		require.NoError(t, err)
		var m map[string]any
		require.NoError(t, json.Unmarshal(octets, &m))
		return m
	}
	v4, v5 := card(standardhistory.Derivation4), card(standardhistory.Derivation5)
	assert.Equal(t, map[string]any{"of": 16.0, "counted": 14.0, "not_counted": 2.0}, v4["in_window"])
	assert.NotContains(t, v4, "shop_preauth")
	assert.Equal(t, map[string]any{"of": 16.0, "counted": 16.0, "not_counted": 0.0}, v5["in_window"])
	assert.Equal(t, map[string]any{"of": 16.0, "count": 2.0}, v5["shop_preauth"])
	raised := func(m map[string]any) any { return m["disputes"].(map[string]any)["raised"].(map[string]any)["of"] }
	assert.Equal(t, 1.0, raised(v4))
	assert.Equal(t, 2.0, raised(v5))
	received := func(m map[string]any) any { return m["disputes"].(map[string]any)["received"].(map[string]any)["of"] }
	assert.Equal(t, 2.0, received(v4))
	assert.Equal(t, 3.0, received(v5))

	deals := slices.Clone(tc.Inputs.Deals)
	reason := "no_witness_time"
	deals[0].LeftOut = &reason
	_, err := standardhistory.CheckAs(standardhistory.Derivation5, tc.Inputs.Card, tc.Inputs.Policy, tc.Inputs.AsOf,
		deals)
	require.Error(t, err)
}

// TestFinality runs finality-7.json: SH §16.1's finality of a ruling as of the
// card's time.
func TestFinality(t *testing.T) {
	var corpus struct {
		Cases []struct {
			ID     string `json:"id"`
			Inputs struct {
				Ruling standardhistory.Ruling `json:"ruling"`
				At     string                 `json:"at"`
			} `json:"inputs"`
			Expected string `json:"expected"`
		} `json:"cases"`
		Count int `json:"count"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "standard-history-v0", "finality-7.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &corpus))
	require.Len(t, corpus.Cases, corpus.Count)
	for _, tc := range corpus.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			at, err := time.Parse(time.RFC3339, tc.Inputs.At)
			require.NoError(t, err)
			got, err := standardhistory.Finality(tc.Inputs.Ruling, at)
			require.NoError(t, err)
			assert.Equal(t, tc.Expected, got)
		})
	}
	// A malformed time is an error whatever the ruling's mark.
	str := func(s string) *string { return &s }
	by := str("2026-10-20T12:00:00Z")
	for _, final := range []bool{true, false} {
		for _, bad := range []string{"tomorrow", ""} {
			_, err = standardhistory.Finality(standardhistory.Ruling{Final: final, ChallengeBy: str(bad)}, time.Now())
			require.Error(t, err, bad)
			_, err = standardhistory.Finality(standardhistory.Ruling{Final: final, ChallengeBy: by,
				Challenges: []standardhistory.Challenge{{At: "2026-10-18T12:00:00Z", DecidedAt: str(bad)}}}, time.Now())
			require.Error(t, err, bad)
		}
	}
	_, err = standardhistory.Finality(standardhistory.Ruling{ChallengeBy: by,
		Challenges: []standardhistory.Challenge{{At: "soon"}}}, time.Now())
	require.Error(t, err)
}

// TestV7EntryErrors: a /7 dispute whose finality is missing, unknown, not a
// string or at odds with its outcome is the caller's error, never a count
// (SH §16.1); /6 reads no finality.
func TestV7EntryErrors(t *testing.T) {
	load7 := func(t *testing.T) vectorCase {
		for _, c := range loadFile(t, "vectors-7.json").Cases {
			if c.ID == "provisional-and-final" {
				return c
			}
		}
		t.Fatal("no case")
		return vectorCase{}
	}
	at := func(d []standardhistory.Deal, ref string) *standardhistory.Dispute {
		i := slices.IndexFunc(d, func(x standardhistory.Deal) bool { return x.Deal == ref })
		require.GreaterOrEqual(t, i, 0)
		return &d[i].Disputes[0]
	}
	for name, mutate := range map[string]func([]standardhistory.Deal){
		"finality missing":     func(d []standardhistory.Deal) { at(d, "deal-302").Finality = "" },
		"finality unknown":     func(d []standardhistory.Deal) { at(d, "deal-302").Finality = "pending" },
		"final on an open one": func(d []standardhistory.Deal) { at(d, "deal-307").Finality = "final" },
		"none on a ruled one":  func(d []standardhistory.Deal) { at(d, "deal-302").Finality = "none" },
		"provisional on withdrawn": func(d []standardhistory.Deal) {
			x := at(d, "deal-307")
			x.Outcome, x.Finality = "withdrawn", "provisional"
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc := load7(t)
			mutate(tc.Inputs.Deals)
			_, err := standardhistory.CheckAs(standardhistory.Derivation7, tc.Inputs.Card, tc.Inputs.Policy,
				tc.Inputs.AsOf, tc.Inputs.Deals)
			require.Error(t, err)
			_, err = standardhistory.DeriveAs(standardhistory.Derivation7, "person", "person_declared",
				*tc.Inputs.AsOf, *tc.Inputs.Policy, tc.Inputs.Deals)
			require.Error(t, err)
		})
	}
	// The member is named `finality` exactly: another case is a missing member.
	{
		tc := load7(t)
		var deals []standardhistory.Deal
		raw := strings.Replace(mustJSON(t, tc.Inputs.Deals), `"finality":"final"`, `"FINALITY":"final"`, 1)
		require.NoError(t, json.Unmarshal([]byte(raw), &deals))
		_, err := standardhistory.DeriveAs(standardhistory.Derivation7, "person", "person_declared",
			*tc.Inputs.AsOf, *tc.Inputs.Policy, deals)
		require.Error(t, err)
	}
	// Another case beside the exact member does not override it.
	{
		tc := load7(t)
		var deals []standardhistory.Deal
		raw := strings.Replace(mustJSON(t, tc.Inputs.Deals), `"finality":"provisional"`,
			`"finality":"provisional","FINALITY":"final"`, 1)
		require.NoError(t, json.Unmarshal([]byte(raw), &deals))
		i := slices.IndexFunc(deals, func(d standardhistory.Deal) bool { return d.Deal == "deal-308" })
		require.Equal(t, "provisional", deals[i].Disputes[0].Finality)
	}
	// finality that is not a string is refused too.
	var deals []standardhistory.Deal
	tc := load7(t)
	raw := strings.Replace(mustJSON(t, tc.Inputs.Deals), `"finality":"final"`, `"finality":7`, 1)
	require.NoError(t, json.Unmarshal([]byte(raw), &deals))
	_, err := standardhistory.DeriveAs(standardhistory.Derivation7, "person", "person_declared",
		*tc.Inputs.AsOf, *tc.Inputs.Policy, deals)
	require.Error(t, err)
}

// v6Case is the vectors-6.json case id, loaded afresh so a test may change
// its deal entries.
func v6Case(t *testing.T, id string) vectorCase {
	t.Helper()
	for _, c := range loadFile(t, "vectors-6.json").Cases {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no case %s", id)
	return vectorCase{}
}

// TestV6EntryErrors: a /6 entry whose row, dispute or return result is not
// SH §15.2's is the caller's error, never a count; /5 reads none of the new
// members.
func TestV6EntryErrors(t *testing.T) {
	index := func(deals []standardhistory.Deal, ref string) int {
		i := slices.IndexFunc(deals, func(d standardhistory.Deal) bool { return d.Deal == ref })
		require.GreaterOrEqual(t, i, 0, ref)
		return i
	}
	for name, mutate := range map[string]func([]standardhistory.Deal){
		"row without kind":       func(d []standardhistory.Deal) { d[0].Rows[0].Kind = "" },
		"row kind unknown":       func(d []standardhistory.Deal) { d[0].Rows[0].Kind = "shipping" },
		"row without stated_by":  func(d []standardhistory.Deal) { d[0].Rows[0].StatedBy = "" },
		"agreed stated by one":   func(d []standardhistory.Deal) { d[0].Rows[0].StatedBy = "holder" },
		"no_statement by holder": func(d []standardhistory.Deal) { d[index(d, "deal-316")].Rows[0].StatedBy = "holder" },
		"waiting stated by both": func(d []standardhistory.Deal) { d[index(d, "deal-601")].Rows[1].StatedBy = "both" },
		"dispute without row_kind": func(d []standardhistory.Deal) {
			d[index(d, "deal-602")].Disputes[0].RowKind = ""
		},
		"no returns": func(d []standardhistory.Deal) { d[0].Returns = nil },
		"return one side differs": func(d []standardhistory.Deal) {
			(*d[index(d, "deal-603")].Returns)[1].Condition = "differs"
		},
		"return recorded_by unknown": func(d []standardhistory.Deal) {
			(*d[index(d, "deal-603")].Returns)[1].RecordedBy = "witness"
		},
		"return at not a time": func(d []standardhistory.Deal) {
			bad := "2026-10-11"
			(*d[index(d, "deal-603")].Returns)[1].At = &bad
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc := v6Case(t, "counts-by-kind")
			mutate(tc.Inputs.Deals)
			_, err := standardhistory.CheckAs(standardhistory.Derivation6, tc.Inputs.Card, tc.Inputs.Policy,
				tc.Inputs.AsOf, tc.Inputs.Deals)
			require.Error(t, err)
			_, err = standardhistory.DeriveAs(standardhistory.Derivation6, "person", "person_declared",
				*tc.Inputs.AsOf, *tc.Inputs.Policy, tc.Inputs.Deals)
			require.Error(t, err)
		})
	}
	// A /6 entry is not a /5 entry: /5 refuses its returns member and its
	// rows' kind and stated_by, as the Python reference does.
	tc := v6Case(t, "counts-by-kind")
	_, err := standardhistory.DeriveAs(standardhistory.Derivation5, "person", "person_declared",
		*tc.Inputs.AsOf, *tc.Inputs.Policy, tc.Inputs.Deals)
	require.ErrorContains(t, err, "a member a standard_history/5 entry does not have")
	var raw []map[string]any
	require.NoError(t, json.Unmarshal([]byte(mustJSON(t, tc.Inputs.Deals)), &raw))
	for _, d := range raw {
		delete(d, "returns")
	}
	var stripped []standardhistory.Deal
	require.NoError(t, json.Unmarshal([]byte(mustJSON(t, raw)), &stripped))
	_, err = standardhistory.DeriveAs(standardhistory.Derivation5, "person", "person_declared",
		*tc.Inputs.AsOf, *tc.Inputs.Policy, stripped)
	require.ErrorContains(t, err, "a member a standard_history/5 row result does not have")
}

// Row stays comparable, as it was before /6: a caller may compare rows or
// key a map by them.
var _ = map[standardhistory.Row]bool{}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

// TestReturnWithoutAt: SH §15.2 writes at as null when no record has a
// time; a return result without at is refused, and a null one is in the
// window.
func TestReturnWithoutAt(t *testing.T) {
	var r standardhistory.Return
	require.Error(t, json.Unmarshal([]byte(`{"recorded_by":"both","condition":"used"}`), &r))
	require.NoError(t, json.Unmarshal([]byte(`{"at":null,"recorded_by":"buyer","condition":"used"}`), &r))
	assert.Nil(t, r.At)

	tc := v6Case(t, "counts-by-kind")
	i := slices.IndexFunc(tc.Inputs.Deals, func(d standardhistory.Deal) bool { return d.Deal == "deal-603" })
	*tc.Inputs.Deals[i].Returns = append(*tc.Inputs.Deals[i].Returns, r)
	octets, err := standardhistory.DeriveAs(standardhistory.Derivation6, "person", "person_declared",
		*tc.Inputs.AsOf, *tc.Inputs.Policy, tc.Inputs.Deals)
	require.NoError(t, err)
	var card map[string]any
	require.NoError(t, json.Unmarshal(octets, &card))
	assert.Equal(t, map[string]any{"of": 13.0, "both": 7.0, "buyer_only": 4.0, "seller_only": 2.0,
		"used_both": 4.0, "condition_differs": 1.0}, card["returns"])
}

// TestV6DecodedMembers: a /6 return result has exactly at, recorded_by and
// condition, and /6 refuses a returns member or a dispute row_kind that
// does not read; /1 reads the same entry as it always has (SH §15.2, the
// Python reference's _check_entry).
func TestV6DecodedMembers(t *testing.T) {
	tc := v6Case(t, "counts-by-kind")
	entry := func(t *testing.T, edit func(map[string]any)) []standardhistory.Deal {
		t.Helper()
		var raw []map[string]any
		require.NoError(t, json.Unmarshal([]byte(mustJSON(t, tc.Inputs.Deals)), &raw))
		edit(raw[0])
		var deals []standardhistory.Deal
		require.NoError(t, json.Unmarshal([]byte(mustJSON(t, raw)), &deals), "an entry always decodes")
		return deals
	}
	for name, edit := range map[string]func(map[string]any){
		"return with another member": func(d map[string]any) {
			d["returns"] = []any{map[string]any{"at": nil, "recorded_by": "buyer", "condition": "used", "note": "x"}}
		},
		"empty return":              func(d map[string]any) { d["returns"] = []any{map[string]any{}} },
		"entry with another member": func(d map[string]any) { d["note"] = "x" },
		"row with another member": func(d map[string]any) {
			d["rows"].([]any)[0].(map[string]any)["note"] = "x"
		},
		"row member in another case": func(d map[string]any) {
			row := d["rows"].([]any)[0].(map[string]any)
			row["Kind"] = row["kind"]
		},
		"returns not an array": func(d map[string]any) { d["returns"] = "none" },
		"row_kind not a string": func(d map[string]any) {
			d["disputes"] = []any{map[string]any{"side": "raised", "outcome": "open", "forum": "rail", "row_kind": 5}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := standardhistory.DeriveAs(standardhistory.Derivation6, "person", "person_declared",
				*tc.Inputs.AsOf, *tc.Inputs.Policy, entry(t, edit))
			require.Error(t, err)
		})
	}
}

// TestV8EntryErrors: a /8 entry whose forums is missing, not the sorted
// forum classes each once, or names a forum id, or whose dispute has no
// answer of SH §17.1's values, or withdrawn for a dispute not withdrawn, is
// the caller's error, never a count (SH §17.1, §17.2); /7 refuses the /8
// member forums.
func TestV8EntryErrors(t *testing.T) {
	load8 := func(t *testing.T) vectorCase {
		for _, c := range loadFile(t, "vectors-8.json").Cases {
			if c.ID == "seller-tallies" {
				return c
			}
		}
		t.Fatal("no case")
		return vectorCase{}
	}
	derive := func(t *testing.T, token string, deals []standardhistory.Deal) error {
		tc := load8(t)
		_, err := standardhistory.DeriveAs(token, "person", "person_declared", *tc.Inputs.AsOf, *tc.Inputs.Policy, deals)
		return err
	}
	reread := func(t *testing.T, from, to string) []standardhistory.Deal {
		raw := mustJSON(t, load8(t).Inputs.Deals)
		require.Contains(t, raw, from)
		var deals []standardhistory.Deal
		require.NoError(t, json.Unmarshal([]byte(strings.Replace(raw, from, to, 1)), &deals))
		return deals
	}
	require.NoError(t, derive(t, standardhistory.Derivation8, load8(t).Inputs.Deals))
	for name, edit := range map[string][2]string{
		"forums unsorted":         {`"forums":["auto","external"]`, `"forums":["external","auto"]`},
		"forums repeated":         {`"forums":["auto","external"]`, `"forums":["auto","auto"]`},
		"forums a forum id":       {`"forums":["rail"]`, `"forums":["forum-7f3a"]`},
		"forums not an array":     {`"forums":["rail"]`, `"forums":"rail"`},
		"forums null":             {`"forums":["rail"]`, `"forums":null`},
		"forums missing":          {`,"forums":["rail"]`, ``},
		"answer missing":          {`,"answer":"answered"`, ``},
		"answer unknown":          {`"answer":"answered"`, `"answer":"late"`},
		"answer a boolean":        {`"answer":"answered"`, `"answer":true`},
		"answer null":             {`"answer":"answered"`, `"answer":null`},
		"answer another case":     {`"answer":"answered"`, `"ANSWER":"answered"`},
		"withdrawn not withdrawn": {`"answer":"answered"`, `"answer":"withdrawn"`},
	} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, derive(t, standardhistory.Derivation8, reread(t, edit[0], edit[1])))
		})
	}
	// A withdrawn dispute never waits for an answer (SH §17.1).
	for _, c := range loadFile(t, "vectors-8.json").Cases {
		if c.ID != "withdrawn-within-window" {
			continue
		}
		raw := mustJSON(t, c.Inputs.Deals)
		require.Contains(t, raw, `"answer":"withdrawn"`)
		var deals []standardhistory.Deal
		require.NoError(t, json.Unmarshal([]byte(strings.Replace(raw, `"answer":"withdrawn"`, `"answer":"waiting"`, 1)), &deals))
		require.Error(t, derive(t, standardhistory.Derivation8, deals))
	}
	// /7 reads no answer, and refuses the member forums as any member its entry does not have.
	require.Error(t, derive(t, standardhistory.Derivation7, load8(t).Inputs.Deals))
}

// SH §18.2 and §18.3: a row states its settlement under /9 only, and only a
// payment row names one; only a node holder declares itself a business.
func TestDerivation9Refusals(t *testing.T) {
	c := loadFile(t, "vectors-9.json").Cases[0]
	derive := func(derivation, kind string, deals []standardhistory.Deal, opts ...standardhistory.Option) error {
		controller := map[string]string{"person": "person_declared", "node": "node_declared"}[kind]
		_, err := standardhistory.DeriveAs(derivation, kind, controller, *c.Inputs.AsOf, *c.Inputs.Policy, deals, opts...)
		return err
	}
	require.NoError(t, derive(standardhistory.Derivation9, "person", c.Inputs.Deals))
	require.Error(t, derive(standardhistory.Derivation8, "person", c.Inputs.Deals))
	require.Error(t, derive(standardhistory.Derivation9, "person", c.Inputs.Deals, standardhistory.DeclaredBusiness()))
	for _, bad := range []string{`"xyz"`, `7`} {
		octets, err := json.Marshal(c.Inputs.Deals)
		require.NoError(t, err)
		require.Contains(t, string(octets), `"settlement":null`)
		var deals []standardhistory.Deal
		require.NoError(t, json.Unmarshal([]byte(strings.Replace(string(octets), `"settlement":null`,
			`"settlement":`+bad, 1)), &deals))
		require.Error(t, derive(standardhistory.Derivation9, "node", deals), bad)
	}
}

// SH §18.2: at one agreed_at the lowest deal reference holds the settlement,
// whatever the order given, and an entry given twice holds it once.
func TestOneSettlementOneRow(t *testing.T) {
	c := loadFile(t, "vectors-9.json").Cases[0]
	var paid standardhistory.Deal
	for _, d := range c.Inputs.Deals {
		for _, r := range d.Rows {
			if r.Settlement.ID != "" && paid.Deal == "" {
				paid = d
				paid.Rows, paid.Disputes = []standardhistory.Row{r}, []standardhistory.Dispute{}
			}
		}
	}
	require.NotEmpty(t, paid.Deal)
	first, second := paid, paid
	first.Deal, second.Deal = "a", "b"
	unsettled := paid.Rows[0]
	unsettled.Settlement = standardhistory.Settlement{Stated: true}
	second.Rows = []standardhistory.Row{paid.Rows[0], unsettled}
	for name, deals := range map[string][]standardhistory.Deal{
		"a tie, the lower reference given last": {second, first},
		"one entry given twice":                 {first, first},
	} {
		octets, err := standardhistory.DeriveAs(standardhistory.Derivation9, "node", "node_declared", *c.Inputs.AsOf,
			*c.Inputs.Policy, deals, standardhistory.DeclaredBusiness())
		require.NoError(t, err, name)
		var card struct {
			Outside map[string]int `json:"outside_payment"`
		}
		require.NoError(t, json.Unmarshal(octets, &card), name)
		assert.Equal(t, map[string]int{"of": 2, "settled_outside": 1, "no_outside_record": 1}, card.Outside, name)
	}
}
