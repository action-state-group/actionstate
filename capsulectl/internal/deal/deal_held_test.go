package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func heldList(t *testing.T) []any {
	t.Helper()
	return runJSON(t, "deal", "held")["held"].([]any)
}

// The holder lists a held request, declines it with a signed policy_declined
// refusal, and it leaves the list; declining again rewrites the refusal and
// records nothing more (#178).
func TestDealHeldListAndDecline(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, crossPartyBuyerOpen))["deal_id"].(string)
	assert.Empty(t, heldList(t))
	request := writeJSONFile(t, "req.json", map[string]any{"subject": map[string]any{"kind": "correlation", "value": id},
		"coverage": map[string]any{"min_freshness": map[string]any{"size": 1}}, "derivation": "outcome/1"})
	scratch := t.TempDir()
	reply := filepath.Join(scratch, "response.json")
	held := runJSON(t, "deal", "respond", "--request", request, "--requester", "x", "--output", reply)
	digest := held["request_digest"].(string)

	list := heldList(t)
	require.Len(t, list, 1)
	item := list[0].(map[string]any)
	assert.Equal(t, digest, item["request_digest"])
	assert.Equal(t, "x", item["requester"])
	assert.Equal(t, "outcome/1", item["derivation"])
	assert.Equal(t, id, item["receipt_id"])
	assert.Equal(t, "held, can be declined", item["state"])

	out := filepath.Join(scratch, "refusal.json")
	got := runJSON(t, "deal", "decline", "--request-digest", digest, "--output", out)
	assert.Equal(t, "refusal", got["outcome"])
	assert.Equal(t, "policy_declined", got["reason"])
	assert.NotEmpty(t, got["record_id"])
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	var resp struct {
		Refusal struct {
			RequestDigest string `json:"request_digest"`
			Reason        string `json:"reason"`
			Sig           string `json:"sig"`
		} `json:"refusal"`
	}
	require.NoError(t, json.Unmarshal(raw, &resp))
	assert.Equal(t, digest, resp.Refusal.RequestDigest)
	assert.Equal(t, "policy_declined", resp.Refusal.Reason)
	assert.NotEmpty(t, resp.Refusal.Sig)
	assert.Empty(t, heldList(t), "a declined request is no longer pending")

	again := runJSON(t, "deal", "decline", "--request-digest", digest, "--output", filepath.Join(scratch, "refusal2.json"))
	assert.Empty(t, again["record_id"], "declining twice records nothing more")
	retry := filepath.Join(scratch, "retry.json")
	asked := runJSON(t, "deal", "respond", "--request", request, "--requester", "x", "--output", retry)
	assert.Equal(t, "refusal", asked["outcome"], "asking again after a decline is a retry")
	assert.Empty(t, asked["record_id"])
	assert.Equal(t, readBytes(t, out), readBytes(t, retry), "the stored refusal, byte for byte")
	assert.Empty(t, heldList(t))
}

func TestDealDeclineInteropShapeAndErrors(t *testing.T) {
	dealFixture(t)
	scratch := t.TempDir()
	interop := writeFile(t, "interop.json", []byte(`{"subject":{"full_history":null},"coverage":{"min_freshness":1},"derivation":"outcome/1","profile":"evidence-interop/0"}`))
	digest := runJSON(t, "deal", "respond", "--request", interop, "--requester", "x", "--output", filepath.Join(scratch, "r.json"))["request_digest"].(string)
	out := filepath.Join(scratch, "refusal.json")
	assert.Equal(t, "policy_declined", runJSON(t, "deal", "decline", "--request-digest", digest, "--output", out)["reason"])
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "policy_declined")
	assert.Contains(t, string(raw), digest)
	// The refusal conforms to the profile and verifies for the request, even
	// when the clock has a fraction of a second.
	old := cli.Clock
	cli.Clock = func() time.Time { return time.Date(2026, 9, 27, 18, 0, 0, 123456789, time.UTC) }
	t.Cleanup(func() { cli.Clock = old })
	frac := filepath.Join(scratch, "frac.json")
	other := writeFile(t, "other.json", []byte(`{"subject":{"full_history":null},"coverage":{"min_freshness":1},"derivation":"outcome/2","profile":"evidence-interop/0"}`))
	d2 := runJSON(t, "deal", "respond", "--request", other, "--requester", "x", "--output", filepath.Join(scratch, "r2.json"))["request_digest"].(string)
	runJSON(t, "deal", "decline", "--request-digest", d2, "--output", frac)
	fracRaw, err := os.ReadFile(frac)
	require.NoError(t, err)
	reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: fracRaw, MediaType: evidencerequest.MediaTypeJSON})
	require.NoError(t, err)
	require.NotNil(t, reply.Refusal)
	assert.NoError(t, reply.Refusal.VerifyFor(reply.Refusal.KeyID, d2))

	require.Error(t, dealRunErr(t, "respond", "--request", interop, "--requester", "x\xff", "--output", filepath.Join(scratch, "bad.json")), "a requester a record would alter")
	require.Error(t, dealRunErr(t, "decline", "--request-digest", "0000", "--output", out), "not a held request")
	require.Error(t, dealRunErr(t, "decline", "--output", out), "digest required")
	require.Error(t, dealRunErr(t, "decline", "--request-digest", digest), "output required")
}

