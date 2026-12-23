package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An x-deal-v1 check reads the profile's earlier x-deal-v0 acts from their own
// deals' logs: the session has no deal log open, and it panicked (#2839). The
// acts of a deal made before books and of one on a book are both read, with
// who they were with; one whose deal cannot be opened leaves the history
// incomplete.
func TestAV1CheckReadsEarlierV0Acts(t *testing.T) {
	for _, books := range []bool{false, true} {
		t.Run(fmt.Sprintf("books=%v", books), func(t *testing.T) {
			old := dealNewDealsOnBooks
			dealNewDealsOnBooks = books
			t.Cleanup(func() { dealNewDealsOnBooks = old })
			dealID := stickerDeal(t, "card", false)
			checker := recordingChecker(t, checkerPrints("allow", passFinding))
			require.Equal(t, "pass", dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, stickerPay))["verdict"])
			act := payNow(t, dealID, 454)
			require.Equal(t, false, act["unchecked"])

			// The upgrade: the profile starts x-deal-v1 deals from here on.
			dealRun(t, "set-version", "x-deal-v1", "--migrate")
			check := func() (history []any, scope map[string]any) {
				id := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(v1OfferInput, "2026-11-02T10:00:00Z", "2099-11-02T10:00:00Z", 1)),
					"--out", t.TempDir()+"/offer.json")["deal_id"].(string)
				dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
				dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
				inputs := checkerInputs(t, checker)
				last := inputs[len(inputs)-1]
				history, _ = last["history"].([]any)
				return history, last["history_scope"].(map[string]any)
			}
			history, scope := check()
			require.Len(t, history, 1)
			record := history[0].(map[string]any)
			assert.Equal(t, act["capsule_id"], record["capsule_id"])
			assert.NotNil(t, record["counterparty"])
			assert.Equal(t, true, scope["complete"])

			// An act whose time cannot be read is left out, and said so.
			if !books {
				withSession(t, func(s *dealSession) {
					_, err := s.db.ExecContext(t.Context(), `CREATE TEMP TABLE kept AS SELECT * FROM deal_steps`)
					require.NoError(t, err)
					_, err = s.db.ExecContext(t.Context(), `CREATE TABLE kept_steps AS SELECT * FROM kept`)
					require.NoError(t, err)
					_, err = s.db.ExecContext(t.Context(), `UPDATE deal_steps SET local=json_set(local,'$.at','never') WHERE deal_id=? AND json_extract(local,'$.act') IS NOT NULL`, dealID)
					require.NoError(t, err)
				})
				history, scope = check()
				assert.Empty(t, history)
				assert.Equal(t, false, scope["complete"])
				// Put the time back, so the next case starts from a readable act.
				withSession(t, func(s *dealSession) {
					_, err := s.db.ExecContext(t.Context(), `UPDATE deal_steps SET local=(SELECT local FROM kept_steps k WHERE k.deal_id=deal_steps.deal_id AND k.n=deal_steps.n)`)
					require.NoError(t, err)
				})
				history, scope = check()
				require.Len(t, history, 1)
				assert.Equal(t, true, scope["complete"])
			}

			// The act's deal can no longer be opened: the history says so.
			withSession(t, func(s *dealSession) {
				_, err := s.db.ExecContext(t.Context(), `DELETE FROM deal_keys WHERE deal_id=?`, dealID)
				require.NoError(t, err)
			})
			history, scope = check()
			assert.Empty(t, history)
			assert.Equal(t, false, scope["complete"])
		})
	}
}
