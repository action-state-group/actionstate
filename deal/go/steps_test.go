// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func passVerdict(card string) xdealv1.VerdictBody {
	return xdealv1.VerdictBody{VerdictBody: dealprofile.VerdictBody{Result: "pass", Differences: []dealprofile.Difference{}, Options: []string{},
		CardCommitment: card, Rules: &dealprofile.VerdictBodyRules{Status: "not_configured"}}}
}

// approvalStep is the person's answer to verdict, as a journal step.
func approvalStep(verdict, card, said string) JournalStep {
	return JournalStep{Kind: xdealv1.TypeApproval, Build: func(StepFacts) (StepParts, error) {
		ref := xdealv1.RefTo(verdict)
		body := map[string]any{"choice": "proceed", "proceed": true, "approver": "user", "said_commitment": said}
		if card != "" {
			body["card_commitment"] = card
		}
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeApproval,
			Block: map[string]any{"refs": []any{map[string]any{"rel": "approves", "type": ref.Type, "digest_alg": ref.DigestAlg, "digest": ref.Digest}}},
			Body:  body}}, nil
	}}
}

// A deal opened, checked, approved and acted on with this package alone.
func TestCheckApproveAndPerformWithTheLibraryAlone(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	card := nonceOf("library card")
	checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: passVerdict(card)})
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, card, nonceOf("said")))
	require.NoError(t, err)

	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, journal, 3)
	assert.Equal(t, dealID, journal[0].Block.DealID)
	cb, ok := journal[0].Body.(*xdealv1.CheckBody)
	require.True(t, ok, "%T", journal[0].Body)
	assert.Len(t, cb.Nonce, 64, "the store drew the check's nonce")
	require.Len(t, journal[1].Block.Refs, 1)
	assert.Equal(t, checked.Check, journal[1].Block.Refs[0].Digest, "the verdict cites its check")

	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, steps, 3)
	assert.Equal(t, []int64{1, 2, 3}, []int64{steps[0].N, steps[1].N, steps[2].N})
	assert.Equal(t, json.RawMessage("null"), steps[0].Local, "a step written with no local form")

	seller.tick()
	got, err := seller.store.Perform(ctx, dealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
	require.NoError(t, err)
	require.NotNil(t, got.Authorization)
	assert.True(t, got.Authorization.NeedsPersonSignature)
	assert.False(t, got.Authorization.RulesNotRecorded)
}

func TestCheckRefusesAVerdictWithNoRules(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	v := passVerdict(nonceOf("card"))
	v.Rules = nil
	_, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: v})
	assert.Contains(t, inputReason(t, err), "verdict carries no rules")
	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Empty(t, steps)
}

// A record the authorization walk would refuse is never sealed: the
// person's approval must commit to the card it answered.
func TestSealJournalRefusesWhatTheWalkRefuses(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	card := nonceOf("card")
	checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: passVerdict(card)})
	require.NoError(t, err)
	_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, "", nonceOf("said")))
	assert.Contains(t, inputReason(t, err), "commits to the card it answered")
	// A confirm_limits approval whose approves ref names no intent.
	confirm := JournalStep{Kind: xdealv1.TypeApproval, Build: func(StepFacts) (StepParts, error) {
		ref := xdealv1.RefTo(checked.Verdict)
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeApproval,
			Block: map[string]any{"refs": []any{map[string]any{"rel": "approves", "type": ref.Type, "digest_alg": ref.DigestAlg, "digest": ref.Digest}}},
			Body: map[string]any{"choice": xdealv1.ChoiceConfirm, "proceed": true, "approver": "user", "said_commitment": nonceOf("s"),
				"limits": map[string]any{"previous": map[string]any{}, "new": map[string]any{"allowed": []any{"pay"}}}}}}, nil
	}}
	_, err = seller.store.SealJournal(ctx, dealID, confirm)
	assert.Contains(t, inputReason(t, err), "names no earlier intent")
	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, steps, 2, "only the check and the verdict")
}