// A refusal that cannot be written (the path exists) is reported with the
// signed response inline, the decision is on record, and a retry elsewhere
// records nothing twice.
func TestDealDeclineWriteFailureKeepsTheDecision(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, crossPartyBuyerOpen))["deal_id"].(string)
	request := writeJSONFile(t, "req.json", map[string]any{"subject": map[string]any{"kind": "correlation", "value": id},
		"coverage": map[string]any{"min_freshness": map[string]any{"size": 1}}, "derivation": "outcome/1"})
	scratch := t.TempDir()
	digest := runJSON(t, "deal", "respond", "--request", request, "--requester", "x", "--output", filepath.Join(scratch, "r.json"))["request_digest"].(string)
	taken := writeFile(t, "taken.json", []byte("keep"))
	outText, err := dealInvoke(t, "", "--profile", "deal", "deal", "decline", "--request-digest", digest, "--output", taken)
	require.Error(t, err)
	assert.Contains(t, outText, "policy_declined")
	assert.Contains(t, outText, `"response"`, "the signed refusal is returned inline")
	kept, _ := os.ReadFile(taken)
	assert.Equal(t, "keep", string(kept), "the existing file is untouched")
	assert.Empty(t, heldList(t), "the decision is on record")
	movingClock(t)
	again := runJSON(t, "deal", "decline", "--request-digest", digest, "--output", filepath.Join(scratch, "retry.json"))
	assert.Empty(t, again["record_id"])
	runJSON(t, "deal", "respond", "--request", request, "--requester", "x", "--output", filepath.Join(scratch, "asked.json"))
	assert.Equal(t, readBytes(t, filepath.Join(scratch, "retry.json")), readBytes(t, filepath.Join(scratch, "asked.json")))
	var first struct {
		Response json.RawMessage `json:"response"`
	}
	require.NoError(t, json.Unmarshal([]byte(outText[:strings.LastIndex(outText, "}")+1]), &first))
	assert.JSONEq(t, string(first.Response), string(readBytes(t, filepath.Join(scratch, "retry.json"))), "the refusal that could not be written is the one a retry writes")
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	rows, err := s.exchangeRows(t.Context(), `kind=?`, dealExchangeAnswered)
	require.NoError(t, err)
	assert.Len(t, rows, 1, "one decision however often it is written")
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return raw
}

// movingClock makes every reading of the clock later than the one before, so
// that a refusal signed again could not be mistaken for the stored one.
func movingClock(t *testing.T) {
	t.Helper()
	old, now := cli.Clock, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	cli.Clock = func() time.Time { now = now.Add(time.Minute); return now }
	t.Cleanup(func() { cli.Clock = old })
}

// heldBy is who `deal held` lists as holding digest, in the order listed.
func heldBy(t *testing.T, digest string) (requesters []string) {
	t.Helper()
	for _, item := range heldList(t) {
		if m := item.(map[string]any); m["request_digest"] == digest {
			requesters = append(requesters, m["requester"].(string))
		}
	}
	return requesters
}

