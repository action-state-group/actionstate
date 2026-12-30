package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	cllsqlite "github.com/action-state-group/checkpointed-local-log/go/store/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func readBundle(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var b map[string]any
	require.NoError(t, json.Unmarshal(raw, &b))
	return b
}

// assertCheckpointIsTheAnchor checks that as_of.checkpoint is lowercase hex
// of octets whose SHA-256 is as_of.anchor (capsule-viewer
// spec/presentation-contract-v0.md §3).
func assertCheckpointIsTheAnchor(t *testing.T, asOf map[string]any, name string) {
	t.Helper()
	text, _ := asOf["checkpoint"].(string)
	octets, err := hex.DecodeString(text)
	require.NoError(t, err, name)
	assert.Equal(t, hex.EncodeToString(octets), text, name+": lowercase hex")
	digest := sha256.Sum256(octets)
	assert.Equal(t, asOf["anchor"], hex.EncodeToString(digest[:]), name+": its SHA-256 is the anchor")
}

func shBlock(t *testing.T, b map[string]any) map[string]any {
	t.Helper()
	block, ok := b["extensions"].(map[string]any)[shExtension].(map[string]any)
	require.True(t, ok, "the bundle carries the x-standard-history/v0 block")
	return block
}

// No declaration, no card: the holder kind is never defaulted, and a card
// needs a checkpoint to be as of.
func TestNoCardWithoutADeclarationOrATick(t *testing.T) {
	dealFixture(t)
	out := filepath.Join(t.TempDir(), "card.json")
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", out)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "declare")

	_, err = invoke(t, "", "--profile", "deal", "deal", "standard-history", "declare")
	require.Error(t, err, "the kind is required")
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	_, err = invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", out)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deal tick")
}

// The answer default follows the holder kind, a flag overrides it, and
// declaring again confirms: it never turns answering back on, and the kind
// is set once.
func TestTheAnswerDefaultFollowsTheHolderKind(t *testing.T) {
	dealFixture(t)
	node := dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	assert.Equal(t, true, node["answers"])
	assert.Contains(t, node["notice"], "--no-answer")
	assert.Equal(t, false, dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--no-answer")["answers"])
	assert.Equal(t, false, dealRun(t, "standard-history", "declare", "--holder-kind", "node")["answers"], "declaring again keeps the opt-out")
	assert.Equal(t, true, dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--answer")["answers"])
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "declare", "--holder-kind", "person")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "set once")
}

func TestAPersonDoesNotAnswerByDefault(t *testing.T) {
	dealFixture(t)
	person := dealRun(t, "standard-history", "declare", "--holder-kind", "person")
	assert.Equal(t, false, person["answers"])
	assert.NotContains(t, person, "notice")
	assert.Equal(t, true, dealRun(t, "standard-history", "declare", "--holder-kind", "person", "--answer")["answers"])
}

// The policy is its own file: the default is the last 3 months, its digest
// is the SHA-256 of the file's octets, and a change moves the digest.
func TestThePolicyDefaultAndDigest(t *testing.T) {
	dealFixture(t)
	first := dealRun(t, "standard-history", "policy")
	assert.Equal(t, map[string]any{"months": float64(3)}, first["window"])
	digest := first["policy_digest"].(string)
	assert.Len(t, digest, 64)
	set := dealRun(t, "standard-history", "policy", "--months", "6")
	assert.Equal(t, map[string]any{"months": float64(6)}, set["window"])
	assert.NotEqual(t, digest, set["policy_digest"])
	assert.Equal(t, map[string]any{"all": true}, dealRun(t, "standard-history", "policy", "--all")["window"])
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "policy", "--months", "3", "--all")
	require.Error(t, err)
}

// A deal under the anchor is counted, with the amount its check rests on; the
// shared copy carries the card, policy and anchor but never the deal entries.
func TestTheCardCountsTheDealsUnderTheAnchor(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	id := retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	dir := t.TempDir()
	own := filepath.Join(dir, "own.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", own)
	shared := filepath.Join(dir, "shared.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", shared, "--shared")

	ownBlock := shBlock(t, readBundle(t, own))
	deals, ok := ownBlock["deals"].([]any)
	require.True(t, ok, "the own copy holds the deal entries")
	require.Len(t, deals, 1)
	entry := deals[0].(map[string]any)
	assert.Equal(t, id, entry["deal"])
	assert.Equal(t, "no_record", entry["happened"])
	assert.Equal(t, "undecided", entry["outcome"])
	assert.Contains(t, entry, "amount")

	sharedBlock := shBlock(t, readBundle(t, shared))
	assert.NotContains(t, sharedBlock, "deals", "no deal entry leaves in the shared copy")
	assert.Equal(t, ownBlock["policy"], sharedBlock["policy"])
	assert.Equal(t, ownBlock["as_of"], sharedBlock["as_of"])
	assert.Equal(t, map[string]any{"months": float64(3)}, ownBlock["policy"].(map[string]any)["window"])
	assert.Equal(t, standardhistory.Derivation, "standard_history/1")
}

// cardRequest is a standard_history/1 request over full_history in
// evidence-interop's own wire, freshness a log size of 1.
func cardRequest(t *testing.T, subject evidencerequest.Subject) string {
	t.Helper()
	size := uint64(1)
	octets, err := evidencerequest.EncodeRequest(evidencerequest.Request{
		Subject: subject, Derivation: standardhistory.Derivation, Profile: evidencerequest.ProfileID,
		Coverage: evidencerequest.Coverage{MinFreshness: &evidencerequest.Freshness{Size: &size}},
	}, evidencerequest.MediaTypeJSON)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, octets, 0o600))
	return path
}

func respondCard(t *testing.T, request string) evidencerequest.Reply {
	t.Helper()
	out := filepath.Join(t.TempDir(), "reply.json")
	dealRun(t, "respond", "--request", request, "--requester", "the asking party", "--output", out)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
	if err != nil {
		t.Logf("reply: %s", raw)
	}
	require.NoError(t, err)
	return reply
}

func refusedWith(t *testing.T, reply evidencerequest.Reply) string {
	t.Helper()
	require.NotNil(t, reply.Refusal, "the reply is a refusal")
	require.NoError(t, reply.Refusal.Verify())
	return reply.Refusal.Reason
}

var fullHistory = evidencerequest.Subject{Kind: evidencerequest.SubjectFullHistory}