// A valid confirm_limits approval seals, carries no deal id, and puts the
// limits in force for an act under a standing intent.
func TestSealJournalConfirmsLimits(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	intentStep := func(label string, allowed ...any) JournalStep {
		return JournalStep{Kind: "intent", Build: func(StepFacts) (StepParts, error) {
			return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf(label), "allowed": allowed}}}, nil
		}}
	}
	// The first intent is in force; a wider later one is a proposal until
	// the person confirms it.
	steps, err := seller.store.SealJournal(ctx, dealID, intentStep("first", "pay"), intentStep("wider", "pay", "commit"))
	require.NoError(t, err)
	intent := steps[1].Digest
	seller.tick()
	confirmed, err := seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeApproval, Build: func(StepFacts) (StepParts, error) {
		ref := xdealv1.RefTo(intent)
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeApproval,
			Block: map[string]any{"refs": []any{map[string]any{"rel": "approves", "type": ref.Type, "digest_alg": ref.DigestAlg, "digest": ref.Digest}}},
			Body: map[string]any{"choice": xdealv1.ChoiceConfirm, "proceed": true, "approver": "user", "said_commitment": nonceOf("s"),
				"limits": map[string]any{"previous": map[string]any{"allowed": []any{"pay"}}, "new": map[string]any{"allowed": []any{"pay", "commit"}}}}}}, nil
	}})
	require.NoError(t, err)
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, journal, 3, "all bound by the deal's steps")
	assert.Empty(t, journal[2].Block.DealID, "a confirm_limits approval spans deals")
	_ = confirmed

	// The act the confirmed limits allow, under the standing intent.
	check := seller.approvedCheck(dealID, "commit", "standing_intent", "confirmed")
	got, err := seller.store.Perform(ctx, dealID, PerformIn{Check: check, Act: "deliver", Observed: "scan"})
	require.NoError(t, err)
	assert.Len(t, got.Authorization.LimitApprovals, 1)
}

func TestSealJournalWaitsWhileAPaymentIsInFlight(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	check := strings.Repeat("c", 64)
	_, err := seller.db.ExecContext(ctx, `INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json) VALUES (?, ?, 1, 6000, 'USD', 'ln.payment_hash', 'x', '{}')`, dealID, check)
	require.NoError(t, err)
	change := JournalStep{Kind: "change", Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeDetailChange, Body: map[string]any{"source": "counterparty", "changed": []any{"when"}}}}, nil
	}}
	_, err = seller.store.SealJournal(ctx, dealID, change)
	assertCoded(t, err, CodeInFlight, dealID, check, "", "ln.payment_hash", xdealv1.TypeDetailChange)

	_, err = seller.db.ExecContext(ctx, `UPDATE deal_v1_sends SET leg_digest=? WHERE deal_id=?`, strings.Repeat("d", 64), dealID)
	require.NoError(t, err)
	_, err = seller.store.SealJournal(ctx, dealID, change)
	require.NoError(t, err, "once the payment is settled or failed")
}

func TestSealJournalScansTheCallersLocalValues(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	// A local value the record carries. Digests and times are exempt from
	// the scan, and a message's other values are tokens, so the value here
	// is a member name, which the scan reads too.
	content, sent := nonceOf("content"), "2026-11-01T09:30:00Z"
	msg := func(local string) JournalStep {
		return JournalStep{Kind: "message", Build: func(StepFacts) (StepParts, error) {
			return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeMessage, Body: map[string]any{"from": "counterparty", "content_commitment": content, "sent_at": sent},
				LocalValues: []string{local}}}, nil
		}}
	}
	_, err := seller.store.SealJournal(ctx, dealID, msg("content_commitment"))
	assert.Contains(t, inputReason(t, err), "carries what it may not")
	_, err = seller.store.SealJournal(ctx, dealID, msg("alice-the-seller"))
	require.NoError(t, err)
}

