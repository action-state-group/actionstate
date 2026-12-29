// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/internal/plugin/testtmp"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	emitartifact "github.com/action-state-group/capsule-evidence/go/artifact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The check-plugin/v0 contract on the deal plugin (capsule-emit#536 step 2):
// the existing rules checker answers through `check-adapter`, and
// `deal settle --sent` is gated when the profile's pin sets the protocol.

// contractPlugin is the built capsulectl-deal and the plugin root it sits in.
func contractPlugin(t *testing.T) string {
	t.Helper()
	dir, err := buildInstalled()
	require.NoError(t, err, installed.out)
	return filepath.Join(dir, "plugins", "capsulectl-deal")
}

// homePlugins is the trusted plugin root every process finds by default
// under the test HOME: the check runner sends the plugin only PATH and HOME,
// so a checker the adapter itself runs must sit in a root HOME names.
func homePlugins(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(os.Getenv("HOME"), ".local", "lib", "capsulectl", "plugins")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	return dir
}

// homeStub is stubChecker in homePlugins.
func homeStub(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(homePlugins(t), name)
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\ncat > \""+path+".input\"\n"+body+"\n"), 0o700))
	return path
}

// trustRoots makes homePlugins and the built plugin's root both trusted for
// the parent process (the adapter's own process finds homePlugins by default).
func trustRoots(t *testing.T, _ string) {
	t.Helper()
	plugin := filepath.Dir(contractPlugin(t))
	t.Setenv("CAPSULECTL_PLUGIN_ROOTS", homePlugins(t)+string(os.PathListSeparator)+plugin)
}

func fileSHA(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// contractKeys are the person's approver key and a profile-key-like stranger.
type contractKeys struct {
	person, stranger ed25519.PrivateKey
}

func newContractKeys(t *testing.T) contractKeys {
	t.Helper()
	_, a, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, b, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return contractKeys{person: a, stranger: b}
}

func pubHex(k ed25519.PrivateKey) string { return hex.EncodeToString(k.Public().(ed25519.PublicKey)) }

// pinAdapter pins today's rules checker, a sequenced stub (first answers the
// deal's own check, later the send-time run), through check-adapter.
func pinAdapter(t *testing.T, first, later string, mod func(pin map[string]any)) contractKeys {
	t.Helper()
	count := filepath.Join(t.TempDir(), "count")
	body := `n=$(cat "` + count + `" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "` + count + `"
if [ "$n" -eq 1 ]; then ` + first + `; else ` + later + `; fi`
	stub := homeStub(t, "rules-seq", body)
	trustRoots(t, filepath.Dir(stub))
	inner := filepath.Join(t.TempDir(), "inner-pin.json")
	raw, err := json.Marshal(map[string]any{"command": []string{stub}, "sha256": fileSHA(t, stub)})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(inner, raw, 0o600))
	keys := newContractKeys(t)
	pin := map[string]any{
		"command":       []string{contractPlugin(t), checkAdapterName, "--inner-pin", inner, "--inner-pin-sha256", fileSHA(t, inner)},
		"protocol":      cli.CheckProtocol,
		"send_payload":  true,
		"approver_keys": []string{pubHex(keys.person)},
	}
	if mod != nil {
		mod(pin)
	}
	pinChecker(t, pin)
	return keys
}

// contractChecked is a deal whose buyer's pay check passed under the pinned
// adapter, ready for `settle --sent`; it returns the check's digest.
func contractChecked(t *testing.T, first, later string, mod func(pin map[string]any)) (*handshakeV1, string, contractKeys) {
	t.Helper()
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	keys := pinAdapter(t, first, later, mod)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	var d string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		d = checkDigest(t, journal)
	})
	return h, d, keys
}

// sentArgs are the arguments of the send.
func sentArgs(h *handshakeV1, check string, more ...string) []string {
	return append([]string{"--profile", "deal", "deal", "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"}, more...)
}

// recArtifact is the present content of a record's named original.
func recArtifact(rec emitartifact.Record, name string) []byte {
	for _, a := range rec.Artifacts {
		if a.Name == name && a.State == emitartifact.Present {
			return a.Content
		}
	}
	return nil
}

// checkLogRecords are the capsules of the store's check log, in order, as
// {kind, payload, record}.
type loggedCapsule struct {
	ID      string
	Kind    string
	Payload map[string]any
	Record  emitartifact.Record
}

