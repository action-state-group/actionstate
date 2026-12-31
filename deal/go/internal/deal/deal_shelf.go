package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"crypto/ed25519"
	"encoding/hex"
	"path/filepath"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/disclosure"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
)

// The deal store on an evidence-book shelf (capsule-cli#242 PR2b, design
// note §1-§3 and §7): one SQLite file, one writer (the shelf, holding the
// store's own lock file), each deal's log in the cadence as a legacy log,
// and the cadence evidencebook's, taken over from deal_cadence once.

// dealShelfSchema is the migration marker and the store's mutation counter.
// shelf_mutations' triggers count every write any build makes to the tables
// a released capsulectl writes, so a write the new build did not make (a
// released build run on a migrated store) is seen on the next open. A
// trigger aborts the write it fires on when the counter row is missing, so
// the counter is never silently skipped (note §3.3, §7).
var dealShelfSchema = []string{
	`CREATE TABLE IF NOT EXISTS deal_shelf (id INTEGER PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL, seen INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS shelf_mutations (id INTEGER PRIMARY KEY CHECK (id = 1), n INTEGER NOT NULL)`,
	`INSERT OR IGNORE INTO shelf_mutations (id, n) VALUES (1, 0)`,
}

// dealShelfVersion is the deal_shelf marker's version.
const dealShelfVersion = 1

// dealCountedTables are the tables a released capsulectl writes on a deal
// store: every log append (cll_entries), every witness delivery attempt
// (cll_witnesses), and the deal index and cadence.
var dealCountedTables = []string{"cll_entries", "cll_witnesses", "deal_steps", "deal_reports", "deal_cadence"}

// dealStoreChanged is what a store changed by something else says: no older
// copy is offered, since going on from one signs a second history
// (evidencebook#2889).
const dealStoreChanged = "This deal store was changed outside capsulectl, and nothing can repair it yet. " + keepDealFolder

// keepDealFolder is what to do with a store that cannot be read as it was written.
const keepDealFolder = "Keep the folder as it is, don't put an older copy back, and don't send it to anyone (it holds your signing keys). Report only this message at https://github.com/action-state-group/actionstate/issues."

// replaceCounterTriggers writes this build's words into a store whose counter
// triggers carry an older release's: CREATE TRIGGER IF NOT EXISTS keeps those,
// which told the user to restore a backup (evidencebook#2889).
func (s *dealSession) replaceCounterTriggers(ctx context.Context) (err error) {
	var stale int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'shelf\_mutations\_%' ESCAPE '\' AND instr(sql, ?) > 0`,
		"restore it from a backup").Scan(&stale); err != nil || stale == 0 {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	for _, table := range dealCountedTables {
		for _, event := range []string{"insert", "update"} {
			if _, err = tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS shelf_mutations_`+event+`_`+table); err != nil {
				return err
			}
		}
	}
	for _, stmt := range dealCounterTriggers() {
		if _, err = tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func dealCounterTriggers() []string {
	var out []string
	for _, table := range dealCountedTables {
		for _, event := range []string{"INSERT", "UPDATE"} {
			out = append(out, fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS shelf_mutations_%s_%s AFTER %s ON %s BEGIN
	SELECT RAISE(ABORT, '%s') WHERE NOT EXISTS (SELECT 1 FROM shelf_mutations WHERE id = 1);
	UPDATE shelf_mutations SET n = n + 1 WHERE id = 1;
END`, strings.ToLower(event), table, event, table, strings.ReplaceAll(dealStoreChanged, "'", "''")))
		}
	}
	return out
}

// errNoCheckpointKey refuses a deal profile without a configured checkpoint
// key: the shelf signs every log's checkpoints with it (note §7.4).
func errNoCheckpointKey(p cli.Profile) error {
	return cli.InputError("deal profile " + p.Name + " has no checkpoint key, which its deal store needs to checkpoint each deal: `capsulectl profile update --profile " + p.Name + " --checkpoint-signing-key-file FILE --checkpoint-trusted-key <64-hex public key>`")
}