// olderCadence starts the profile's cadence log in the older format, as
// every release before evidence-interop/3 did.
func olderCadence(t *testing.T) {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	log, err := cllsqlite.Open(p.Connection.Database, p.LogID)
	require.NoError(t, err)
	_, err = log.Append(t.Context(), cll.AppendInput{Value: bytes.Repeat([]byte{7}, 32), AppendedAt: cli.Clock()})
	require.NoError(t, err)
	key, err := cli.PrivateKey(p.Checkpoint.Signing)
	require.NoError(t, err)
	signer, err := checkpoint.NewEd25519Signer(key)
	require.NoError(t, err)
	cfg := checkpoint.DefaultRunnerConfig(p.LogID)
	cfg.LeafFormat = mmr.LeafFormatCLL02
	cfg.Cadence = checkpoint.Config{CadenceEntries: math.MaxUint64, CadenceAge: math.MaxInt64}
	runner, err := checkpoint.NewRunner(cfg, log, signer)
	require.NoError(t, err)
	_, err = runner.RunOnce(t.Context(), cli.Clock())
	require.NoError(t, err)
	require.NoError(t, log.Close())
}

// A card anchored in an older cadence log is no answer under the profile: the
// request is refused with why and what the owner does, and the steps named
// give a profile that answers.
func TestAnOlderCadenceLogAnswersNoCard(t *testing.T) {
	dir := dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	olderCadence(t)
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--no-answer")
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, cardRequest(t, fullHistory))), "a holder that declines does not say more")
	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--answer")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	reply := respondCard(t, cardRequest(t, fullHistory))
	assert.Equal(t, evidencebook.ReasonRequestMalformed, refusedWith(t, reply))
	assert.Equal(t, olderCadenceDetail, reply.Refusal.Detail)
	_, err := invoke(t, "", "deal", "standard-history", "staple", "--profile", "deal")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Equal(t, olderCadenceDetail, cli.SafeError(err), "the staple says the same, not that the operation failed")
	const openDeals = "The old one stays readable. Its open deals stay there: finish them under the name `profile retire` prints as \"now\" (for example --profile NAME-retired-YYYYMMDD). " +
		"If anything runs under NAME, move only when no deal is open or inside its dispute time: after the move, files about those deals sent to NAME are refused."
	assert.Contains(t, reply.Refusal.Detail, openDeals)
	assert.Contains(t, cli.SafeError(err), openDeals)

	out, err := invoke(t, "", "profile", "retire", "deal")
	require.NoError(t, err, out)
	out, err = invoke(t, "", "deal", "init", "--profile", "deal", "--dir", filepath.Join(t.TempDir(), "new"), "--no-witness",
		"--signing-key-file", filepath.Join(dir, "signing.seed"), "--checkpoint-key-file", filepath.Join(dir, "checkpoint.seed"))
	require.NoError(t, err, out)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	reply = respondCard(t, cardRequest(t, fullHistory))
	require.NotNil(t, reply.Envelope, "%+v", reply.Refusal)
}

// A request under an earlier profile, or under none, is refused in
// evidence-interop's reply with the profiles this node speaks: for the card,
// and for a derivation it would otherwise hold and never answer.
func TestARequestUnderAnotherProfileIsRefusedByName(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	for _, derivation := range []string{standardhistory.Derivation, "outcome/1", xdealv1.DerivationAdjudicatorCopy, ""} {
		member := `"derivation":"` + derivation + `",`
		if derivation == "" {
			member = "" // it asks for the records themselves
		}
		for name, profile := range map[string]string{"0": `,"profile":"evidence-interop/0"`, "1": `,"profile":"evidence-interop/1"`, "2": `,"profile":"evidence-interop/2"`, "empty": `,"profile":""`, "none": ""} {
			if name == "none" && derivation != standardhistory.Derivation {
				continue // a deal-shaped request, which names no profile
			}
			for coverage, reason := range map[string]string{`{"min_freshness":1}`: evidencebook.ReasonRequestMalformed, `{}`: evidencebook.ReasonCoverageUnsatisfiable, `null`: evidencebook.ReasonRequestMalformed} {
				request := filepath.Join(t.TempDir(), "request.json")
				require.NoError(t, os.WriteFile(request, []byte(`{`+member+`"coverage":`+coverage+profile+`,"subject":{"full_history":null}}`), 0o600))
				reply := respondCard(t, request)
				assert.Equal(t, reason, refusedWith(t, reply), "%s %s %s", derivation, name, coverage)
				if coverage == "null" {
					continue // malformed before its profile is read
				}
				assert.Contains(t, reply.Refusal.Detail, "profiles supported: "+evidencerequest.ProfileID, "%s %s %s", derivation, name, coverage)
			}
		}
	}

	// Under the profile it speaks, a deal node holds no records to serve.
	request := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(request, []byte(`{"coverage":{"min_freshness":1},"profile":"`+evidencerequest.ProfileID+`","subject":{"full_history":null}}`), 0o600))
	assert.Equal(t, evidencebook.ReasonNoSuchSubject, refusedWith(t, respondCard(t, request)))
}

// A node answers by default: the signed envelope's artifact is the card, its
// anchor is the cadence checkpoint the bundle's as_of names, and the shared
// bundle's block carries the same anchor and policy.
func TestANodeAnswersTheCard(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	reply := respondCard(t, cardRequest(t, fullHistory))
	require.NotNil(t, reply.Envelope, "an envelope, not a refusal")
	require.NoError(t, reply.Envelope.Verify())
	assert.Equal(t, standardhistory.Derivation, reply.Envelope.Derivation)

	shared := filepath.Join(t.TempDir(), "shared.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", shared, "--shared")
	block := shBlock(t, readBundle(t, shared))
	assert.Equal(t, block["as_of"].(map[string]any)["anchor"], reply.Envelope.Anchor.Digest)
	var card map[string]any
	require.NoError(t, json.Unmarshal(reply.Envelope.Artifact, &card))
	assert.Equal(t, block["policy"].(map[string]any)["digest"], card["policy"])
	assert.Equal(t, "node", card["holder_kind"])
	assert.Equal(t, reply.Envelope.Anchor.Digest, card["anchor"])
}

// Who is answered is the holder's policy, and what is not a choice is not
// said as one: a person's default and a node's opt-out decline, an
// undeclared holder does not serve the derivation, no tick is no anchor, and a
// subject form the derivation is not registered for has no such subject,
// said only to a holder that answers.
func TestTheCardRefusalsAreTheRightTokens(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	request := cardRequest(t, fullHistory)
	wrong := cardRequest(t, evidencerequest.Subject{Kind: evidencerequest.SubjectCheckpoints})

	assert.Equal(t, evidencebook.ReasonDerivationUnsupported, refusedWith(t, respondCard(t, request)), "undeclared")

	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--no-answer")
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, request)), "a node that opted out")
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, wrong)), "a holder that declines does not say which subjects it serves")

	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--answer")
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, request)), "no finished tick yet")

	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	require.NotNil(t, respondCard(t, request).Envelope)
	assert.Equal(t, evidencebook.ReasonNoSuchSubject, refusedWith(t, respondCard(t, wrong)))
}