func checkLogCapsules(t *testing.T) []loggedCapsule {
	t.Helper()
	var out []loggedCapsule
	withSession(t, func(s *dealSession) {
		s.contract = &checkContract{}
		c, err := s.checker(t.Context())
		require.NoError(t, err)
		require.NoError(t, c.Log.Entries(t.Context(), func(id string, rec emitartifact.Record) bool {
			var payload map[string]any
			if raw := recArtifact(rec, "payload"); len(raw) > 0 {
				require.NoError(t, json.Unmarshal(raw, &payload))
			}
			kind, _ := payload["kind"].(string)
			out = append(out, loggedCapsule{ID: id, Kind: kind, Payload: payload, Record: rec})
			return false
		}))
	})
	return out
}

func kinds(cs []loggedCapsule) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Kind)
	}
	return out
}

// noSideEffect asserts that nothing was sent: no send row, no act event.
func noSideEffect(t *testing.T, h *handshakeV1, check string) {
	t.Helper()
	assert.Nil(t, sendRow(t, h.dealID, check), "no send row")
	assert.Empty(t, v1ActEvents(t, h.dealID), "no act event")
}

const newFinding = `{"id":"new-merchant","check":"caps/1","verdict":"fail","reason":"first time paying this seller"}`

// allow runs the send and leaves the answer and the action record linked.
func TestContractAllowSendsAndLinksTheRecords(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.NoError(t, err, out)
	require.NotNil(t, sendRow(t, h.dealID, check))
	caps := checkLogCapsules(t)
	require.Equal(t, []string{"check-answer/v0", "check-action-record/v0"}, kinds(caps))
	answer, record := caps[0], caps[1]
	assert.Equal(t, "allow", answer.Payload["effective_decision"])
	assert.Equal(t, answer.ID, record.Payload["answer_capsule_id"])
	assert.Equal(t, true, record.Payload["ran"])
	assert.Equal(t, "answered", record.Payload["check"])
	assert.Equal(t, answer.Payload["action_digest"], record.Payload["action_digest"])
	// The plugin's own bytes are bound as the capsule's original.
	assert.NotEmpty(t, recArtifact(answer.Record, "agent_output"))
}

// Only the payload digest reaches the log: never the record or history bytes
// the adapter was given (Sherlock2's condition on capsule-emit#536).
func TestContractLogHoldsOnlyThePayloadDigest(t *testing.T) {
	for name, later := range map[string]string{
		"allow":     checkerPrints("allow", passFinding),
		"refuse":    checkerPrints("deny", denyFinding),
		"ask_human": checkerPrints("escalate", newFinding),
	} {
		t.Run(name, func(t *testing.T) {
			h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), later, nil)
			_, err := invoke(t, "", sentArgs(h, check)...)
			if name == "allow" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			caps := checkLogCapsules(t)
			require.NotEmpty(t, caps)
			for _, c := range caps {
				raw, err := json.Marshal(c.Record)
				require.NoError(t, err)
				text := string(raw) + string(recArtifact(c.Record, "payload"))
				for _, secret := range []string{`"lamp"`, "counterparty_profile", "received_history", `"input"`, "approved_rules", "external-check-input"} {
					assert.NotContains(t, text, secret, c.Kind)
				}
				if c.Kind == "check-action-record/v0" {
					assert.Contains(t, text, "payload_digest")
				}
			}
		})
	}
}

// refuse and every way the check cannot answer leave no side effect and seal
// the answer and a not-run record.
func TestContractRefuseAndFailuresSendNothing(t *testing.T) {
	for name, c := range map[string]struct {
		later  string
		reason string
	}{
		"deny":                   {checkerPrints("deny", denyFinding), "rules_deny"},
		"the checker crashes":    {"exit 3", "refused"},
		"the checker is garbled": {"echo not-json", "unreadable"},
	} {
		t.Run(name, func(t *testing.T) {
			h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), c.later, nil)
			out, err := invoke(t, "", sentArgs(h, check)...)
			require.ErrorIs(t, err, cli.ErrRefused, out)
			noSideEffect(t, h, check)
			caps := checkLogCapsules(t)
			require.Equal(t, []string{"check-answer/v0", "check-action-record/v0"}, kinds(caps))
			assert.Equal(t, "refuse", caps[0].Payload["effective_decision"])
			assert.Contains(t, string(recArtifact(caps[0].Record, "agent_output")), c.reason)
			assert.Equal(t, false, caps[1].Payload["ran"])
			assert.Equal(t, caps[0].ID, caps[1].Payload["answer_capsule_id"])
		})
	}
}