// openShelf opens the deal store's shelf, taking its writer lock (the same
// lock file every released build takes), in place of lockDealStore.
func (s *dealSession) openShelf(ctx context.Context, dbPath string, originals evidencebook.ArtifactStore) error {
	checkpointKey, err := s.checkpointKey()
	if err != nil {
		return err
	}
	signer, err := evidencebook.NewEd25519Signer(s.key)
	if err != nil {
		return err
	}
	// A store whose records an ML-DSA key signs keeps it beside deal.db. A
	// read needs only its public key; a write needs the seed, and the profile
	// must list the key, or the store's originals refuse every record.
	dir := filepath.Dir(dbPath)
	identity, err := recordkey.Identity(dir, s.shared)
	if err != nil {
		return err
	}
	if identity != nil && !s.shared {
		if err = recordkey.RequireListed(s.p, dir, identity); err != nil {
			return err
		}
	}
	// An x-deal-v1 verb that takes a record from the other side asks, through
	// its context, for the shelf's store of received records, with the v1
	// profile that reads them (v1ReceiveContext); no other verb opens it.
	var receive evidencebook.ReceiveConfig
	if on, _ := ctx.Value(v1ReceiveKey{}).(bool); on {
		s.v1Profile = &xdealv1.ReceiveProfile{}
		receive = evidencebook.ReceiveConfig{Profile: s.v1Profile}
	}
	// A store created with a window (deal init --window, evidencebook#797)
	// opens with the policy it stored; any other store has none. It is read
	// on the session's handle, which is open on the store already
	// (evidencebook#1040).
	window, err := evidencebook.ReadShelfWindowFrom(ctx, s.db)
	if err != nil {
		return err
	}
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
		Path: dbPath, LockPath: dbPath + ".deal.lock", Receive: receive, Window: window,
		Operator: s.operator(), Developer: "capsulectl-deal",
		Signer: signer, RecordIdentity: identity, CheckpointKey: checkpointKey, Originals: originals,
		// The deal clock (cli.Clock), or, while a book record is appended,
		// the time it carries (appendBook, note §2.2).
		Now: func() time.Time {
			if !s.inFlight.IsZero() {
				return s.inFlight
			}
			return cli.Clock().UTC()
		},
		// A deal's log holds its own steps and reports only: no
		// authenticated index, so no index_root leaves (note §2.2).
		AuthenticatedIndexes: func(string) []evidencebook.AuthenticatedIndex { return []evidencebook.AuthenticatedIndex{} },
	})
	if err != nil {
		return err
	}
	s.shelf = shelf
	if s.v1Profile != nil {
		s.v1Profile.Shelf = shelf
	}
	s.unlock = shelf.Release
	s.identity = identity
	if s.coseKeys, err = cli.ParseCOSEKeys(s.p.TrustedCOSEKeys); err != nil {
		return err
	}
	if identity != nil {
		s.coseKeys = append(s.coseKeys, shelf.RecordKey())
	}
	if s.shared {
		return nil
	}
	return s.markRecordKey(ctx, dir)
}

// markRecordKey keeps in the store itself which ML-DSA key signs its
// records, and refuses to write with any other: another key restored over it,
// or the Ed25519 key of a store that lost both record key files and would
// otherwise read as an Ed25519 one, whatever its profile still lists. An
// Ed25519 store gets no table.
func (s *dealSession) markRecordKey(ctx context.Context, dir string) error {
	if s.identity == nil {
		return s.requireUnmarked(ctx, dir)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS deal_record_key (id INTEGER PRIMARY KEY CHECK (id = 1), public_key TEXT NOT NULL, key_id TEXT NOT NULL)`); err != nil {
		return err
	}
	own := hex.EncodeToString(s.identity.PublicKey())
	ownID := hex.EncodeToString(s.identity.KeyID())
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO deal_record_key (id, public_key, key_id) VALUES (1, ?, ?)`, own, ownID); err != nil {
		return err
	}
	var kept, keptID string
	if err := s.db.QueryRowContext(ctx, `SELECT public_key, key_id FROM deal_record_key WHERE id = 1`).Scan(&kept, &keptID); err != nil {
		return err
	}
	if kept != own {
		return cli.InputError(fmt.Sprintf("%s holds ML-DSA key %s, but this store's records are signed with key %s, and the store stays signed with that key: restore %s and %s from this store's backup",
			filepath.Join(dir, recordkey.File), ownID, keptID, recordkey.File, recordkey.SeedFile))
	}
	return nil
}

