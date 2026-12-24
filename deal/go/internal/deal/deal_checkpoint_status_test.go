package deal

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// storeFiles is every file under the deal store's directory, by path, with
// the SHA-256 of its bytes.
func storeFiles(t *testing.T, p cli.Profile) map[string]string {
	t.Helper()
	dir := filepath.Dir(p.Connection.Database)
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		files[path] = hex.EncodeToString(sum[:])
		return nil
	}))
	require.NotEmpty(t, files)
	return files
}

// checkpointStatusOf runs the status read and checks it changed no byte of
// the store.
func checkpointStatusOf(t *testing.T, dealID string) map[string]any {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	before := storeFiles(t, p)
	out := dealRun(t, "checkpoint", "status", "--deal", dealID)
	assert.Equal(t, before, storeFiles(t, p), "the read changes no file under the store")
	return out
}

// latestDealCheckpoint is the deal log's latest stored checkpoint.
func latestDealCheckpoint(t *testing.T, p cli.Profile, dealID string) (string, checkpoint.Record) {
	t.Helper()
	p.LogID = dealLogID(dealID)
	target, err := cli.OpenTarget(t.Context(), p, cli.UseCLLRead)
	require.NoError(t, err)
	defer func() { require.NoError(t, target.Close()) }()
	state, err := target.Log.LoadCLL(t.Context())
	require.NoError(t, err)
	require.NotNil(t, state.Checkpoint)
	record, err := checkpoint.ParseRecord(state.Checkpoint.Bytes)
	require.NoError(t, err)
	sum := sha256.Sum256(state.Checkpoint.Bytes)
	return hex.EncodeToString(sum[:]), record
}

// The status follows the deal checkpoint through the cadence: scheduled,
// pending while the witness is down, then witnessed once a receipt is
// stored. It never reaches the witness, never cuts a checkpoint, and changes
// no byte of the store.
func TestDealCheckpointStatusFollowsTheWitness(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, connections := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	dealID := retailDeal(t)

	status := checkpointStatusOf(t, dealID)
	id, record := latestDealCheckpoint(t, p, dealID)
	assert.Equal(t, dealID, status["deal_id"])
	assert.Equal(t, "deal/"+dealID, status["log_id"])
	cp := status["checkpoint"].(map[string]any)
	assert.Equal(t, id, cp["id"], "the checkpoint is named by the SHA-256 of its signed statement")
	assert.EqualValues(t, record.MMRSize, cp["mmr_size"])
	assert.Equal(t, record.Root, cp["root"])
	assert.Equal(t, record.Timestamp.UTC().Format("2006-01-02T15:04:05Z"), cp["at"])
	assert.EqualValues(t, mmrLeafCount(record.MMRSize), cp["entries"], "the log entries the checkpoint covers")
	assert.GreaterOrEqual(t, status["log_entries"].(float64), cp["entries"].(float64), "the log head is at or past the checkpoint")
	assert.Equal(t, "scheduled", status["witness"].(map[string]any)["state"], "not in a tick yet")

	tick := dealRun(t, "tick")
	require.Equal(t, "ticked", tick["state"])
	reached := connections.Load()
	id, record = latestDealCheckpoint(t, p, dealID)
	status = checkpointStatusOf(t, dealID)
	assert.Equal(t, id, status["checkpoint"].(map[string]any)["id"])
	witness := status["witness"].(map[string]any)
	assert.Equal(t, "pending", witness["state"], "the witness is down")
	assert.NotEmpty(t, witness["reason"])
	assert.NotEmpty(t, witness["text"])

	deliver(t, p, cadenceSize(t, p), key)
	status = checkpointStatusOf(t, dealID)
	witness = status["witness"].(map[string]any)
	assert.Equal(t, "witnessed", witness["state"])
	assert.Equal(t, "all", witness["extent"], "the tick holds this very checkpoint")
	assert.EqualValues(t, record.MMRSize, witness["witnessed_mmr_size"])
	assert.NotEmpty(t, witness["tick_at"])
	assert.Equal(t, reached, connections.Load(), "the status reads never contact the witness")
	again, _ := latestDealCheckpoint(t, p, dealID)
	assert.Equal(t, id, again, "the status reads never cut a checkpoint")
}

// Without a witness the state says so.
func TestDealCheckpointStatusWithoutAWitness(t *testing.T) {
	dealFixture(t)
	dealID := retailDeal(t)
	status := checkpointStatusOf(t, dealID)
	require.NotNil(t, status["checkpoint"])
	assert.Equal(t, map[string]any{"state": "not_configured"}, status["witness"])
}

