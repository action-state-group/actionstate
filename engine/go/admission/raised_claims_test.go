// SPDX-License-Identifier: Apache-2.0

package admission

import (
	"encoding/json"
	"testing"
)

// The raised tally is read by outcome, apart from the received one; on a card
// with finality only the _final parts of a ruling count.
func TestRaisedClaims(t *testing.T) {
	plain := `{"of":9,"by_outcome":{"open":2,"for":1,"against":5,"split":0,"no_finding":0,"withdrawn":1}}`
	want := Raised{Of: 9, Open: 2, For: 1, Against: 5, Withdrawn: 1}
	if got := raisedClaims(json.RawMessage(plain), false); got == nil || *got != want {
		t.Errorf("plain: got %+v, want %+v", got, want)
	}

	final := `{"of":7,"by_outcome":{"open":1,"for_final":1,"for_provisional":1,"against_final":2,"against_provisional":1,` +
		`"split_final":0,"split_provisional":0,"no_finding_final":0,"no_finding_provisional":0,"withdrawn":1}}`
	want = Raised{Of: 7, Open: 1, For: 1, Against: 2, Withdrawn: 1}
	if got := raisedClaims(json.RawMessage(final), true); got == nil || *got != want {
		t.Errorf("final: got %+v, want %+v", got, want)
	}

	for name, bad := range map[string]string{
		"missing":       ``,
		"null":          `null`,
		"no by_outcome": `{"of":1}`,
		"a part absent": `{"of":1,"by_outcome":{"open":1,"for":0,"against":0,"split":0,"no_finding":0}}`,
		"a negative":    `{"of":1,"by_outcome":{"open":-1,"for":0,"against":0,"split":0,"no_finding":0,"withdrawn":0}}`,
	} {
		if got := raisedClaims(json.RawMessage(bad), false); got != nil {
			t.Errorf("%s: got %+v, want nil", name, got)
		}
	}
}
