// SPDX-License-Identifier: Apache-2.0

package standardhistory_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/action-state-group/actionstate/internal/plugin/standardhistory"
)

func FuzzStandardHistoryCheck(f *testing.F) {
	seeds := []string{
		`{}`,
		`null`,
		`[]`,
		`{"derivation":"standard_history/1","bands":[]}`,
		`{"derivation":"standard_history/1","counts":{"x":1.5}}`,
		`[[[[[[[[[[`,
		`not-json`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	validStates := map[string]bool{
		standardhistory.Pass:       true,
		standardhistory.Fail:       true,
		standardhistory.NotChecked: true,
	}
	f.Fuzz(func(t *testing.T, card []byte) {
		p1, err1 := standardhistory.Check(card, nil, nil, nil)
		if err1 != nil {
			t.Fatalf("Check returned unexpected error: %v", err1)
		}
		p2, err2 := standardhistory.Check(card, nil, nil, nil)
		if err2 != nil || !maps.Equal(p1, p2) {
			t.Fatalf("nondeterministic Check: (%v,%v) vs (%v,%v)", p1, err1, p2, err2)
		}
		for _, prop := range standardhistory.Properties {
			st, ok := p1[prop]
			if !ok || !validStates[st] {
				t.Fatalf("property %q missing or invalid state %q", prop, st)
			}
		}
		if (p1["card_form"] != standardhistory.Pass || p1["counts_integral"] != standardhistory.Pass) &&
			p1["denominator"] != standardhistory.NotChecked {
			t.Fatalf("denominator=%q when card_form=%q counts_integral=%q", p1["denominator"], p1["card_form"], p1["counts_integral"])
		}
		wantStd := p1["card_form"] == standardhistory.Pass &&
			p1["counts_integral"] == standardhistory.Pass &&
			p1["denominator"] == standardhistory.Pass
		for _, v := range p1 {
			if v == standardhistory.Fail {
				wantStd = false
				break
			}
		}
		if got := standardhistory.IsStandard(p1); got != wantStd {
			t.Fatalf("IsStandard=%v want %v for %v", got, wantStd, p1)
		}
	})
}

// A deal entry member is read only under its exact name, at every level, as
// the Rust and Python readers read it (actionstate#3182).
func TestADealEntryMemberNameMustBeExact(t *testing.T) {
	const dispute = `{"side":"raised","outcome":"open","forum":"none",%s:"payment"}`
	for level, entry := range map[string]string{
		"deal":    `{"Deal":"d","disputes":[]}`,
		"amount":  `{"deal":"d","amount":{"value":"1","assetcode":"USD","assetScale":2},"disputes":[]}`,
		"dispute": `{"deal":"d","disputes":[` + fmt.Sprintf(dispute, `"ROW_KIND"`) + `]}`,
	} {
		var d standardhistory.Deal
		assert.ErrorContains(t, json.Unmarshal([]byte(entry), &d), "is not exact", level)
	}
	var row standardhistory.Row
	assert.ErrorContains(t, json.Unmarshal([]byte(`{"owed_by":"buyer","Status":"met"}`), &row), "is not exact")
	var exact standardhistory.Deal
	assert.NoError(t, json.Unmarshal([]byte(`{"deal":"d","amount":{"value":"1","assetCode":"USD","assetScale":2},"disputes":[`+fmt.Sprintf(dispute, `"row_kind"`)+`]}`), &exact))
}