// SealJournal scans a v1 record with dealprofile.CheckText, whose email rule
// skips a model reference's "@revision/file.ext" (evidencebook#1674).
func TestSealJournalReadsAModelReferenceAsNoEmail(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	item := func(text string) JournalStep {
		return JournalStep{Kind: xdealv1.TypeDetailChange, Build: func(StepFacts) (StepParts, error) {
			return StepParts{Local: json.RawMessage(`{}`), Record: &JournalRecord{RecordType: xdealv1.TypeDetailChange,
				Body: map[string]any{"source": "user", "changed": []any{"item"}, "terms": map[string]any{"item": text}}}}, nil
		}}
	}
	const qwen = "Qwen/Qwen2.5-0.5B-Instruct-GGUF@9217f5db/qwen2.5-0.5b-instruct-q4_k_m.gguf"
	_, err := seller.store.SealJournal(ctx, dealID, item(qwen+" a@b.co"))
	assert.Contains(t, inputReason(t, err), "raw email address")
	_, err = seller.store.SealJournal(ctx, dealID, item(qwen))
	require.NoError(t, err)
}

func TestSealJournalLocalOnlySteps(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	named := strings.Repeat("b", 64)
	steps, err := seller.store.SealJournal(ctx, dealID,
		JournalStep{Kind: "open", Build: func(f StepFacts) (StepParts, error) {
			assert.Equal(t, int64(1), f.N)
			assert.Empty(t, f.Prev)
			return StepParts{Local: json.RawMessage(`{"kind":"open"}`)}, nil
		}},
		JournalStep{Kind: "act", Build: func(f StepFacts) (StepParts, error) {
			sum := sha256.Sum256([]byte(`{"kind":"open"}`))
			assert.Equal(t, hex.EncodeToString(sum[:]), f.Prev, "the step before it, by its local form's digest")
			return StepParts{Local: json.RawMessage(`{"kind":"act"}`), Digest: named}, nil
		}},
	)
	require.NoError(t, err)
	assert.Equal(t, named, steps[1].Digest)
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	assert.Empty(t, journal, "local steps seal nothing")

	_, err = seller.store.SealJournal(ctx, dealID, JournalStep{Kind: "x", Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeMessage, Block: map[string]any{"deal_id": "deal-x"}, Body: map[string]any{}}}, nil
	}})
	assert.Contains(t, inputReason(t, err), "block member deal_id is the store's")
}

// An append that fails before the record is stored withdraws the batch; one
// that fails after leaves it, and the next read finishes it.
func TestSealJournalRecovery(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	step := JournalStep{Kind: "change", Build: func(StepFacts) (StepParts, error) {
		return StepParts{Local: json.RawMessage(`{}`), Record: &JournalRecord{RecordType: xdealv1.TypeDetailChange, Body: map[string]any{"source": "user", "changed": []any{"when"}}}}, nil
	}}
	stop := errors.New("the process died")
	appendJournalHook = func() error { return stop }
	t.Cleanup(func() { appendJournalHook, appendJournalAfterHook = nil, nil })
	_, err := seller.store.SealJournal(ctx, dealID, step)
	require.ErrorIs(t, err, stop)
	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Empty(t, steps, "withdrawn: nothing reached the journal")

	appendJournalHook = nil
	appendJournalAfterHook = func() error { return stop }
	_, err = seller.store.SealJournal(ctx, dealID, step)
	require.ErrorIs(t, err, stop)
	appendJournalAfterHook = nil
	var pending int
	require.NoError(t, seller.db.QueryRowContext(ctx, `SELECT count(*) FROM deal_v1_events WHERE deal_id=? AND payload IS NOT NULL`, dealID).Scan(&pending))
	assert.Equal(t, 1, pending, "kept: its record reached the journal")
	stored, err := seller.store.StoredSteps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, stored, 1)
	require.NoError(t, seller.db.QueryRowContext(ctx, `SELECT count(*) FROM deal_v1_events WHERE deal_id=? AND payload IS NOT NULL`, dealID).Scan(&pending))
	assert.Equal(t, 1, pending, "StoredSteps writes nothing")
	steps, err = seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, steps, 1)
	require.NoError(t, seller.db.QueryRowContext(ctx, `SELECT count(*) FROM deal_v1_events WHERE deal_id=? AND payload IS NOT NULL`, dealID).Scan(&pending))
	assert.Zero(t, pending, "the read finished it")
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, journal, 1, "sealed once")
}

