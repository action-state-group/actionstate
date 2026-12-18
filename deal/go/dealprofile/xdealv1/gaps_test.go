// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
)

func gapJournal(t *testing.T, shown int, place int64) []Record {
	t.Helper()
	f := &authFlow{t: t}
	f.intent("pay")
	items := make([]dealprofile.AgentMoveBodyOptionsItem, shown)
	for i := range items {
		items[i] = dealprofile.AgentMoveBodyOptionsItem{ItemCommitment: label(fmt.Sprint("option ", i))}
	}
	found := int64(shown)
	f.seal(TypeAgentMove, true, &dealprofile.AgentMoveBody{Move: "options", Options: items, Found: &found})
	f.seal(TypeIntent, false, &IntentBody{IntentBody: dealprofile.IntentBody{VerbatimCommitment: label("pick"), Move: "picked", AskedOption: place}})
	return f.journal // intent, options (1), pick (2)
}

func TestUnverifiedPick(t *testing.T) {
	j := gapJournal(t, 2, 2)
	for _, tc := range []struct {
		name  string
		gaps  []Gap
		bad   bool
		wantI int
	}{
		{"no gap", nil, false, -1},
		{"a gap before the list it names", []Gap{{State: GapUnreadable, After: 1}}, false, -1},
		{"a gap between the list and the pick", []Gap{{State: GapUnknownOwner, After: 2}}, true, 2},
		{"a gap after the pick", []Gap{{State: GapMissing, After: 3}}, false, -1},
		{"an order mismatch is no newer list", []Gap{{State: GapMisordered, After: 2}}, false, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i, err := UnverifiedPick(j, tc.gaps)
			assert.Equal(t, tc.bad, err != nil)
			assert.Equal(t, tc.wantI, i)
		})
	}
	// No list read at all: any gap before the pick may be one.
	pickOnly := []Record{j[0], j[2]}
	_, err := UnverifiedPick(pickOnly, []Gap{{State: GapUnknownOwner, After: 1}})
	assert.Error(t, err)
	// A list that is readable later does not let an earlier pick pass.
	later := append(append([]Record{}, j...), j[1])
	i, err := UnverifiedPick(later, []Gap{{State: GapUnknownOwner, After: 2}})
	assert.Error(t, err)
	assert.Equal(t, 2, i)
}

func TestCheckActsGapsCouldNotCheck(t *testing.T) {
	j := gapJournal(t, 2, 1)
	act := Record{Block: Block{RecordType: TypePerform}}
	ins := []ActIn{{Record: act}}
	for _, tc := range []struct {
		name string
		gap  Gap
		bad  bool
	}{
		{"a missing mutating step", Gap{State: GapMissing, RecordType: TypeApproval, N: 4, After: 3}, true},
		{"an unreadable options list", Gap{State: GapUnreadable, RecordType: TypeAgentMove, N: 2, After: 1}, true},
		{"a step out of order", Gap{State: GapMisordered, RecordType: TypeIntent, N: 3, After: 1}, true},
		{"an unreadable disclosure changes no authorization", Gap{State: GapUnreadable, RecordType: "disclosure", N: 2, After: 1}, false},
		{"an unreadable claim changes none", Gap{State: GapUnreadable, Kind: "change", RecordType: TypeClaim, N: 2, After: 1}, false},
		{"a record type not known is taken to", Gap{State: GapUnreadable, Kind: "claim", N: 2, After: 1}, true},
		{"an unknown owner outside a pick", Gap{State: GapUnknownOwner, After: 0}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CheckActsGaps(j, []Gap{tc.gap}, ins)
			var cnc *CouldNotCheckError
			if tc.bad {
				require.True(t, errors.As(err, &cnc), "%v", err)
				return
			}
			// Decided as CheckActs decides it: this act cites no check.
			assert.False(t, errors.As(err, &cnc), "%v", err)
		})
	}
	// No act, nothing to decide.
	_, err := CheckActsGaps(j, []Gap{{State: GapMissing, Kind: TypeApproval}}, nil)
	assert.NoError(t, err)
}
