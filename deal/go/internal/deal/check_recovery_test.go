// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Recovery of a send's check record (evidencebook#1365).

// crashed is a deal whose send committed and whose action record was not
// sealed (the process "died" between), under a plugin that counts its runs at
// the send in mark.
func crashed(t *testing.T) (h *handshakeV1, check, mark string, keys contractKeys) {
	t.Helper()
	mark = filepath.Join(t.TempDir(), "runs")
	later := `echo run >> "` + mark + `"; ` + checkerPrints("allow", passFinding)
	h, check, keys = contractChecked(t, checkerPrints("allow", passFinding), later, nil)
	failPublish(t, "check-action-record/v0")
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPending, out)
	checkPublishHook = nil
	require.NotNil(t, sendRow(t, h.dealID, check))
	require.Equal(t, []string{"check-answer/v0"}, kinds(checkLogCapsules(t)))
	return h, check, mark, keys
}

func checkerRuns(t *testing.T, mark string) int {
	t.Helper()
	raw, err := os.ReadFile(mark)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	require.NoError(t, err)
	return strings.Count(string(raw), "run")
}

func finishArgs(h *handshakeV1, check string, more ...string) []string {
	return append([]string{"--profile", "deal", "deal", "settle", "--deal", h.dealID, "--check", check, "--finish-check-record"}, more...)
}

// actionRecordsOf are the action records of the check log.
func actionRecordsOf(caps []loggedCapsule) []loggedCapsule {
	var out []loggedCapsule
	for _, c := range caps {
		if c.Kind == "check-action-record/v0" {
			out = append(out, c)
		}
	}
	return out
}

func decodeOut(t *testing.T, out string) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &m), out)
	return m
}

// assertOneRecordOfTheStoredAnswer is the end state of every recovery: one
// record, linking the send's own answer, the send unchanged, the payment sent
// once and the checker run once.
func assertOneRecordOfTheStoredAnswer(t *testing.T, h *handshakeV1, check, mark string) loggedCapsule {
	t.Helper()
	caps := checkLogCapsules(t)
	require.Equal(t, []string{"check-answer/v0", "check-action-record/v0"}, kinds(caps))
	rec := caps[1]
	assert.Equal(t, caps[0].ID, rec.Payload["answer_capsule_id"], "the record links the answer the send was committed with")
	assert.Equal(t, true, rec.Payload["ran"])
	assert.Equal(t, "answered", rec.Payload["check"])
	assert.Len(t, v1ActEvents(t, h.dealID), 1, "no second payment")
	assert.Equal(t, 1, checkerRuns(t, mark), "the checker is not run again")
	return rec
}

// (1) The same `deal settle --sent`, run again by a new process, seals the
// record and sends nothing.
func TestRecoveryAutomaticOnRerun(t *testing.T) {
	h, check, mark, _ := crashed(t)
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.NoError(t, err, out)
	got := decodeOut(t, out)
	assert.Equal(t, true, got["recovered"])
	assert.NotContains(t, got, "sent", "not the result of a send")
	assert.NotContains(t, got, "next", "no hand-off line")
	rec := assertOneRecordOfTheStoredAnswer(t, h, check, mark)
	assert.Equal(t, rec.ID, got["record_capsule_id"])

	// (5) Run again, nothing more is sealed: the store answers as it did.
	_, err = invoke(t, "", sentArgs(h, check)...)
	require.Error(t, err, "the send is in flight")
	assertOneRecordOfTheStoredAnswer(t, h, check, mark)
}

// (2) The manual entry point, same assertions, and (5) a second run reports
// the sealed record and changes nothing.
func TestRecoveryManual(t *testing.T) {
	h, check, mark, _ := crashed(t)
	out, err := invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	got := decodeOut(t, out)
	assert.Equal(t, true, got["recovered"])
	assert.Equal(t, false, got["already_sealed"])
	rec := assertOneRecordOfTheStoredAnswer(t, h, check, mark)
	assert.Equal(t, rec.ID, got["record_capsule_id"])

	out, err = invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	got = decodeOut(t, out)
	assert.Equal(t, true, got["already_sealed"])
	assert.Equal(t, false, got["recovered"])
	assert.Equal(t, rec.ID, got["record_capsule_id"], "the sealed record is reported")
	assertOneRecordOfTheStoredAnswer(t, h, check, mark)
}