// A batch whose second record's append fails after its first reached the
// journal keeps every step, and the next read appends only what is missing,
// once, with N and Prev as built.
func TestSealJournalPartialBatchRecovery(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	change := func(what string) JournalStep {
		return JournalStep{Kind: "change", Build: func(StepFacts) (StepParts, error) {
			return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeDetailChange, Body: map[string]any{"source": "user", "changed": []any{what}}}}, nil
		}}
	}
	var prevs []string
	local := JournalStep{Kind: "open", Build: func(f StepFacts) (StepParts, error) {
		prevs = append(prevs, f.Prev)
		return StepParts{Local: json.RawMessage(`{"open":true}`)}, nil
	}}
	appends := 0
	stop := errors.New("the second append failed")
	appendJournalHook = func() error {
		appends++
		if appends == 2 {
			return stop
		}
		return nil
	}
	t.Cleanup(func() { appendJournalHook = nil })
	_, err := seller.store.SealJournal(ctx, dealID, local, change("when"), change("place"))
	require.ErrorIs(t, err, stop)
	appendJournalHook = nil

	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, steps, 3, "kept: the first record reached the journal")
	assert.Equal(t, []int64{1, 2, 3}, []int64{steps[0].N, steps[1].N, steps[2].N})
	assert.Equal(t, []string{""}, prevs)
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, journal, 2, "each record once")
	again, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, again, 3)
	journal, err = seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, journal, 2, "nothing appended twice")
}

// A batch whose first record's append fails is withdrawn whole: a deal is
// never left with a local step but not the record beside it. (Moved from
// capsulectl-deal's TestAV1OpeningIsStoredWithItsIntentOrNotAtAll.)
func TestSealJournalWithdrawsAWholeBatch(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	stop := errors.New("stopped")
	appendJournalHook = func() error { return stop }
	t.Cleanup(func() { appendJournalHook = nil })
	_, err := seller.store.SealJournal(ctx, dealID,
		JournalStep{Kind: "open", Build: func(StepFacts) (StepParts, error) { return StepParts{Local: json.RawMessage(`{"open":true}`)}, nil }},
		JournalStep{Kind: "intent", Build: func(StepFacts) (StepParts, error) {
			return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("v"), "allowed": []any{"pay"}}}}, nil
		}})
	require.ErrorIs(t, err, stop)
	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Empty(t, steps, "the opening and the intent both withdrawn")
}

// A verdict the caller seals through Store.Check whose rules could not
// evaluate a measured cap: an act on it under a standing intent needs the
// person's signature, though the verdict passes (u503; evidencebook#982).
// One whose not_evaluable findings are all rules the ruleset only declares
// (no check) does not.
func TestStandingIntentOnUnevaluatedRulesEscalates(t *testing.T) {
	measured, declared := "caps/5.1.0", dealprofile.VerdictBodyRulesFindingsItem{ID: "r14", Verdict: "not_evaluable"}
	for _, tc := range []struct {
		name     string
		findings []dealprofile.VerdictBodyRulesFindingsItem
		escalate bool
	}{
		{"a measured cap not evaluable", []dealprofile.VerdictBodyRulesFindingsItem{{ID: "r05#7d", Check: &measured, Verdict: "not_evaluable"}, declared}, true},
		{"declared rules only", []dealprofile.VerdictBodyRulesFindingsItem{{ID: "r05#7d", Check: &measured, Verdict: "pass"}, declared}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			_, seller, dealID := agreedFull(t)
			_, err := seller.store.SealJournal(ctx, dealID, JournalStep{Kind: "intent", Build: func(StepFacts) (StepParts, error) {
				return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("intent"), "allowed": []any{"commit"}}}}, nil
			}})
			require.NoError(t, err)
			seller.tick()
			v := passVerdict(nonceOf("card"))
			v.Rules = &dealprofile.VerdictBodyRules{Status: "evaluated", RulesetID: "asg/everyday/0.3.8", DefinitionDigest: nonceOf("definition"), CheckerSHA256: nonceOf("checker"),
				Verdict: "allow", Tier: "recomputed", History: &dealprofile.VerdictBodyRulesHistory{Days: 30, Acts: 1, Complete: true}, Findings: tc.findings}
			checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}}, Verdict: v})
			require.NoError(t, err)
			seller.tick()
			_, err = seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeApproval, Build: func(StepFacts) (StepParts, error) {
				ref := xdealv1.RefTo(checked.Verdict)
				return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeApproval,
					Block: map[string]any{"refs": []any{map[string]any{"rel": "approves", "type": ref.Type, "digest_alg": ref.DigestAlg, "digest": ref.Digest}}},
					Body:  map[string]any{"choice": "proceed", "proceed": true, "approver": "standing_intent"}}}, nil
			}})
			require.NoError(t, err)
			seller.tick()
			got, err := seller.store.Perform(ctx, dealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
			require.NoError(t, err)
			require.NotNil(t, got.Authorization)
			assert.Equal(t, tc.escalate, got.Authorization.RulesNotEvaluable)
			assert.Equal(t, tc.escalate, got.Authorization.NeedsPersonSignature)
			assert.NotEmpty(t, got.Authorization.Intent)
		})
	}
}

