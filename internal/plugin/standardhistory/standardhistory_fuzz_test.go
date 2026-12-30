// SPDX-License-Identifier: Apache-2.0

package standardhistory_test

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
func TestADealEntryMemberIsReadOnlyUnderItsExactName(t *testing.T) {
	read := func(entry string) standardhistory.Deal {
		var d standardhistory.Deal
		require.NoError(t, json.Unmarshal([]byte(entry), &d), entry)
		return d
	}
	assert.Empty(t, read(`{"Deal":"d","disputes":[]}`).Deal)
	assert.True(t, read(`{"deal":"d","Amount":{"value":"1"},"disputes":[]}`).Unpriced)
	amount := read(`{"deal":"d","amount":{"assetCode":"USD","AssetCode":"EUR","assetScale":2},"disputes":[]}`).Amount
	assert.Equal(t, "USD", amount.AssetCode)
	assert.Empty(t, read(`{"deal":"d","disputes":[{"side":"raised","ROW_KIND":"payment"}]}`).Disputes[0].RowKind)
	assert.Equal(t, "payment", read(`{"deal":"d","disputes":[{"row_kind":"payment","Row_Kind":"delivery"}]}`).Disputes[0].RowKind)
	var row standardhistory.Row
	require.NoError(t, json.Unmarshal([]byte(`{"owed_by":"buyer","Status":"met"}`), &row))
	assert.Empty(t, row.Status)
}