// A deal profile without a checkpoint key is refused by every deal
// command, read-only ones included: its shelf signs each deal log's
// checkpoints (capsule-cli#242 note §7.4). The message names the fix, and
// the profile works again once the key is back.
func TestADealProfileWithoutACheckpointKeyIsRefused(t *testing.T) {
	dealFixture(t)
	dealID := retailDeal(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	key := p.Checkpoint.Signing
	p.Checkpoint.Signing = cli.Secret{}
	require.NoError(t, cli.SaveProfile(p, true))
	for _, args := range [][]string{
		{"open", "--input", filepath.Join(retailDemo, "open.json")},
		{"list", "--json"},
		{"checkpoint", "status", "--deal", dealID},
		{"tick"},
	} {
		_, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
		require.Error(t, err, "%v", args)
		assert.Contains(t, err.Error(), "--checkpoint-signing-key-file", "%v", args)
		assert.Contains(t, err.Error(), "--checkpoint-trusted-key", "%v", args)
	}
	p.Checkpoint.Signing = key
	require.NoError(t, cli.SaveProfile(p, true))
	status := checkpointStatusOf(t, dealID)
	assert.NotNil(t, status["checkpoint"])
}

// A read_only profile reads the status; the same profile cannot seal.
func TestDealCheckpointStatusOnAReadOnlyProfile(t *testing.T) {
	dealFixture(t)
	dealID := retailDeal(t)
	writable := checkpointStatusOf(t, dealID)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.ReadOnly = true
	require.NoError(t, cli.SaveProfile(p, true))
	assert.Equal(t, writable, checkpointStatusOf(t, dealID))
	_, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"hi"}`))
	assert.ErrorIs(t, err, cli.ErrReadOnlyCLL, "the profile is read-only")
}

// An unknown deal is an input error, and the read still writes nothing.
func TestDealCheckpointStatusOfAnUnknownDeal(t *testing.T) {
	dealFixture(t)
	retailDeal(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	before := storeFiles(t, p)
	_, err = invoke(t, "", "--profile", "deal", "deal", "checkpoint", "status", "--deal", "deal-0000000000000000")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown deal")
	assert.Equal(t, before, storeFiles(t, p))
}

// Opening a log that does not exist fails with the log's error; its cleanup
// never calls Close on the failed open's typed nil.
func TestOpenTargetOnAMissingLogFailsCleanly(t *testing.T) {
	dealFixture(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.LogID = dealLogID("deal-0000000000000000")
	require.NotPanics(t, func() {
		_, err = cli.OpenTarget(t.Context(), p, cli.UseCLLRead)
	})
	require.Error(t, err)
}

// `deal checkpoint status` on an x-deal-v1 deal reads the holder's deal book
// and its witness state from the cadence's stamps
// (docs/design/2568-v1-history.md section 5), changing no file and calling no
// witness: pending once a stamp binds the checkpoint (agreeing stamps the
// first), witnessed all once its receipt verifies, part when the book
// moved on, all again when a later stamp witnesses an unchanged book, and
// unverified under another pinned key.
func TestV1CheckpointStatusFollowsTheStamps(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, connections := countingWitness(t)
	h := agreedBoth(t, oneForum)
	h.buyer.act(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	witnessOf := func() map[string]any {
		t.Helper()
		before := connections.Load()
		out := checkpointStatusOf(t, h.dealID)["witness"].(map[string]any)
		assert.Equal(t, before, connections.Load(), "the status read never contacts the witness")
		return out
	}

	status := checkpointStatusOf(t, h.dealID)
	assert.Equal(t, h.dealID, status["deal_id"])
	assert.Regexp(t, `^deal/[0-9a-f]{32}$`, status["log_id"], "the deal book's own log")
	assert.EqualValues(t, 1, status["log_entries"], "the agreement")
	cp := status["checkpoint"].(map[string]any)
	assert.EqualValues(t, 1, cp["entries"])
	// Agreeing stamped the book's first checkpoint already.
	pending := witnessOf()
	assert.Equal(t, "pending", pending["state"], "a stamp binds it, no receipt yet")
	assert.NotNil(t, pending["tick"])

	// A later stamp of the unchanged book holds no fact for it, yet covers
	// it: its receipt witnesses the latest checkpoint.
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	witnessLastStamp(t, endpoint, key, cli.Clock().UTC().Truncate(time.Second))
	all := witnessOf()
	assert.Equal(t, "witnessed", all["state"])
	assert.Equal(t, "all", all["extent"])
	assert.EqualValues(t, cp["mmr_size"], all["witnessed_mmr_size"])
	assert.NotEmpty(t, all["tick_at"])

	// The book moves on: its new checkpoint is pending, the earlier one witnessed.
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	part := witnessOf()
	assert.Equal(t, "witnessed", part["state"])
	assert.Equal(t, "part", part["extent"])
	assert.EqualValues(t, cp["mmr_size"], part["witnessed_mmr_size"], "the earlier checkpoint")
	assert.Equal(t, "pending", part["current"].(map[string]any)["state"])

	// An interrupted append (a record stored above the book's log): proving
	// the part would open the book and finish it, so the read shows the
	// latest checkpoint's own state and writes nothing.
	db := openWritableDB(t)
	_, err = db.Exec(`INSERT INTO book_records (book_id, seq, record_id, header, capsule, envelope)
		SELECT book_id, seq + 1, ?, header, capsule, envelope FROM book_records WHERE book_id = ? ORDER BY seq DESC LIMIT 1`,
		strings.Repeat("ab", 32), status["log_id"])
	require.NoError(t, err)
	require.NoError(t, db.Close())
	// The first opener after a writer closes rebuilds SQLite's -shm index,
	// which holds no data; a plain read does that before the snapshot.
	var n int
	db = openWritableDB(t)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM book_records`).Scan(&n))
	require.NoError(t, db.Close())
	before := storeFiles(t, p)
	withPending := witnessOf()
	assert.Equal(t, before, storeFiles(t, p), "the read finishes no interrupted append")
	assert.Equal(t, "pending", withPending["state"], "no part while an append is pending")
	assert.Nil(t, withPending["extent"])
	db = openWritableDB(t)
	_, err = db.Exec(`DELETE FROM book_records WHERE record_id = ?`, strings.Repeat("ab", 32))
	require.NoError(t, err)
	require.NoError(t, db.Close())
	db = openWritableDB(t)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM book_records`).Scan(&n))
	require.NoError(t, db.Close())
	assert.Equal(t, "part", witnessOf()["extent"])

	// The part rests on the book's consistency proofs from the witnessed
	// checkpoint to the latest: a chain that does not start at a fact of the
	// book, or does not reach the latest, shows no part.
	withSession(t, func(s *dealSession) {
		cad, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		var agreementID string
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT own_agreement_id FROM deal_v1 WHERE deal_id = ?`, h.dealID).Scan(&agreementID))
		var witnessed, latest evidencebook.Checkpoint
		require.NoError(t, eachStampProof(t.Context(), cad, agreementID, func(_ evidencebook.CadenceTick, _ evidencebook.StampProof, v evidencebook.VerifiedStampProof) (bool, error) {
			if latest.Statement == nil {
				latest = v.BookCheckpoint
			}
			if v.BookCheckpoint.TreeSize < latest.TreeSize {
				witnessed = v.BookCheckpoint
				return true, nil
			}
			return false, nil
		}))
		require.NotNil(t, witnessed.Statement)
		ok, err := v1WitnessedBefore(t.Context(), cad, agreementID, witnessed, latest.Statement)
		require.NoError(t, err)
		assert.True(t, ok, "the book's own chain")
		ok, err = v1WitnessedBefore(t.Context(), cad, agreementID, latest, latest.Statement)
		require.NoError(t, err)
		assert.False(t, ok, "no checkpoint extends itself")
		ok, err = v1WitnessedBefore(t.Context(), cad, agreementID, witnessed, witnessed.Statement)
		require.NoError(t, err)
		assert.False(t, ok, "a chain that does not reach the latest")
		other := witnessed
		other.Statement = append([]byte(nil), witnessed.Statement...)
		other.Statement[len(other.Statement)-1] ^= 1
		ok, err = v1WitnessedBefore(t.Context(), cad, agreementID, other, latest.Statement)
		require.NoError(t, err)
		assert.False(t, ok, "a checkpoint that is not one of the book's")
	})

	witnessLastStamp(t, endpoint, key, cli.Clock().UTC().Truncate(time.Second))
	assert.Equal(t, "all", witnessOf()["extent"], "the new checkpoint witnessed")

	// Another pinned key: the receipts held no longer verify.
	other, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	p.Checkpoint.PublicKey = hex.EncodeToString(other)
	require.NoError(t, cli.SaveProfile(p, true))
	assert.Equal(t, map[string]any{"state": "unverified"}, witnessOf())

	p.Checkpoint.PublicKey = hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	// The witness refuses the next one for good: said first, and the part it
	// witnessed stays beside it (evidencebook#2894).
	held := witnessOf()
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(t.TempDir(), "r.json"))
	clockAt(t, cli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	refuseLatestDelivery(t, p, "witness returned HTTP 400: "+cli.WitnessFailureBody(409)+causeRearmed+causeNotReanchored+"the witness's last accepted checkpoint is not this log's")
	got := witnessOf()
	assert.Equal(t, "refused", got["state"])
	assert.Equal(t, "part", got["extent"])
	assert.Equal(t, held["witnessed_mmr_size"], got["witnessed_mmr_size"])
	assert.Equal(t, held["tick"], got["tick"])
	assert.Equal(t, held["tick_at"], got["tick_at"])
}