// optionsStep and pickStep seal a shown list and a pick of its second option
// by place (evidencebook#1573).
func optionsStep(n int) JournalStep {
	return JournalStep{Kind: xdealv1.TypeAgentMove, Build: func(StepFacts) (StepParts, error) {
		items := make([]any, n)
		for i := range items {
			items[i] = map[string]any{"item_commitment": nonceOf("item " + string(rune('a'+i)))}
		}
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeAgentMove,
			Body: map[string]any{"move": "options", "options": items, "found": int64(n)}}}, nil
	}}
}

func pickStep(place int64) JournalStep {
	return JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent,
			Body: map[string]any{"verbatim_commitment": nonceOf("pick"), "move": "picked", "asked_option": place}}}, nil
	}}
}

// A new pick by place is checked against the latest options step; where the
// journal has a withheld payload, the pick reports that it cannot be checked
// instead of reading an older list (evidencebook#1573).
func TestSealJournalChecksAPickByPlaceAgainstTheLatestList(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	_, err := seller.store.SealJournal(ctx, dealID, optionsStep(2))
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, pickStep(3))
	assert.Contains(t, inputReason(t, err), "names no option of the latest options step")
	seller.tick()
	// A newer, shorter list, withheld after it was sealed.
	_, err = seller.store.SealJournal(ctx, dealID, optionsStep(1))
	require.NoError(t, err)
	journal, err := seller.store.cfg.Shelf.Journal(ctx)
	require.NoError(t, err)
	records, err := journal.Query(ctx, evidencebook.Filter{})
	require.NoError(t, err)
	_, err = journal.SetRetention(ctx, records[len(records)-1].RecordID, evidencebook.Withheld, "test")
	require.NoError(t, err)
	seller.tick()
	// The older list shows place 2, the withheld newer one does not: the pick
	// is not checked against the older list.
	_, err = seller.store.SealJournal(ctx, dealID, pickStep(2))
	assert.Contains(t, inputReason(t, err), "cannot be checked")
}

// A record withheld before the latest readable options step cannot hide a
// newer list: the pick is checked against that step.
func TestAnOlderWithheldRecordDoesNotBlockAPickByPlace(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	journal, err := seller.store.cfg.Shelf.Journal(ctx)
	require.NoError(t, err)
	before, err := journal.Query(ctx, evidencebook.Filter{})
	require.NoError(t, err)
	require.NotEmpty(t, before)
	_, err = journal.SetRetention(ctx, before[0].RecordID, evidencebook.Withheld, "test")
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, optionsStep(2))
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, pickStep(2))
	assert.NoError(t, err, "the withheld record is older than the list the pick names")
}

