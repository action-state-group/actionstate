package book

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// evidenceExchange is one requester (a) and one responder (b) with a book of
// one exchange, and helpers for the evidence-request round trip.
type evidenceExchange struct {
	t     *testing.T
	dir   string
	b     cli.Profile
	bKeys bookKeys
}

func newEvidenceExchange(t *testing.T) *evidenceExchange {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	set := bookClock(t, day0)
	a, _ := bookProfile(t, "a")
	initBook(t, a)
	b, bKeys := bookProfile(t, "b")
	appendHalves(t, b, half{"x1", "r1", "p1"})
	set(day1)
	return &evidenceExchange{t: t, dir: t.TempDir(), b: b, bKeys: bKeys}
}

func (x *evidenceExchange) ask(name, body string) cli.EvidenceRequestResult {
	path := filepath.Join(x.dir, name+".json")
	require.NoError(x.t, os.WriteFile(path, []byte(body), 0o600))
	out, err := invoke(x.t, "", "request", "--profile", "a", "--request", path, "--responder", "b", "--output", filepath.Join(x.dir, name+".sent"))
	require.NoError(x.t, err, out)
	var r cli.EvidenceRequestResult
	require.NoError(x.t, json.Unmarshal([]byte(out), &r))
	return r
}

func (x *evidenceExchange) respond(name string) evidencebook.Reply {
	return x.respondAs(name, name)
}

// respondAs answers the request sent as name, writing the reply as out.
func (x *evidenceExchange) respondAs(name, out string) evidencebook.Reply {
	_, err := invoke(x.t, "", "respond", "--profile", "b", "--request", filepath.Join(x.dir, name+".sent"), "--requester", "a", "--output", filepath.Join(x.dir, out+".response"))
	require.NoError(x.t, err)
	raw, err := os.ReadFile(filepath.Join(x.dir, out+".response"))
	require.NoError(x.t, err)
	reply, err := evidencebook.ParseReply(evidencebook.Message{Octets: raw, MediaType: evidencebook.MediaTypeJSON})
	require.NoError(x.t, err)
	return reply
}

// The witness standing `book request --response` prints (evidencebook#209):
// "witnessed" only when a receipt the reply carries (witness_receipts), from a
// witness in --witness-directory, covers the answer's anchor checkpoint;
// "unwitnessed" for a chain that verifies only against its holder's own
// signatures. A receipt that does not verify counts for nothing.
func TestBookResponsePrintsWitnessStanding(t *testing.T) {
	witnessKey := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{77}, ed25519.SeedSize))
	holderKey := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{78}, ed25519.SeedSize))
	listed := []map[string]interface{}{{"name": "test witness", "endpoint": testWitnessURL, "binding": "cll",
		"key_ids": []string{hex.EncodeToString(witnessKey.Public().(ed25519.PublicKey))}}}
	for name, tc := range map[string]struct {
		key       ed25519.PrivateKey // the receipt's signer; nil carries none
		directory []map[string]interface{}
		want      string
	}{
		"no receipt, no directory":      {nil, nil, evidencebook.Unwitnessed},
		"no receipt":                    {nil, listed, evidencebook.Unwitnessed},
		"receipt, no directory":         {witnessKey, nil, evidencebook.Unwitnessed},
		"receipt from a listed witness": {witnessKey, listed, evidencebook.Witnessed},
		"receipt forged under its name": {holderKey, listed, evidencebook.Unwitnessed},
	} {
		t.Run(name, func(t *testing.T) {
			x := newEvidenceExchange(t)
			sent := x.ask("history", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":1}}`)
			reply := x.respond("history")
			path := filepath.Join(x.dir, "history.response")
			if tc.key != nil {
				carryReceipt(t, path, reply, tc.key)
			}
			args := []string{"request", "--profile", "a", "--for", sent.RecordID, "--response", path,
				"--responder-key", hex.EncodeToString(x.bKeys.record), "--responder-checkpoint-key", hex.EncodeToString(x.bKeys.checkpoint)}
			if tc.directory != nil {
				args = append(args, "--witness-directory", writeDirectory(t, tc.directory...))
			}
			out, err := invoke(t, "", args...)
			require.NoError(t, err, out)
			var got struct {
				Outcome, Witness string
			}
			require.NoError(t, json.Unmarshal([]byte(out), &got), out)
			assert.Equal(t, evidencebook.OutcomeArtifact, got.Outcome)
			assert.Equal(t, tc.want, got.Witness)
		})
	}
}