func TestAPersonWhoTurnedAnsweringOnIsAnswered(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "person")
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	request := cardRequest(t, fullHistory)
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, request)))
	dealRun(t, "standard-history", "declare", "--holder-kind", "person", "--answer")
	require.NotNil(t, respondCard(t, request).Envelope, "answering is not in the card, so no new tick is needed")
}

// The card is as of its anchor: a deal agreed after the tick is not on it, a
// pin to the older anchor answers that anchor's card whatever came since, and
// a change of policy needs a later tick before it is in a card.
func TestTheCardIsAsOfItsAnchor(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	retailDeal(t)
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	first := respondCard(t, cardRequest(t, fullHistory))
	require.NotNil(t, first.Envelope)
	pin := first.Envelope.Anchor.Digest

	*now = now.Add(3 * time.Hour)
	retailDeal(t)
	own := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", own)
	assert.Len(t, shBlock(t, readBundle(t, own))["deals"], 1, "a deal agreed after the tick is not on the card")

	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	own2 := filepath.Join(t.TempDir(), "own2.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", own2)
	deals := shBlock(t, readBundle(t, own2))["deals"].([]any)
	require.Len(t, deals, 2)
	assert.Less(t, deals[0].(map[string]any)["deal"], deals[1].(map[string]any)["deal"], "in deal id order")

	// A pin to the first anchor is answered with its own card: one deal.
	pinned := pinRequest(t, pin)
	reply := respondCard(t, pinned)
	require.NotNil(t, reply.Envelope)
	assert.Equal(t, pin, reply.Envelope.Anchor.Digest)
	var card map[string]any
	require.NoError(t, json.Unmarshal(reply.Envelope.Artifact, &card))
	assert.Equal(t, float64(1), card["in_window"].(map[string]any)["of"])
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, pinRequest(t, otherDigest(pin)))), "a pin that names no anchor")

	// A policy change is in no card until a tick follows it.
	*now = now.Add(3 * time.Hour)
	dealRun(t, "standard-history", "policy", "--months", "6")
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", filepath.Join(t.TempDir(), "x.json"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deal tick")
	assert.Equal(t, "the History card was not built: the declaration or policy changed after the last checkpoint. "+askAgainUnscheduled("deal"), cli.SafeError(err))
	assert.Equal(t, 4, cli.ExitCode(err))
	assert.ErrorIs(t, err, errStaleAnchor)
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, pinRequest(t, pin))))
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	later := respondCard(t, cardRequest(t, fullHistory))
	require.NotNil(t, later.Envelope)
	require.NoError(t, json.Unmarshal(later.Envelope.Artifact, &card))
	assert.Equal(t, map[string]any{"months": float64(6)}, card["window"])
}

func pinRequest(t *testing.T, pin string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pin.json")
	body := `{"subject":{"full_history":null},"coverage":{"expected_pin":"` + pin + `"},"derivation":"standard_history/1","profile":"evidence-interop/3"}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// historyCard2Request writes a history_card/2 request with this subject and
// coverage, both JSON.
func historyCard2Request(t *testing.T, subject, coverage string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "request.json")
	body := `{"coverage":` + coverage + `,"derivation":"history_card/2","profile":"` + evidencerequest.ProfileID + `","subject":` + subject + `}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// cardOver is a card's members but for the subject it names.
func cardOver(t *testing.T, artifact []byte, subject string) map[string]any {
	t.Helper()
	var card map[string]any
	require.NoError(t, json.Unmarshal(artifact, &card))
	assert.Equal(t, map[string]any{subject: nil}, card["subject"])
	delete(card, "subject")
	return card
}

// A holder that answers card requests by itself answers history_card/2 with
// the card its staple carries, over the two subjects the draft names, at the
// checkpoint the coverage names, and refuses any other subject
// (actionstate#4047).
func TestANodeAnswersHistoryCard2(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 30, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	checkpoints, size1 := `{"checkpoints":null}`, `{"min_freshness":1}`
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, historyCard2Request(t, checkpoints, size1))), "no finished tick yet")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	staple := func() evidencebook.Staple {
		out, err := stapleRun(t)
		require.NoError(t, err, out)
		_, s := readStaple(t, out)
		return s
	}
	first := staple().Reply.Envelope
	retailDeal(t)
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	newest := staple().Reply.Envelope
	require.NotEqual(t, first.Anchor.Digest, newest.Anchor.Digest)

	verified := func(request string, want *evidencerequest.Envelope, subject string) *evidencerequest.Envelope {
		reply := respondCard(t, request)
		require.NotNil(t, reply.Envelope, "%+v", reply.Refusal)
		got := reply.Envelope
		require.NoError(t, got.Verify())
		assert.Equal(t, want.Responder, got.Responder)
		assert.Equal(t, want.Anchor.Digest, got.Anchor.Digest)
		assert.Equal(t, evidencerequest.Digest(got.Artifact), got.ArtifactDigest)
		require.NoError(t, evidencebook.CheckHistoryCard2(got.Artifact, got.Anchor.Digest))
		assert.Equal(t, cardOver(t, want.Artifact, "checkpoints"), cardOver(t, got.Artifact, subject), "the staple's card")
		return got
	}
	verified(historyCard2Request(t, checkpoints, size1), newest, "checkpoints")
	verified(historyCard2Request(t, `{"full_history":null}`, size1), newest, "full_history")
	verified(historyCard2Request(t, checkpoints, `{"expected_pin":"`+first.Anchor.Digest+`"}`), first, "checkpoints")
	verified(historyCard2Request(t, checkpoints, `{"min_freshness":"2026-10-04T18:30:00Z"}`), newest, "checkpoints")

	// The store's own reader takes each answer for the request that asked,
	// freshness included.
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	signer, checkpointKey := p.TrustedKeys[0], p.Checkpoint.TrustedKeys[0]
	for _, coverage := range []string{size1, `{"expected_pin":"` + first.Anchor.Digest + `"}`, `{"min_freshness":"2026-10-04T18:30:00Z"}`} {
		for _, subject := range []string{checkpoints, `{"full_history":null}`} {
			request, out := filepath.Join(t.TempDir(), "request.json"), filepath.Join(t.TempDir(), "reply.json")
			asked, err := nodeVerb(t, "request", "--request", writeJSON(t, `{"subject":`+subject+`,"coverage":`+coverage+`,"derivation":"history_card/2"}`), "--responder", signer, "--output", request)
			require.NoError(t, err)
			dealRun(t, "respond", "--request", request, "--requester", "the asking party", "--output", out)
			recorded, err := nodeVerb(t, "request", "--response", out, "--for", asked["record_id"].(string), "--responder-key", signer, "--responder-checkpoint-key", checkpointKey)
			require.NoError(t, err, "%s %s", subject, coverage)
			assert.Equal(t, evidencebook.OutcomeArtifact, recorded["outcome"], "%s %s", subject, coverage)
		}
	}

	digest := strings.Repeat("a", 64)
	for name, subject := range map[string]string{"record": `{"record":"` + digest + `"}`, "exchange": `{"exchange":"` + digest + `"}`, "checkpoint_range": `{"checkpoint_range":[0,1]}`, "correlation": `{"correlation":"x"}`} {
		assert.Equal(t, evidencebook.ReasonNoSuchSubject, refusedWith(t, respondCard(t, historyCard2Request(t, subject, size1))), name)
	}
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, historyCard2Request(t, checkpoints, `{"expected_pin":"`+otherDigest(first.Anchor.Digest)+`"}`))))
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, historyCard2Request(t, checkpoints, `{"min_freshness":"2030-01-01T00:00:00Z"}`))))
}