// withholdLast withholds the journal's newest record and returns its payload
// commitment.
func withholdLast(t *testing.T, s *side) string {
	t.Helper()
	ctx := t.Context()
	journal, err := s.store.cfg.Shelf.Journal(ctx)
	require.NoError(t, err)
	records, err := journal.Query(ctx, evidencebook.Filter{})
	require.NoError(t, err)
	last := records[len(records)-1]
	_, err = journal.SetRetention(ctx, last.RecordID, evidencebook.Withheld, "test")
	require.NoError(t, err)
	return last.Header.PayloadCommitments[0]
}

// A list sealed in the same call is newer than a record the journal lacks:
// the pick in that call is checked against it.
func TestAListSealedWithThePickClearsAnOlderGap(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	_, err := seller.store.SealJournal(ctx, dealID, optionsStep(1))
	require.NoError(t, err)
	withholdLast(t, seller)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, pickStep(1))
	assert.Contains(t, inputReason(t, err), "cannot be checked")
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, optionsStep(2), pickStep(2))
	assert.NoError(t, err)
}

// A withheld record that another deal's step sealed, and none of this
// deal's, is not this deal's gap.
func TestAWithheldRecordOfAnotherDealDoesNotBlockAPick(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	_, err := seller.store.SealJournal(ctx, dealID, optionsStep(2), pickStep(1))
	require.NoError(t, err)
	seller.tick()
	digest := withholdLast(t, seller) // the pick, after the list
	// No step of this deal names it any more: its owner is unknown.
	_, err = seller.store.cfg.DB.ExecContext(ctx, `DELETE FROM deal_v1_events WHERE deal_id=? AND record_digest=?`, dealID, digest)
	require.NoError(t, err)
	_, err = seller.store.SealJournal(ctx, dealID, pickStep(2))
	require.Error(t, err, "a withheld record of unknown deal blocks the pick")
	_, err = seller.store.cfg.DB.ExecContext(ctx, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload) VALUES (?, ?, ?, ?, ?, NULL)`,
		"another-deal", int64(1), xdealv1.TypeAgentMove, "null", digest)
	require.NoError(t, err)
	_, err = seller.store.SealJournal(ctx, dealID, pickStep(2))
	assert.NoError(t, err, "its step belongs to another deal")
}

// A pick is told apart from other intents by its place.
func TestPickByPlace(t *testing.T) {
	assert.True(t, pickByPlace(xdealv1.Record{Body: &xdealv1.IntentBody{IntentBody: dealprofile.IntentBody{AskedOption: 2}}}))
	assert.False(t, pickByPlace(xdealv1.Record{Body: &xdealv1.IntentBody{}}))
}

// pendingCopy stores a second step of the deal that carries the same record
// as the journal's record of digest, as a stopped run leaves one: the row is
// stored with its payload and not yet appended (evidencebook#1597).
func pendingCopy(t *testing.T, s *side, dealID, digest string) int64 {
	t.Helper()
	ctx := t.Context()
	j, records, err := s.store.journalRecords(ctx)
	require.NoError(t, err)
	for _, r := range records {
		for _, c := range r.Header.PayloadCommitments {
			if c != digest {
				continue
			}
			payload, err := j.ResolvePayload(ctx, r.RecordID, digest)
			require.NoError(t, err)
			var n int64
			require.NoError(t, s.db.QueryRowContext(ctx, `SELECT coalesce(max(n), 0) + 1 FROM deal_v1_events WHERE deal_id=?`, dealID).Scan(&n))
			_, err = s.db.ExecContext(ctx, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type) VALUES (?, ?, 'change', 'null', ?, ?, ?)`,
				dealID, n, digest, payload, xdealv1.TypeDetailChange)
			require.NoError(t, err)
			return n
		}
	}
	t.Fatalf("the journal holds no record %s", digest)
	return 0
}

func pendingPayloads(t *testing.T, s *side, dealID string) []int64 {
	t.Helper()
	rows, err := s.db.QueryContext(t.Context(), `SELECT n FROM deal_v1_events WHERE deal_id=? AND payload IS NOT NULL ORDER BY n`, dealID)
	require.NoError(t, err)
	defer rows.Close()
	var ns []int64
	for rows.Next() {
		var n int64
		require.NoError(t, rows.Scan(&n))
		ns = append(ns, n)
	}
	require.NoError(t, rows.Err())
	return ns
}