// A refusal has no witness standing, and a directory that cannot be read
// records nothing, so the genuine answer still records after it.
func TestBookResponseWitnessEdges(t *testing.T) {
	x := newEvidenceExchange(t)
	sent := x.ask("history", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":1}}`)
	x.respond("history")
	path := filepath.Join(x.dir, "history.response")
	keys := []string{"--responder-key", hex.EncodeToString(x.bKeys.record), "--responder-checkpoint-key", hex.EncodeToString(x.bKeys.checkpoint)}
	base := append([]string{"request", "--profile", "a", "--for", sent.RecordID, "--response", path}, keys...)

	_, err := invoke(t, "", append(base, "--witness-directory", filepath.Join(t.TempDir(), "no-such-witnesses.json"))...)
	assert.ErrorIs(t, err, cli.ErrInput)
	bad := filepath.Join(t.TempDir(), "bad.json")
	require.NoError(t, os.WriteFile(bad, []byte("{"), 0o600))
	_, err = invoke(t, "", append(base, "--witness-directory", bad)...)
	assert.ErrorIs(t, err, cli.ErrInput)
	out, err := invoke(t, "", base...)
	require.NoError(t, err, out, "the answer still records after the refused directories")
	assert.Contains(t, out, `"witness":"unwitnessed"`)

	// Without --requester a protected subject is refused: the refusal records
	// with no witness member.
	refused := x.ask("records", `{"subject":{"full_history":null},"coverage":{"min_freshness":1}}`)
	_, err = invoke(t, "", "respond", "--profile", "b", "--request", filepath.Join(x.dir, "records.sent"), "--output", filepath.Join(x.dir, "records.response"))
	require.NoError(t, err)
	out, err = invoke(t, "", append([]string{"request", "--profile", "a", "--for", refused.RecordID, "--response", filepath.Join(x.dir, "records.response")}, keys...)...)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"outcome":"`+evidencebook.OutcomeRefusal+`"`)
	assert.NotContains(t, out, `"witness"`)

	_, err = invoke(t, "", "request", "--profile", "a", "--for", sent.RecordID, "--absent-until", day1.Format(time.RFC3339), "--witness-directory", writeDirectory(t))
	assert.ErrorIs(t, err, cli.ErrInput, "--witness-directory goes with --response only")
}

// A fixed pin: the same pinned request, answered before and after the log
// grows by unrelated records and a newer checkpoint, gets the same artifact
// bytes: the pin is the anchor, never the latest checkpoint.
func TestFixedPinArtifactSurvivesLogGrowth(t *testing.T) {
	x := newEvidenceExchange(t)
	x.ask("first", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":1}}`)
	first := x.respond("first")
	require.NotNil(t, first.Envelope)
	anchor := first.Envelope.Anchor.Digest
	x.ask("pinned", `{"subject":{"checkpoints":null},"coverage":{"expected_pin":"`+anchor+`"}}`)
	before := x.respond("pinned").Envelope
	require.NotNil(t, before)

	appendHalves(t, x.b, half{"x2", "r2", "p2"}, half{"x3", "r3", "p3"})
	x.ask("grow", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":`+strconv.FormatUint(bookSize(t, x.b), 10)+`}}`)
	grown := x.respond("grow").Envelope
	require.NotNil(t, grown)
	require.NotEqual(t, anchor, grown.Anchor.Digest, "the log grew and a newer checkpoint was issued")

	after := x.respondAs("pinned", "pinned-again").Envelope
	require.NotNil(t, after)
	require.Equal(t, before.Anchor.Digest, after.Anchor.Digest)
	require.Equal(t, string(before.Artifact), string(after.Artifact), "a fixed pin's artifact does not change as the log grows")
}

// A checkpoint_range request (Evidence Request -03 §8.1.3), which the request
// parser accepts since agent-action-capsule go v0.24.0, is answered
// with the checkpoints at those positions and a consistency proof to the
// anchor, never the whole chain.
func TestRespondAnswersACheckpointRangeRequest(t *testing.T) {
	x := newEvidenceExchange(t)
	x.ask("cut", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":1}}`)
	require.NotNil(t, x.respond("cut").Envelope)
	appendHalves(t, x.b, half{"x2", "r2", "p2"}, half{"x3", "r3", "p3"})
	x.ask("grow", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":`+strconv.FormatUint(bookSize(t, x.b), 10)+`}}`)
	require.NotNil(t, x.respond("grow").Envelope)

	x.ask("ranged", `{"subject":{"checkpoint_range":[0,0]},"coverage":{"min_freshness":1}}`)
	env := x.respond("ranged").Envelope
	require.NotNil(t, env)
	var artifact map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(env.Artifact, &artifact))
	var history []json.RawMessage
	require.NoError(t, json.Unmarshal(artifact["history"], &history))
	assert.Len(t, history, 1, "positions 0 through 0: one checkpoint, not the chain")
	assert.Contains(t, artifact, "consistency_to_anchor")
	assert.NotContains(t, artifact, "checkpoints")
}

// Without --requester the request's sender is unauthenticated: a protected
// subject is refused policy_declined and nothing is recorded, while the
// public checkpoints subject is still answered.
func TestRespondWithoutRequesterAnswersOnlyPublicSubjects(t *testing.T) {
	x := newEvidenceExchange(t)
	unauthenticated := func(name string) cli.EvidenceRespondResult {
		out, _, err := invokeSplit(t, "respond", "--profile", "b", "--request", filepath.Join(x.dir, name+".sent"), "--output", filepath.Join(x.dir, name+".response"))
		require.NoError(t, err, out)
		var r cli.EvidenceRespondResult
		require.NoError(t, json.Unmarshal([]byte(out), &r))
		return r
	}
	sent := x.ask("history", `{"subject":{"full_history":null},"coverage":{"min_freshness":1}}`)
	size := bookSize(t, x.b)
	got := unauthenticated("history")
	assert.Equal(t, evidencebook.OutcomeRefusal, got.Outcome)
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, got.Reason)
	assert.Equal(t, sent.RequestDigest, got.RequestDigest)
	assert.Empty(t, got.RecordID, "unauthenticated traffic is not recorded")
	assert.Equal(t, size, bookSize(t, x.b))

	// An unauthenticated request never makes the book checkpoint: it is
	// answered from a checkpoint an authenticated answer already cut.
	x.ask("cut", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":1}}`)
	x.respond("cut")
	x.ask("checkpoints", `{"subject":{"checkpoints":null},"coverage":{"min_freshness":1}}`)
	size = bookSize(t, x.b)
	got = unauthenticated("checkpoints")
	assert.Equal(t, evidencebook.OutcomeArtifact, got.Outcome, got.Reason)
	assert.Empty(t, got.RecordID)
	assert.Equal(t, size, bookSize(t, x.b))
}

// request --request reads the request map's wire shape; a subject that is
// not one form, or a coverage value of the wrong type, is an input error,
// and values are checked by the book.
func TestBookRequestInput(t *testing.T) {
	digest := hex.EncodeToString(make([]byte, 32))
	size := uint64(3)
	for name, tc := range map[string]struct {
		body string
		want evidencebook.EvidenceRequest
	}{
		"full history": {`{"subject":{"full_history":null},"coverage":{"min_freshness":3}}`,
			evidencebook.EvidenceRequest{Subject: evidencebook.Subject{Kind: evidencebook.SubjectFullHistory}, Coverage: evidencebook.Coverage{MinFreshness: &evidencebook.Freshness{Size: &size}}}},
		"record, pinned": {`{"subject":{"record":"` + digest + `"},"coverage":{"expected_pin":"` + digest + `"},"nonce":"n","route":"r"}`,
			evidencebook.EvidenceRequest{Subject: evidencebook.Subject{Kind: evidencebook.SubjectRecord, Digest: digest}, Coverage: evidencebook.Coverage{ExpectedPin: digest}, Nonce: "n", Route: "r"}},
		"range, by time": {`{"subject":{"range":[0,2]},"coverage":{"min_freshness":"2026-09-25T00:00:00Z"},"derivation":"history_card/1"}`,
			evidencebook.EvidenceRequest{Subject: evidencebook.Subject{Kind: evidencebook.SubjectRange, Range: [2]uint64{0, 2}}, Coverage: evidencebook.Coverage{MinFreshness: &evidencebook.Freshness{Time: "2026-09-25T00:00:00Z"}}, Derivation: "history_card/1"}},
		"checkpoint_range": {`{"subject":{"checkpoint_range":[1,2]},"coverage":{"min_freshness":3}}`,
			evidencebook.EvidenceRequest{Subject: evidencebook.Subject{Kind: evidencebook.SubjectCheckpointRange, Range: [2]uint64{1, 2}}, Coverage: evidencebook.Coverage{MinFreshness: &evidencebook.Freshness{Size: &size}}}},
		"correlation": {`{"subject":{"correlation":"deal-1"},"coverage":{"min_freshness":3},"profile":"evidence-interop/3"}`,
			evidencebook.EvidenceRequest{Subject: evidencebook.Subject{Kind: evidencebook.SubjectCorrelation, Correlation: "deal-1"}, Coverage: evidencebook.Coverage{MinFreshness: &evidencebook.Freshness{Size: &size}}, Profile: evidencebook.ProfileID}},
	} {
		got, err := parseBookRequest("--request", []byte(tc.body))
		require.NoError(t, err, name)
		assert.Equal(t, tc.want, got, name)
	}
	for name, body := range map[string]string{
		"old shape":                       `{"subject":{"kind":"full_history"},"coverage":{"min_freshness":{"size":1}}}`,
		"two forms":                       `{"subject":{"full_history":null,"checkpoints":null},"coverage":{"min_freshness":1}}`,
		"no subject":                      `{"coverage":{"min_freshness":1}}`,
		"unknown form":                    `{"subject":{"everything":null},"coverage":{"min_freshness":1}}`,
		"content on history":              `{"subject":{"full_history":"x"},"coverage":{"min_freshness":1}}`,
		"range not a pair":                `{"subject":{"range":[1]},"coverage":{"min_freshness":1}}`,
		"checkpoint_range not a pair":     `{"subject":{"checkpoint_range":[1,2,3]},"coverage":{"min_freshness":1}}`,
		"checkpoint_range null positions": `{"subject":{"checkpoint_range":[null,null]},"coverage":{"min_freshness":1}}`,
		"range null position":             `{"subject":{"range":[0,null]},"coverage":{"min_freshness":1}}`,
		"null floor":                      `{"subject":{"full_history":null},"coverage":{"min_freshness":null}}`,
		"negative floor":                  `{"subject":{"full_history":null},"coverage":{"min_freshness":-1}}`,
		"unknown member":                  `{"subject":{"full_history":null},"coverage":{"min_freshness":1},"extra":1}`,
	} {
		_, err := parseBookRequest("--request", []byte(body))
		assert.ErrorIs(t, err, cli.ErrInput, name)
	}

	// A value the wire shape admits but the profile does not is refused by
	// the book, before anything is recorded.
	x := newEvidenceExchange(t)
	path := writeJSON(t, `{"subject":{"record":"not a digest"},"coverage":{"min_freshness":1}}`)
	_, err := invoke(t, "", "request", "--profile", "a", "--request", path, "--responder", "b", "--output", filepath.Join(x.dir, "bad.sent"))
	assert.ErrorIs(t, err, evidencebook.ErrInvalid)
}

// sentElsewhere is the request the capsules plugin sealed in live-16 07-ask
// (testdata/live16-ask), as it was sent and as it reads under the current
// profile, in JCS.
func sentElsewhere(t *testing.T, name string) (sent, current []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "live16-ask", name+".json"))
	require.NoError(t, err)
	var fixture struct {
		Request json.RawMessage `json:"request"`
	}
	require.NoError(t, json.Unmarshal(raw, &fixture))
	value, err := evidencerequest.DecodeJSON(fixture.Request)
	require.NoError(t, err)
	members, ok := value.(map[string]any)
	require.True(t, ok)
	members["profile"] = evidencerequest.ProfileID
	current, err = evidencerequest.EncodeJCS(members)
	require.NoError(t, err)
	return fixture.Request, current
}

