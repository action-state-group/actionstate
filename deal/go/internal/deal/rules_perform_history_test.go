// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A perform (a return, a receipt or any other) moves no money, so the rules
// history reads it as a decided act of amount 0 that the checker's own decoder
// accepts, for the acts of a shelf written before this too (evidencebook#2089).
func TestAPerformInTheRulesHistoryIsReadAsAmountZero(t *testing.T) {
	setups := map[string]func(*testing.T) (*handshakeV1, string){"buyer": buyerCommitted, "seller": sellerChecked}
	acts := map[string][]string{
		"buyer":  {"return_used", "return_unused", "deliver"},
		"seller": {"return_received_used", "return_received_unused", "deliver"},
	}
	for side, setup := range setups {
		for _, act := range acts[side] {
			t.Run(side+" "+act, func(t *testing.T) {
				h, check := setup(t)
				dealRun(t, "perform", "--deal", h.dealID, "--check", check, "--act", act, "--observed", act,
					"--out", filepath.Join(t.TempDir(), "perform.json"))
				// The stored event is unchanged: no amount.
				events := v1ActEvents(t, h.dealID)
				require.Len(t, events, 1)
				assert.Nil(t, events[0].Event.Act.AmountMinor)
				withSession(t, func(s *dealSession) {
					history, scope, err := s.rulesHistory(t.Context())
					require.NoError(t, err)
					assert.True(t, scope.Complete)
					require.Len(t, history, 1)
					raw, err := json.Marshal(history[0])
					require.NoError(t, err)
					rec, err := guard.DecodeHistoryAct(raw)
					require.NoError(t, err, "the checker's decoder reads the perform: %s", raw)
					require.NotNil(t, rec.AmountMinor)
					assert.Zero(t, *rec.AmountMinor)
					if rec.SpendMinor != nil {
						assert.Zero(t, *rec.SpendMinor)
					}
				})
			})
		}
	}
}

// Only a perform's amountless commit is read as 0: a commit that states an
// amount, a payment and an act that is not the one asked for are returned as
// they are.
func TestPerformMovesNoMoneyLeavesOtherActsAlone(t *testing.T) {
	n := int64(700)
	evs := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "commit"}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "commit", AmountMinor: &n}}},
		{CapsuleID: "c", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", Direction: "out"}}},
	}
	got := performMovesNoMoney(evs, "a")
	require.NotNil(t, got[0].Event.Act.AmountMinor)
	assert.Zero(t, *got[0].Event.Act.AmountMinor)
	assert.Nil(t, evs[0].Event.Act.AmountMinor, "the caller's events are not changed")
	for _, id := range []string{"b", "c", "missing"} {
		same := performMovesNoMoney(evs, id)
		assert.Equal(t, evs, same, id)
	}
}
