// SPDX-License-Identifier: Apache-2.0

package readiness

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asked is what each reason asks of each side and the rule it rests on, held
// apart from the pack and the cases so a dropped row, a dropped case or a
// wrong citation fails here.
var asked = map[[2]string]map[string]string{
	{"13.1", "cardholder"}: {"item_not_received": "11.11.2.5", "expected_date_or_address": "11.11.2.5", "purchase_description": "11.11.2.5", "attempt_to_resolve": "11.11.2.5"},
	{"13.1", "merchant"}:   {"credit_issued": "11.11.2.6", "delivery_proof": "11.11.2.6"},
	{"13.3", "cardholder"}: {"problem_described": "11.11.4.5", "date_received": "11.11.4.5", "item_description": "11.11.4.5", "attempt_to_resolve": "11.11.4.5", "return_made": "11.11.4.2", "return_details": "11.11.4.5"},
	{"13.3", "merchant"}:   {"credit_issued": "11.11.4.6", "matched_description": "11.11.4.6", "claim_answered": "11.11.4.6"},
	{"13.6", "cardholder"}: {"credit_due": "11.11.7.5"},
	{"13.6", "merchant"}:   {"credit_issued": "11.11.7.6"},
	{"13.7", "cardholder"}: {"cancellation_date": "11.11.8.5", "purchase_description": "11.11.8.5", "date_received": "11.11.8.5", "return_details": "11.11.8.5", "attempt_to_resolve": "11.11.8.2"},
	{"13.7", "merchant"}:   {"credit_issued": "11.11.8.6", "limited_policy_shown": "11.11.8.6", "policy_not_followed": "11.11.8.6"},
	{"10.4", "cardholder"}: {"participation_denied": "11.8.5.5"},
	{"10.4", "merchant"}:   {"authenticated_or_earlier_purchases": "11.8.5.3"},
}