// A holder that does not answer card requests by itself is asked, whatever
// the subject, and a request held then stays the one pending item after the
// holder starts answering: only its decision completes it.
func TestAPersonIsAskedForHistoryCard2(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	out := filepath.Join(t.TempDir(), "reply.json")
	respond := func(request string) map[string]any {
		return dealRun(t, "respond", "--request", request, "--requester", "the asking party", "--output", out)
	}
	request := historyCard2Request(t, `{"checkpoints":null}`, `{"min_freshness":1}`)
	held := respond(request)
	assert.Equal(t, "held", held["outcome"], "undeclared")
	for _, declare := range [][]string{{"person"}, {"person", "--no-answer"}} {
		dealRun(t, append([]string{"standard-history", "declare", "--holder-kind"}, declare...)...)
		assert.Equal(t, held["record_id"], respond(request)["record_id"], declare)
	}
	assert.Equal(t, "held", respond(historyCard2Request(t, `{"record":"`+strings.Repeat("a", 64)+`"}`, `{"min_freshness":1}`))["outcome"], "a record subject is held too")

	dealRun(t, "standard-history", "declare", "--holder-kind", "person", "--answer")
	assert.Equal(t, held["record_id"], respond(request)["record_id"], "the same request is still the one held")
	assert.NoFileExists(t, out)
	assert.Len(t, dealRun(t, "held")["held"], 2)
	require.NotNil(t, respondCard(t, historyCard2Request(t, `{"checkpoints":null}`, `{"min_freshness":0}`)).Envelope, "a new request is answered")
}

// A request already answered is never held afterwards: the earlier answer would
// read as the hold's decision, and nothing could end the hold.
func TestAnAnsweredHistoryCard2RequestIsNotHeldLater(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	card := historyCard2Request(t, `{"checkpoints":null}`, `{"min_freshness":1}`)
	refused := historyCard2Request(t, `{"checkpoints":null}`, `{"min_freshness":"2030-01-01T00:00:00Z"}`)
	require.NotNil(t, respondCard(t, card).Envelope)
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, refused)))

	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--no-answer")
	for _, request := range []string{card, refused} {
		assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, request)))
	}
	assert.Empty(t, dealRun(t, "held")["held"])
}

// Coverage of the request: a time floor is met by the anchor's own time and
// the envelope states it; both members, or none, is the request reader's
// refusal in an interop reply; a deadline already past is deadline_unmet.
func TestTheCardCoverageAndDeadline(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	retailDeal(t)
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	base := respondCard(t, cardRequest(t, fullHistory))
	require.NotNil(t, base.Envelope)
	pin := base.Envelope.Anchor.Digest

	write := func(body string) string {
		path := filepath.Join(t.TempDir(), "req.json")
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
		return path
	}
	head := `{"subject":{"full_history":null},"derivation":"standard_history/1","profile":"evidence-interop/3",`
	shared := filepath.Join(t.TempDir(), "shared.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", shared, "--shared")
	anchorTime := shBlock(t, readBundle(t, shared))["as_of"].(map[string]any)["anchor_time"].(string)

	met := respondCard(t, write(head+`"coverage":{"min_freshness":"`+anchorTime+`"}}`))
	require.NotNil(t, met.Envelope)
	assert.Equal(t, anchorTime, met.Envelope.Anchor.FreshnessTime)
	future := respondCard(t, write(head+`"coverage":{"min_freshness":"2030-01-01T00:00:00Z"}}`))
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, future))

	both := respondCard(t, write(head+`"coverage":{"expected_pin":"`+pin+`","min_freshness":1}}`))
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, both), "both members, in an interop reply")
	none := respondCard(t, write(head+`"coverage":{}}`))
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, none))

	bad := respondCard(t, write(head+`"coverage":{"min_freshness":"not a time"}}`))
	assert.Equal(t, evidencebook.ReasonRequestMalformed, refusedWith(t, bad), "a malformed request is refused in an interop reply too")

	late := respondCard(t, write(head+`"deadline":"2020-01-01T00:00:00Z","coverage":{"expected_pin":"`+pin+`"}}`))
	assert.Equal(t, evidencebook.ReasonDeadlineUnmet, refusedWith(t, late))
}

// The settings are the holder's: a file another user can write is not
// trusted, a malformed policy is refused with what it must be, and the error
// names the fix.
func TestTheSettingsFilesAreProtectedAndChecked(t *testing.T) {
	dir := dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	policy := filepath.Join(dir, shPolicyFile)
	require.NoError(t, os.WriteFile(policy, []byte(`{"months":0}`), 0o600))
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "policy")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "positive whole number")
	require.NoError(t, os.WriteFile(policy, []byte(`{"months":3,"all":true}`), 0o600))
	_, err = invoke(t, "", "--profile", "deal", "deal", "standard-history", "policy")
	require.Error(t, err)

	require.NoError(t, os.WriteFile(policy, []byte(`{"months":3}`), 0o666))
	require.NoError(t, os.Chmod(policy, 0o666))
	_, err = invoke(t, "", "--profile", "deal", "deal", "standard-history", "policy")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "chmod 600")
	require.NoError(t, os.Chmod(policy, 0o600))
	assert.Equal(t, map[string]any{"months": float64(3)}, dealRun(t, "standard-history", "policy")["window"])
}