// (5) A send whose record sealed the first time: recovery changes nothing.
func TestRecoveryOfASealedRecordChangesNothing(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.NoError(t, err, out)
	before := checkLogCapsules(t)
	require.Equal(t, []string{"check-answer/v0", "check-action-record/v0"}, kinds(before))

	out, err = invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	assert.Equal(t, true, decodeOut(t, out)["already_sealed"])
	_, err = invoke(t, "", sentArgs(h, check)...)
	require.Error(t, err, "the in-flight answer, as before")
	after := checkLogCapsules(t)
	assert.Equal(t, kinds(before), kinds(after))
	assert.Equal(t, before[1].ID, after[1].ID)
	assert.Len(t, v1ActEvents(t, h.dealID), 1)
}

// (3) The stored binding is the authority; a recovery input is only checked
// against it. A request that names another real sealed answer of the same
// action digest is refused, nothing is sealed and the send is unchanged.
func TestRecoveryRefusesASwappedAnswer(t *testing.T) {
	h, check, mark, _ := crashed(t)
	before := sendRow(t, h.dealID, check)
	var bound struct {
		Payload json.RawMessage `json:"payload"`
	}
	require.NoError(t, json.Unmarshal(before.Binding, &bound))
	var payload map[string]any
	require.NoError(t, json.Unmarshal(bound.Payload, &payload))

	// Another real, sealed answer for the same action digest.
	var other string
	withSession(t, func(s *dealSession) {
		s.contract = &checkContract{}
		c, err := s.checker(t.Context())
		require.NoError(t, err)
		other, err = c.SealAnswer(t.Context(), payload["action_digest"].(string), cli.CheckOutcome{Decision: cli.DecisionRefuse, Failure: cli.CheckFailureUnavailable, Detail: "another attempt"})
		require.NoError(t, err)
	})
	require.NotEqual(t, payload["answer_capsule_id"], other)

	var req map[string]any
	require.NoError(t, json.Unmarshal(before.Binding, &req))
	payload["answer_capsule_id"] = other
	swapped, err := json.Marshal(payload)
	require.NoError(t, err)
	req["payload"] = json.RawMessage(swapped)
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	file := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(file, raw, 0o600))

	out, err := invoke(t, "", finishArgs(h, check, "--check-record-request", file)...)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "answer_capsule_id")
	assert.Contains(t, out+err.Error(), "refused, nothing was sealed")
	assert.Empty(t, actionRecordsOf(checkLogCapsules(t)), "no action record sealed")
	after := sendRow(t, h.dealID, check)
	assert.Equal(t, before, after, "the send is unchanged")

	// The stored binding still recovers, linking the original answer.
	out, err = invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	caps := checkLogCapsules(t)
	rec := actionRecordsOf(caps)
	require.Len(t, rec, 1)
	assert.Equal(t, caps[0].ID, rec[0].Payload["answer_capsule_id"])
	assert.NotEqual(t, other, rec[0].Payload["answer_capsule_id"])
	assert.Equal(t, 1, checkerRuns(t, mark))

	// The request the run itself froze matches its binding and is accepted.
	frozen := filepath.Join(t.TempDir(), "frozen.json")
	require.NoError(t, os.WriteFile(frozen, before.Binding, 0o600))
	out, err = invoke(t, "", finishArgs(h, check, "--check-record-request", frozen)...)
	require.NoError(t, err, out)
	assert.Equal(t, true, decodeOut(t, out)["already_sealed"])
}

