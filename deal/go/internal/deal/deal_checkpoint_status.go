package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	aacwitness "github.com/action-state-group/agent-action-capsule/go/witness"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/spf13/cobra"
)

// dealCheckpointCommands groups the deal log's checkpoint reads.
func dealCheckpointCommands() *cobra.Command {
	group := &cobra.Command{Use: "checkpoint", Short: "Read a deal log's checkpoints (read-only)"}
	group.AddCommand(dealCheckpointStatusCommand(), dealCheckpointProofCommand())
	return group
}

func dealCheckpointStatusCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "status", Short: "The deal log's latest checkpoint, the log head it covers, and its stored witness state; read-only: never seals, cuts a checkpoint or contacts the witness", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		dealID, _ := c.Flags().GetString("deal")
		if dealID == "" {
			return cli.InputError("--deal is required: " + dealIDHint)
		}
		if !dealIDPattern.MatchString(dealID) {
			return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
		}
		// One read session: an x-deal-v1 deal is told apart before any deal
		// log is opened, and a v0 deal's log opens in the same session, so
		// the shelf is opened and locked once (docs/design/2568-v1-history.md
		// section 5).
		s, err := openDealReadFor(c.Context(), p, dealID)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		var out map[string]any
		if v1, err := s.isV1Deal(c.Context(), dealID); err != nil {
			return err
		} else if v1 {
			out, err = s.v1CheckpointStatus(c.Context(), s.p, dealID)
			if err != nil {
				return err
			}
			return cli.Output(c, out)
		}
		if err = s.openDealLogRead(c.Context(), s.p, dealID); err != nil {
			return err
		}
		out, err = s.checkpointStatus(c.Context(), dealID)
		if err != nil {
			return err
		}
		return cli.Output(c, out)
	}}
	cmd.Flags().String("deal", "", "Deal id")
	return cmd
}

// openDealSessionRead opens the deal store and a known deal's own log for
// reading only. It provisions nothing in the store and never migrates. On a
// migrated store the shelf it opens finds its tables already there, so the
// read changes no row and serves a read-only store file too; only the
// shelf's lock file, beside the store, is created if no writer has made it.
// An unmigrated store is refused before the shelf is opened. It uses the
// store's own handle (sqliteConnection), which closes last, so SQLite's -wal
// and -shm files are left as the read found them. Holding the shelf's lock,
// the read never sees a step half sealed.
func openDealSessionRead(ctx context.Context, p cli.Profile, dealID string) (_ *dealSession, err error) {
	s, err := openDealReadFor(ctx, p, dealID)
	if err != nil {
		return nil, err
	}
	if err = s.openDealLogRead(ctx, s.p, dealID); err != nil {
		return nil, errors.Join(err, s.close())
	}
	return s, nil
}

// openDealLogRead opens a known x-deal-v0 deal's own log for reading on a
// session openDealStoreRead opened; an x-deal-v1 deal, which has no such log,
// is refused for the verbs that read one.
func (s *dealSession) openDealLogRead(ctx context.Context, p cli.Profile, dealID string) (err error) {
	steps, err := s.index.stepCount(ctx, dealID)
	if err != nil && !strings.Contains(err.Error(), "no such table") {
		return err
	}
	if steps == 0 {
		if v1, verr := s.isV1Deal(ctx, dealID); verr == nil && v1 {
			return cli.InputError("deal " + dealID + " is an x-deal-v1 deal: this command is not served for x-deal-v1 deals yet")
		}
		return cli.InputError("unknown deal: " + dealID)
	}
	s.dp = p
	s.dp.LogID = dealLogID(dealID)
	if x, ok := s.index.(shelfDealIndex); ok {
		legacy, err := x.isLegacy(ctx, dealID)
		if err != nil {
			return err
		}
		s.onBook = !legacy
	}
	use := cli.UseCLLRead
	if s.onBook {
		// A book deal's steps are re-verified from its records' originals.
		use = cli.UseRead
	}
	s.t, err = cli.OpenTarget(ctx, s.dp, use)
	return err
}

