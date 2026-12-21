// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/deal/go/agentact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resolutionOf(t *testing.T, out map[string]any, requirement string) (claim map[string]any, input, verdict map[string]any) {
	t.Helper()
	for _, c := range out["claims"].([]any) {
		if m := c.(map[string]any); m["requirement_ref"] == requirement {
			evidence := m["evidence"].([]any)
			require.Len(t, evidence, 2)
			return m, evidence[0].(map[string]any), evidence[1].(map[string]any)
		}
	}
	require.Failf(t, "no claim", "%s in %v", requirement, out)
	return nil, nil, nil
}

func assertSupported(t *testing.T, out map[string]any) {
	t.Helper()
	assert.EqualValues(t, 0, out["unsupported"], "%v", out["claims"])
	claim, input, verdict := resolutionOf(t, out, capsRuleID)
	assert.Equal(t, "not_met", claim["verdict"])
	assert.Equal(t, true, claim["supported"])
	assert.Equal(t, true, input["resolved"], "%v", input)
	assert.Equal(t, true, verdict["resolved"], "%v", verdict)
}

func TestAHeldAndApprovedPaymentsClaimsAreSupported(t *testing.T) {
	h, check, _ := heldPay(t)
	payOn(t, h.dealID, check)
	out := rulesResultOf(t, h.dealID, check)
	assertSupported(t, out)
	again := rulesResultOf(t, h.dealID, check)
	assert.Equal(t, rulesResultExisting, again["status"])
	assert.Equal(t, out["record_id"], again["record_id"])
	assert.Equal(t, out["claims"], again["claims"])
	assert.Len(t, rulesBookRecords(t, h.dealID, evidencebook.RecordTypeEvidenceResult), 1)
}

// The hold declined before the offer was sent: the deal has no agreement.
func TestADeclinedHoldWithNoAgreementIsSupported(t *testing.T) {
	h, _, _ := heldPay(t)
	h.buyer.act(t)
	res := dealRun(t, "offer", "--input", writeJSON(t, everydayOffer(h.seller.party.signer)), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, everydayIntent), "--opening", writeJSON(t, v1Opening))
	check := everydayPayCheck(t, dealID, 6000, strings.Repeat("e", 64))
	require.Equal(t, "pause", check["verdict"], "%v", check)
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "hold", "--said", "no", "--shown-card", shownCard(t, check["card"].(string)))
	dealRun(t, "offer", "cancel", res["offer"].(string), "--out", filepath.Join(t.TempDir(), "cancel.json"))
	assert.ErrorContains(t, dealRunErr(t, "report", "--deal", dealID, "--out", filepath.Join(t.TempDir(), "r.html")), "no agreement")
	assertSupported(t, rulesResultOf(t, dealID, check))
}

// citing resolves a Result written by hand: one good claim and one citing the
// two digests given. The verb returns only a Result it checked, so none is
// sealed.
func citing(t *testing.T, dealID, input, verdict string, bad ...string) (answer map[string]any) {
	t.Helper()
	claim := func(requirement string, digests ...string) map[string]any {
		var evidence []map[string]string
		for _, d := range digests {
			evidence = append(evidence, map[string]string{"digest": d})
		}
		return map[string]any{"requirement_ref": requirement, "verdict": "met", "evidence": evidence}
	}
	statement, err := json.Marshal(map[string]any{"claims": []any{claim("good", input, verdict), claim("bad", bad...)}})
	require.NoError(t, err)
	out := map[string]any{"result": json.RawMessage(statement)}
	require.NoError(t, addRulesResolution(t.Context(), dealProfile(t), dealID, out))
	text, err := json.Marshal(out)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(text, &answer))
	return answer
}

// citationsOf are the input record id and verdict digest of a check.
func citationsOf(t *testing.T, dealID string, check map[string]any) (input, verdict string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), dealID)
		require.NoError(t, err)
		for _, se := range events {
			if se.CapsuleID == check["check_id"] {
				verdict = se.Digest
			}
		}
	})
	return sealedRulesInput(t, dealID, check), verdict
}