// (4) Two attempts on one deal and check: only the one whose commit the store
// holds is bound; the other attempt's finishGate seals nothing, whatever the
// store said to it.
func TestRecoveryLosingAttemptSealsNothing(t *testing.T) {
	h, check, mark, _ := crashed(t)
	before := sendRow(t, h.dealID, check)
	var loserErr = errors.New("another attempt committed this send")
	withSession(t, func(s *dealSession) {
		s.contract = &checkContract{}
		checker, err := s.checker(t.Context())
		require.NoError(t, err)
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		// The loser passed the gate: it sealed an answer of its own and froze
		// its record, which the store never committed.
		digest := strings.Repeat("a", 64)
		answer, err := checker.SealAnswer(t.Context(), digest, cli.CheckOutcome{Decision: cli.DecisionRefuse, Failure: cli.CheckFailureUnavailable, Detail: "loser"})
		require.NoError(t, err)
		g := &sendGate{checker: checker, actionDigest: digest, allowed: true, decision: cli.DecisionAllow,
			record: map[string]any{"action_name": "x", "deal_id": h.dealID, "check_id": check, "action_digest": digest, "check": "answered", "answer_capsule_id": answer}}
		_, err = g.freeze()
		require.NoError(t, err)
		err = s.finishGate(t.Context(), &cobra.Command{}, st, g, settleIn{dealID: h.dealID, check: check}, loserErr)
		assert.Equal(t, loserErr, err, "the store's error, and nothing more")
	})
	assert.Empty(t, actionRecordsOf(checkLogCapsules(t)), "the losing attempt sealed nothing")
	assert.Equal(t, before, sendRow(t, h.dealID, check))

	// Only the committing attempt's answer is bound.
	out, err := invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	caps := checkLogCapsules(t)
	require.Len(t, actionRecordsOf(caps), 1)
	assert.Equal(t, caps[0].ID, actionRecordsOf(caps)[0].Payload["answer_capsule_id"])
	assert.Equal(t, 1, checkerRuns(t, mark))
}

// (4b) A send a person released: ask_human, approval, send commit, crash. With
// the approval file gone, recovery seals one record that keeps the checker's
// answer, the person's answer and allow_by_human, and the approval is not
// spent a second time.
func TestRecoveryOfAHumanApprovedSend(t *testing.T) {
	h, check, keys, answer := askHuman(t)
	approval := humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow")
	failPublish(t, "check-action-record/v0")
	out, err := invoke(t, "", sentArgs(h, check, "--approval", approval)...)
	require.ErrorIs(t, err, cli.ErrPending, out)
	checkPublishHook = nil
	require.NoError(t, os.Remove(approval))
	claims := func() int {
		n := 0
		for _, c := range checkLogCapsules(t) {
			if c.Kind == "check-claim/v0" {
				n++
			}
		}
		return n
	}
	require.Equal(t, 1, claims())
	sealed := func() []loggedCapsule {
		var out []loggedCapsule
		for _, c := range actionRecordsOf(checkLogCapsules(t)) {
			if c.Payload["ran"] == true {
				out = append(out, c)
			}
		}
		return out
	}
	require.Empty(t, sealed())

	out, err = invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	rec := sealed()
	require.Len(t, rec, 1)
	assert.Equal(t, answer.ID, rec[0].Payload["answer_capsule_id"], "the checker's answer")
	assert.NotEmpty(t, rec[0].Payload["human_answer_capsule_id"], "the person's answer")
	assert.Equal(t, "allow_by_human", rec[0].Payload["decision"])
	assert.Equal(t, 1, claims(), "the approval is not spent twice")
	assert.Len(t, v1ActEvents(t, h.dealID), 1)

	out, err = invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	assert.Equal(t, true, decodeOut(t, out)["already_sealed"])
	assert.Len(t, sealed(), 1)
	assert.Equal(t, 1, claims())
}

