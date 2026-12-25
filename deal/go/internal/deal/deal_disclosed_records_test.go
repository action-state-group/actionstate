package deal

import (
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A deal's bundle carries the originals of the deal's steps and reports that
// its audience may see. The core carries those of the root and what it cites
// only (action-state-group/capsule-evidence#1210), so the plugin adds the
// rest itself, and must add nothing else: not a step or report it withholds,
// and not a record on the log that is neither.
func TestADealBundleDisclosesItsOwnRecordsOnly(t *testing.T) {
	for name, setup := range map[string]func(*testing.T){
		"a deal on a book": func(*testing.T) {}, "a v0 deal on the store's log": legacyDeals,
	} {
		t.Run(name, func(t *testing.T) {
			setup(t)
			inLogReports(t)
			id := cancelAfterPurchase(t)
			_, own := dealReceipt(t, id) // seals a report on the log, which no step cites
			reportID := reportIDOf(t, own)
			withSession(t, func(s *dealSession) {
				require.NoError(t, s.useDeal(t.Context(), id, false))
				events, err := s.load(t.Context(), id)
				require.NoError(t, err)
				require.Greater(t, len(events), 2)
				var steps []string
				for _, e := range events {
					steps = append(steps, e.CapsuleID)
				}

				assert.ElementsMatch(t, append([]string{reportID}, steps...), originalsIn(t, s, events, nil))
				assert.ElementsMatch(t, append([]string{steps[0]}, steps[2:]...),
					originalsIn(t, s, events, map[string]bool{reportID: true, steps[1]: true}), "one step and the report withheld")

				other, err := s.publishRecord(t.Context(), s.t, cli.Request{Version: "capsule-seal-request/v1", Capsule: emit.Input{
					ActionID: "another-tool/1", ActionType: emit.ActionTypeFYI, Operator: "someone", Developer: "another-tool", Timestamp: time.Now().UTC(),
				}, Payload: []byte(`{"type":"another_tool_note","text":"not part of this deal"}`)})
				require.NoError(t, err)
				got := originalsIn(t, s, events, nil)
				assert.ElementsMatch(t, append([]string{reportID}, steps...), got)
				assert.NotContains(t, got, other.CapsuleID, "a record the plugin does not know")
			})
		})
	}
}

// originalsIn assembles the deal's bundle and lists the records whose
// original it carries; every record on the log is in it.
func originalsIn(t *testing.T, s *dealSession, events []sealedEvent, withhold map[string]bool) []string {
	t.Helper()
	b, _, err := s.dealAssemble(t.Context(), events, withhold)
	require.NoError(t, err)
	entries, err := s.t.Log.ScanEntries(t.Context(), 0, 100)
	require.NoError(t, err)
	assert.Len(t, b["records"], len(entries))
	var out []string
	for id, d := range b["disclosures"].(map[string]interface{}) {
		if _, ok := d.(map[string]interface{})["agent_input"]; ok {
			out = append(out, id)
		}
	}
	return out
}
