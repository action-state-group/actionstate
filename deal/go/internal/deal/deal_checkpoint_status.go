package deal

import (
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
		s, err := openDealStoreRead(c.Context(), p)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		var out map[string]any
		if v1, err := s.isV1Deal(c.Context(), dealID); err != nil {
			return err
		} else if v1 {
			out, err = s.v1CheckpointStatus(c.Context(), dealID)
			if err != nil {
				return err
			}
			return cli.Output(c, out)
		}
		if err = s.openDealLogRead(c.Context(), p, dealID); err != nil {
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
	s, err := openDealStoreRead(ctx, p)
	if err != nil {
		return nil, err
	}
	if err = s.openDealLogRead(ctx, p, dealID); err != nil {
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
	out["witness"] = witnessStatus(cadence)
	return out, nil
}

// v1CheckpointStatus is checkpointStatus for an x-deal-v1 deal: the holder's
// deal book, its latest checkpoint and where that checkpoint stands with the
// witness, in the same shape. The deal's rows are read with plain queries
// (never v1DealOf, whose store open creates tables), so the read provisions
// nothing. A deal with no agreement of the holder's has no book yet and is
// refused, even when an interrupted agreement left its log id
// (deal/go/book.go stores the log id before the agreement).
func (s *dealSession) v1CheckpointStatus(ctx context.Context, dealID string) (map[string]any, error) {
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
	book, err := s.shelf.Open(ctx, logID.String)
	if err != nil {
		return nil, err
	}
	records, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"deal_id": dealID, "log_id": logID.String, "log_entries": len(records), "checkpoint": nil, "witness": nil}
	cps, err := book.Checkpoints(ctx)
	if err != nil {
		return nil, err
	}
	var latest *evidencebook.Checkpoint
	for i := range cps {
		if cps[i].LogID == logID.String && (latest == nil || cps[i].TreeSize > latest.TreeSize) {
			latest = &cps[i]
		}
	}
	if latest == nil {
		return out, nil
	}
	record, err := checkpoint.ParseRecord(latest.Statement)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(latest.Statement)
	out["checkpoint"] = map[string]any{
		"id": hex.EncodeToString(sum[:]), "at": record.Timestamp.UTC().Format(time.RFC3339),
		"mmr_size": record.MMRSize, "entries": mmrLeafCount(record.MMRSize), "root": record.Root,
	}
	if out["witness"], err = s.v1WitnessStatus(ctx, agreementID.String, *latest, cps); err != nil {
		return nil, err
	}
	return out, nil
}

// v1WitnessStatus is where a deal book's latest checkpoint stands with the
// witness, read from the cadence's stamps (docs/design/2568-v1-history.md
// section 5). On a migrated store every tick is a stamp, whose receipt the
// cadence chain v0 reads does not index, so the stamps are walked from the
// newest (eachStampProof, as `deal checkpoint proof` walks them):
//   - a stamp proof binding the latest checkpoint with a receipt that
//     verifies under the profile's pinned witness: witnessed, extent all;
//   - else one binding an earlier checkpoint of the book (one the book itself
//     stores, so the latest extends it) with such a receipt: witnessed,
//     extent part, with current the state of the latest checkpoint;
//   - the latest bound but no receipt held yet: pending, with its tick;
//     receipts held, none verifying (a changed pin, a tampered receipt):
//     unverified; no stamp binds it yet: scheduled.
//
// The words are witnessStatus's; it reads only the local store and contacts
// no witness.
func (s *dealSession) v1WitnessStatus(ctx context.Context, agreementID string, latest evidencebook.Checkpoint, stored []evidencebook.Checkpoint) (map[string]any, error) {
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
	verifies := func(statement []byte, receipts []evidencebook.WitnessReceipt) bool {
		for _, rc := range receipts {
			if check, _, err := evidencebook.VerifyWitnessReceipt(statement, rc, dir); err == nil && check.State == evidencebook.WitnessVerified {
				return true
			}
		}
		return false
	}
	var current, witnessed map[string]any
	err = eachStampProof(ctx, cad, agreementID, func(tick evidencebook.CadenceTick, p evidencebook.StampProof, v evidencebook.VerifiedStampProof) (bool, error) {
		bc := v.BookCheckpoint
		if bc.LogID != latest.LogID || bc.TreeSize > latest.TreeSize {
			return false, nil
		}
		ofLatest := bc.TreeSize == latest.TreeSize && bc.Root == latest.Root
		if !ofLatest && !slices.ContainsFunc(stored, func(c evidencebook.Checkpoint) bool {
			return c.LogID == bc.LogID && c.TreeSize == bc.TreeSize && c.Root == bc.Root
		}) {
			return false, nil
		}
		receipts, err := cad.Receipts(ctx, p.ShelfCheckpoint)
		if err != nil {
			return true, err
		}
		ok := verifies(p.ShelfCheckpoint, receipts)
		if ofLatest && current == nil {
			switch {
			case ok:
			case len(receipts) > 0:
				current = map[string]any{"state": "unverified"}
			default:
				current = map[string]any{"state": "pending", "tick": cli.Integer(tick.N)}
			}
		}
		if !ok {
			return false, nil
		}
		extent := "all"
		if !ofLatest {
			extent = "part"
		}
		witnessed = map[string]any{"state": "witnessed", "extent": extent, "witnessed_mmr_size": bc.TreeSize,
			"tick": cli.Integer(tick.N), "tick_at": tick.At.UTC().Format(time.RFC3339)}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	if current == nil {
		current = map[string]any{"state": "scheduled"}
	}
	switch {
	case witnessed == nil:
		return current, nil
	case witnessed["extent"] == "part":
		witnessed["current"] = current
	}
	return witnessed, nil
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