// TestBookRequestSent is evidencebook#245: the capsules plugin's sealed
// requests carry members `--request` does not define (audience, requester_id,
// requester_auth), so they are refused without --sent. With it each is
// recorded as sent, and the answer to it verifies as an artifact. One sent
// under an earlier profile is no new request of this book's.
func TestBookRequestSent(t *testing.T) {
	x := newEvidenceExchange(t)
	const key = "1dd25d9938ba4841f5e127e39e8dcc71df82b2072d9186ece75e431063ab26d9"
	for _, name := range []string{"checkpoints", "history_card", "exchange"} {
		older, jcs := sentElsewhere(t, name)
		output := filepath.Join(x.dir, name+".sent")
		_, err := invoke(t, "", "request", "--profile", "a", "--request", writeJSON(t, string(older)), "--sent", "--responder", "b", "--output", output)
		assert.ErrorIs(t, err, cli.ErrInput, name)
		assert.ErrorContains(t, err, "asks under evidence-interop/", name)

		// Indented: what is recorded and written to transmit is its JCS.
		var indented bytes.Buffer
		require.NoError(t, json.Indent(&indented, jcs, "", "  "))
		request := writeJSON(t, indented.String())
		_, err = invoke(t, "", "request", "--profile", "a", "--request", request, "--responder", "b", "--output", output)
		assert.ErrorIs(t, err, cli.ErrInput, name)

		out, err := invoke(t, "", "request", "--profile", "a", "--request", request, "--sent", "--responder", "b", "--output", output)
		require.NoError(t, err, out)
		var asked cli.EvidenceRequestResult
		require.NoError(t, json.Unmarshal([]byte(out), &asked))
		sum := sha256.Sum256(jcs)
		assert.Equal(t, hex.EncodeToString(sum[:]), asked.RequestDigest, name)
		written, err := os.ReadFile(output)
		require.NoError(t, err)
		assert.Equal(t, string(jcs), string(written), name)
		assert.Contains(t, string(written), `"audience":`, name)
		if name != "checkpoints" {
			continue // the other two name a record and a card book b does not hold
		}

		x.respond(name)
		out, err = invoke(t, "", "request", "--profile", "a", "--for", asked.RecordID, "--response", filepath.Join(x.dir, name+".response"),
			"--responder-key", hex.EncodeToString(x.bKeys.record), "--responder-checkpoint-key", hex.EncodeToString(x.bKeys.checkpoint))
		require.NoError(t, err, out)
		var answered bookResponseResult
		require.NoError(t, json.Unmarshal([]byte(out), &answered))
		assert.Equal(t, evidencebook.OutcomeArtifact, answered.Outcome, name)
	}

	// --sent records a request on this book's own log, never on a remote
	// profile, where the deprecated alias would ask another party's book.
	remote := cli.Profile{Name: "remote", Type: cli.RemoteProfileType, LogID: "remote"}
	remote.Connection.URL = "http://127.0.0.1:1"
	require.NoError(t, cli.SaveProfile(remote, false))
	_, err := invoke(t, "", "request", "--profile", "remote", "--request", writeJSON(t, `{"subject":{"checkpoints":null},"coverage":{"min_freshness":1}}`), "--sent", "--responder", "b", "--output", filepath.Join(x.dir, "remote.sent"))
	require.ErrorIs(t, err, cli.ErrInput, "--sent on a remote profile")
	assert.Contains(t, err.Error(), "--sent", "--sent on a remote profile is refused for --sent, not for another reason")

	// --sent records nothing but a request, and only a well-formed one.
	_, err = invoke(t, "", "request", "--profile", "a", "--sent", "--for", "x", "--response", writeJSON(t, `{}`), "--responder-key", key, "--responder-checkpoint-key", key)
	assert.ErrorIs(t, err, cli.ErrInput, "--sent without --request")
	for name, tc := range map[string]struct {
		body string
		want error
	}{
		"not JSON":        {`{"subject":`, cli.ErrInput},
		"no subject":      {`{"coverage":{"min_freshness":1},"audience":"a"}`, evidencebook.ErrInvalid},
		"unknown profile": {`{"subject":{"checkpoints":null},"coverage":{"min_freshness":1},"profile":"evidence-interop/9"}`, evidencebook.ErrInvalid},
	} {
		_, err := invoke(t, "", "request", "--profile", "a", "--request", writeJSON(t, tc.body), "--sent", "--responder", "b", "--output", filepath.Join(x.dir, "bad.sent"))
		assert.ErrorIs(t, err, tc.want, name)
	}
}