// Two requesters sending identical bytes are two requests (#1699), in the deal
// shape and in evidence-interop's.
func TestDealHeldIsPerRequester(t *testing.T) {
	for _, shape := range []string{"deal", "interop"} {
		t.Run(shape, func(t *testing.T) {
			dealFixture(t)
			scratch := t.TempDir()
			var request string
			if shape == "deal" {
				id := dealRun(t, "open", "--input", writeJSON(t, crossPartyBuyerOpen))["deal_id"].(string)
				request = writeJSONFile(t, "req.json", map[string]any{"subject": map[string]any{"kind": "correlation", "value": id},
					"coverage": map[string]any{"min_freshness": map[string]any{"size": 1}}, "derivation": "outcome/1"})
			} else {
				request = writeFile(t, "interop.json", []byte(`{"subject":{"full_history":null},"coverage":{"min_freshness":1},"derivation":"outcome/1","profile":"evidence-interop/0"}`))
			}
			movingClock(t)
			ask := func(requester, name string) map[string]any {
				return runJSON(t, "deal", "respond", "--request", request, "--requester", requester, "--output", filepath.Join(scratch, name))
			}
			decline := func(requester, name string) map[string]any {
				return runJSON(t, "deal", "decline", "--request-digest", cli.BytesDigest(readBytes(t, request)), "--requester", requester, "--output", filepath.Join(scratch, name))
			}
			digest := ask("a", "a.held")["request_digest"].(string)
			assert.Equal(t, "held", ask("b", "b.held")["outcome"])
			assert.Equal(t, []string{"a", "b"}, heldBy(t, digest))

			err := dealRunErr(t, "decline", "--request-digest", digest, "--output", filepath.Join(scratch, "none.json"))
			require.Error(t, err, "two hold these bytes")
			assert.Contains(t, err.Error(), "a, b")
			assert.Contains(t, err.Error(), "--requester KEY")
			assert.NoFileExists(t, filepath.Join(scratch, "none.json"))
			require.Error(t, dealRunErr(t, "decline", "--request-digest", digest, "--requester", "nobody", "--output", filepath.Join(scratch, "none.json")))

			assert.NotEmpty(t, decline("a", "a.refusal")["record_id"])
			assert.Equal(t, []string{"b"}, heldBy(t, digest), "b stays pending")
			assert.Equal(t, "held", ask("b", "b.again")["outcome"])

			assert.Empty(t, decline("a", "a.repeat")["record_id"])
			assert.Equal(t, readBytes(t, filepath.Join(scratch, "a.refusal")), readBytes(t, filepath.Join(scratch, "a.repeat")))
			assert.Equal(t, "refusal", ask("a", "a.retry")["outcome"])
			assert.Equal(t, readBytes(t, filepath.Join(scratch, "a.refusal")), readBytes(t, filepath.Join(scratch, "a.retry")))
			assert.Equal(t, []string{"b"}, heldBy(t, digest), "a repeat decides nothing of b's")

			require.Error(t, dealRunErr(t, "decline", "--request-digest", digest, "--output", filepath.Join(scratch, "none.json")),
				"one pending, but two have held: the requester is still named")

			// A third requester asking bytes others hold or had decided gets
			// their own hold.
			assert.Equal(t, "held", ask("c", "c.held")["outcome"])
			assert.Equal(t, []string{"b", "c"}, heldBy(t, digest))
			assert.NotEmpty(t, decline("b", "b.refusal")["record_id"])
			assert.NotEqual(t, readBytes(t, filepath.Join(scratch, "a.refusal")), readBytes(t, filepath.Join(scratch, "b.refusal")))
			assert.Equal(t, []string{"c"}, heldBy(t, digest))
		})
	}
}