// A plugin that cannot answer, by the runner's failure classes, is a refuse
// that sends nothing and is sealed.
func TestContractPluginFailureClassesSendNothing(t *testing.T) {
	for name, c := range map[string]struct{ body, class, timeout string }{
		"crash":         {`exit 3`, "crashed", ""},
		"malformed":     {`echo not-json`, "malformed", ""},
		"nonconforming": {`echo '{"schema":"check-plugin-result/v0","decision":"maybe","reasons":[],"plugin":{"name":"x","version":"1"}}'`, "nonconforming", ""},
		"timeout":       {`sleep 30`, "timeout", "1s"},
	} {
		t.Run(name, func(t *testing.T) {
			h := agreedBoth(t, offerTo)
			h.buyer.act(t)
			stub := homeStub(t, "check-"+name, c.body)
			trustRoots(t, filepath.Dir(stub))
			pin := map[string]any{"command": []string{stub}, "protocol": cli.CheckProtocol}
			if c.timeout != "" {
				pin["timeout"] = c.timeout
			}
			pinChecker(t, pin)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
			out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
			require.Equal(t, "pass", out["verdict"])
			var check string
			withSession(t, func(s *dealSession) {
				journal, err := s.v1DealJournal(t.Context(), h.dealID)
				require.NoError(t, err)
				check = checkDigest(t, journal)
			})
			_, err := invoke(t, "", sentArgs(h, check)...)
			require.ErrorIs(t, err, cli.ErrRefused)
			noSideEffect(t, h, check)
			caps := checkLogCapsules(t)
			require.Equal(t, []string{"check-answer/v0", "check-action-record/v0"}, kinds(caps))
			assert.Equal(t, c.class, caps[0].Payload["failure"])
		})
	}
}

// An executable swapped after it was pinned is untrusted: refuse, nothing sent.
func TestContractSwappedPluginSendsNothing(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	stub := homeStub(t, "check-swap", `echo '{"schema":"check-plugin-result/v0","decision":"allow","reasons":[],"plugin":{"name":"x","version":"1"}}'`)
	trustRoots(t, filepath.Dir(stub))
	pinChecker(t, map[string]any{"command": []string{stub}, "protocol": cli.CheckProtocol})
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	var check string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		check = checkDigest(t, journal)
	})
	require.NoError(t, os.WriteFile(stub, []byte("#!/bin/sh\ncat >/dev/null\necho '{}'\n"), 0o700))
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrRefused)
	assert.ErrorContains(t, err, "Nothing was sent"+rePinHint, "the refusal says what to do (actionstate#4049)")
	noSideEffect(t, h, check)
	caps := checkLogCapsules(t)
	require.Equal(t, []string{"check-answer/v0", "check-action-record/v0"}, kinds(caps))
	assert.Equal(t, "unavailable", caps[0].Payload["failure"])
}

// Without send_payload the adapter is not given the record: refuse.
func TestContractAdapterWithoutPayloadRefuses(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), func(pin map[string]any) { delete(pin, "send_payload") })
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrRefused)
	noSideEffect(t, h, check)
	caps := checkLogCapsules(t)
	assert.Contains(t, string(recArtifact(caps[0].Record, "agent_output")), "payload_required")
}

// humanAnswer is what `capsulectl record answer` seals: a person's signed
// answer to an ask_human check answer.
func humanAnswer(t *testing.T, key ed25519.PrivateKey, answer map[string]any, answerID, decision string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"kind": "check-human-answer/v0", "check_answer_capsule_id": answerID, "action_digest": answer["action_digest"], "decision": decision, "reason": "checked with the owner"})
	require.NoError(t, err)
	rec, err := cli.Seal(cli.Request{Version: "capsule-seal-request/v1", Capsule: emit.Input{ActionID: "check-human-answer:" + answerID, ActionType: emit.ActionTypeFYI, Operator: "person", Developer: "capsulectl", Timestamp: time.Now().UTC()}, Payload: body}, key)
	require.NoError(t, err)
	raw, err := json.Marshal(rec)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "approval.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

