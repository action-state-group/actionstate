package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/internal/plugin/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// request5 is a standard_history/5 request over subject, with a freshness of
// a log size of 1, or a pin when pin is not empty.
func request5(t *testing.T, subject evidencerequest.Subject, pin string) string {
	t.Helper()
	return requestFor(t, standardhistory.Derivation5, subject, pin)
}

// requestFor is request5 for another derivation.
func requestFor(t *testing.T, derivation string, subject evidencerequest.Subject, pin string) string {
	t.Helper()
	size := uint64(1)
	cov := evidencerequest.Coverage{MinFreshness: &evidencerequest.Freshness{Size: &size}}
	if pin != "" {
		cov = evidencerequest.Coverage{ExpectedPin: pin}
	}
	octets, err := evidencerequest.EncodeRequest(evidencerequest.Request{
		Subject: subject, Derivation: derivation, Profile: evidencerequest.ProfileID, Coverage: cov,
	}, evidencerequest.MediaTypeJSON)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "request.json")
	require.NoError(t, os.WriteFile(path, octets, 0o600))
	return path
}

// A holder of x-deal-v1 deals answers a standard_history/5 request with its
// own card as of the newest checkpoint: the signed envelope's artifact is the
// bytes `deal standard-history card` derives at that anchor, and it counts
// the same deals.
func TestRespondAnswersStandardHistory5OverV1Deals(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	reply := respondCard(t, request5(t, fullHistory, ""))
	require.NotNil(t, reply.Envelope, "an envelope, not a refusal")
	require.NoError(t, reply.Envelope.Verify())
	assert.Equal(t, standardhistory.Derivation5, reply.Envelope.Derivation)

	withSession(t, func(s *dealSession) {
		want, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation5)
		require.NoError(t, err)
		assert.Equal(t, want.Card, reply.Envelope.Artifact, "the same card the holder derives itself at that anchor")
		assert.Equal(t, want.AsOf.Anchor, reply.Envelope.Anchor.Digest)
		require.Len(t, want.Deals, 1)
	})
}

// Who is answered is the holder's declaration, as for /1: an undeclared holder
// does not serve the derivation, one that does not answer declines, a subject
// form /5 is not registered for is no such subject, and no tick is no anchor.
func TestRespondStandardHistory5RefusalsAreTheRightTokens(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	now := clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	request := request5(t, fullHistory, "")
	wrong := request5(t, evidencerequest.Subject{Kind: evidencerequest.SubjectCheckpoints}, "")

	assert.Equal(t, evidencebook.ReasonDerivationUnsupported, refusedWith(t, respondCard(t, request)), "undeclared")

	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--no-answer")
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, request)), "a node that opted out")
	assert.Equal(t, evidencebook.ReasonPolicyDeclined, refusedWith(t, respondCard(t, wrong)), "a holder that declines does not say which subjects it serves")

	dealRun(t, "standard-history", "declare", "--holder-kind", "node", "--answer")
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, request)), "no finished tick yet")

	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	require.NotNil(t, respondCard(t, request).Envelope)
	assert.Equal(t, evidencebook.ReasonNoSuchSubject, refusedWith(t, respondCard(t, wrong)))
}

// A /5 card is as of the newest checkpoint only: a pin on an older checkpoint,
// or on none, is a coverage the holder cannot satisfy (a signed refusal, not a
// failed command), and so is a declaration changed after the last checkpoint.
func TestRespondStandardHistory5ServesOnlyTheNewestAnchor(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	now := clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	first := respondCard(t, request5(t, fullHistory, ""))
	require.NotNil(t, first.Envelope)
	older := first.Envelope.Anchor.Digest

	pinned := respondCard(t, request5(t, fullHistory, older))
	require.NotNil(t, pinned.Envelope, "a pin on the newest anchor is answered")

	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	newest := respondCard(t, request5(t, fullHistory, ""))
	require.NotNil(t, newest.Envelope)
	require.NotEqual(t, older, newest.Envelope.Anchor.Digest)
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, request5(t, fullHistory, older))), "an older anchor")
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, request5(t, fullHistory, otherDigest(older)))), "no anchor")

	*now = now.Add(time.Hour)
	dealRun(t, "standard-history", "policy", "--months", "6")
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, request5(t, fullHistory, ""))), "a declaration changed after the last checkpoint")
}