func assertBadClaim(t *testing.T, out map[string]any, inputResolved, verdictResolved bool, reason string) {
	t.Helper()
	assert.EqualValues(t, 1, out["unsupported"], "%v", out["claims"])
	good, _, _ := resolutionOf(t, out, "good")
	assert.Equal(t, "met", good["verdict"], "%v", good)
	claim, input, verdict := resolutionOf(t, out, "bad")
	assert.Equal(t, claimUnsupported, claim["verdict"])
	assert.Equal(t, false, claim["supported"])
	assert.Equal(t, inputResolved, input["resolved"], "%v", input)
	assert.Equal(t, verdictResolved, verdict["resolved"], "%v", verdict)
	why := input
	if inputResolved {
		why = verdict
	}
	assert.Contains(t, why["reason"], reason)
}

func TestACitationThatDoesNotResolveIsUnsupported(t *testing.T) {
	t.Run("a tampered input digest", func(t *testing.T) {
		h, check, _ := heldPay(t)
		input, verdict := citationsOf(t, h.dealID, check)
		assertBadClaim(t, citing(t, h.dealID, input, verdict, strings.Repeat("0", 64), verdict), false, false, "not found")
	})
	t.Run("a tampered verdict digest", func(t *testing.T) {
		h, check, _ := heldPay(t)
		input, verdict := citationsOf(t, h.dealID, check)
		assertBadClaim(t, citing(t, h.dealID, input, verdict, input, strings.Repeat("0", 64)), true, false, "journal does not hold")
	})
	t.Run("a verdict of another deal", func(t *testing.T) {
		h, check, _ := heldPay(t)
		input, verdict := citationsOf(t, h.dealID, check)
		g := againWith(t, h)
		other := everydayPayCheck(t, g.dealID, 6000, strings.Repeat("c", 64))
		_, otherVerdict := citationsOf(t, g.dealID, other)
		assertBadClaim(t, citing(t, h.dealID, input, verdict, input, otherVerdict), true, false, "another deal")
	})
	t.Run("a verdict naming another input", func(t *testing.T) {
		h, check, _ := heldPay(t)
		input, verdict := citationsOf(t, h.dealID, check)
		second := everydayPayCheck(t, h.dealID, 4000, strings.Repeat("d", 64))
		_, secondVerdict := citationsOf(t, h.dealID, second)
		assertBadClaim(t, citing(t, h.dealID, input, verdict, input, secondVerdict), true, false, "rules_input")
	})
	t.Run("a cited record that is not a verdict", func(t *testing.T) {
		h, check, _ := heldPay(t)
		input, verdict := citationsOf(t, h.dealID, check)
		var checkRecord string
		withSession(t, func(s *dealSession) {
			records, err := s.v1JournalRecords(t.Context())
			require.NoError(t, err)
			for _, r := range records {
				if r.rec.Block.DealID == h.dealID && r.rec.Block.RecordType == "check" {
					checkRecord = r.digest
				}
			}
		})
		require.NotEmpty(t, checkRecord)
		assertBadClaim(t, citing(t, h.dealID, input, verdict, input, checkRecord), true, false, "not a verdict")
	})
	t.Run("a withheld input", func(t *testing.T) {
		h, check, _ := heldPay(t)
		out := rulesResultOf(t, h.dealID, check)
		input, _ := citationsOf(t, h.dealID, check)
		withSession(t, func(s *dealSession) {
			book, err := s.shelf.Open(t.Context(), dealRulesLogID(h.dealID))
			require.NoError(t, err)
			_, err = book.SetRetention(t.Context(), input, evidencebook.Withheld, "test")
			require.NoError(t, err)
		})
		again := rulesResultOf(t, h.dealID, check)
		assert.Equal(t, out["record_id"], again["record_id"])
		assert.EqualValues(t, len(again["claims"].([]any)), again["unsupported"])
		claim, gotInput, gotVerdict := resolutionOf(t, again, capsRuleID)
		assert.Equal(t, claimUnsupported, claim["verdict"])
		assert.Equal(t, false, gotInput["resolved"])
		assert.Equal(t, true, gotVerdict["resolved"])
	})
}