// askHuman runs the send until the check asks a person, and returns the
// answer capsule.
func askHuman(t *testing.T) (*handshakeV1, string, contractKeys, loggedCapsule) {
	t.Helper()
	h, check, keys := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("escalate", newFinding), nil)
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPaused, out)
	assert.Contains(t, out, `"check_answer"`, "the answer's record is printed for the person")
	noSideEffect(t, h, check)
	caps := checkLogCapsules(t)
	require.Equal(t, []string{"check-answer/v0", "check-action-record/v0"}, kinds(caps))
	assert.Equal(t, "ask_human", caps[0].Payload["effective_decision"])
	assert.Equal(t, false, caps[1].Payload["ran"])
	return h, check, keys, caps[0]
}

// ask_human resumes only with a person's answer from a pinned approver key,
// bound to this action, and only once.
func TestContractAskHumanResumesWithAPinnedApproversAnswer(t *testing.T) {
	h, check, keys, answer := askHuman(t)
	approval := humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow")
	out, err := invoke(t, "", sentArgs(h, check, "--approval", approval)...)
	require.NoError(t, err, out)
	require.NotNil(t, sendRow(t, h.dealID, check))
	caps := checkLogCapsules(t)
	last := caps[len(caps)-1]
	assert.Equal(t, "check-action-record/v0", last.Kind)
	assert.Equal(t, true, last.Payload["ran"])
	assert.Equal(t, answer.ID, last.Payload["answer_capsule_id"])
	assert.NotEmpty(t, last.Payload["human_answer_capsule_id"], "the person's answer is on the record")
	assert.Contains(t, kinds(caps), "check-claim/v0")

	// A replay sends nothing more.
	_, err = invoke(t, "", sentArgs(h, check, "--approval", approval)...)
	require.ErrorIs(t, err, cli.ErrApprovalSpent, "a replay is the contract's approval_spent")
	assert.Len(t, v1ActEvents(t, h.dealID), 1)
	after := checkLogCapsules(t)
	assert.Equal(t, "approval_spent", after[len(after)-1].Payload["check"])
}

func TestContractApprovalsThatAreNotAccepted(t *testing.T) {
	h, check, keys, answer := askHuman(t)
	for name, path := range map[string]string{
		"an unpinned key":       humanAnswer(t, keys.stranger, answer.Payload, answer.ID, "allow"),
		"another action":        humanAnswer(t, keys.person, map[string]any{"action_digest": strings.Repeat("ab", 32)}, answer.ID, "allow"),
		"not a person's answer": answerFile(t, answer.Record),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := invoke(t, "", sentArgs(h, check, "--approval", path)...)
			require.Error(t, err)
			noSideEffect(t, h, check)
		})
	}
	t.Run("a tampered file", func(t *testing.T) {
		// A person's refusal with its payload flipped to allow: the signed
		// capsule commits to the original payload, so the edit is refused.
		path := humanAnswer(t, keys.person, answer.Payload, answer.ID, "refuse")
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		var rec emitartifact.Record
		require.NoError(t, json.Unmarshal(raw, &rec))
		edited := false
		for i, a := range rec.Artifacts {
			if a.Name == "payload" {
				rec.Artifacts[i].Content = bytes.Replace(a.Content, []byte(`"decision":"refuse"`), []byte(`"decision":"allow"`), 1)
				edited = !bytes.Equal(a.Content, rec.Artifacts[i].Content)
			}
		}
		require.True(t, edited)
		raw, err = json.Marshal(rec)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, raw, 0o600))
		_, err = invoke(t, "", sentArgs(h, check, "--approval", path)...)
		require.Error(t, err)
		noSideEffect(t, h, check)
	})
	t.Run("the person refuses", func(t *testing.T) {
		path := humanAnswer(t, keys.person, answer.Payload, answer.ID, "refuse")
		_, err := invoke(t, "", sentArgs(h, check, "--approval", path)...)
		require.ErrorIs(t, err, cli.ErrRefused)
		noSideEffect(t, h, check)
		caps := checkLogCapsules(t)
		last := caps[len(caps)-1]
		assert.Equal(t, "refuse_by_human", last.Payload["decision"])
		assert.Equal(t, false, last.Payload["ran"])
	})
}

