package readiness

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOneAnswerVerdicts(t *testing.T) {
	row := func(answer, verdict string) RowAnswer { return RowAnswer{Answer: answer, Verdict: verdict} }
	for name, c := range map[string]struct {
		rows          []RowAnswer
		verdict, said string
	}{
		"one whole answer":   {[]RowAnswer{row("refunded", NotMet), row("policy", Met), row("policy", Met)}, Met, SayAnswer + "policy"},
		"each lacks a row":   {[]RowAnswer{row("refunded", NotMet), row("policy", Met), row("policy", NotMet)}, NotMet, ""},
		"one cannot be seen": {[]RowAnswer{row("refunded", NotMet), row("received", NotEvaluable)}, NotEvaluable, SayNotCheckable},
		"halves of two":      {[]RowAnswer{row("a", Met), row("a", NotEvaluable), row("b", Met), row("b", NotMet)}, NotEvaluable, SayNotCheckable},
	} {
		got, ok := Answer{Reason: "13.1", Side: "merchant", Rows: c.rows}.OneAnswer()
		require.True(t, ok, name)
		assert.Equal(t, "r13_1_merchant_one_answer", got.ID, name)
		assert.Equal(t, c.verdict, got.Verdict, name)
		assert.Equal(t, c.said, got.Say, name)
	}
	with := Answer{Reason: "13.1", Side: "merchant", Rows: []RowAnswer{row("refunded", Met), {Answer: "refunded", Verdict: NotMet, optional: true}}}
	got, _ := with.OneAnswer()
	assert.Equal(t, Met, got.Verdict, "an optional row never counts against its answer")
	_, ok := Answer{Reason: "13.6", Side: "merchant", Rows: []RowAnswer{row("", Met)}}.OneAnswer()
	assert.False(t, ok, "a side with no alternatives has no such row")
}

// The contract requires exactly the sides the evaluator decides this way, with
// the same ids and words; a card seller with nothing under 13.1 is never met.
func TestOneAnswerIsTheContractsRequirement(t *testing.T) {
	data, err := os.ReadFile("../../../packs/dispute-readiness/compiled/contract.json")
	require.NoError(t, err)
	var contract struct {
		Requirements []struct{ ID, Statement, Tier string }
	}
	require.NoError(t, json.Unmarshal(data, &contract))
	required := map[string]string{}
	mustHave := map[string]bool{}
	for _, r := range contract.Requirements {
		if len(r.ID) > 11 && r.ID[len(r.ID)-11:] == "_one_answer" {
			required[r.ID] = r.Statement
			mustHave[r.ID] = r.Tier == "must_have"
		}
	}
	p, err := Embedded()
	require.NoError(t, err)
	decided := map[string]string{}
	for _, row := range p.Rows {
		a := Evaluate(p, Facts{Rails: []string{railCard}}, row.Reason, row.Side)
		if got, ok := a.OneAnswer(); ok {
			decided[got.ID] = got.Statement
			assert.NotEqual(t, Met, got.Verdict, got.ID)
			assert.True(t, mustHave[got.ID], got.ID)
		}
	}
	assert.Equal(t, decided, required)
	// A card file for goods: nothing refunded, and no field holds delivery proof.
	got, ok := Evaluate(p, Facts{Rails: []string{railCard}, Held: map[string]State{"delivery_proof": Unseen}}, "13.1", "merchant").OneAnswer()
	require.True(t, ok)
	assert.Equal(t, NotEvaluable, got.Verdict)
	assert.Equal(t, SayNotCheckable, got.Say)
}