// standardHistoryDir holds the golden bundles of a real run: a node's own
// copy and the copy it sends, with what `verify --bundle` printed for each.
// CAPSULECTL_UPDATE_STANDARD_HISTORY=1 rewrites them from a fresh run (keys and
// capsule ids are new each time); a normal run checks the committed files.
const standardHistoryDir = "../../testdata/standard-history"

// The golden bundles are VALID under `verify --bundle`, and each carries the
// block capsule-viewer's History module reads: exactly policy and as_of
// (as_of's three members), plus deals in the own copy only.
func TestTheStandardHistoryGoldens(t *testing.T) {
	if os.Getenv("CAPSULECTL_UPDATE_STANDARD_HISTORY") == "1" {
		dealFixture(t)
		now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
		retailDeal(t)
		dealRun(t, "standard-history", "declare", "--holder-kind", "node")
		*now = now.Add(3 * time.Hour)
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		require.NoError(t, os.MkdirAll(filepath.Join(standardHistoryDir, "verify"), 0o755))
		for name, extra := range map[string][]string{"node-own": nil, "node-shared": {"--shared"}} {
			path := filepath.Join(standardHistoryDir, name+".bundle.json")
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				require.NoError(t, err)
			}
			dealRun(t, append([]string{"standard-history", "card", "--derivation", "standard_history/1", "--out", path}, extra...)...)
			out, err := invoke(t, "", "verify", "--bundle", path)
			require.NoError(t, err, out)
			var v any
			require.NoError(t, json.Unmarshal([]byte(out), &v))
			pretty, err := json.MarshalIndent(v, "", "  ")
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(standardHistoryDir, "verify", name+".json"), append(pretty, '\n'), 0o644))
		}
	}
	for name, own := range map[string]bool{"node-own": true, "node-shared": false} {
		path := filepath.Join(standardHistoryDir, name+".bundle.json")
		result, err := verifyBundleOutput(t, path)
		require.NoError(t, err, name)
		assert.Equal(t, "VALID", result["verdict"], name)
		block := shBlock(t, readBundle(t, path))
		if own {
			assert.ElementsMatch(t, []string{"policy", "as_of", "deals"}, keysOf(block), name)
		} else {
			assert.ElementsMatch(t, []string{"policy", "as_of"}, keysOf(block), name)
		}
		asOf := block["as_of"].(map[string]any)
		assert.ElementsMatch(t, []string{"anchor", "anchor_time", "first_checkpoint_time", "checkpoint"}, keysOf(asOf), name+": the anchor's checkpoint, and no receipts with no witness")
		assertCheckpointIsTheAnchor(t, asOf, name)
		policy, _ := block["policy"].(map[string]any)
		assert.Equal(t, map[string]any{"months": float64(3)}, policy["window"], name+": the default window")
		digest := sha256.Sum256([]byte(shDefaultPolicy))
		assert.Equal(t, hex.EncodeToString(digest[:]), policy["digest"], name+": the default policy's digest")
	}
}

// The policy's change time is written before the policy: a settings file the
// command refuses leaves the policy as it was, and the card is still built.
func TestAFailedPolicyChangeLeavesThePolicyAlone(t *testing.T) {
	dir := dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	settings := filepath.Join(dir, shSettingsFile)
	require.NoError(t, os.Chmod(settings, 0o644))
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "policy", "--all")
	require.Error(t, err)
	require.NoError(t, os.Chmod(settings, 0o600))
	assert.Equal(t, map[string]any{"months": float64(3)}, dealRun(t, "standard-history", "policy")["window"])
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", filepath.Join(t.TempDir(), "card.json"))
}

// A request whose member is a case variant of derivation asks for no derivation.
func TestADerivationMemberIsMatchedExactly(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	path := filepath.Join(t.TempDir(), "req.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"subject":{"full_history":null},"coverage":{"min_freshness":1},"Derivation":"standard_history/1","profile":"evidence-interop/3"}`), 0o600))
	out := filepath.Join(t.TempDir(), "reply.json")
	dealRun(t, "respond", "--request", path, "--requester", "x", "--output", out)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "artifact_digest", "no card is signed for a request that names no derivation")
}

// The same policy again changes nothing, so a card as of an earlier tick is
// still built.
func TestTheSamePolicyAgainMakesNoAnchorStale(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	dealRun(t, "standard-history", "policy", "--months", "3")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", filepath.Join(t.TempDir(), "card.json"))
	dealRun(t, "standard-history", "policy", "--months", "6")
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", filepath.Join(t.TempDir(), "again.json"))
	require.Error(t, err, "a different policy does")
}

// retailDealWithClass is retailDeal whose pay check states a counterparty
// class ("" states none).
func retailDealWithClass(t *testing.T, class string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(retailDemo, "check-pay.json"))
	require.NoError(t, err)
	var check map[string]any
	require.NoError(t, json.Unmarshal(raw, &check))
	if class != "" {
		check["counterparty_class"] = class
	}
	withClass, err := json.Marshal(check)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "check-pay.json")
	require.NoError(t, os.WriteFile(path, withClass, 0o600))
	dealID := dealRun(t, "open", "--input", filepath.Join(retailDemo, "open.json"))["deal_id"].(string)
	dealRun(t, "check", "--deal", dealID, "--input", path)
	dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", filepath.Join(retailDemo, "act-pay.json"))
	return dealID
}

// A pay check that states its counterparty class carries it into the deal's
// entry, and a shop_preauth deal is out of every count but in_window; a deal
// that states none is counted and in class_missing (SH §5.3, F4.5).
func TestTheStatedCounterpartyClassReachesTheCard(t *testing.T) {
	for class, want := range map[string]string{"shop_preauth": "shop_preauth", "business_agent": "business_agent", "": ""} {
		t.Run("class "+class, func(t *testing.T) { statedClassReachesTheCard(t, class, want) })
	}
}