// requireUnmarked refuses the Ed25519 key on a store whose records an ML-DSA
// key signs.
func (s *dealSession) requireUnmarked(ctx context.Context, dir string) error {
	var marked int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'deal_record_key'`).Scan(&marked); err != nil {
		return err
	}
	if marked == 0 {
		return nil
	}
	return cli.InputError(fmt.Sprintf("this store's records are signed with ML-DSA and %s is missing: restore %s and %s from a backup", filepath.Join(dir, recordkey.File), recordkey.File, recordkey.SeedFile))
}

// recordSigningIdentity is the identity that signs the records the plugin
// seals itself: the store's ML-DSA record key, else the profile's Ed25519 key.
// The responses, refusals, card registrations, pins and checkpoints a store
// signs stay with the Ed25519 key.
func (s *dealSession) recordSigningIdentity() (emit.SigningIdentity, error) {
	// A read session holds the public key only; a report it signs (--out)
	// needs the seed, which is refused when missing.
	if s.identity != nil && s.shared {
		identity, err := recordkey.Identity(s.storeDir(), false)
		if err != nil {
			return emit.SigningIdentity{}, err
		}
		if identity == nil {
			return emit.SigningIdentity{}, cli.ErrConflict
		}
		return *identity, nil
	}
	if s.identity != nil {
		return *s.identity, nil
	}
	// A read session did not check this when it opened.
	if s.shared {
		if err := s.requireUnmarked(context.Background(), s.storeDir()); err != nil {
			return emit.SigningIdentity{}, err
		}
	}
	return emit.NewEd25519SigningIdentity(s.key)
}

// sealRecord is cli.Seal under the store's record key.
func (s *dealSession) sealRecord(request cli.Request) (artifact.Record, error) {
	if s.identity == nil {
		return cli.Seal(request, s.key)
	}
	identity, err := s.recordSigningIdentity()
	if err != nil {
		return artifact.Record{}, err
	}
	return cli.SealWith(request, identity)
}

// publishRecord is t.Publish under the store's record key.
func (s *dealSession) publishRecord(ctx context.Context, t *cli.Target, request cli.Request) (cli.Publication, error) {
	if s.identity == nil {
		return t.Publish(ctx, request, s.key)
	}
	identity, err := s.recordSigningIdentity()
	if err != nil {
		return cli.Publication{}, err
	}
	return t.PublishWith(ctx, request, identity)
}

// verifyOptions trusts the ML-DSA keys in artifact.Verify.
func (s *dealSession) verifyOptions() []artifact.Option {
	if len(s.coseKeys) == 0 {
		return nil
	}
	return []artifact.Option{artifact.TrustMLDSA(s.candidateKeys()...)}
}

// partyKey is the hex of the store's record key: the key that names this
// party in a deal.
func (s *dealSession) partyKey() string {
	if s.identity != nil {
		return hex.EncodeToString(s.identity.PublicKey())
	}
	return hex.EncodeToString(s.key.Public().(ed25519.PublicKey))
}

// verifyProducedBundle is verifyProducedWith under the session's ML-DSA keys.
func (s *dealSession) verifyProducedBundle(value map[string]interface{}, disclosuresRequired bool) error {
	return verifyProducedWith(value, disclosuresRequired, s.coseKeys)
}

// verifyProducedWith is cli.VerifyProducedBundle, which checks no ML-DSA
// signature. On a bundle with ML-DSA records it makes the same checks with
// keys and refuses one whose verdict is not VALID, so with no key that
// verifies them it is refused.
func verifyProducedWith(value map[string]interface{}, disclosuresRequired bool, keys []cosekey.Key) error {
	if !hasMLDSARecord(value) {
		return cli.VerifyProducedBundle(value, disclosuresRequired)
	}
	result := aacbundle.VerifyBundleWithOptions(value, aacbundle.Options{CandidateKeys: keys})
	if result.GraphClosure.Status == "fail" || result.IntervalCoverage.Status != "pass" || result.PerRecordMembership.Status != "pass" {
		return fmt.Errorf("authoritative bundle verification rejected produced evidence: graph=%s interval=%s membership=%s", result.GraphClosure.Status, result.IntervalCoverage.Status, result.PerRecordMembership.Status)
	}
	if disclosuresRequired {
		for _, d := range result.Disclosures {
			if d.Status == disclosure.Mismatch || d.Status == disclosure.Ineligible || d.Status == disclosure.NoCommittedDigest {
				return errors.New("authoritative bundle verification rejected disclosures")
			}
		}
	}
	verdict, _, _, err := cli.AssessBundleWithKeys(value, nil, keys, dealReaderWith(keys))
	if err != nil {
		return err
	}
	if verdict != "VALID" {
		return fmt.Errorf("authoritative bundle verification rejected produced evidence: verdict %s", verdict)
	}
	return nil
}

// candidateKeys are the raw ML-DSA public keys a record may verify under: an
// ML-DSA envelope does not carry its key.
func (s *dealSession) candidateKeys() [][]byte {
	var keys [][]byte
	for _, key := range s.coseKeys {
		keys = append(keys, key.Pub)
	}
	return keys
}

// cadenceOf opens the profile's cadence on the shelf, once per session.
// cadenceStatus is the status provider a cadence reads each deal book's fact through. A test wraps it to make one book's
// status fail at a stamp (evidencebook#2597); nothing else sets it.
var cadenceStatus = func(p *xdealv1.StatusProvider) evidencebook.BookStatusProvider { return p }

func (s *dealSession) cadenceOf(ctx context.Context) (*evidencebook.Cadence, cli.Profile, error) {
	p, err := s.cadenceProfile()
	if err != nil {
		return nil, cli.Profile{}, err
	}
	if s.cadence != nil {
		return s.cadence, p, nil
	}
	cfg, err := dealCadenceOf(p)
	if err != nil {
		return nil, cli.Profile{}, err
	}
	service, err := cli.ServiceID(p)
	if err != nil {
		return nil, cli.Profile{}, err
	}
	cc := evidencebook.CadenceConfig{LogID: p.LogID, Interval: cfg.Interval, Jitter: cfg.Jitter, NoJitter: cfg.Jitter == 0, PadBucket: cfg.PadBucket, Ended: s.ended}
	hostDir, err := joinedHost(p)
	if err != nil {
		return nil, cli.Profile{}, err
	}
	// A member's checkpoints are stamped through its host: none is queued for
	// a witness of the profile's own, and a receipt is checked under the host's
	// witness as well as the profile's (evidencebook#1085).
	if hostDir == "" && service != "" {
		cc.WitnessIDs = []string{service}
	}
	if hostDir != "" || service != "" {
		if cc.Witnesses, err = pinnedWitnessDirectory(p); err != nil {
			return nil, cli.Profile{}, err
		}
	}
	// A v1 deal book's fact carries its status value only through this
	// provider; without it the fact says profile "none" and a /3 card counts
	// no v1 deal. It claims no other book.
	cc.Status = cadenceStatus(&xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair})
	if s.cadence, err = s.shelf.Cadence(ctx, cc); err != nil {
		return nil, cli.Profile{}, err
	}
	noteUnusedPadBucket(ctx, os.Stderr, s.cadence, p.Connection.Database, cfg.PadBucket)
	return s.cadence, p, nil
}

// ended is the cadence's Ended predicate for the profile's logs: a deal has
// ended once its final close is indexed (finalClose: a close whose outcome
// is not open; a pending close leaves it open, note §2.4), and a sale once
// its sale_close is (capsule-cli#271). The cadence calls it under the shelf's lock, so it
// never reads the shelf: a legacy deal is answered from the SQLite index, a
// book deal from bookEnded, read before a receipt is reported (settleEnded).
func (s *dealSession) ended(ctx context.Context, logID string) (bool, error) {
	// A results book has ended exactly when its deal has (note §2.10 v7,
	// 7.1), and so has a rules book. Only book deals have one, and
	// settleEnded settled its deal.
	if dealID, ok := dealOfSideBook(logID); ok {
		return s.bookEnded[dealID], nil
	}
	// A closed journal window of a windowed store (evidencebook#797).
	if strings.HasPrefix(logID, evidencebook.JournalLogID+"/") {
		return s.shelf.WindowEnded(ctx, logID)
	}
	dealID, ok := strings.CutPrefix(logID, "deal/")
	if !ok || !(dealIDPattern.MatchString(dealID) || saleIDPattern.MatchString(dealID)) {
		return false, nil
	}
	legacy := sqliteDealIndex{s.db}
	if n, err := legacy.stepCount(ctx, dealID); err != nil || n == 0 {
		return s.bookEnded[dealID], err
	}
	steps, err := legacy.steps(ctx, stepFilter{DealID: dealID})
	if err != nil {
		return false, err
	}
	events := make([]sealedEvent, 0, len(steps))
	for _, st := range steps {
		var ev dealEvent
		if err := json.Unmarshal([]byte(st.Local), &ev); err != nil {
			return false, cli.ErrConflict
		}
		events = append(events, sealedEvent{Event: ev})
	}
	return dealFinallyClosed(events), nil
}

// migrate takes a store a released build wrote onto the shelf, once (note
// §3.2, §7.2), and on every later open repairs what a released build
// wrote since (note §3.3).
func (s *dealSession) migrate(ctx context.Context) error {
	var seen, mutations int64
	err := s.db.QueryRowContext(ctx, `SELECT seen FROM deal_shelf WHERE id = 1`).Scan(&seen)
	marked := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !strings.Contains(err.Error(), "no such table") {
		return err
	}
	if marked {
		if err := s.replaceCounterTriggers(ctx); err != nil {
			return err
		}
		if err := s.db.QueryRowContext(ctx, `SELECT n FROM shelf_mutations WHERE id = 1`).Scan(&mutations); err != nil {
			if errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), "no such table") {
				return cli.InputError(dealStoreChanged)
			}
			return err
		}
		if mutations == seen {
			s.migrated = true
			return nil
		}
	}
	if err := dealMigrateStopsAt("start"); err != nil {
		return err
	}
	// Phase 1: recover every step a released build prepared but never
	// logged, as load does, before anything is seeded.
	ids, err := s.index.dealIDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		indexed, err := s.index.stepCount(ctx, id)
		if err != nil {
			return err
		}
		if err := s.useDeal(ctx, id, false); err != nil {
			return err
		}
		entries, err := s.stepEntries(ctx, id)
		if err == nil && len(entries) < indexed {
			_, err = s.load(ctx, id)
		}
		err = errors.Join(err, s.t.Close())
		s.t, s.legacy = nil, nil
		if err != nil {
			return fmt.Errorf("deal %s: %w", id, err)
		}
	}
	// Phase 2: the cadence takes over the store's pre-shelf ticks and logs,
	// then the marker and the counter (two idempotent steps: H is a set).
	c, p, err := s.cadenceOf(ctx)
	if err != nil {
		return err
	}
	if last, ok, err := c.Last(ctx); err != nil {
		return err
	} else if ok && last.CheckpointSize == 0 {
		// The cadence's own tick, unfinished: finish it before importing
		// any later one.
		if _, err := c.Tick(ctx, cli.Clock()); err != nil {
			return err
		}
	}
	legacy := evidencebook.LegacyCadence{}
	for _, id := range ids {
		legacy.Logs = append(legacy.Logs, dealLogID(id))
	}
	if legacy.Ticks, err = s.legacyTicks(ctx, p); err != nil {
		return err
	}
	if err := c.ImportLegacy(ctx, legacy); err != nil {
		return err
	}
	if err := s.witnessNativeTicks(ctx, c, p); err != nil {
		return err
	}
	if err := dealMigrateStopsAt("imported"); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, stmt := range append(dealShelfSchema, dealCounterTriggers()...) {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO deal_shelf (id, version, seen) VALUES (1, ?, (SELECT n FROM shelf_mutations WHERE id = 1))
ON CONFLICT(id) DO UPDATE SET seen = excluded.seen`, dealShelfVersion); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.migrated = true
	return nil
}