// The data-caused ways a /5 card cannot be built are signed refusals with the
// tokens the spec names: a deal agreed after it was witnessed is no_such_subject
// (SH §11.2), an anchor that is not the newest or a store in the older layout
// is coverage_unsatisfiable, and any other error is a fault, not a refusal.
func TestV1CardRefusalTokens(t *testing.T) {
	late := agreedNoLaterThanWitnessed(t.Context(), func(context.Context, string, uint64, []string) (time.Time, bool, error) {
		return time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC), true, nil
	}, "book", "2026-12-05T12:00:00Z", []string{"ab"})
	require.Error(t, late)
	reason, ok := v1CardRefusal(late)
	assert.True(t, ok)
	assert.Equal(t, evidencebook.ReasonNoSuchSubject, reason)

	for _, err := range []error{errAnchorNotNewest, errNotMigratedForCard, shRefusal("x", errNotMigratedForCard)} {
		reason, ok = v1CardRefusal(err)
		assert.True(t, ok, err)
		assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, reason)
	}
	_, ok = v1CardRefusal(errors.New("disk"))
	assert.False(t, ok)
}

// An unfinished tick (one cut with no checkpoint, as a failed stamp leaves)
// after the newest finished one does not make the newest finished anchor an
// older one: the pin still gets its card.
func TestRespondStandardHistory5SkipsAnUnfinishedLastTick(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	now := clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	first := respondCard(t, request5(t, fullHistory, ""))
	require.NotNil(t, first.Envelope)

	withSession(t, func(s *dealSession) {
		var last int64
		var leaves string
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT tick, leaves FROM cadence_ticks ORDER BY tick DESC LIMIT 1`).Scan(&last, &leaves))
		_, err := s.db.ExecContext(t.Context(), `INSERT INTO cadence_ticks (tick, at, due_next, entry_seq, checkpoint_size, checkpoint, leaves) VALUES (?, ?, ?, 0, 0, x'', ?)`,
			last+1, cli.Clock().UTC().Format(time.RFC3339), cli.Clock().UTC().Add(time.Hour).Format(time.RFC3339), leaves)
		require.NoError(t, err)
	})
	pinned := respondCard(t, request5(t, fullHistory, first.Envelope.Anchor.Digest))
	require.NotNil(t, pinned.Envelope, "the newest finished checkpoint is still the anchor")
	assert.Equal(t, first.Envelope.Anchor.Digest, pinned.Envelope.Anchor.Digest)
}

// A /5 reply is signed only when no witness receipt can still arrive for what
// its card reads (evidencebook#1594): with a witness configured, the anchor
// and every earlier checkpoint need the witness's receipt, else the answer is
// a signed coverage_unsatisfiable. Once they are held, two replies to one pin
// and the holder's own card at that anchor carry the same octets.
func TestRespondStandardHistory5WaitsForTheWitnessReceipts(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	now := clockAt(t, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	request := request5(t, fullHistory, "")

	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, request)), "no receipt for any checkpoint")
	res := dealRun(t, "respond", "--request", request, "--requester", "the asking party", "--output", filepath.Join(t.TempDir(), "r.json"))
	assert.Contains(t, res["note"], "ask again after the next `deal tick`", "the refusal says what to do next")
	deliver(t, p, cadenceSize(t, p), key)
	first := respondCard(t, request)
	require.NotNil(t, first.Envelope, "every receipt is held")
	second := respondCard(t, request5(t, fullHistory, first.Envelope.Anchor.Digest))
	require.NotNil(t, second.Envelope)
	assert.Equal(t, first.Envelope.Artifact, second.Envelope.Artifact, "two replies to one pin carry one card")
	withSession(t, func(s *dealSession) {
		own, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation5)
		require.NoError(t, err)
		assert.Equal(t, own.Card, first.Envelope.Artifact, "the holder's own card at that anchor")
	})
}

// The first reply to the newest anchor keeps its card and the handover it was
// counted from, and every later reply to that pin is made from them: a witness
// receipt that changes after the first reply (here a same-witness receipt for
// the same checkpoint stating another registration time, and a witness that
// gains a later checkpoint is the newest anchor's own business) cannot change
// what the answered pin carries (evidencebook#1594). The handover kept still
// verifies against the pinned keys.
func TestRespondStandardHistory5KeepsTheFirstCardForAPin(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	now := clockAt(t, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	size := cadenceSize(t, p)
	deliverAt(t, p, size, key, now.Add(-30*time.Minute))

	first := respondCard(t, request5(t, fullHistory, ""))
	require.NotNil(t, first.Envelope)
	var keptHandover []byte
	withSession(t, func(s *dealSession) {
		cadence, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		stored, ok, err := s.storedV1Card(t.Context(), mustTick(t, cadence, 0), standardhistory.Derivation5)
		require.NoError(t, err)
		require.True(t, ok, "the first reply kept its card")
		assert.Equal(t, first.Envelope.Artifact, stored.Card)
		keptHandover, err = json.Marshal(stored.Handover)
		require.NoError(t, err)
	})

	// The same witness registers the checkpoint again at an earlier time: a
	// card built now would resolve other times, but the pin's card is the kept one.
	storeReceiptAt(t, p, size, key, now.Add(-50*time.Minute))
	withSession(t, func(s *dealSession) {
		cadence, cp, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		service, err := cli.ServiceID(cp)
		require.NoError(t, err)
		target, err := cli.OpenTarget(t.Context(), cp, cli.UseCLLRead)
		require.NoError(t, err)
		defer func() { require.NoError(t, target.Close()) }()
		receipt, ok, err := verifiedReceipt(t.Context(), cp, target.Log, service, size)
		require.NoError(t, err)
		require.True(t, ok)
		tickN := mustTick(t, cadence, 0).N
		_, err = cadence.Witnessed(t.Context(), tickN, *receipt)
		require.NoError(t, err)
		live, err := cadence.Handover(t.Context(), mustTick(t, cadence, 0).N)
		require.NoError(t, err)
		liveJSON, err := json.Marshal(live)
		require.NoError(t, err)
		assert.NotEqual(t, string(keptHandover), string(liveJSON), "a card built now would read the replacement receipt")
	})
	second := respondCard(t, request5(t, fullHistory, first.Envelope.Anchor.Digest))
	require.NotNil(t, second.Envelope)
	assert.Equal(t, first.Envelope.Artifact, second.Envelope.Artifact, "one card for one pin")
	assert.Equal(t, first.Envelope.ArtifactDigest, second.Envelope.ArtifactDigest)
	assert.Equal(t, first.Envelope.Anchor.Digest, second.Envelope.Anchor.Digest)
	// The holder's own export is the card the replies carried, with its deal
	// entries formed from the handover kept (evidencebook#1600).
	withSession(t, func(s *dealSession) {
		own, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation5)
		require.NoError(t, err)
		assert.Equal(t, first.Envelope.Artifact, own.Card, "the export carries the card the replies carried")
		assert.NotEmpty(t, own.Deals, "the deal entries are formed from the kept handover")
	})
	exported := filepath.Join(t.TempDir(), "card.json")
	dealRun(t, "standard-history", "card", "--derivation", "standard_history/5", "--out", exported)
	withSession(t, func(s *dealSession) {
		cadence, cp, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		stored, ok, err := s.storedV1Card(t.Context(), mustTick(t, cadence, 0), standardhistory.Derivation5)
		require.NoError(t, err)
		require.True(t, ok)
		again, err := json.Marshal(stored.Handover)
		require.NoError(t, err)
		assert.Equal(t, keptHandover, again, "the kept handover does not move with later receipts")
		witnesses, err := pinnedWitnessDirectory(cp)
		require.NoError(t, err)
		checkpointKey, err := cli.PrivateKey(cp.Checkpoint.Signing)
		require.NoError(t, err)
		_, err = evidencebook.VerifyHandover(stored.Handover, hex.EncodeToString(checkpointKey.Public().(ed25519.PublicKey)), witnesses)
		require.NoError(t, err, "the handover carried verifies")
	})

	// A policy written after the card was kept is not served for that anchor.
	dealRun(t, "standard-history", "policy", "--months", "6")
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, refusedWith(t, respondCard(t, request5(t, fullHistory, first.Envelope.Anchor.Digest))))
	dealRun(t, "standard-history", "policy", "--months", "3")

	// A new checkpoint is a new anchor: the older row is replaced by its first reply.
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliverAt(t, p, cadenceSize(t, p), key, now.Add(-10*time.Minute))
	third := respondCard(t, request5(t, fullHistory, ""))
	require.NotNil(t, third.Envelope)
	assert.NotEqual(t, first.Envelope.Anchor.Digest, third.Envelope.Anchor.Digest)
	withSession(t, func(s *dealSession) {
		var n int
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM deal_v1_cards`).Scan(&n))
		assert.Equal(t, 1, n, "only the newest anchor's card is kept")
	})
}