func statedClassReachesTheCard(t *testing.T, class, want string) {
	{
		dealFixture(t)
		now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
		retailDealWithClass(t, class)
		dealRun(t, "standard-history", "declare", "--holder-kind", "node")
		*now = now.Add(2 * time.Minute)
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		own := filepath.Join(t.TempDir(), "own.json")
		dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", own)
		entry := shBlock(t, readBundle(t, own))["deals"].([]any)[0].(map[string]any)
		if want == "" {
			assert.NotContains(t, entry, "counterparty_class", class)
		} else {
			assert.Equal(t, want, entry["counterparty_class"], class)
		}
		reply := respondCard(t, cardRequest(t, fullHistory))
		require.NotNil(t, reply.Envelope, class)
		var card map[string]any
		require.NoError(t, json.Unmarshal(reply.Envelope.Artifact, &card))
		inWindow := card["in_window"].(map[string]any)
		missing := card["class_missing"].(map[string]any)
		if class == "shop_preauth" {
			assert.Equal(t, map[string]any{"counted": float64(0), "not_counted": float64(1), "of": float64(1)}, inWindow)
			assert.Equal(t, map[string]any{"count": float64(0), "of": float64(0)}, missing)
		} else {
			assert.Equal(t, map[string]any{"counted": float64(1), "not_counted": float64(0), "of": float64(1)}, inWindow, class)
			wantMissing := float64(0)
			if class == "" {
				wantMissing = 1
			}
			assert.Equal(t, map[string]any{"count": wantMissing, "of": float64(1)}, missing, class)
		}
	}
}

// The class is the caller's statement on a pay check, one of SH's three
// values: anything else is refused before it is sealed.
func TestACounterpartyClassIsRefusedWhereTheProfileCannotCarryIt(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", filepath.Join(retailDemo, "open.json"))["deal_id"].(string)
	raw, err := os.ReadFile(filepath.Join(retailDemo, "check-pay.json"))
	require.NoError(t, err)
	for name, tc := range map[string]struct {
		edit func(map[string]any)
		want string
	}{
		"another value": {func(c map[string]any) { c["counterparty_class"] = "shop" }, "must be one of"},
		"not a pay": {func(c map[string]any) {
			c["counterparty_class"] = "shop_preauth"
			c["action"] = "commit"
			delete(c, "authorized_max_minor")
		}, "pay check only"},
	} {
		var check map[string]any
		require.NoError(t, json.Unmarshal(raw, &check))
		tc.edit(check)
		text, err := json.Marshal(check)
		require.NoError(t, err)
		path := filepath.Join(t.TempDir(), "check.json")
		require.NoError(t, os.WriteFile(path, text, 0o600))
		out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", path)
		require.Error(t, err, name)
		assert.Contains(t, err.Error()+out, tc.want, name)
	}
}

// A deal in the typed action records has no x-deal-v0 pay check to carry the
// class (the profile carries it on that record only), so it refuses a stated
// one rather than drop it.
func TestATypedDealRefusesACounterpartyClass(t *testing.T) {
	dealFixture(t)
	id := openTypedSticker(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t,
		`{"action":"pay","amount_minor":600,"authorized_max_minor":600,"counterparty_class":"shop_preauth","terms":{"item":"otter sticker","price_minor":600}}`))
	require.Error(t, err)
	assert.Contains(t, err.Error()+out, "typed action records")
}

// Only one check of a deal states the class (two carriers read as none, SH
// §7): a re-check that states it again is refused, one that leaves it out is
// not, and the card still leaves the shop_preauth deal out of its counts.
func TestACounterpartyClassIsStatedOnceAcrossReChecks(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	raw, err := os.ReadFile(filepath.Join(retailDemo, "check-pay.json"))
	require.NoError(t, err)
	var check map[string]any
	require.NoError(t, json.Unmarshal(raw, &check))
	check["counterparty_class"] = "shop_preauth"
	withClass, err := json.Marshal(check)
	require.NoError(t, err)
	stated := filepath.Join(t.TempDir(), "stated.json")
	require.NoError(t, os.WriteFile(stated, withClass, 0o600))

	dealID := dealRun(t, "open", "--input", filepath.Join(retailDemo, "open.json"))["deal_id"].(string)
	dealRun(t, "check", "--deal", dealID, "--input", stated)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", stated)
	require.Error(t, err)
	assert.Contains(t, err.Error()+out, "state it once")
	dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(retailDemo, "check-pay.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", filepath.Join(retailDemo, "act-pay.json"))

	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	reply := respondCard(t, cardRequest(t, fullHistory))
	require.NotNil(t, reply.Envelope)
	var card map[string]any
	require.NoError(t, json.Unmarshal(reply.Envelope.Artifact, &card))
	assert.Equal(t, map[string]any{"counted": float64(0), "not_counted": float64(1), "of": float64(1)}, card["in_window"])
}

// A card as of a tick a scrapi+https:// witness registered carries that
// Receipt in both copies, and it is a Receipt for the anchor: AAC's
// anchor_witnessed passes under a list naming the witness's key, and fails
// under one naming another key.
func TestAWitnessedCardCarriesItsAnchorReceipt(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, "scrapi+"+endpoint, public, "1h", "0s", 0)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliverAnchorReceipt(t, p, cadenceSize(t, p), key)

	other, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	for name, extra := range map[string][]string{"own": nil, "shared": {"--shared"}} {
		path := filepath.Join(t.TempDir(), name+".json")
		dealRun(t, append([]string{"standard-history", "card", "--derivation", "standard_history/1", "--out", path}, extra...)...)
		result, err := verifyBundleOutput(t, path)
		require.NoError(t, err, name)
		assert.Equal(t, "VALID", result["verdict"], name)
		asOf := shBlock(t, readBundle(t, path))["as_of"].(map[string]any)
		assertCheckpointIsTheAnchor(t, asOf, name)
		texts, ok := asOf["receipts"].([]any)
		require.True(t, ok, name+": the receipts member")
		require.Len(t, texts, 1, name)
		receipt, err := hex.DecodeString(texts[0].(string))
		require.NoError(t, err, name)
		anchor := asOf["anchor"].(string)
		report := witness.CheckAnchorWitnessed(anchor, [][]byte{receipt}, anchorPolicy(t, "the witness", public))
		assert.Equal(t, witness.AnchorPass, report.Status, name)
		require.NotNil(t, report.Witness, name)
		assert.Equal(t, "the witness", *report.Witness, name)
		assert.Equal(t, witness.AnchorFail, witness.CheckAnchorWitnessed(anchor, [][]byte{receipt}, anchorPolicy(t, "someone else", other)).Status, name)
	}
}