// A policy refusal can complete a hold too: it is kept, and a later ask is
// given it again rather than a second answer.
func TestDealHeldCompletedByPolicyRefusalIsKept(t *testing.T) {
	id := closedUnderPack(t, packID, "")
	scratch := t.TempDir()
	request := writeJSONFile(t, "req.json", map[string]any{"subject": map[string]any{"kind": "correlation", "value": id},
		"coverage": map[string]any{"min_freshness": map[string]any{"size": 1}}, "derivation": "outcome/1"})
	movingClock(t)
	ask := func(requester, name string) map[string]any {
		return runJSON(t, "deal", "respond", "--request", request, "--requester", requester, "--output", filepath.Join(scratch, name))
	}
	require.Equal(t, "held", ask("a", "a.held")["outcome"])
	sealOutcomeNote(t, id, "dispute_lost")
	first := ask("a", "a.first")
	require.Equal(t, "policy_declined", first["reason"])
	assert.NotEmpty(t, first["record_id"])
	again := ask("a", "a.second")
	assert.Empty(t, again["record_id"])
	assert.Equal(t, readBytes(t, filepath.Join(scratch, "a.first")), readBytes(t, filepath.Join(scratch, "a.second")))
	assert.Empty(t, heldList(t))
	other := ask("b", "b.first")
	assert.Equal(t, "policy_declined", other["reason"])
	assert.NotEmpty(t, other["record_id"], "another requester gets their own answer")
}

// A decision recorded before the refusal was kept is signed again, and an
// answer given before the deal was here completes no later hold.
func TestDealHeldOlderRecords(t *testing.T) {
	dealFixture(t)
	scratch := t.TempDir()
	const id = "deal-0000000000001699"
	request := writeJSONFile(t, "req.json", map[string]any{"subject": map[string]any{"kind": "correlation", "value": id},
		"coverage": map[string]any{"min_freshness": map[string]any{"size": 1}}, "derivation": "outcome/1"})
	ask := func(name string) map[string]any {
		return runJSON(t, "deal", "respond", "--request", request, "--requester", "a", "--output", filepath.Join(scratch, name))
	}
	require.Equal(t, "no_such_subject", ask("early")["reason"])
	dealRun(t, "open", "--deal-id", id, "--input", writeJSON(t, crossPartyBuyerOpen))
	digest := ask("held")["request_digest"].(string)
	require.Equal(t, []string{"a"}, heldBy(t, digest))

	withSession(t, func(s *dealSession) {
		_, err := s.recordExchange(t.Context(), id, dealExchangeAnswered, "", map[string]interface{}{"request_digest": digest, "requester": "a", "outcome": "refusal", "reason": "policy_declined"})
		require.NoError(t, err)
	})
	assert.Empty(t, heldList(t))
	got := runJSON(t, "deal", "decline", "--request-digest", digest, "--output", filepath.Join(scratch, "old.json"))
	assert.Equal(t, "policy_declined", got["reason"])
	assert.Empty(t, got["record_id"])
	assert.Contains(t, string(readBytes(t, filepath.Join(scratch, "old.json"))), digest)
}

// Only a recorded refusal is written again as one: a hold completed by any
// other answer is neither declined nor refused on a retry.
func TestDealHeldAnsweredIsNeverRefused(t *testing.T) {
	dealFixture(t)
	scratch := t.TempDir()
	request := writeFile(t, "interop.json", []byte(`{"subject":{"full_history":null},"coverage":{"min_freshness":1},"derivation":"outcome/1","profile":"evidence-interop/0"}`))
	out := filepath.Join(scratch, "out.json")
	digest := runJSON(t, "deal", "respond", "--request", request, "--requester", "a", "--output", filepath.Join(scratch, "held.json"))["request_digest"].(string)
	withSession(t, func(s *dealSession) {
		_, err := s.recordExchange(t.Context(), "", dealExchangeAnswered, "", map[string]interface{}{"request_digest": digest, "requester": "a", "outcome": "artifact"})
		require.NoError(t, err)
	})
	require.ErrorContains(t, dealRunErr(t, "decline", "--request-digest", digest, "--output", out), "from requester a was answered, not declined")
	require.ErrorContains(t, dealRunErr(t, "respond", "--request", request, "--requester", "a", "--output", out), "from requester a was answered, not declined")
	assert.NoFileExists(t, out)
}

// A backquoted phrase in a usage string becomes the flag's value placeholder,
// so the request digest's line names no other command that way.
func TestDealDeclineHelpPlaceholder(t *testing.T) {
	help, err := invoke(t, "", "--profile", "deal", "deal", "decline", "--help")
	require.NoError(t, err, help)
	assert.Regexp(t, `--request-digest string +The held request's digest, as deal held lists it`, help)
}