func answerFile(t *testing.T, rec emitartifact.Record) string {
	t.Helper()
	raw, err := json.Marshal(rec)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "answer.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

// The agent's own key is never an approver: a pin that holds it is refused.
func TestContractTheProfileKeyIsNotAnApprover(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	stub := homeStub(t, "check-own", `echo ok`)
	trustRoots(t, filepath.Dir(stub))
	var own string
	withSession(t, func(s *dealSession) { own = pubHex(s.key) })
	path := writePin(t, map[string]any{"command": []string{stub}, "protocol": cli.CheckProtocol, "approver_keys": []string{own}})
	out, err := invoke(t, "", "--profile", "deal", "profile", "update", "--rules-checker", path)
	require.Error(t, err, out)
}

// The older pin (no protocol) is untouched: nothing in the contract runs.
func TestContractOlderPinIsUnchanged(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	stub := homeStub(t, "rules-old", checkerPrints("allow", passFinding))
	pinChecker(t, map[string]any{"command": []string{stub}})
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	var check string
	withSession(t, func(s *dealSession) {
		assert.Nil(t, s.contract)
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		check = checkDigest(t, journal)
	})
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.NoError(t, err, out)
	assert.Empty(t, checkLogCapsules(t), "no check capsule for the older pin")
}

// The verdict map: Sherlock2's rulings (capsule-emit#536, plan section 8).
func TestMapRulesAnswer(t *testing.T) {
	ev := func(verdict string, findings ...dealRulesFinding) dealRules {
		return dealRules{Status: "evaluated", Verdict: verdict, Findings: findings}
	}
	approvedAllow := &dealRules{Status: "evaluated", Verdict: "allow"}
	failing := dealRulesFinding{ID: "weekly", Verdict: "fail", Reason: "over the 7-day limit"}
	notEval := dealRulesFinding{ID: "weekly", Verdict: "not_evaluable", Reason: "no week of history"}
	for name, c := range map[string]struct {
		orig *dealRules
		now  dealRules
		want string
		code string
	}{
		"allow, nothing approved":       {nil, ev("allow"), "allow", "rules_no_worse"},
		"the same escalation approved":  {&dealRules{Status: "evaluated", Verdict: "escalate", Findings: []dealRulesFinding{failing}}, ev("escalate", failing), "allow", "rules_no_worse"},
		"a new escalation":              {approvedAllow, ev("escalate", failing), "ask_human", "rules_escalate"},
		"not_evaluable asks":            {approvedAllow, ev("not_evaluable", notEval), "ask_human", "not_evaluable"},
		"deny refuses":                  {approvedAllow, ev("deny", failing), "refuse", "rules_deny"},
		"a checker that did not answer": {approvedAllow, dealRules{Status: "not_evaluated", Cause: "timeout", Reason: "no answer in 10s"}, "refuse", "timeout"},
		"both not evaluated":            {&dealRules{Status: "not_evaluated"}, dealRules{Status: "not_evaluated", Cause: "refused", Reason: "exit 3"}, "refuse", "refused"},
	} {
		t.Run(name, func(t *testing.T) {
			a := mapRulesAnswer(c.orig, c.now)
			assert.Equal(t, c.want, a.Decision)
			require.NotEmpty(t, a.Reasons)
			assert.Equal(t, c.code, a.Reasons[0].Code)
			raw, err := json.Marshal(a)
			require.NoError(t, err)
			_, err = cli.ParseCheckAnswer(raw)
			assert.NoError(t, err, "a conforming answer")
		})
	}
	// A deny the counterparty's History alone caused asks the person.
	hist := ev("deny", failing)
	hist.ReceivedHistory = &xdealv1.ReceivedHistoryDigests{AloneDeny: true}
	a := mapRulesAnswer(approvedAllow, hist)
	assert.Equal(t, "ask_human", a.Decision)
}

// The pin's adapter arguments are held to the pinned file's digest.
func TestAdapterInnerPin(t *testing.T) {
	dir := t.TempDir()
	stub := homeStub(t, "rules-inner", checkerPrints("allow", passFinding))
	file := filepath.Join(dir, "inner.json")
	raw, _ := json.Marshal(map[string]any{"command": []string{stub}, "sha256": fileSHA(t, stub), "definition_digest": exampleRulesDigest, "timeout": "5s", "kind": "deal"})
	require.NoError(t, os.WriteFile(file, raw, 0o600))
	cmd := []string{"/x/capsulectl-deal", checkAdapterName, "--inner-pin", file, "--inner-pin-sha256", fileSHA(t, file)}
	pin, err := adapterInnerPin(cmd)
	require.NoError(t, err)
	assert.Equal(t, []string{stub}, pin.Command)
	assert.Equal(t, exampleRulesDigest, pin.DefinitionDigest)
	assert.Equal(t, "deal", pin.Kind)

	require.NoError(t, os.WriteFile(file, append(raw, ' '), 0o600))
	_, err = adapterInnerPin(cmd)
	require.ErrorContains(t, err, "changed since it was pinned")
	for _, bad := range [][]string{{"/x/p"}, {"/x/p", "check"}, {"/x/p", checkAdapterName}, {"/x/p", checkAdapterName, "--inner-pin", "rel", "--inner-pin-sha256", strings.Repeat("0", 64)}} {
		_, err = adapterInnerPin(bad)
		assert.Error(t, err, bad)
	}
}

// ---- the contract test: both binaries answer the same cases ------------------

var (
	allowlistOnce sync.Once
	allowlistPath string
	allowlistErr  error
)

// builtAllowlist is the example check plugin, built once.
func builtAllowlist(t *testing.T) string {
	t.Helper()
	allowlistOnce.Do(func() {
		dir, err := testtmp.MkdirTemp("check-allowlist-")
		if err != nil {
			allowlistErr = err
			return
		}
		allowlistPath = filepath.Join(dir, "check-allowlist")
		out, err := onceAQueue("check-allowlist", allowlistPath, func(to string) ([]byte, error) {
			return testtmp.Exec("go", "build", "-o", to, "github.com/action-state-group/actionstate/deal/go/examples/check-allowlist")
		})
		if err != nil {
			allowlistErr = fmt.Errorf("%w: %s", err, out)
		}
	})
	require.NoError(t, allowlistErr)
	return allowlistPath
}

// runPlugin runs a check plugin executable on one input, as the runner does.
func runPlugin(t *testing.T, args []string, input []byte) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
	cmd.Stdin = bytes.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.Bytes(), err
}