// runDealRead is runDeal over a read session (openDealSessionRead): the deal
// is loaded as the store holds it, and nothing is written, cut or migrated.
func runDealRead(c *cobra.Command, _ bool, fn func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error) (err error) {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	dealID, _ := c.Flags().GetString("deal")
	if dealID == "" {
		return cli.InputError("--deal is required: " + dealIDHint)
	}
	if !dealIDPattern.MatchString(dealID) {
		return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
	}
	ctx := c.Context()
	s, err := openDealSessionRead(ctx, p, dealID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	err = s.db.QueryRowContext(ctx, `SELECT deal_key FROM deal_keys WHERE deal_id=?`, dealID).Scan(&s.dkey)
	if errors.Is(err, sql.ErrNoRows) {
		if v1, verr := s.isV1Deal(ctx, dealID); verr == nil && v1 {
			return cli.InputError("deal " + dealID + " is an x-deal-v1 deal: this command is not served for x-deal-v1 deals yet")
		}
		return cli.InputError("unknown deal: " + dealID)
	}
	if err != nil {
		return err
	}
	events, err := s.load(ctx, dealID)
	if err != nil {
		return err
	}
	return fn(ctx, s, dealID, events)
}

// errNotCovered is a read session's answer when the deal's latest checkpoint
// does not cover its last step: a writer would cut one, a read cannot.
var errNotCovered = errors.New("no checkpoint covers the deal's last step yet")

// openDealStoreRead is openDealSessionRead without a deal: the store's
// handle, holding its shelf (and so its lock: a read waits for a step being
// sealed, never for a tick's sleep), and no log opened. A read session
// never migrates and is no writer (HoldsPluginStore); a store no build with
// the shelf has opened yet is refused, untouched, until a deal command has
// run on a writable profile.
func openDealStoreRead(ctx context.Context, p cli.Profile) (_ *dealSession, err error) {
	if p.Type != "sqlite" {
		return nil, cli.InputError("deal commands need a sqlite profile; create one with `deal init`")
	}
	dbPath, err := filepath.Abs(p.Connection.Database)
	if err != nil {
		return nil, err
	}
	if _, err = os.Stat(dbPath); err != nil {
		return nil, cli.InputError("deal store does not exist; run `deal init`")
	}
	if err = checkSHOwner(p); err != nil {
		return nil, err
	}
	s := &dealSession{p: p, shared: true}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.close())
		}
	}()
	// The read seals nothing: without the profile's signing key, the shelf
	// gets a key of its own that it never uses.
	if s.key, err = cli.PrivateKey(p.Signing); err != nil || s.key == nil {
		if _, s.key, err = ed25519.GenerateKey(rand.Reader); err != nil {
			return nil, err
		}
	}
	keys, err := cli.ParseKeys(append(append([]string{}, p.TrustedKeys...), hex.EncodeToString(s.key.Public().(ed25519.PublicKey))))
	if err != nil {
		return nil, err
	}
	// A record verifies under the profile's trusted keys only, as a writer
	// verifies it, never under the read's own unused key.
	if s.keys, err = cli.ParseKeys(p.TrustedKeys); err != nil {
		return nil, err
	}
	if s.db, _, err = cli.SqliteConnection(p); err != nil {
		return nil, err
	}
	// An unmigrated store is refused before anything is opened on it, so the
	// refusal leaves the file as it was.
	var marked int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'deal_shelf'`).Scan(&marked); err != nil {
		return nil, err
	}
	if marked == 0 {
		var steps int
		if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'deal_steps'`).Scan(&steps); err != nil {
			return nil, err
		}
		if steps > 0 {
			return nil, cli.InputError("the deal store has not moved onto its shelf yet: run any deal command on its writable profile once, then read it again")
		}
	}
	originals, err := dealOriginals(p, s.db, keys)
	if err != nil {
		return nil, err
	}
	if err = s.openShelf(ctx, dbPath, originals); err != nil {
		return nil, err
	}
	s.originals = originals
	s.index = s.books()
	return s, nil
}