// A cll witness's receipt covers the checkpoint payload's digest, not the
// anchor, so a card as of a tick only it witnessed carries the checkpoint
// and no receipts.
func TestACllWitnessedCardCarriesNoReceipt(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(3 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliver(t, p, cadenceSize(t, p), key)
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	c, _, err := s.cadenceOf(t.Context())
	require.NoError(t, err)
	anchor, err := c.StandardHistoryAnchor(t.Context(), 0)
	require.NoError(t, err)
	require.NoError(t, s.close())
	require.True(t, anchor.Tick.Witnessed, "the cll witness did witness the tick")

	path := filepath.Join(t.TempDir(), "card.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", path)
	asOf := shBlock(t, readBundle(t, path))["as_of"].(map[string]any)
	assertCheckpointIsTheAnchor(t, asOf, "cll")
	assert.NotContains(t, asOf, "receipts")
}

// anchorPolicy is a reader's witness list of one witness with one Ed25519
// key, as hex DER SubjectPublicKeyInfo.
func anchorPolicy(t *testing.T, name string, public ed25519.PublicKey) witness.AnchorWitnessPolicy {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(public)
	require.NoError(t, err)
	return witness.AnchorWitnessPolicy{Witnesses: []witness.AnchorWitness{{Name: name, Keys: []string{hex.EncodeToString(der)}}}}
}

// pricedPair is closedPair with the buyer's deal rests on a pay action, so
// it is a deal on the buyer's card; the seller's copy is recorded as in
// closedPair. It returns with the buyer selected.
func pricedPair(t *testing.T) reconcilePair {
	t.Helper()
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, crossPartyBuyerOpen))["deal_id"].(string)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":190000,"authorized_max_minor":190000,
 "who":{"name":"Example Seller","domain":"seller.example"},
 "terms":{"item":"example bicycle","price_minor":190000,"currency":"USD"},
 "recourse":{"rail":"card","refundable":false}}`))
	dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":190000,"currency":"USD","payee":"Example Seller","rail":"card","reference":"ORDER-1"}`))
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, received))
	buyer := thisDealParty(t)
	dealFixture(t)
	dealRun(t, "open", "--records", "typed", "--deal-id", id, "--input", writeJSON(t, sellerTyped))
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, received))
	seller := thisDealParty(t)
	pair := reconcilePair{id: id, buyer: buyer, seller: seller}
	pair.response = recordedCopy(t, buyer, seller, id)
	party(t, seller.config)
	pair.sellerFile = discloseTo(t, id, "the buyer")
	party(t, buyer.config)
	return pair
}

// happenedOnTheCard declares a node, ticks and returns the one deal entry
// of the holder's own card.
func happenedOnTheCard(t *testing.T, now *time.Time) map[string]any {
	t.Helper()
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	own := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", own)
	deals, ok := shBlock(t, readBundle(t, own))["deals"].([]any)
	require.True(t, ok)
	require.Len(t, deals, 1)
	return deals[0].(map[string]any)
}

// The counterparty's half read into a Result under the anchor makes the
// deal "stamped_by_both" (F4.2, evidencebook-deal#85); without it the
// deal stays "receipt_only".
func TestTheCardStampsADealBothSidesHalvesReconciled(t *testing.T) {
	inLogReports(t)
	pair := pricedPair(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	_, _, _, err := runTermsResult(t, pair.id, pair.response, "--openings", pair.sellerFile)
	require.NoError(t, err)
	entry := happenedOnTheCard(t, now)
	assert.Equal(t, "stamped_by_both", entry["happened"])
}

func TestTheCardWithoutTheCounterpartysHalfIsReceiptOnly(t *testing.T) {
	inLogReports(t)
	pair := pricedPair(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	// The seller's copy is recorded, but no openings name its half: only
	// the holder's own half is admitted, so the Result cites one digest.
	_, _, _, err := runTermsResult(t, pair.id, pair.response)
	require.NoError(t, err)
	entry := happenedOnTheCard(t, now)
	assert.Equal(t, "receipt_only", entry["happened"])
}

func TestCitesTwoHalves(t *testing.T) {
	claims := func(digests ...string) []byte {
		evidence := []map[string]string{}
		for _, d := range digests {
			evidence = append(evidence, map[string]string{"digest": d, "digest_alg": "sha-256"})
		}
		raw, err := json.Marshal(map[string]any{"claims": []any{map[string]any{"evidence": evidence}, map[string]any{"evidence": evidence}}})
		require.NoError(t, err)
		return raw
	}
	assert.True(t, citesTwoHalves(claims("a", "b")))
	assert.False(t, citesTwoHalves(claims("a")))
	assert.False(t, citesTwoHalves(claims()))
	assert.False(t, citesTwoHalves([]byte("not json")))
}

// A deal the card cannot count says why, with its id and nothing the records
// hold; every other failure stays masked (evidencebook-deal#139).
func TestAnUnpricedDealSaysWhyItIsNotOnTheCard(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	// A code with no ISO 4217 minor units, so the check has no amount to count.
	xts := func(name string) string {
		b, err := os.ReadFile(filepath.Join(retailDemo, name))
		require.NoError(t, err)
		return writeJSON(t, strings.ReplaceAll(string(b), "USD", "XTS"))
	}
	dealID := dealRun(t, "open", "--input", xts("open.json"))["deal_id"].(string)
	dealRun(t, "check", "--deal", dealID, "--input", xts("check-pay.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", xts("act-pay.json"))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	out := filepath.Join(t.TempDir(), "card.json")
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", out)
	require.Error(t, err)
	shown := cli.SafeError(err)
	assert.Contains(t, shown, "deal "+dealID+" can't be counted yet: its agreed amount isn't recorded")
	assert.NotContains(t, shown, "XTS")
	// The amount must not show; the random deal id may hold the digits
	// (evidencebook#730), so it is left out of that check.
	assert.NotContains(t, strings.ReplaceAll(shown, dealID, "DEAL"), "627")
	assert.NotContains(t, shown, "suppressed")
	assert.Equal(t, 1, cli.ExitCode(err), "the exit code is unchanged")
	assert.ErrorIs(t, err, dealprofile.ErrUnpriced, "deal respond still refuses on the cause")

	// A deal respond serves the same refusal, as before.
	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--answer")
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, cardRequest(t, fullHistory))))
}