func TestTheShippedPackAnswersEveryScriptedDeal(t *testing.T) {
	data, err := os.ReadFile("../../../packs/dispute-readiness/compiled/compiled.json")
	require.NoError(t, err)
	pack, err := Load(data)
	require.NoError(t, err)
	var scripted struct {
		Edition string `json:"rulebook_edition"`
		Cases   []struct {
			Name   string `json:"name"`
			Reason string `json:"reason"`
			Side   string `json:"side"`
			Facts  Facts  `json:"facts"`
			Only   bool   `json:"evaluator_only"`
			Want   struct {
				State   string            `json:"state"`
				Missing [][2]string       `json:"missing"`
				Say     map[string]string `json:"say"`
			} `json:"want"`
		} `json:"cases"`
	}
	raw, err := os.ReadFile("../../../testdata/dispute-readiness/cases.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &scripted))
	assert.Equal(t, scripted.Edition, pack.Edition)

	inPack := map[[2]string]map[string]string{}
	check := map[string]string{} // row id -> its check
	for _, r := range pack.Rows {
		cell := [2]string{r.Reason, r.Side}
		if inPack[cell] == nil {
			inPack[cell] = map[string]string{}
		}
		inPack[cell][r.Check], check[r.ID] = r.Rule, r.Check
	}
	assert.Equal(t, asked, inPack)

	ready, lacking := map[[2]string]bool{}, map[string]bool{}
	for _, c := range scripted.Cases {
		cell := [2]string{c.Reason, c.Side}
		assert.Equal(t, !fromAFile(c.Facts), c.Only, c.Name)
		if c.Facts.Held["return_details"] == Held {
			assert.Equal(t, Held, c.Facts.Held["return_made"], c.Name)
		}
		got := Evaluate(pack, c.Facts, c.Reason, c.Side)
		assert.Equal(t, got, Evaluate(pack, c.Facts, c.Reason, c.Side), c.Name)
		assert.Equal(t, c.Want.State, got.State, c.Name)
		assert.Equal(t, scripted.Edition, got.Edition, c.Name)
		missing := [][2]string{}
		for _, row := range got.Rows {
			assert.Equal(t, asked[cell][check[row.ID]], row.Rule, c.Name)
			if say, ok := c.Want.Say[check[row.ID]]; ok {
				assert.Equal(t, say, row.Say, c.Name)
			}
			if row.Verdict == Met {
				continue
			}
			if row.Get == "" {
				// Only a row of an answer the side did not need asks nothing.
				assert.NotEmpty(t, row.Answer, c.Name)
				continue
			}
			missing = append(missing, [2]string{check[row.ID], row.Rule})
		}
		assert.ElementsMatch(t, c.Want.Missing, missing, c.Name)
		ready[cell] = ready[cell] || got.State == Ready
		// A fact is shown to be needed by a deal that lacks it, and no other
		// of its answer, and is not ready.
		for _, m := range missing {
			alone := true
			for _, other := range missing {
				alone = alone && (other == m || answerOf(pack, cell, other[0]) != answerOf(pack, cell, m[0]))
			}
			if alone && got.State != Ready {
				lacking[c.Reason+c.Side+m[0]] = true
			}
		}
		// A ready side lists as not given only an optional row, or a row of an
		// answer it did not take.
		for _, m := range missing {
			if got.State == Ready && answerOf(pack, cell, m[0]) == "" {
				assert.Equal(t, checkReturnDetails, m[0], c.Name)
			}
		}
		out, err := json.Marshal(got)
		require.NoError(t, err)
		noVerdictWords(t, string(out), c.Name)
	}
	for cell, facts := range asked {
		assert.True(t, ready[cell], "no ready case for %v", cell)
		for fact := range facts {
			if fact == checkReturnDetails {
				continue // never a reason to be missing
			}
			assert.True(t, lacking[cell[0]+cell[1]+fact], "no case lacks only %s for %v", fact, cell)
		}
	}
	noVerdictWords(t, string(data), "the pack")
}

// fromAFile says whether Read can give these facts: a case it cannot give is
// marked evaluator_only.
func fromAFile(f Facts) bool {
	if f.Authentication != "" || len(f.Earlier) > 0 {
		return false
	}
	// The reader sets both together.
	if f.Held["return_details"] == Held && f.Held["return_made"] != Held {
		return false
	}
	for fact, state := range f.Held {
		switch fact {
		case "matched_description", "limited_policy_shown", "policy_not_followed", "participation_denied":
			if state != Unseen {
				return false
			}
		case "item_description", "purchase_description":
			if state != Unseen && state != NotOpened {
				return false
			}
		case "expected_date_or_address", "attempt_to_resolve", "cancellation_date", "return_details", "claim_answered":
			if state != Held && state != Unseen {
				return false
			}
		case "item_not_received", "problem_described", "delivery_proof", "authenticated_or_earlier_purchases":
			if state != Unseen {
				return false
			}
		default:
			if state != Absent && state != Held {
				return false
			}
		}
	}
	return true
}

func answerOf(p Pack, cell [2]string, check string) string {
	for _, r := range p.cell(cell[0], cell[1]) {
		if r.Check == check {
			return r.Answer
		}
	}
	return ""
}

func noVerdictWords(t *testing.T, text, where string) {
	t.Helper()
	for _, word := range []string{"compliant", "will win"} {
		assert.NotContains(t, strings.ToLower(text), word, where)
	}
}

// No record says whether a sale was goods or a service (actionstate#3420), so
// a service, which has no return to hold, reads missing and its line says why.
func TestAServiceDealReadsMissingAndSaysTheVersionCoversGoodsOnly(t *testing.T) {
	data, err := os.ReadFile("../../../packs/dispute-readiness/compiled/compiled.json")
	require.NoError(t, err)
	pack, err := Load(data)
	require.NoError(t, err)
	service := Facts{Rails: []string{"card"}, CancelReached: true, Held: map[string]State{
		"problem_described": Held, "date_received": Held, "item_description": Held, "cancellation_date": Held}}
	got := Evaluate(pack, service, "13.3", "cardholder")
	assert.Equal(t, Missing, got.State)
	said := false
	for _, row := range got.Rows {
		if row.Verdict == Met {
			continue
		}
		said = true
		assert.Contains(t, row.Get, "this version covers goods only; for a service the rule asks for a cancellation, or a credit request if the service was already given")
	}
	assert.True(t, said)
}