// What else the v1 status says: not_configured without a witness, the same
// answer on a read-only profile, a refusal before the holder's agreement,
// an interrupted agreement, and the other read verbs still refusing an
// x-deal-v1 deal.
func TestV1CheckpointStatusEdges(t *testing.T) {
	h := auditDeal(t)
	status := checkpointStatusOf(t, h.dealID)
	assert.Equal(t, map[string]any{"state": "not_configured"}, status["witness"])
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.ReadOnly = true
	require.NoError(t, cli.SaveProfile(p, true))
	assert.Equal(t, status, checkpointStatusOf(t, h.dealID), "a read-only profile reads the same")
	_, err = invoke(t, "", "--profile", "deal", "deal", "disclosures", "--deal", h.dealID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not served for x-deal-v1 deals yet", "the other read verbs keep their refusal")

	// An append interrupted after the record was stored, before the book's
	// log took it: opening the book would finish it (capsule-evidence
	// go/store/book.go commits stored records on open); the status read
	// never opens the book, so it writes nothing.
	db := openWritableDB(t)
	_, err = db.Exec(`INSERT INTO book_records (book_id, seq, record_id, header, capsule, envelope)
		SELECT book_id, seq + 1, ?, header, capsule, envelope FROM book_records WHERE book_id = ? ORDER BY seq DESC LIMIT 1`,
		strings.Repeat("ab", 32), status["log_id"])
	require.NoError(t, err)
	require.NoError(t, db.Close())
	before := storeFiles(t, p)
	interrupted := checkpointStatusOf(t, h.dealID)
	assert.Equal(t, before, storeFiles(t, p), "the read finishes no interrupted append")
	assert.Equal(t, status["checkpoint"], interrupted["checkpoint"])
	_, err = openWritableDB(t).Exec(`DELETE FROM book_records WHERE record_id = ?`, strings.Repeat("ab", 32))
	require.NoError(t, err)

	// An agreement interrupted after its book was named (deal/go/book.go
	// names the log before it stores the agreement) has no book yet.
	p.ReadOnly = false
	require.NoError(t, cli.SaveProfile(p, true))
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET own_agreement_id = '' WHERE deal_id = ?`, h.dealID)
		require.NoError(t, err)
	})
	_, err = invoke(t, "", "--profile", "deal", "deal", "checkpoint", "status", "--deal", h.dealID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no deal book of yours yet", "an interrupted agreement")

	seller := newV1Side(t)
	offerFile := filepath.Join(t.TempDir(), "offer.json")
	dealID := dealRun(t, "offer", "--input", writeJSON(t, oneForum(seller.party.signer)), "--out", offerFile)["deal_id"].(string)
	newV1Side(t)
	dealRun(t, "receive", offerFile)
	p, err = cli.LoadProfile("deal")
	require.NoError(t, err)
	before = storeFiles(t, p)
	_, err = invoke(t, "", "--profile", "deal", "deal", "checkpoint", "status", "--deal", dealID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no deal book of yours yet")
	assert.Equal(t, before, storeFiles(t, p))
}

// A witness that refuses a later checkpoint as not continuing, for good, is
// said first; what it witnessed before stays beside it (evidencebook#2894).
func TestDealCheckpointStatusSaysTheWitnessRefuses(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	now := clockAt(t, time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC))
	dealID := retailDeal(t)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliver(t, p, cadenceSize(t, p), key)
	assert.Equal(t, "witnessed", checkpointStatusOf(t, dealID)["witness"].(map[string]any)["state"])

	*now = now.Add(2 * time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	refused := func(cause string) { refuseLatestDelivery(t, p, cause) }
	conflict := "witness returned HTTP 400: " + cli.WitnessFailureBody(409)
	refused(conflict)
	assert.Equal(t, "witnessed", checkpointStatusOf(t, dealID)["witness"].(map[string]any)["state"], "a first refusal is sent once more")
	refused(conflict + causeRearmed + causeNotReanchored + "the witness's last accepted checkpoint is not an earlier one")
	got := checkpointStatusOf(t, dealID)["witness"].(map[string]any)
	assert.Equal(t, "refused", got["state"])
	assert.Equal(t, witnessRefusedText, got["text"])
	assert.Equal(t, "all", got["extent"], "what was witnessed is still shown")

	// A profile with a witness and no cadence log delivers nothing, so
	// nothing is refused, and the command changes neither it nor the store.
	bare := p
	bare.LogID = ""
	require.NoError(t, cli.SaveProfile(bare, true))
	saved, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"state": "not_configured"}, checkpointStatusOf(t, dealID)["witness"])
	after, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	assert.Equal(t, saved, after)
	require.NoError(t, cli.SaveProfile(p, true))
}

// Which answer stands: the one for the largest checkpoint that has a receipt
// or a refusal for good; a re-anchored refusal lets later ones through.
func TestWitnessRefuses(t *testing.T) {
	conflict := "witness returned HTTP 400: " + cli.WitnessFailureBody(409)
	row := func(size uint64, cause string, receipt bool) cll.WitnessState {
		w := cll.WitnessState{WitnessID: "w", CheckpointSize: size, Attempts: 2, Permanent: cause != "", LastError: cause, Marks: marksFromCause(cause)}
		if receipt {
			w.Receipt = &cll.WitnessReceiptState{}
		}
		return w
	}
	final := conflict + causeRearmed + causeNotReanchored + "the witness's last accepted checkpoint is not this log's"
	for name, c := range map[string]struct {
		rows []cll.WitnessState
		want bool
	}{
		"nothing sent":                         {nil, false},
		"refused for good":                     {[]cll.WitnessState{row(1, "", true), row(3, final, false)}, true},
		"a later one not yet tried":            {[]cll.WitnessState{row(3, final, false), row(4, "", false)}, true},
		"a later receipt":                      {[]cll.WitnessState{row(4, "", true), row(3, final, false)}, false},
		"a later receipt that does not verify": {[]cll.WitnessState{row(3, final, false), {WitnessID: "w", CheckpointSize: 4, Receipt: &cll.WitnessReceiptState{EntryHash: "bad"}}}, true},
		"to be proved again":                   {[]cll.WitnessState{row(3, conflict+causeRearmed+"; the witness last accepted mmr_size 1 root "+strings.Repeat("ab", 32), false)}, false},
		"given up for another reason":          {[]cll.WitnessState{row(3, conflict+causeRearmed+causeNotReanchored+"the witness's receipt for the re-anchor did not verify", false)}, false},
		"a later one re-anchored":              {[]cll.WitnessState{row(3, final, false), row(4, conflict+causeRearmed+causeReanchored, false)}, false},
		"re-anchored, listed first":            {[]cll.WitnessState{row(4, conflict+causeRearmed+causeReanchored, false), row(3, final, false)}, false},
		"to be sent again":                     {[]cll.WitnessState{row(3, conflict, false)}, false},
		"re-anchored":                          {[]cll.WitnessState{row(3, conflict+causeRearmed+causeReanchored, false)}, false},
		"another witness's":                    {[]cll.WitnessState{{WitnessID: "other", CheckpointSize: 3, Permanent: true, LastError: final, Marks: marksFromCause(final)}}, false},
	} {
		assert.Equal(t, c.want, witnessRefuses(c.rows, "w", DealDefaultWitness, func(w cll.WitnessState) bool { return w.Receipt.EntryHash == "" }), name)
	}
}

// refuseLatestDelivery marks the cadence log's latest delivery as the witness
// refusing it, with the cause capsule-cli would keep on the row.
func refuseLatestDelivery(t *testing.T, p cli.Profile, cause string) {
	t.Helper()
	service, err := cli.ServiceID(p)
	require.NoError(t, err)
	size := cadenceSize(t, p)
	target, err := openOwnedTarget(t.Context(), p, cli.UseCLL, &dealStoreLock{held: true})
	require.NoError(t, err)
	defer func() { require.NoError(t, target.Close()) }()
	state, err := target.Log.GetWitness(t.Context(), service, size)
	require.NoError(t, err)
	next := state
	next.Attempts++
	next.Permanent = true
	next.LastError = cause
	next.Marks = marksFromCause(cause)
	require.NoError(t, target.Log.CommitWitness(t.Context(), state.Attempts, next))
}
