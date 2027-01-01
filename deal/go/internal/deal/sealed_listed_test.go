// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Two checks of two equal listed payments, both made before either is sent: the
// second says it is the first payment, so it is not sent on that check.
func TestTheSecondOfTwoEqualPaymentsNeedsItsOwnCheck(t *testing.T) {
	now := clockAt(t, cli.Clock())
	b := listedDeal(t, 4000, 4000)
	// The checks are made after the agreement, not in its second.
	*now = now.Add(time.Minute)
	first, second := b.check(4000), b.check(4000)
	b.yes(first)
	b.yes(second)
	require.NoError(t, b.settle(first, "--sent", "--payment-ref-type", "ln.payment_hash"))
	assert.Error(t, b.settle(second, "--sent", "--payment-ref-type", "ln.payment_hash"))
}

// Two payments that together are over the agreed $60, both checked before either
// is sent: the second is not sent on its check.
func TestAnEarlierPaymentIsReadAsSealed(t *testing.T) {
	h := everydayBuyer(t)
	yes := func(c map[string]any) {
		if c["verdict"] == "pause" {
			_, err := answer(t, h.dealID, c["check_id"].(string), "Buy anyway", shownCard(t, c["card"].(string)))
			require.NoError(t, err)
		}
	}
	send := func(c map[string]any) error {
		_, err := invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", h.dealID, "--check", c["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
		return err
	}
	first := everydayPayCheck(t, h.dealID, 4000, strings.Repeat("e1", 32))
	yes(first)
	second := everydayPayCheck(t, h.dealID, 4000, strings.Repeat("e2", 32))
	yes(second)
	require.NoError(t, send(first))
	err := send(second)
	require.Error(t, err)
	// The refusal never sends the person to an older copy.
	assert.NotContains(t, err.Error(), "restore")
}

// A payment sealed as failed counts no amount, and the deal goes on.
func TestAFailedPaymentStopsNoLaterOne(t *testing.T) {
	b := listedDeal(t, 4000, 4000)
	first := b.check(4000)
	b.yes(first)
	require.NoError(t, b.settle(first, "--sent", "--payment-ref-type", "ln.payment_hash"))
	require.NoError(t, b.settle(first, "--status", "failed", "--out", filepath.Join(t.TempDir(), "f.json")))
	b.pay(4000, "")
}

// A person's own evidence note may name any source: it is no send.
func TestAnEvidenceNoteCalledPaymentSentStopsNothing(t *testing.T) {
	b := listedDeal(t, 4000, 4000)
	dealRun(t, "note", "--deal", b.dealID, "--kind", "evidence", "--input",
		writeJSON(t, `{"about":"invoice","source":"payment_sent","detail":"Payment receipt"}`))
	b.pay(4000, "")
	// Nor is a note holding what a send printed.
	first := b.check(4000)
	b.yes(first)
	sent := dealRun(t, "settle", "--deal", b.dealID, "--row", "part_1", "--check", first["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	printed, err := json.Marshal(sent)
	require.NoError(t, err)
	note, err := json.Marshal(map[string]string{"about": "invoice", "source": "payment_sent", "detail": string(printed)})
	require.NoError(t, err)
	dealRun(t, "note", "--deal", b.dealID, "--kind", "evidence", "--input", writeJSON(t, string(note)))
	require.NoError(t, b.settle(first, "--status", "failed", "--out", filepath.Join(t.TempDir(), "s.json")))
}

// A check made after the first payment says it is the balance, and sends it.
func TestTheBalanceOfTwoEqualPaymentsIsSent(t *testing.T) {
	b := listedDeal(t, 4000, 4000)
	b.pay(4000, "")
	b.says(b.pay(4000, ""), "Balance, $40. "+unknown1)
}