// Two steps of a deal that seal one record share its digest. The first's
// record stands in the journal, so the second, never appended, is reported
// missing and the next Steps appends it, once; nothing clears its payload
// with the first's (evidencebook#1597).
func TestASecondIdenticalStepStaysPendingUntilItsOwnAppend(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	first, err := seller.store.SealJournal(ctx, dealID, changeStep())
	require.NoError(t, err)
	require.Empty(t, pendingPayloads(t, seller, dealID), "the first step's payload is cleared")
	n := pendingCopy(t, seller, dealID, first[0].Digest)

	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	assert.Equal(t, []xdealv1.Gap{{State: xdealv1.GapMissing, Kind: "change", RecordType: xdealv1.TypeDetailChange, N: n, Digest: first[0].Digest, After: 1}}, v.Gaps)

	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, steps, 2)
	assert.Empty(t, pendingPayloads(t, seller, dealID))
	_, err = seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, journal, 2, "each step's record once")
	v, err = seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	assert.Empty(t, v.Gaps)
}

// A payload an older run cleared by digest, which hid the second of two
// identical steps, still shows as a missing record: the row names a record
// type and the journal holds one record for two steps.
func TestAClearedIdenticalStepIsStillReportedMissing(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	first, err := seller.store.SealJournal(ctx, dealID, changeStep())
	require.NoError(t, err)
	n := pendingCopy(t, seller, dealID, first[0].Digest)
	_, err = seller.db.ExecContext(ctx, `UPDATE deal_v1_events SET payload=NULL WHERE deal_id=?`, dealID)
	require.NoError(t, err)
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, v.Gaps, 1)
	assert.Equal(t, xdealv1.GapMissing, v.Gaps[0].State)
	assert.Equal(t, n, v.Gaps[0].N)
}

// A batch whose append fails before anything is stored is withdrawn even
// when an earlier step of the deal sealed the same record: that record in the
// journal is the earlier step's, not the batch's.
func TestAFailedBatchIsWithdrawnWhenAnEarlierStepSealedTheSameRecord(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	_, err := seller.store.SealJournal(ctx, dealID, changeStep())
	require.NoError(t, err)
	stop := errors.New("the process died")
	appendJournalHook = func() error { return stop }
	t.Cleanup(func() { appendJournalHook = nil })
	_, err = seller.store.SealJournal(ctx, dealID, changeStep())
	require.ErrorIs(t, err, stop)
	appendJournalHook = nil
	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, steps, 1, "the failed batch is withdrawn")
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, journal, 1)
}

// Two identical steps sealed in one batch: when the second's append fails
// before its record is stored, the first's append does not clear the second's
// payload, and the next Steps appends it once.
func TestAnIdenticalStepOfTheSameBatchKeepsItsPayload(t *testing.T) {
	ctx := t.Context()
	_, seller, dealID := agreedFull(t)
	appends := 0
	stop := errors.New("the second append failed")
	appendJournalHook = func() error {
		appends++
		if appends == 2 {
			return stop
		}
		return nil
	}
	t.Cleanup(func() { appendJournalHook = nil })
	_, err := seller.store.SealJournal(ctx, dealID, changeStep(), changeStep())
	require.ErrorIs(t, err, stop)
	appendJournalHook = nil
	stored, err := seller.store.StoredSteps(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, stored, 2, "kept: the first record reached the journal")
	require.Equal(t, stored[0].Digest, stored[1].Digest, "the two steps seal one record")
	assert.Equal(t, []int64{2}, pendingPayloads(t, seller, dealID), "only the second is still pending")
	v, err := seller.store.DealJournalView(ctx, dealID)
	require.NoError(t, err)
	require.Len(t, v.Gaps, 1)
	assert.Equal(t, xdealv1.GapMissing, v.Gaps[0].State)
	assert.EqualValues(t, 2, v.Gaps[0].N)
	for range 2 {
		_, err = seller.store.Steps(ctx, dealID)
		require.NoError(t, err)
	}
	journal, err := seller.store.DealJournal(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, journal, 2, "the second appended once")
}