// (4b, automatic) The same crash, recovered by running the send again with the
// approval file still given: the record is sealed and the approval is not
// claimed again.
func TestRecoveryAutomaticWithTheApprovalGiven(t *testing.T) {
	h, check, keys, answer := askHuman(t)
	approval := humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow")
	failPublish(t, "check-action-record/v0")
	out, err := invoke(t, "", sentArgs(h, check, "--approval", approval)...)
	require.ErrorIs(t, err, cli.ErrPending, out)
	checkPublishHook = nil

	out, err = invoke(t, "", sentArgs(h, check, "--approval", approval)...)
	require.NoError(t, err, out)
	assert.Equal(t, true, decodeOut(t, out)["recovered"])
	var claims, released int
	for _, c := range checkLogCapsules(t) {
		if c.Kind == "check-claim/v0" {
			claims++
		}
		if c.Kind == "check-action-record/v0" && c.Payload["ran"] == true && c.Payload["human_answer_capsule_id"] != nil {
			released++
		}
	}
	assert.Equal(t, 1, claims)
	assert.Equal(t, 1, released)
}

// (6) A send that never committed has nothing to recover: both ways say so and
// write nothing.
func TestRecoveryOfASendThatNeverCommitted(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	out, err := invoke(t, "", finishArgs(h, check)...)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "nothing to recover")
	assert.Empty(t, checkLogCapsules(t))
	assert.Nil(t, sendRow(t, h.dealID, check))
	assert.Empty(t, v1ActEvents(t, h.dealID))

	// A send refused at the gate seals its own not-run record and has no send.
	h2, check2, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("escalate", newFinding), nil)
	_, err = invoke(t, "", sentArgs(h2, check2)...)
	require.ErrorIs(t, err, cli.ErrPaused)
	n := len(checkLogCapsules(t))
	out, err = invoke(t, "", finishArgs(h2, check2)...)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "nothing to recover")
	assert.Len(t, checkLogCapsules(t), n)
}