// An earlier Result among several on one rules book resolves alone.
func TestAnEarlierResultResolvesAlone(t *testing.T) {
	h, check, _ := heldPay(t)
	first := rulesResultOf(t, h.dealID, check)
	second := everydayPayCheck(t, h.dealID, 4000, strings.Repeat("d", 64))
	rulesResultOf(t, h.dealID, second)
	require.Len(t, rulesBookRecords(t, h.dealID, agentact.RulesInputRecordType), 2)
	again := rulesResultOf(t, h.dealID, check)
	assert.Equal(t, first["record_id"], again["record_id"])
	assertSupported(t, again)
}

// Resolution holds no lock the payment path uses and writes nothing.
func TestThePaymentPathDoesNotWaitOnResolution(t *testing.T) {
	h, check, _ := heldPay(t)
	rulesResultOf(t, h.dealID, check)
	before := len(rulesBookRecords(t, h.dealID, ""))
	old := rulesResolveStarts
	t.Cleanup(func() { rulesResolveStarts = old })
	rulesResolveStarts = func() {
		rulesResolveStarts = old
		offer := dealRun(t, "offer", "--input", writeJSON(t, everydayOffer(h.seller.party.signer)), "--out", filepath.Join(t.TempDir(), "o.json"))
		dealRun(t, "offer", "cancel", offer["offer"].(string), "--out", filepath.Join(t.TempDir(), "c.json"))
	}
	assertSupported(t, rulesResultOf(t, h.dealID, check))
	assert.Len(t, rulesBookRecords(t, h.dealID, ""), before)
}

// What the journal stores is changed after the Result was sealed: the same
// command still returns the Result, and no claim of it is supported.
func TestAChangedJournalLeavesTheClaimsUnsupported(t *testing.T) {
	for name, change := range map[string]string{
		"the verdict payload":  `UPDATE capsule_store_artifacts SET content_bytes = X'7b7d' WHERE content_sha256 = ?`,
		"the enclosing record": `UPDATE book_records SET capsule = X'7b7d' WHERE record_id IN (SELECT capsule_id FROM capsule_store_artifacts WHERE content_sha256 = ?)`,
	} {
		t.Run(name, func(t *testing.T) {
			h, check, _ := heldPay(t)
			out := rulesResultOf(t, h.dealID, check)
			_, verdict := citationsOf(t, h.dealID, check)
			withSession(t, func(s *dealSession) {
				done, err := s.db.ExecContext(t.Context(), change, verdict)
				require.NoError(t, err)
				n, err := done.RowsAffected()
				require.NoError(t, err)
				require.Positive(t, n)
			})
			again := rulesResultOf(t, h.dealID, check)
			assert.Equal(t, rulesResultExisting, again["status"])
			assert.Equal(t, out["record_id"], again["record_id"])
			assert.EqualValues(t, len(again["claims"].([]any)), again["unsupported"])
			claim, input, got := resolutionOf(t, again, capsRuleID)
			assert.Equal(t, claimUnsupported, claim["verdict"])
			assert.Equal(t, true, input["resolved"], "%v", input)
			assert.Equal(t, false, got["resolved"], "%v", got)
		})
	}
}

// With no Result there is nothing to resolve: the answer is as it was.
func TestAnAnswerWithNoResultHasNoResolution(t *testing.T) {
	h := everydayBuyer(t)
	out := rulesResultOf(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	assert.Equal(t, rulesResultNone, out["status"], "%v", out)
	assert.NotContains(t, out, "claims")
	assert.NotContains(t, out, "unsupported")
}