func TestNoCardWithoutATickSaysSo(t *testing.T) {
	dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", filepath.Join(t.TempDir(), "card.json"))
	require.Error(t, err)
	assert.Equal(t, "the History card was not built: no finished checkpoint yet. "+askAgainUnscheduled("deal"), cli.SafeError(err))
	assert.ErrorIs(t, err, errNoTick)
	assert.Equal(t, 1, cli.ExitCode(err))

	// The staple reaches the same checkpoint check first and says the same.
	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--answer")
	_, err = invoke(t, "", "--profile", "deal", "deal", "standard-history", "staple")
	require.Error(t, err)
	assert.Contains(t, cli.SafeError(err), "no finished checkpoint yet. "+askAgainUnscheduled("deal"))
	assert.ErrorIs(t, err, errNoTick)
}

func TestAnUnrelatedCardFailureStaysMasked(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	// A card that is built but cannot be written (the path is a directory): not a refusal, so nothing is shown.
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", t.TempDir())
	require.Error(t, err)
	assert.Contains(t, cli.SafeError(err), "sensitive details suppressed")
}

// A deal kept on the old index is said to be, not masked.
func TestALegacyDealSaysWhyItIsNotOnTheCard(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC))
	legacyDeals(t)
	dealID := retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(2 * time.Minute)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", filepath.Join(t.TempDir(), "card.json"))
	require.Error(t, err)
	assert.Contains(t, cli.SafeError(err), "deal "+dealID+" was recorded in an older format")
	assert.ErrorIs(t, err, errLegacyDeal)
	assert.Equal(t, 5, cli.ExitCode(err), "a legacy deal was already a conflict")
}

// The documented order on a new profile (declare, tick, card) works when the
// tick is cut in the same minute as the declaration: a tick's stored time is
// coarsened to the minute, so the guard reads the real cut time. A change made
// after the tick, even in that same minute, is still refused, and the refusal
// says when the next tick is due and is no fault of the device (evidencebook-deal#153).
func TestCardRightAfterDeclareAndTickInTheSameMinute(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 5, 0, time.UTC))
	retailDeal(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "person")
	*now = now.Add(10 * time.Second)
	tick := dealRun(t, "tick")
	require.Equal(t, "ticked", tick["state"])
	out := filepath.Join(t.TempDir(), "card.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/1", "--out", out)
	assert.FileExists(t, out)

	*now = now.Add(10 * time.Second)
	dealRun(t, "standard-history", "policy", "--months", "6")
	// A tick that is not due cuts nothing, so it must not move the recorded cut:
	// retried later (still before its due time) it would otherwise admit the change.
	*now = now.Add(10 * time.Second)
	assert.Equal(t, "not_due", dealRun(t, "tick")["state"])
	_, err := invoke(t, "", "--profile", "deal", "deal", "standard-history", "card", "--derivation", "standard_history/1", "--out", filepath.Join(t.TempDir(), "x.json"))
	require.Error(t, err)
	assert.ErrorIs(t, err, errStaleAnchor)
	due, parseErr := time.Parse(time.RFC3339, tick["due"].(string))
	require.NoError(t, parseErr)
	wait := (due.Sub(*now) + time.Minute - 1).Truncate(time.Minute)
	assert.Contains(t, cli.SafeError(err), "The next checkpoint is due in about "+spokenInterval(wait)+": ask again then.", "the refusal says when to ask again")
	assert.Equal(t, 4, cli.ExitCode(err))
	assert.ErrorIs(t, err, cli.ErrPending, "narrated as waiting on something, not as a device fault")
}

// cutOf trusts the recorded cut only for the tick it names and only inside the
// minute that tick's time was coarsened to; anything else is the coarse time.
func TestCutOfFallsBackToTheCoarseTime(t *testing.T) {
	dealFixture(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	coarse := time.Date(2026, 10, 4, 18, 24, 0, 0, time.UTC)
	real := coarse.Add(15 * time.Second)

	assert.Equal(t, coarse, cutOf(p, 1, coarse), "no record")
	require.NoError(t, recordSHCut(p, 1, real))
	assert.Equal(t, real, cutOf(p, 1, coarse), "the recorded tick")
	assert.Equal(t, coarse, cutOf(p, 2, coarse), "another tick")
	assert.Equal(t, coarse.Add(time.Minute), cutOf(p, 1, coarse.Add(time.Minute)), "a record before the coarse time")
	require.NoError(t, recordSHCut(p, 1, coarse.Add(time.Minute)))
	assert.Equal(t, coarse, cutOf(p, 1, coarse), "a record past the coarse minute")
	dir, err := shDir(p)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, shCutFile), []byte("not json"), 0o600))
	assert.Equal(t, coarse, cutOf(p, 1, coarse), "a corrupt record")
}

// A cut-time file the settings check refuses (here, group and world readable)
// costs the card its sharper guard, never the tick itself.
func TestATickSurvivesARefusedCutFile(t *testing.T) {
	dealFixture(t)
	now := clockAt(t, time.Date(2026, 10, 4, 18, 24, 5, 0, time.UTC))
	retailDeal(t)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	dir, err := shDir(p)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(filepath.Join(dir, shCutFile), 0o644))
	*now = now.Add(3 * time.Hour)
	tick := dealRun(t, "tick")
	assert.Equal(t, "ticked", tick["state"])
	assert.Equal(t, true, tick["cut_time_not_recorded"])
}

// otherDigest is a digest that differs from d in its first byte, whatever
// that byte is: "00"+d[2:] equals d when d itself starts with 00 (1 run in
// 256), and the test then asked for the real anchor (evidencebook#941).
func otherDigest(d string) string {
	if strings.HasPrefix(d, "00") {
		return "01" + d[2:]
	}
	return "00" + d[2:]
}

func TestOtherDigestAlwaysDiffers(t *testing.T) {
	for _, d := range []string{"00" + strings.Repeat("ab", 31), "ff" + strings.Repeat("ab", 31), "01" + strings.Repeat("00", 31)} {
		got := otherDigest(d)
		assert.NotEqual(t, d, got)
		assert.Len(t, got, len(d))
	}
}

// A history card counts no sharing row and no dispute of one (#3416).
func TestCountedRowsLeavesSharingOut(t *testing.T) {
	v := xdealv1.StatusValue{
		Rows:     []xdealv1.StatusRow{{ID: "goods"}, {ID: "share_book", Kind: xdealv1.RowKindSharing}},
		Disputes: []xdealv1.StatusDispute{{Row: "share_book"}, {Row: "goods"}},
	}
	got := countedRows(v)
	assert.Equal(t, []xdealv1.StatusRow{{ID: "goods"}}, got.Rows)
	assert.Equal(t, []xdealv1.StatusDispute{{Row: "goods"}}, got.Disputes)
	assert.Len(t, v.Rows, 2, "the status value is not changed")
	assert.Equal(t, "share_book", v.Disputes[0].Row)
}
