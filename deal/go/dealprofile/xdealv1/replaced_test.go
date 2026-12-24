// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/stretchr/testify/assert"
)

// A replaced ruling stands until the decision's time, and its replacement has
// no effect before it (PROFILE.md section 5); an untimed decision is not made.
func TestRulingsAt(t *testing.T) {
	early, late := "2026-11-02T00:00:00Z", "2026-11-05T00:00:00Z"
	decision := recRef{bookCase, 2}
	in := rowstatus.Input{Rulings: []rowstatus.Ruling{{Final: true, Value: ValueNotMet}, {Final: true, Value: ValueMet}}}
	src := rowSources{rulings: []recRef{{bookCase, 0}, {bookCase, 1}}, rulingChallengeBy: []string{"", ""},
		rulingChallenges: [][]recRef{nil, nil}, decided: [][]*recRef{nil, nil},
		replaced: []*recRef{&decision, nil}, replaces: []*recRef{nil, &decision}}
	for _, c := range []struct {
		name     string
		decided  rowstatus.Time
		at, want string
	}{
		{"before the decision", &late, early, ValueNotMet},
		{"at the decision", &late, late, ValueMet},
		{"untimed decision", nil, late, ValueNotMet},
	} {
		got, _ := rulingsAt(in, src, func(recRef) rowstatus.Time { return c.decided }, c.at)
		if assert.Len(t, got.Rulings, 1, c.name) {
			assert.Equal(t, c.want, got.Rulings[0].Value, c.name)
		}
	}

	row := StatusRow{Input: StatusRowInput{Rulings: []StatusRuling{
		{Final: true, Value: ValueNotMet, Time: KnownTime(early), ReplacedAt: &StatusTime{Known: late}},
		{Final: true, Value: ValueMet, Time: KnownTime(early), EffectiveFrom: &StatusTime{Known: late}},
	}}}
	for at, want := range map[string]string{early: ValueNotMet, late: ValueMet} {
		got, err := ResolveRow(row, at, nil)
		assert.NoError(t, err)
		if assert.Len(t, got.Rulings, 1, at) {
			assert.Equal(t, want, got.Rulings[0].Value, at)
		}
	}
}
