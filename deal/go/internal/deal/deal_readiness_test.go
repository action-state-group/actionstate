// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/readiness"
)

// What must not stand in any answer (actionstate#3420, Sherlock).
var readinessMustNot = []string{"compliant", "compliance", "valid", "eligible", "eligibility", "win", "wins", "likely",
	"approved", "verified by", "you should", "open a dispute"}

func readinessRun(t *testing.T, args ...string) string {
	t.Helper()
	out := dealRunRaw(t, append([]string{"report"}, args...)...)
	for _, word := range readinessMustNot {
		assert.NotRegexp(t, `(?i)\b`+word+`\b`, out)
	}
	return out
}

func checkpointDeals(t *testing.T) {
	t.Helper()
	clockAt(t, cli.Clock().Add(72*time.Hour))
	dealRun(t, "tick")
}

// A seller's card sale, before and after the refund: missing, then ready. The
// answer is printed, and nothing is written to the deal's store.
func TestDisputeReadinessMissingThenReady(t *testing.T) {
	h, check := buyerCheckedFor(t, paymentOffer, 6000, v1LnHash)
	payer := filepath.Join(t.TempDir(), "payer.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--rail", "card", "--out", payer)
	h.seller.act(t)
	dealRun(t, "receive", payer)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "6000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json"))
	checkpointDeals(t)

	missing := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.6")
	assert.True(t, strings.HasPrefix(missing, "Rules: Visa "), missing)
	for _, want := range []string{"13.6 (the buyer says a refund they are owed was not paid), you are the seller (the rules say merchant): missing",
		readinessNote, "rule 11.11.7.6, the refund was paid: missing (not in this file). Get: if the refund was paid, record it as settled with its reference (`capsulectl deal settle` with your cancel check and --reverses LEG: --sent before paying, then --status settled --rail card, or failed if it did not go through); if it was paid without --sent, keep the rail's proof outside the record; if it was never paid or sent, there is no record to add"} {
		assert.Contains(t, missing, want)
	}
	assert.NotContains(t, missing, readinessReadyNote)
	// A word works as the code does, and --json carries the same lines.
	asWord := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "credit-not-processed")
	assert.Equal(t, missing, asWord)
	obj := dealRun(t, "report", "--deal", h.dealID, "--dispute-readiness", "13.6", "--json")
	var lines []string
	for _, l := range obj["lines"].([]any) {
		lines = append(lines, l.(string))
	}
	assert.Equal(t, strings.TrimSuffix(missing, "\n"), strings.Join(lines, "\n"))
	assert.Equal(t, "missing", obj["dispute_readiness"].(map[string]any)["state"])

	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"}}`))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	refund := []string{"settle", "--deal", h.dealID, "--check", out["check_id"].(string), "--reverses", received["digest"].(string)}
	dealRun(t, append(refund, "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat("71", 32))...)
	dealRun(t, append(refund, "--status", "settled", "--rail", "card", "--out", filepath.Join(t.TempDir(), "refund.json"))...)

	// Records past the last checkpoint: the report's own wait, and no answer.
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--dispute-readiness", "13.6"), "Run `capsulectl --profile deal deal tick --unless-scheduled`")
	checkpointDeals(t)

	// Reading needs no signing key.
	unsigned := dealProfile(t)
	unsigned.Signing = cli.Secret{}
	require.NoError(t, cli.SaveProfile(unsigned, true))
	db := v1Profile(t).Connection.Database
	files := func() (got []string) {
		for _, f := range []string{db, db + "-wal"} {
			b, _ := os.ReadFile(f)
			got = append(got, string(b))
		}
		return got
	}
	before := files()
	ready := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.6")
	assert.True(t, before[0] == files()[0] && before[1] == files()[1], "nothing is written to the store or its log")
	assert.Contains(t, ready, "you are the seller (the rules say merchant): ready\n"+readinessReadyNote+"\n"+readinessNote)
	assert.Contains(t, ready, "the refund was paid: in your file, as your own record that it settled (reference: "+strings.Repeat("71", 32)+").")
	for _, r := range readinessReasons {
		readinessRun(t, "--deal", h.dealID, "--dispute-readiness", r.name)
	}
}

// The buyer is the cardholder; a payment that names no method is not
// evaluable, and a Lightning one does not apply.
func TestDisputeReadinessPaymentMethod(t *testing.T) {
	for rail, want := range map[string]string{
		"":          "you are the buyer (the rules say cardholder): not evaluable (" + readiness.SayNoMethod + ")",
		"lightning": "you are the buyer (the rules say cardholder): does not apply to this payment",
		"card":      "you are the buyer (the rules say cardholder): missing",
	} {
		t.Run("rail "+rail, func(t *testing.T) {
			h, check := buyerCheckedFor(t, paymentOffer, 6000, v1LnHash)
			settle := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "payer.json")}
			if rail != "" {
				settle = append(settle, "--rail", rail)
			}
			dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
			dealRun(t, settle...)
			checkpointDeals(t)
			assert.Contains(t, readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.1"), want)
		})
	}
}