// vectorInputs are the check-plugin input vectors (checkplugin/check-plugin-vectors).
func vectorInputs(t *testing.T) map[string][]byte {
	t.Helper()
	dir := filepath.Join(checkPluginDir(), "check-plugin-vectors")
	files, err := filepath.Glob(filepath.Join(dir, "input-*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, files, "the contract's input vectors")
	out := map[string][]byte{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		out[filepath.Base(f)] = raw
	}
	return out
}

// adapterInput is a check-plugin input whose payload is what a deal sends.
func adapterInput(t *testing.T, approved *dealRules) []byte {
	t.Helper()
	record := `{"schema":"external-check-input/v0","marker":"the-record-bytes"}`
	payload, err := json.Marshal(contractPayload{Role: "buyer", Input: json.RawMessage(record), Approved: approved})
	require.NoError(t, err)
	in, err := json.Marshal(cli.CheckInput{Schema: cli.CheckInputSchema,
		Action:   cli.CheckAction{Name: "deal.settle.sent.pay", PayloadDigest: "sha256:" + gateSHA256Hex(payload), ArgvDigest: "sha256:" + strings.Repeat("0", 64), Payload: payload},
		Identity: cli.CheckIdentity{Operator: "alice", Developer: "acme"}})
	require.NoError(t, err)
	return in
}

// Both plugins, the example and the deal's adapter over the existing
// checker, are run as executables on the same check-plugin/v0 inputs, and both
// answer with a conforming answer.
func TestBothPluginsAnswerTheSameCases(t *testing.T) {
	allowlist := builtAllowlist(t)
	adapter := contractPlugin(t)
	stub := homeStub(t, "rules-vectors", checkerPrints("allow", passFinding))
	trustRoots(t, filepath.Dir(stub))
	inner := filepath.Join(t.TempDir(), "inner.json")
	raw, _ := json.Marshal(map[string]any{"command": []string{stub}, "sha256": fileSHA(t, stub)})
	require.NoError(t, os.WriteFile(inner, raw, 0o600))
	adapterCmd := []string{adapter, checkAdapterName, "--inner-pin", inner, "--inner-pin-sha256", fileSHA(t, inner)}

	cases := vectorInputs(t)
	cases["adapter-allow.json"] = adapterInput(t, nil)
	for name, input := range cases {
		for plugin, cmd := range map[string][]string{"allowlist": {allowlist, "--allow", "send-payment", "--ask", "other"}, "adapter": adapterCmd} {
			t.Run(plugin+"/"+name, func(t *testing.T) {
				out, err := runPlugin(t, cmd, input)
				require.NoError(t, err, string(out))
				answer, err := cli.ParseCheckAnswer(out)
				require.NoError(t, err, string(out))
				assert.Contains(t, []string{cli.DecisionAllow, cli.DecisionRefuse, cli.DecisionAskHuman}, answer.Decision)
				assert.NotEmpty(t, answer.Plugin.Name)
			})
		}
	}

	// The adapter really ran the existing checker on the full input.
	out, err := runPlugin(t, adapterCmd, adapterInput(t, nil))
	require.NoError(t, err)
	answer, err := cli.ParseCheckAnswer(out)
	require.NoError(t, err)
	assert.Equal(t, cli.DecisionAllow, answer.Decision)
	got, err := os.ReadFile(stub + ".input")
	require.NoError(t, err)
	assert.Contains(t, string(got), "the-record-bytes", "the checker was given the record the payload carried")

	// A deny from the checker is a refuse; a payload that does not match its digest is a refuse.
	denyStub := homeStub(t, "rules-deny", checkerPrints("deny", denyFinding))
	innerDeny := filepath.Join(t.TempDir(), "inner-deny.json")
	rawDeny, _ := json.Marshal(map[string]any{"command": []string{denyStub}, "sha256": fileSHA(t, denyStub)})
	require.NoError(t, os.WriteFile(innerDeny, rawDeny, 0o600))
	out, err = runPlugin(t, []string{adapter, checkAdapterName, "--inner-pin", innerDeny, "--inner-pin-sha256", fileSHA(t, innerDeny)}, adapterInput(t, nil))
	require.NoError(t, err)
	answer, err = cli.ParseCheckAnswer(out)
	require.NoError(t, err)
	assert.Equal(t, cli.DecisionRefuse, answer.Decision)

	var in cli.CheckInput
	require.NoError(t, json.Unmarshal(adapterInput(t, nil), &in))
	in.Action.PayloadDigest = "sha256:" + strings.Repeat("1", 64)
	bad, _ := json.Marshal(in)
	out, err = runPlugin(t, adapterCmd, bad)
	require.NoError(t, err)
	answer, err = cli.ParseCheckAnswer(out)
	require.NoError(t, err)
	assert.Equal(t, cli.DecisionRefuse, answer.Decision)
	assert.Equal(t, "payload_digest_mismatch", answer.Reasons[0].Code)
}

// The example plugin gates a real deal send through the contract.
func TestContractAllowlistPluginGatesASend(t *testing.T) {
	for name, c := range map[string]struct {
		args    []string
		allowed bool
	}{
		"allowed":     {[]string{"--allow", "deal.settle.sent.pay"}, true},
		"not allowed": {[]string{"--allow", "something-else"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			h := agreedBoth(t, offerTo)
			h.buyer.act(t)
			plugin := builtAllowlist(t)
			stub := homeStub(t, "check-allowlist", "true")
			copyFile(t, plugin, stub)
			trustRoots(t, filepath.Dir(stub))
			pinChecker(t, map[string]any{"command": append([]string{stub}, c.args...), "protocol": cli.CheckProtocol})
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
			dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
			var check string
			withSession(t, func(s *dealSession) {
				journal, err := s.v1DealJournal(t.Context(), h.dealID)
				require.NoError(t, err)
				check = checkDigest(t, journal)
			})
			_, err := invoke(t, "", sentArgs(h, check)...)
			if c.allowed {
				require.NoError(t, err)
				require.NotNil(t, sendRow(t, h.dealID, check))
				return
			}
			require.ErrorIs(t, err, cli.ErrRefused)
			noSideEffect(t, h, check)
		})
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	raw, err := os.ReadFile(from)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(to, raw, 0o700))
}

// failPublish makes the next publish of the named kind fail, once.
func failPublish(t *testing.T, kind string) {
	t.Helper()
	failed := false
	checkPublishHook = func(k string) error {
		if k == kind && !failed {
			failed = true
			return errors.New("injected: the log refused the capsule")
		}
		return nil
	}
	t.Cleanup(func() { checkPublishHook = nil })
}

// Nothing is sent unless the answer is sealed first.
func TestContractAnswerNotSealedMeansNothingSent(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	failPublish(t, "check-answer/v0")
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.Error(t, err)
	noSideEffect(t, h, check)
	assert.Empty(t, checkLogCapsules(t))
}

// After the send, a record that cannot be sealed is pending (exit 4), says how
// to recover it, and the payment is not sent again; the recovery itself is
// check_recovery_test.go's (evidencebook#1365).
func TestContractRecordNotSealedAfterTheSendIsPending(t *testing.T) {
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), checkerPrints("allow", passFinding), nil)
	failPublish(t, "check-action-record/v0")
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPending, out)
	require.NotNil(t, sendRow(t, h.dealID, check), "the payment was recorded as sent")
	require.Len(t, v1ActEvents(t, h.dealID), 1)
	assert.Equal(t, []string{"check-answer/v0"}, kinds(checkLogCapsules(t)))
	assert.Contains(t, out, "--finish-check-record", "the way to recover is printed")
	assert.Contains(t, out, "Run the same `deal settle --sent` command again")
	assert.NotContains(t, out, `"spec_version"`, "no request is left for the caller to keep")
	assert.Len(t, v1ActEvents(t, h.dealID), 1, "no second send")
}