// An answer to a request sent under an earlier profile is refused by that
// profile's name and leaves no record: recorded, it would stand as an answer
// that failed its checks, and one valid under its own version may not.
func TestBookAnswerToAnOlderRequestIsRefusedByName(t *testing.T) {
	x := newEvidenceExchange(t)
	p, err := cli.LoadProfile("a")
	require.NoError(t, err)
	withBook := func(do func(b *evidencebook.Book)) {
		opened, err := openBook(t.Context(), p, false)
		require.NoError(t, err)
		defer func() { require.NoError(t, opened.release()) }()
		do(opened.book)
	}
	all := func() (rows []evidencebook.Record) {
		withBook(func(b *evidencebook.Book) {
			var err error
			rows, err = b.Query(t.Context(), evidencebook.Filter{})
			require.NoError(t, err)
		})
		return rows
	}
	appendRequest := func(statement json.RawMessage) (r evidencebook.Record) {
		withBook(func(b *evidencebook.Book) {
			var err error
			r, err = b.Append(t.Context(), evidencebook.Entry{RecordType: evidencebook.RecordTypeRequest, EpistemicType: evidencebook.ObservedEvent, Statement: statement})
			require.NoError(t, err)
		})
		return r
	}
	for i, tc := range []struct {
		extra map[string]any
		named string // "": this check says nothing, and the store has its say
	}{
		{map[string]any{"profile": "evidence-interop/0"}, "evidence-interop/0"},
		{map[string]any{"profile": "evidence-interop/1"}, "evidence-interop/1"},
		{map[string]any{"profile": "evidence-interop/2"}, "evidence-interop/2"},
		{nil, "evidence-interop/0"},
		{map[string]any{"profile": ""}, "evidence-interop/0"},
		// A member of the request's own, under another name.
		{map[string]any{"Profile": evidencerequest.ProfileID}, "evidence-interop/0"},
		{map[string]any{"profile": evidencerequest.ProfileID, "Profile": map[string]any{}}, ""},
	} {
		request := map[string]any{"subject": map[string]any{"checkpoints": nil}, "coverage": map[string]any{"min_freshness": 1}, "nonce": strings.Repeat("ab", 16) + strconv.Itoa(i)}
		maps.Copy(request, tc.extra)
		statement, err := json.Marshal(map[string]any{"request": request, "responder_ref": "b"})
		require.NoError(t, err)
		asked := appendRequest(statement)
		_, err = invoke(t, "", "request", "--profile", "a", "--for", asked.RecordID, "--response", writeJSON(t, `{}`),
			"--responder-key", hex.EncodeToString(x.bKeys.record), "--responder-checkpoint-key", hex.EncodeToString(x.bKeys.checkpoint))
		require.ErrorIs(t, err, cli.ErrInput, "%v", tc.extra)
		if tc.named == "" {
			assert.NotContains(t, err.Error(), "asks under", "%v", tc.extra)
		} else {
			assert.Contains(t, err.Error(), "asks under "+tc.named+", an older version this build does not read; it reads "+evidencerequest.ProfileID, "%v", tc.extra)
			assert.Equal(t, tc.named != "evidence-interop/2", strings.Contains(err.Error(), "actionstate v0.45.0 reads it"), "%v", tc.extra)
		}
		after := all()
		assert.Equal(t, asked.RecordID, after[len(after)-1].RecordID, "%v left a record", tc.extra)
	}
}