// A send before the binding was stored, or on a profile without a check
// plugin, has no binding: recovery says so and writes nothing, and the rerun
// of the send answers as it always did.
func TestRecoveryOfASendWithNoBinding(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	failPublish(t, "check-action-record/v0")
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPending, out)
	checkPublishHook = nil
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_sends SET binding=''`)
		require.NoError(t, err)
	})
	out, err = invoke(t, "", finishArgs(h, check)...)
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "no check binding")
	_, err = invoke(t, "", sentArgs(h, check)...)
	require.Error(t, err, "the in-flight answer")
	assert.Equal(t, []string{"check-answer/v0"}, kinds(checkLogCapsules(t)))
}

// The flag goes with --deal and --check alone.
func TestFinishCheckRecordFlags(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	for name, args := range map[string][]string{
		"with --sent":             finishArgs(h, check, "--sent"),
		"with --status":           finishArgs(h, check, "--status", "settled"),
		"without --check":         {"--profile", "deal", "deal", "settle", "--deal", h.dealID, "--finish-check-record"},
		"a request without it":    {"--profile", "deal", "deal", "settle", "--deal", h.dealID, "--check", check, "--sent", "--check-record-request", "x"},
		"with --approval":         finishArgs(h, check, "--approval", "x"),
		"with --out":              finishArgs(h, check, "--out", filepath.Join(t.TempDir(), "o")),
		"an unreadable request":   finishArgs(h, check, "--check-record-request", filepath.Join(t.TempDir(), "missing")),
		"a request not a request": finishArgs(h, check, "--check-record-request", writeJSON(t, "[]")),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := invoke(t, "", args...)
			require.Error(t, err)
		})
	}
}

// Every seal of one send publishes the one request frozen with it, so a second
// publish of it (a recovery that could not see the first, say after a purge of
// the first record's payload) is the same capsule and adds no log entry.
func TestFrozenRequestPublishesOnce(t *testing.T) {
	h, check, _, _ := crashed(t)
	send := sendRow(t, h.dealID, check)
	var req cli.Request
	require.NoError(t, json.Unmarshal(send.Binding, &req))
	var ids []string
	withSession(t, func(s *dealSession) {
		s.contract = &checkContract{}
		c, err := s.checker(t.Context())
		require.NoError(t, err)
		for range 2 {
			pub, err := c.PublishFrozen(t.Context(), req)
			require.NoError(t, err)
			ids = append(ids, pub.CapsuleID)
		}
	})
	assert.Equal(t, ids[0], ids[1], "the same capsule")
	assert.Len(t, actionRecordsOf(checkLogCapsules(t)), 1, "one log entry")
}

// A sealed record is found by its frozen request's own capsule, which does not
// depend on its payload being readable (a purged payload hides it from
// FindActionRecord), and a supplied request must equal the stored record
// field for field, a boolean not matching its text.
func TestRecoveryFindsTheFrozenCapsuleAndComparesStrictly(t *testing.T) {
	h, check, _, _ := crashed(t)
	out, err := invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	sealedID := decodeOut(t, out)["record_capsule_id"]

	send := sendRow(t, h.dealID, check)
	bound, err := readBinding(send.Binding)
	require.NoError(t, err)
	withSession(t, func(s *dealSession) {
		s.contract = &checkContract{}
		c, err := s.checker(t.Context())
		require.NoError(t, err)
		id, found, err := findByActionID(t.Context(), c, bound.req.Capsule.ActionID)
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, sealedID, id)
		_, found, err = findByActionID(t.Context(), c, "no-such-action")
		require.NoError(t, err)
		assert.False(t, found)
	})

	loose := *bound
	payload := map[string]any{}
	require.NoError(t, json.Unmarshal(bound.req.Payload, &payload))
	require.NoError(t, matchSupplied(&bound.req, bound), "the stored request matches itself")
	payload["ran"] = "true"
	loose.req.Payload, err = json.Marshal(payload)
	require.NoError(t, err)
	assert.ErrorContains(t, matchSupplied(&loose.req, bound), "ran")
}

// (1, 2) The recovery runs in a new OS process: the built capsulectl and deal
// plugin, over the store the crashed run left, both ways.
func TestRecoveryInANewProcess(t *testing.T) {
	for name, argsOf := range map[string]func(h *handshakeV1, check string) []string{
		"the same --sent again": func(h *handshakeV1, check string) []string { return sentArgs(h, check) },
		"the manual flag":       func(h *handshakeV1, check string) []string { return finishArgs(h, check) },
	} {
		t.Run(name, func(t *testing.T) {
			h, check, mark, _ := crashed(t)
			dir, err := buildInstalled()
			require.NoError(t, err, installed.out)
			out, err := exec.CommandContext(t.Context(), filepath.Join(dir, "capsulectl"), argsOf(h, check)...).Output()
			require.NoError(t, err, "%s", out)
			got := decodeOut(t, string(out))
			assert.Equal(t, true, got["recovered"])
			rec := assertOneRecordOfTheStoredAnswer(t, h, check, mark)
			assert.Equal(t, rec.ID, got["record_capsule_id"])
		})
	}
}

// A sealed record whose payload was purged is still reported, not sealed
// again: recovery finds the frozen request's own capsule.
func TestRecoveryAfterTheRecordsPayloadWasPurged(t *testing.T) {
	h, check, _, _ := crashed(t)
	out, err := invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	sealedID, _ := decodeOut(t, out)["record_capsule_id"].(string)
	withSession(t, func(s *dealSession) {
		host, err := s.shelf.HostLog(t.Context(), checkLogID, true)
		require.NoError(t, err)
		require.NoError(t, host.Write(t.Context(), func(st evidencebook.HostLogStores) error {
			return st.Originals.Purge(t.Context(), sealedID)
		}))
	})
	out, err = invoke(t, "", finishArgs(h, check)...)
	require.NoError(t, err, out)
	got := decodeOut(t, out)
	assert.Equal(t, true, got["already_sealed"])
	assert.Equal(t, sealedID, got["record_capsule_id"])
}