func TestDisputeReadinessRefusals(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	for _, args := range [][]string{{"--dispute-readiness"}, {"--dispute-readiness", "13.2"}} {
		got := v1Err(t, append([]string{"report", "--deal", h.dealID}, args...)...)
		for _, r := range readinessReasons {
			assert.Contains(t, got, r.code+" or "+r.name+": "+r.words)
		}
	}
	for _, flag := range readinessRefused {
		file := filepath.Join(t.TempDir(), "x")
		assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--dispute-readiness", "13.1", "--"+flag+"="+refusedValue(flag, file)),
			"only reads: it does not take --"+flag, flag)
		_, err := os.Lstat(file)
		assert.ErrorIs(t, err, os.ErrNotExist, flag)
	}
}

func refusedValue(flag, file string) string {
	if flag == "guest-run" || flag == "withheld" || flag == includeAgentClaimsFlag || flag == includeUnauthorizedFlag || flag == includeTrackingFlag {
		return "true"
	}
	return file
}

func TestDisputeReadinessRefusesAV0Deal(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, v0BuyerOpen))["deal_id"].(string)
	assert.Contains(t, v1Err(t, "report", "--deal", id, "--dispute-readiness", "13.1"), "reads an x-deal-v1 deal")
}

// The pack the binary carries is the compiled pack, byte for byte.
func TestTheEmbeddedDisputePackIsTheCompiledOne(t *testing.T) {
	compiled, err := os.ReadFile("../../../../packs/dispute-readiness/compiled/compiled.json")
	require.NoError(t, err)
	copied, err := os.ReadFile("../../readiness/pack.json")
	require.NoError(t, err)
	assert.Equal(t, string(compiled), string(copied), "cp packs/dispute-readiness/compiled/compiled.json deal/go/readiness/pack.json")
}

// The skill's card checkout records the rail, so the check can run; its other
// payment commands, a Lightning one among them, never say card.
func TestTheSkillRecordsACardCheckoutAsCard(t *testing.T) {
	raw, err := os.ReadFile("../../../../skills/deal/references/purchase.md")
	require.NoError(t, err)
	var card, other int
	lines := strings.Split(string(raw), "\n")
	for i, line := range lines {
		if !strings.Contains(line, "deal settle --deal ID --check CHECK_ID --status settled") {
			continue
		}
		if strings.Contains(lines[i-1]+lines[max(i-2, 0)], "x-deal-v1.merchant_order") {
			card++
			assert.Contains(t, line, "--rail card")
		} else {
			other++
			assert.NotContains(t, line, "--rail card")
		}
	}
	assert.Equal(t, 1, card)
	assert.Positive(t, other)
	skill, err := os.ReadFile("../../../../skills/deal/SKILL.md")
	require.NoError(t, err)
	for _, r := range readinessReasons {
		assert.Contains(t, strings.Join(strings.Fields(string(skill)), " "), "`"+r.code+"` or `"+r.name+"`")
	}
}
