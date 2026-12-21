package admission

import (
	"testing"
	"time"
)

// The two record-only rows over a peer's published verdict counts
// (evidencebook#1954, Sherlock2's ruling on capsules-plugin#289).
func TestVerdictRows(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	cell := func(total *int64, why string) ServedPeriod { return ServedPeriod{Total: total, Suppressed: why} }
	cp := func(c ServedPeriod, other bool) ContradictedPeriod {
		return ContradictedPeriod{Cell: c, OtherPublished: other}
	}
	week := func(s *Served) *Served { s.LengthS, s.Floor = 604800, 5; return s }
	row := func(check string) Row { return Row{Check: check, Params: map[string]int64{"window": 4}} }
	verified := func(s *Served) Card { return Card{State: CardVerified, Served: s} }

	for _, tc := range []struct {
		name   string
		check  string
		card   Card
		result string
		count  int64
	}{
		// Corroborated: pass when a total is published; never a fail.
		{"corroborated published", "card.verdicts_corroborated",
			verified(week(&Served{Verdicts: []ServedPeriod{cell(nil, SuppressedBelowFloor), cell(n(7), "")}})), Pass, 1},
		{"corroborated published twice", "card.verdicts_corroborated",
			verified(week(&Served{Verdicts: []ServedPeriod{cell(n(6), ""), cell(n(7), "")}})), Pass, 2},
		{"corroborated zero only", "card.verdicts_corroborated", verified(week(&Served{Verdicts: []ServedPeriod{cell(n(0), "")}})), NotRead, 0},
		{"corroborated zero and published", "card.verdicts_corroborated",
			verified(week(&Served{Verdicts: []ServedPeriod{cell(n(0), ""), cell(n(7), "")}})), Pass, 1},
		{"corroborated only suppressed", "card.verdicts_corroborated",
			verified(week(&Served{Verdicts: []ServedPeriod{cell(nil, SuppressedBelowFloor), cell(nil, SuppressedComplementary)}})), NotRead, 0},
		{"corroborated outside the window", "card.verdicts_corroborated",
			verified(week(&Served{Verdicts: []ServedPeriod{cell(n(9), ""), {}, {}, {}, {}}})), NotRead, 0},
		{"corroborated none listed", "card.verdicts_corroborated", verified(week(&Served{Verdicts: []ServedPeriod{}})), NotRead, 0},
		{"corroborated no verdict counts", "card.verdicts_corroborated", verified(week(&Served{})), NotRead, 0},
		{"corroborated not weekly", "card.verdicts_corroborated",
			verified(&Served{LengthS: 86400, Floor: 5, Verdicts: []ServedPeriod{cell(n(7), "")}}), NotRead, 0},
		{"corroborated floor 10", "card.verdicts_corroborated",
			verified(&Served{LengthS: 604800, Floor: 10, Verdicts: []ServedPeriod{cell(n(7), "")}}), NotRead, 0},
		{"corroborated card unanswered", "card.verdicts_corroborated",
			Card{State: CardUnanswered, Served: week(&Served{Verdicts: []ServedPeriod{cell(n(7), "")}})}, NotRead, 0},
		// Contradicted: fail when published; pass when another class has a
		// total and every contradicted cell is below_floor; else not_read.
		{"contradicted published", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(n(6), ""), true), cp(cell(nil, SuppressedBelowFloor), true)}})), Fail, 1},
		{"contradicted published beats a complementary cell", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(n(5), ""), false), cp(cell(nil, SuppressedComplementary), false)}})), Fail, 1},
		{"contradicted all below floor, other published", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(nil, SuppressedBelowFloor), true), cp(cell(nil, SuppressedBelowFloor), false), cp(cell(nil, SuppressedBelowFloor), true)}})), Pass, 2},
		{"contradicted zero reads as below the floor", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(n(0), ""), true)}})), Pass, 1},
		{"contradicted below floor but no other class", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(nil, SuppressedBelowFloor), false)}})), NotRead, 0},
		{"contradicted complementary", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(nil, SuppressedComplementary), true), cp(cell(nil, SuppressedBelowFloor), true)}})), NotRead, 0},
		{"contradicted negative total", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(n(-1), ""), true)}})), NotRead, 0},
		{"contradicted unknown suppression reason", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(nil, "other"), true)}})), NotRead, 0},
		{"contradicted cell absent", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(nil, ""), true), cp(cell(nil, SuppressedBelowFloor), true)}})), NotRead, 0},
		{"contradicted published outside the window", "card.verdicts_contradicted",
			verified(week(&Served{Contradicted: []ContradictedPeriod{cp(cell(n(9), ""), true), cp(cell(nil, SuppressedBelowFloor), true), cp(cell(nil, SuppressedBelowFloor), true),
				cp(cell(nil, SuppressedBelowFloor), true), cp(cell(nil, SuppressedBelowFloor), true)}})), Pass, 4},
		{"contradicted none listed", "card.verdicts_contradicted", verified(week(&Served{Contradicted: []ContradictedPeriod{}})), NotRead, 0},
		{"contradicted not carried", "card.verdicts_contradicted", verified(week(&Served{})), NotRead, 0},
		{"contradicted not weekly", "card.verdicts_contradicted",
			verified(&Served{LengthS: 86400, Floor: 5, Contradicted: []ContradictedPeriod{cp(cell(nil, SuppressedBelowFloor), true)}}), NotRead, 0},
		{"contradicted floor 10", "card.verdicts_contradicted",
			verified(&Served{LengthS: 604800, Floor: 10, Contradicted: []ContradictedPeriod{cp(cell(nil, SuppressedBelowFloor), true)}}), NotRead, 0},
		{"contradicted card unanswered", "card.verdicts_contradicted",
			Card{State: CardUnanswered, Served: week(&Served{Contradicted: []ContradictedPeriod{cp(cell(n(6), ""), true)}})}, NotRead, 0},
	} {
		var res RowResult
		if tc.check == "card.verdicts_corroborated" {
			res = verdictsCorroborated(row(tc.check), tc.card)
		} else {
			res = verdictsContradicted(row(tc.check), tc.card)
		}
		if res.Result != tc.result {
			t.Errorf("%s: got %s, want %s", tc.name, res.Result, tc.result)
			continue
		}
		if tc.result == NotRead {
			if res.Count != nil {
				t.Errorf("%s: not_read carries a count", tc.name)
			}
			continue
		}
		if *res.Count != tc.count || *res.Denominator != 4 {
			t.Errorf("%s: got %d/%d, want %d/4", tc.name, *res.Count, *res.Denominator, tc.count)
		}
	}
}