func mustTick(t *testing.T, c *evidencebook.Cadence, n uint64) evidencebook.CadenceTick {
	t.Helper()
	if n == 0 {
		last, ok, err := c.Last(t.Context())
		require.NoError(t, err)
		require.True(t, ok)
		n = last.N
	}
	tick, err := c.Get(t.Context(), n)
	require.NoError(t, err)
	return tick
}

// The handover's anchor and each earlier checkpoint it carries must have a
// receipt from every witness of one acceptable set; one missing anywhere is
// not settled, and a checkpoint a joined profile's own witness registered
// before it joined a host is settled by that witness alone.
func TestHandoverReceiptsHeld(t *testing.T) {
	r := func(urls ...string) []evidencebook.WitnessReceipt {
		var out []evidencebook.WitnessReceipt
		for _, u := range urls {
			out = append(out, evidencebook.WitnessReceipt{TSURL: u})
		}
		return out
	}
	both := [][]string{{"https://a", "https://b"}}
	h := evidencebook.Handover{Receipts: r("https://a", "https://b"), Witnessed: []evidencebook.HandoverCheckpoint{{Receipts: r("https://b", "https://a")}}}
	assert.True(t, handoverReceiptsHeld(h, both))
	h.Witnessed = append(h.Witnessed, evidencebook.HandoverCheckpoint{Receipts: r("https://a")})
	assert.False(t, handoverReceiptsHeld(h, both), "an earlier checkpoint lacks one witness")
	assert.False(t, handoverReceiptsHeld(evidencebook.Handover{Receipts: r("https://a")}, both), "the anchor lacks one witness")
	assert.False(t, handoverReceiptsHeld(evidencebook.Handover{}, both), "no receipt at all")

	joined := [][]string{{"https://host"}, {"https://own"}}
	old := evidencebook.Handover{Receipts: r("https://host"), Witnessed: []evidencebook.HandoverCheckpoint{{Receipts: r("https://own")}}}
	assert.True(t, handoverReceiptsHeld(old, joined), "the host's witness for the anchor, the profile's own for the checkpoints before the join")
	old.Witnessed = append(old.Witnessed, evidencebook.HandoverCheckpoint{Receipts: r("https://other")})
	assert.False(t, handoverReceiptsHeld(old, joined), "a checkpoint held by neither")
}

// The witness a receipt names is the profile's endpoint without a trailing
// slash, so the check compares it that way; a profile joined to a host waits
// on the host's witness alone, as its checkpoints are stamped through it only.
func TestConfiguredWitnessSetsAreTheOnesReceiptsName(t *testing.T) {
	p := cli.Profile{}
	got, err := configuredWitnessSets(p)
	require.NoError(t, err)
	assert.Empty(t, got, "no witness configured: no receipt can arrive")
	p.Checkpoint.Endpoint = "https://witness.example/"
	got, err = configuredWitnessSets(p)
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"https://witness.example"}}, got)
}