// dealMigrateStopsAt is a test hook: the migration or repair stops with
// its error at a stage, standing in for a crash or a cancellation there.
var dealMigrateStopsAt = func(stage string) error { return nil }

// legacyTicks reads the store's deal_cadence rows as cadence ticks, in
// cadence-log order, each witnessed when the cadence log holds a verified
// receipt for its checkpoint.
func (s *dealSession) legacyTicks(ctx context.Context, p cli.Profile) (_ []evidencebook.CadenceTick, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tick, at, due_next, entry_seq, checkpoint_size, checkpoint, leaves FROM deal_cadence WHERE checkpoint_size > 0 ORDER BY entry_seq`)
	if err != nil {
		return nil, err
	}
	var ticks []evidencebook.CadenceTick
	for rows.Next() {
		var tick evidencebook.CadenceTick
		var at, due, leaves string
		if err := rows.Scan(&tick.N, &at, &due, &tick.EntrySeq, &tick.CheckpointSize, &tick.Checkpoint, &leaves); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if tick.At, err = time.Parse(time.RFC3339, at); err == nil {
			tick.DueNext, err = time.Parse(time.RFC3339, due)
		}
		if err == nil {
			err = json.Unmarshal([]byte(leaves), &tick.Leaves)
		}
		if err != nil {
			return nil, errors.Join(cli.ErrConflict, err, rows.Close())
		}
		// A released build keyed a tick's leaves by deal id; the cadence
		// keys them by log id. Each leaf names its own log (log_id, in the
		// leaf hash), so only the key changes, never a leaf or the tree.
		byLog := make(map[string]evidencebook.TickLeaf, len(tick.Leaves.Deals))
		for id, leaf := range tick.Leaves.Deals {
			if leaf.LogID == "" {
				leaf.LogID = dealLogID(id)
			}
			byLog[leaf.LogID] = leaf
		}
		tick.Leaves.Deals = byLog
		ticks = append(ticks, tick)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	service, err := cli.ServiceID(p)
	if err != nil || service == "" || len(ticks) == 0 {
		return ticks, err
	}
	t, err := cli.OpenTarget(ctx, p, cli.UseCLLRead)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, t.Close()) }()
	for i := range ticks {
		if receipt, ok, err := verifiedReceipt(ctx, p, t.Log, service, ticks[i].CheckpointSize); err != nil {
			return nil, err
		} else if ok {
			ticks[i].Witnessed, ticks[i].Receipt = true, receipt
		}
	}
	return ticks, nil
}

// witnessNativeTicks reports to the cadence each verified receipt the
// cadence log holds for a tick the cadence has not recorded as witnessed:
// one a released build delivered on the shared log (note §7.2), or one this
// build stored but did not report (deliverCadence). Both are writes this
// build did not see, so it runs only in the repair they trigger. It walks
// back from the newest tick to the newest witnessed one: with a witness that
// never answers, that is every tick, which the repair's rarity bounds.
func (s *dealSession) witnessNativeTicks(ctx context.Context, c *evidencebook.Cadence, p cli.Profile) (err error) {
	service, err := cli.ServiceID(p)
	if err != nil || service == "" {
		return err
	}
	if err := s.settleEnded(ctx, c); err != nil {
		return err
	}
	last, ok, err := c.Last(ctx)
	if err != nil || !ok {
		return err
	}
	t, err := cli.OpenTarget(ctx, p, cli.UseCLLRead)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, t.Close()) }()
	for n := last.N; n >= 1; n-- {
		tick, err := c.Get(ctx, n)
		if err != nil {
			return err
		}
		if tick.Witnessed {
			break
		}
		if tick.CheckpointSize == 0 {
			continue
		}
		receipt, ok, err := verifiedReceipt(ctx, p, t.Log, service, tick.CheckpointSize)
		if err != nil {
			return err
		}
		if ok {
			// NOT_CHECKED stores nothing: the tick stays unwitnessed and is
			// reported again. INVALID comes back as the error.
			if _, err := c.Witnessed(ctx, n, *receipt); err != nil {
				return err
			}
		}
	}
	return nil
}

// pinnedWitnessDirectory is the witness directory the cadence verifies
// receipts under: one row for the witness the profile pins (endpoint and
// Ed25519 key), the same pin cli.VerifyWitness checks a stored receipt
// against. A profile with no pin trusts no witness, so no receipt reads as
// witnessed (evidencebook#115). The row's binding is the one the endpoint
// names, as a receipt's ts_url names it: a scrapi+https:// witness's
// Receipt has SHA-256 of the checkpoint statement as its leaf, so it also
// covers a History card's anchor (IP1 §6.2.2).
//
// A profile that joined a host (evidencebook#1085) also trusts the host's
// witness, which its receipts are over; every reader asks this one function,
// so a member's proofs, History and entry checks see it too. The profile's own
// pin stays beside it, for receipts held from before it joined.
func pinnedWitnessDirectory(p cli.Profile) (witness.Directory, error) {
	pins, err := pinnedWitnessPins(p)
	if err != nil {
		return witness.Directory{}, err
	}
	return directoryOf(pins)
}

// pinnedWitnessPins is the endpoint and key rows pinnedWitnessDirectory reads.
func pinnedWitnessPins(p cli.Profile) ([][2]string, error) {
	var rows [][2]string
	if p.Checkpoint.Endpoint != "" && p.Checkpoint.PublicKey != "" {
		rows = append(rows, [2]string{p.Checkpoint.Endpoint, p.Checkpoint.PublicKey})
	}
	hostDir, err := joinedHost(p)
	if err != nil {
		return nil, err
	}
	if hostDir != "" {
		hs, _, err := readHost(hostDir)
		if err != nil {
			return nil, err
		}
		rows = append(rows, [2]string{hs.Endpoint, hs.PublicKey})
	}
	return rows, nil
}

// directoryOf is a witness directory of pinned rows, each an endpoint and a
// key. Keys at one endpoint and binding share one row, so an old key never
// shadows a newer one at the same URL (a directory finds a row by its
// endpoint).
func directoryOf(pins [][2]string) (witness.Directory, error) {
	row, err := directoryJSONOf(pins)
	if err != nil || row == nil {
		return witness.Directory{}, err
	}
	return witness.ParseDirectory(row)
}

// pinnedWitnessName is what a pinned row is called where a page or report names
// the witness that vouched: its endpoint's host, which the user pinned and can
// check. A pin carries no name of its own.
func pinnedWitnessName(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil && u.Host != "" {
		return u.Host
	}
	return endpoint
}

// pinnedWitnessDomain is the endpoint's host without its port.
func pinnedWitnessDomain(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return endpoint
}

// directoryJSONOf is directoryOf's witnesses.json text, nil for no pins.
func directoryJSONOf(pins [][2]string) ([]byte, error) {
	if len(pins) == 0 {
		return nil, nil
	}
	type site struct{ endpoint, binding string }
	var order []site
	keys := map[site][]string{}
	for _, pin := range pins {
		s := site{witness.EndpointOf(pin[0]), witness.BindingOf(pin[0])}
		if _, ok := keys[s]; !ok {
			order = append(order, s)
		}
		if k := strings.ToLower(pin[1]); !slices.Contains(keys[s], k) { // a directory takes lowercase hex; a profile key may not be
			keys[s] = append(keys[s], k)
		}
	}
	rows := make([]map[string]any, 0, len(order))
	for _, s := range order {
		row := map[string]any{
			"name": pinnedWitnessName(s.endpoint), "endpoint": s.endpoint, "binding": s.binding,
			"key_ids": keys[s], "public_keys": []string{},
		}
		// Ours by key alone: a row that lists any other key is not marked and
		// shows its host.
		if onlyOwnWitnessKey(keys[s]) {
			// A domain has no port: the viewer draws none that carries one.
			row["own_witness"], row["own_witness_domain"] = true, pinnedWitnessDomain(s.endpoint)
		}
		rows = append(rows, row)
	}
	return json.Marshal(map[string]any{"witnesses": rows})
}

// verifiedReceipt is the cadence checkpoint at size's witness receipt, when
// the cadence log holds one that verifies.
func verifiedReceipt(ctx context.Context, p cli.Profile, log cll.WitnessStateStore, service string, size uint64) (*evidencebook.WitnessReceipt, bool, error) {
	state, err := log.GetWitness(ctx, service, size)
	if errors.Is(err, cll.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if state.Receipt == nil || state.Receipt.LeafIndex == nil || state.Receipt.TreeSize == nil || cli.VerifyWitness(p, state) != nil {
		return nil, false, nil
	}
	return &evidencebook.WitnessReceipt{
		TSURL: trimEndpoint(p.Checkpoint.Endpoint), EntryHash: state.Receipt.EntryHash, Receipt: state.Receipt.Bytes,
		LeafIndex: uint64(*state.Receipt.LeafIndex), TreeSize: uint64(*state.Receipt.TreeSize),
	}, true, nil
}

// markSeen records the mutation counter as seen: every write so far is
// this build's own. Run before the shelf is released; a crash before it
// only makes the next open repair once more.
func (s *dealSession) markSeen(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE deal_shelf SET seen = (SELECT n FROM shelf_mutations WHERE id = 1) WHERE id = 1`)
	if err != nil && strings.Contains(err.Error(), "no such table") {
		return nil // a store whose migration never completed: the next open runs it
	}
	return err
}

// appendLegacy runs one append to the current deal's legacy log through the
// shelf (LegacyLog.Append), which puts the log in the cadence's live set
// before the write, so no append is ever left out of the tick.
func (s *dealSession) appendLegacy(ctx context.Context, publish func() (cli.Publication, error)) (cli.Publication, error) {
	if s.legacy == nil {
		return publish()
	}
	var pub cli.Publication
	err := s.legacy.Append(ctx, func() error {
		var err error
		pub, err = publish()
		return err
	})
	return pub, err
}