// own.no_adverse_adjudication counts only final rulings, and with
// trust_roots.adjudicators listed only those from a listed adjudicator
// (evidencebook#1728; Sherlock 2026-12-21: no list counts every final ruling
// held, and the row says which rule it used).
func TestAdverseAdjudicationCounting(t *testing.T) {
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	at := now.AddDate(0, 0, -3)
	r := Row{ID: "adverse", Check: "own.no_adverse_adjudication", Params: map[string]int64{"window_days": 30}}
	in := func(vs ...Verdict) Inputs { return Inputs{Now: now, Own: &OwnHistory{Verdicts: vs}} }
	adv := func(final bool, who string) Verdict {
		return Verdict{At: at, Adverse: true, Final: final, Adjudicator: who}
	}
	for _, tc := range []struct {
		name   string
		roots  TrustRoots
		vs     []Verdict
		result string
		count  int64
		denom  int64
		reason string
	}{
		{"no list, final adverse counts", TrustRoots{}, []Verdict{adv(true, "adj-x")}, Fail, 1, 1, ReasonNoAdjudicatorsListed},
		{"no list, provisional never counts", TrustRoots{}, []Verdict{adv(false, "adj-x")}, Pass, 0, 0, ReasonNoAdjudicatorsListed},
		{"list, listed final counts", TrustRoots{Adjudicators: []string{"adj-x"}}, []Verdict{adv(true, "adj-x")}, Fail, 1, 1, ReasonAdjudicatorsListed},
		{"list, unlisted final does not count", TrustRoots{Adjudicators: []string{"adj-y"}}, []Verdict{adv(true, "adj-x")}, Pass, 0, 0, ReasonAdjudicatorsListed},
		{"list, listed provisional does not count", TrustRoots{Adjudicators: []string{"adj-x"}}, []Verdict{adv(false, "adj-x")}, Pass, 0, 0, ReasonAdjudicatorsListed},
		{"list, one listed final among others", TrustRoots{Adjudicators: []string{"adj-x"}},
			[]Verdict{adv(true, "adj-y"), adv(true, "adj-x"), adv(false, "adj-x")}, Fail, 1, 1, ReasonAdjudicatorsListed},
	} {
		res := readRow(r, in(tc.vs...), nil, tc.roots)
		if res.Result != tc.result || *res.Count != tc.count || *res.Denominator != tc.denom || res.Reason != tc.reason {
			t.Errorf("%s: got %s %d/%d %q", tc.name, res.Result, *res.Count, *res.Denominator, res.Reason)
		}
	}
	// No ruling held at all stays not_read and names no rule.
	if res := readRow(r, in(), nil, TrustRoots{}); res.Result != NotRead || res.Reason != "" {
		t.Errorf("no ruling held: got %s %q", res.Result, res.Reason)
	}
}

func TestDecodeVerdictFinal(t *testing.T) {
	in := func(f string) []byte {
		return []byte(`{"now":"2026-10-30T12:00:00Z","own":{"verdicts":[{"at":"2026-10-20T00:00:00Z","adverse":true` + f + `}]}}`)
	}
	for _, tc := range []struct {
		name, member string
		final, ok    bool
	}{{"absent reads as final", "", true, true}, {"true", `,"final":true`, true, true}, {"false", `,"final":false`, false, true},
		{"null is refused", `,"final":null`, false, false}, {"a string is refused", `,"final":"true"`, false, false}} {
		got, err := DecodeInputs(in(tc.member))
		if (err == nil) != tc.ok {
			t.Errorf("%s: err %v", tc.name, err)
		} else if tc.ok && got.Own.Verdicts[0].Final != tc.final {
			t.Errorf("%s: final %v", tc.name, got.Own.Verdicts[0].Final)
		}
	}
}