// A checker that fails and echoes the record it was given on stderr, and a
// finding whose reason carries deal text, leave neither in the sealed log.
func TestContractSealedReasonsCarryNoCheckerWords(t *testing.T) {
	for name, later := range map[string]string{
		"stderr echo":    `echo "bad record: lamp-secret-text" >&2; exit 3`,
		"finding reason": checkerPrints("deny", `{"id":"weekly","check":"caps/1","verdict":"fail","reason":"lamp-secret-text over the limit"}`),
		"finding id":     checkerPrints("deny", `{"id":"lamp-secret-text over the limit","check":"caps/1","verdict":"fail","reason":"x"}`),
		"item ref id":    checkerPrints("deny", `{"id":"lamp-secret-text","check":"caps/1","verdict":"fail","reason":"x"}`),
	} {
		t.Run(name, func(t *testing.T) {
			h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), later, nil)
			_, err := invoke(t, "", sentArgs(h, check)...)
			require.ErrorIs(t, err, cli.ErrRefused)
			for _, c := range checkLogCapsules(t) {
				raw, _ := json.Marshal(c.Record)
				for _, a := range c.Record.Artifacts {
					raw = append(raw, a.Content...)
				}
				assert.NotContains(t, string(raw), "lamp-secret-text", c.Kind)
			}
		})
	}
}