// checkpointStatus is the deal log's latest checkpoint and where it stands
// with the witness, from what the store holds. A deal with no checkpoint yet
// has checkpoint and witness null.
func (s *dealSession) checkpointStatus(ctx context.Context, dealID string) (map[string]any, error) {
	state, err := s.t.Log.LoadCLL(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := s.logEntries(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"deal_id": dealID, "log_id": s.dp.LogID, "log_entries": len(entries), "checkpoint": nil, "witness": nil}
	if state.Checkpoint == nil {
		return out, nil
	}
	statement := state.Checkpoint.Bytes
	record, err := checkpoint.ParseRecord(statement)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(statement)
	out["checkpoint"] = map[string]any{
		"id": hex.EncodeToString(sum[:]), "at": record.Timestamp.UTC().Format(time.RFC3339),
		"mmr_size": record.MMRSize, "entries": mmrLeafCount(record.MMRSize), "root": record.Root,
	}
	cadence, err := s.dealWitnessState(ctx, dealID, statement)
	if err != nil {
		return nil, err
	}
	if cadence, err = s.registeredOnly(ctx, s.p, cadence); err != nil {
		return nil, err
	}
	if out["witness"], err = s.refusalFirst(ctx, s.p, witnessStatus(cadence)); err != nil {
		return nil, err
	}
	return out, nil
}

// v1CheckpointStatus is checkpointStatus for an x-deal-v1 deal: the holder's
// deal book, its latest checkpoint and where that checkpoint stands with the
// witness, in the same shape. The deal's rows are read with plain queries
// (never v1DealOf, whose store open creates tables), the book's records with
// the shelf's record listing and its latest checkpoint through the read
// target v0 uses, so the read never opens the book (whose open finishes an
// interrupted append) and provisions nothing. A deal with no agreement of the
// holder's has no book yet and is refused, even when an interrupted agreement
// left its log id (deal/go/book.go names the log before it stores the
// agreement).
func (s *dealSession) v1CheckpointStatus(ctx context.Context, p cli.Profile, dealID string) (map[string]any, error) {
	var logID, agreementID sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT v.own_log_id, d.own_agreement_id FROM deal_versions v LEFT JOIN deal_v1 d ON d.deal_id = v.deal_id WHERE v.deal_id = ?`, dealID).Scan(&logID, &agreementID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, cli.InputError("unknown deal: " + dealID)
	}
	if err != nil {
		return nil, err
	}
	if !agreementID.Valid || agreementID.String == "" || logID.String == "" {
		return nil, cli.InputError("deal " + dealID + " has no deal book of yours yet: it opens at your agreement")
	}
	read, err := s.shelf.Records(ctx, logID.String)
	if err != nil {
		return nil, err
	}
	s.dp = p
	s.dp.LogID = logID.String
	if s.t, err = cli.OpenTarget(ctx, s.dp, cli.UseRead); err != nil {
		return nil, err
	}
	state, err := s.t.Log.LoadCLL(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"deal_id": dealID, "log_id": logID.String, "log_entries": len(read.Records), "checkpoint": nil, "witness": nil}
	if state.Checkpoint == nil {
		return out, nil
	}
	statement := state.Checkpoint.Bytes
	record, err := checkpoint.ParseRecord(statement)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(statement)
	out["checkpoint"] = map[string]any{
		"id": hex.EncodeToString(sum[:]), "at": record.Timestamp.UTC().Format(time.RFC3339),
		"mmr_size": record.MMRSize, "entries": mmrLeafCount(record.MMRSize), "root": record.Root,
	}
	witness, err := s.v1WitnessStatus(ctx, agreementID.String, statement, read.Pending[logID.String] > 0)
	if err != nil {
		return nil, err
	}
	if out["witness"], err = s.refusalFirst(ctx, s.p, witness); err != nil {
		return nil, err
	}
	return out, nil
}

// v1WitnessStatus is where a deal book's latest checkpoint (its signed
// statement) stands with the witness, read from the cadence's stamps
// (docs/design/2568-v1-history.md section 5). On a migrated store every tick
// is a stamp, whose receipt the cadence chain v0 reads does not index, so the
// stamps are walked from the newest (eachStampProof, as `deal checkpoint
// proof` walks them):
//   - a stamp binding this very statement with a receipt that verifies under
//     the profile's pinned witness: witnessed, extent all;
//   - else, the newest stamp binding it holds receipts, none verifying (a
//     changed pin, a tampered receipt): unverified; holds none yet: pending,
//     with its tick; no stamp binds it yet: scheduled;
//   - and when it is not witnessed but the newest stamp binding an earlier
//     checkpoint of the book has a verifying receipt, and the book's
//     consistency proofs chain that checkpoint to this one
//     (v1WitnessedBefore): witnessed, extent part, with the state above as
//     current; while an interrupted append is pending, the state above.
//
// The words are witnessStatus's; it reads only the local store and contacts
// no witness.
func (s *dealSession) v1WitnessStatus(ctx context.Context, agreementID string, statement []byte, pending bool) (map[string]any, error) {
	if service, err := cli.ServiceID(s.p); err != nil || service == "" {
		return map[string]any{"state": "not_configured"}, err
	}
	cad, _, err := s.cadenceOf(ctx)
	if err != nil {
		return nil, err
	}
	dir, err := pinnedWitnessDirectory(s.p)
	if err != nil {
		return nil, err
	}
	// verified is a receipt that verifies and asserts continuity;
	// registered, one that verifies and asserts none.
	verifies := func(shelfCheckpoint []byte) (verified, registered, held bool, err error) {
		receipts, err := cad.Receipts(ctx, shelfCheckpoint)
		if err != nil {
			return false, false, false, err
		}
		for _, rc := range receipts {
			if check, _, err := evidencebook.VerifyWitnessReceipt(shelfCheckpoint, rc, dir); err == nil && check.State == evidencebook.WitnessVerified {
				if check.Continuity != aacwitness.ContinuityNotAsserted {
					return true, false, true, nil
				}
				registered = true
			}
		}
		return false, registered, len(receipts) > 0, nil
	}
	var current, earlier map[string]any
	var earlierCheckpoint evidencebook.Checkpoint
	err = eachStampProof(ctx, cad, agreementID, func(tick evidencebook.CadenceTick, p evidencebook.StampProof, v evidencebook.VerifiedStampProof) (bool, error) {
		ok, registered, held, err := verifies(p.ShelfCheckpoint)
		if err != nil {
			return true, err
		}
		if !bytes.Equal(p.BookCheckpoint, statement) {
			// A stamp of an earlier checkpoint: the newest one witnessed
			// is the only one that can count, and every older stamp
			// binds an older checkpoint still.
			if ok {
				earlier = map[string]any{"state": "witnessed", "extent": "part", "witnessed_mmr_size": v.BookCheckpoint.TreeSize,
					"tick": cli.Integer(tick.N), "tick_at": tick.At.UTC().Format(time.RFC3339)}
				earlierCheckpoint = v.BookCheckpoint
			}
			return ok, nil
		}
		if ok {
			current = map[string]any{"state": "witnessed", "extent": "all", "witnessed_mmr_size": v.BookCheckpoint.TreeSize,
				"tick": cli.Integer(tick.N), "tick_at": tick.At.UTC().Format(time.RFC3339)}
			return true, nil
		}
		// A verified registration outlasts a newer stamp of the same
		// checkpoint that is still waiting.
		if registered && (current == nil || current["state"] != stateRegisteredOnly) {
			current = map[string]any{"state": stateRegisteredOnly, "text": registeredOnlyText}
		}
		if current == nil {
			if held {
				current = map[string]any{"state": "unverified"}
			} else {
				current = map[string]any{"state": "pending", "tick": cli.Integer(tick.N)}
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	if current == nil {
		current = map[string]any{"state": "scheduled"}
	}
	// Reading the book's consistency proofs opens the book, which would
	// finish an interrupted append (Shelf.Records counts it as pending): the
	// read leaves it, and shows the latest checkpoint's own state.
	if current["state"] == "witnessed" || earlier == nil || pending {
		return current, nil
	}
	if ok, err := v1WitnessedBefore(ctx, cad, agreementID, earlierCheckpoint, statement); err != nil || !ok {
		return current, err
	}
	earlier["current"] = current
	return earlier, nil
}

// v1WitnessedBefore is whether the book's own consistency proofs show its
// latest checkpoint (statement) append-only extends the earlier, witnessed
// one: the book's facts (Cadence.BookEvidence) from that checkpoint to this
// one, each consecutive pair joined by the proof between them, all verified
// under the earlier checkpoint's key (VerifyCheckpoints). A chain that does
// not reach this statement, or does not verify, shows no such extension, and
// the latest checkpoint's own state is reported instead of a part. Only this
// case reads the book's proofs, which opens the book as v0's cadence chain
// does for its own part (Cadence.Chain).
func v1WitnessedBefore(ctx context.Context, cad *evidencebook.Cadence, agreementID string, earlier evidencebook.Checkpoint, statement []byte) (bool, error) {
	evidence, err := cad.BookEvidence(ctx, agreementID, 0)
	if err != nil {
		return false, err
	}
	var chain []evidencebook.Checkpoint
	for _, f := range evidence.Facts {
		v, err := evidencebook.VerifyStampProof(f.Proof)
		if err != nil {
			return false, err
		}
		c := v.BookCheckpoint
		switch {
		case len(chain) == 0 && bytes.Equal(c.Statement, earlier.Statement):
			chain = append(chain, c)
		case len(chain) > 0 && c.TreeSize > chain[len(chain)-1].TreeSize:
			chain = append(chain, c)
		}
	}
	if len(chain) < 2 || !bytes.Equal(chain[len(chain)-1].Statement, statement) {
		return false, nil
	}
	proofs := make([]evidencebook.ConsistencyEvidence, 0, len(chain)-1)
	for i := 1; i < len(chain); i++ {
		at := slices.IndexFunc(evidence.Consistency, func(h evidencebook.HandoverConsistency) bool {
			return h.LogID == chain[i].LogID && h.FromSize == chain[i-1].TreeSize && h.ToSize == chain[i].TreeSize
		})
		if at < 0 {
			return false, nil
		}
		proofs = append(proofs, evidence.Consistency[at].Proof)
	}
	_, err = evidencebook.VerifyCheckpoints(chain, proofs, earlier.KeyID)
	return err == nil, nil
}

// witnessStatus is the summary of a deal checkpoint's witness state
// (dealWitnessState) without the proofs: the state, and for a witnessed one
// how much of the log the witness covers and the tick that carried it.
func witnessStatus(cadence map[string]any) map[string]any {
	out := map[string]any{"state": cadence["state"]}
	for _, k := range []string{"reason", "text", "due"} {
		if v, ok := cadence[k]; ok {
			out[k] = v
		}
	}
	if v, ok := cadence["tick"]; ok {
		out["tick"] = v
	}
	if cadence["state"] == "witnessed" {
		out["extent"] = cadence["extent"]
		out["witnessed_mmr_size"] = cadence["size"]
		out["tick_at"] = cadence["checkpoint_at"]
		if rest, ok := cadence["rest"].(map[string]any); ok {
			out["current"] = witnessStatus(rest)
		}
	}
	return out
}