// An approval written for another action is not spent by a replay on this
// one: the replay looks up this send's own digest, and a mismatch claims nothing.
func TestContractReplayDoesNotSpendAnotherActionsApproval(t *testing.T) {
	h, check, keys, answer := askHuman(t)
	good := humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow")
	_, err := invoke(t, "", sentArgs(h, check, "--approval", good)...)
	require.NoError(t, err)
	before := len(kinds(checkLogCapsules(t)))
	other := humanAnswer(t, keys.person, map[string]any{"action_digest": strings.Repeat("ab", 32)}, answer.ID, "allow")
	_, err = invoke(t, "", sentArgs(h, check, "--approval", other)...)
	require.Error(t, err)
	assert.NotErrorIs(t, err, cli.ErrApprovalSpent)
	assert.Len(t, kinds(checkLogCapsules(t)), before, "no claim and no record for another action's approval")
}

// A second hold of the same action has its own answer: after the send went out
// on the first approval, the second approval is not claimed by a replay.
func TestContractReplayLeavesALaterHoldsApprovalUnclaimed(t *testing.T) {
	h, check, keys, first := askHuman(t)
	// Hold the same action again, before the first is approved.
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPaused)
	var second loggedCapsule
	for _, c := range checkLogCapsules(t) {
		if c.Kind == "check-answer/v0" && c.ID != first.ID {
			second = c
		}
	}
	require.NotEmpty(t, second.ID)
	_, err = invoke(t, "", sentArgs(h, check, "--approval", humanAnswer(t, keys.person, first.Payload, first.ID, "allow"))...)
	require.NoError(t, err)
	before := kinds(checkLogCapsules(t))
	_, err = invoke(t, "", sentArgs(h, check, "--approval", humanAnswer(t, keys.person, second.Payload, second.ID, "allow"))...)
	require.Error(t, err)
	assert.NotErrorIs(t, err, cli.ErrApprovalSpent)
	assert.Equal(t, before, kinds(checkLogCapsules(t)), "the second answer was not claimed")
}
