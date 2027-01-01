package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	artifactsqlite "github.com/action-state-group/capsule-evidence/go/artifact/sqlite"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// The local store, in the profile's SQLite file. It never leaves the device:
// deal_steps.local holds each step's raw values and commitment nonces,
// deal_disclosures each shared copy's disclosure record, deal_reports the
// sealed report capsule of each copy written (dealSealReport),
// deal_keys each deal's key, deal_store the store secret the keys derive
// from, and deal_countersignatures each countersigned bundle (deal_grade.go). What is sealed is only the x-deal-v0 record derived from them.
var dealIndexSchema = []string{
	dealStepsTable,
	`CREATE TABLE IF NOT EXISTS deal_disclosures (
	deal_id TEXT NOT NULL,
	n INTEGER NOT NULL,
	record_digest TEXT NOT NULL,
	cll_sequence INTEGER NOT NULL,
	record TEXT NOT NULL,
	PRIMARY KEY (deal_id, n)
)`,
	dealReportsTable,
	`CREATE TABLE IF NOT EXISTS deal_keys (deal_id TEXT PRIMARY KEY, deal_key BLOB NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS deal_store (id INTEGER PRIMARY KEY CHECK (id = 1), secret BLOB NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS deal_account_keys (deal_id TEXT PRIMARY KEY, account_key BLOB NOT NULL)`,
	dealCadenceSchema,
	dealDeferredEmailSchema,
	dealRequestsSchema,
	dealCountersignaturesSchema,
}

// dealSession holds the write lock, the index handle and the signing key for
// one deal command, and the store opened for the one deal it acts on.
type dealSession struct {
	// refereeSeesAccount is this run's recorded yes (refereeAccount).
	refereeSeesAccount bool
	// A seller's store (deal_sellers.go): the operator its records name, the
	// seller's name, the profile's store it was opened from, and on that one
	// the sellers' stores opened so far.
	operatorName, label string
	home                *dealSession
	// closesHome is set on the session resolveDeal returns (deal_resolve.go).
	closesHome bool
	sellers    map[string]*dealSession
	p          cli.Profile
	dp         cli.Profile // p with the deal's own log selected
	db         *sql.DB
	index      dealIndex // the store's step and report index (deal_index.go)
	t          *cli.Target
	key        ed25519.PrivateKey
	keys       []ed25519.PublicKey
	// identity is the store's ML-DSA record key, nil for a store whose records
	// the Ed25519 key signs; coseKeys are the ML-DSA keys records verify
	// under, the profile's trusted_cose_keys and the store's own.
	identity *emit.SigningIdentity
	coseKeys []cosekey.Key
	secret   []byte // the store secret
	dkey     []byte // the current deal's key
	unlock   func() error
	shared   bool // a read under the shared lock (openDealStoreRead)
	// hostCadence is the witness state dealReportBundle found for the bundle
	// it last built, what a bundle that is not witnessed no longer carries;
	// "not_carried" for a bundle read from a file (deal report --from-bundle).
	hostCadence map[string]interface{}
	// cardReceiptLeftOut is set by standardHistoryBundle when the card's
	// checkpoint held a witness receipt that did not verify, so it was left
	// out (shAnchorWitness); the card verb says so on stderr.
	cardReceiptLeftOut bool
	// cardNotStated is set by standardHistoryBundle: the holder's deals (ids) the card's tick states no fact of, so the
	// card verb names them in its own output (evidencebook#2597). It is never part of the card.
	cardNotStated, cardMaybeStale []string
	cardLaterRecords              []string
	// htmlDeferred is a --html given with an email that is deferred: no
	// page is written until the email is sealed, and the result says so.
	htmlDeferred bool
	closed       bool
	// v1Profile is the x-deal-v1 receive profile the shelf was opened with, set
	// only for a verb that took v1ReceiveContext (deal_v1_book.go).
	v1Profile *xdealv1.ReceiveProfile
	// store is the x-deal-v1 deal store (evidencebook's package deal), opened
	// by the first x-deal-v1 code that needs it (deal_v1_store.go).
	store *dealapi.Store
	// decides is the deal a payment decision is being made on, whose steps
	// every read verifies (decide). The last such read left badRecords, the
	// sealed records no reader opens, and uncompared, those no deal can be
	// told for, any of which may have held a limit.
	decides    string
	badRecords map[string]bool
	uncompared []string
	// sendsNotRead, while set, is a read that takes no payment's figures: it
	// does not hold the sends to their records (settledAccounts).
	sendsNotRead bool
	// journalRead and namedRead, while set, are the journal and the records the
	// deals' steps name as one read found them, for a read of many deals
	// (accountNotice). An append of a pending record reads the journal again.
	journalRead map[string]sealedRecord
	namedRead   map[string]string
	// shelf is the deal store's one writer (deal_shelf.go), open from
	// openDealSession until close; legacy is the current deal's log on it,
	// and cadence the profile's cadence once opened.
	shelf   *evidencebook.Shelf
	legacy  *evidencebook.LegacyLog
	cadence *evidencebook.Cadence

	// contract is set when the profile's rules_checker pin names check-plugin/v0.
	contract *checkContract
	// onBook is set when the current deal is kept on a book (deal_books.go),
	// and book is that book, opened by a writer only (opening a book can
	// commit a pending record); legacy is nil then. inFlight is the time the
	// shelf's clock gives while a record is appended (appendBook).
	onBook bool
	book   *evidencebook.Book
	// v1 is set when the current deal is an x-deal-v1 deal whose steps go to
	// its local event list and the journal (deal_v1_events.go).
	v1       bool
	inFlight time.Time
	// reportAt, when set, is the time a copy's report is computed at: the
	// bound checkpoint's, for a report off the deal's log (capsule-cli#294),
	// so its lifecycle never states when the copy was made.
	reportAt time.Time
	// shareUnchecked is the seller's choice, for one adjudicator copy, to carry
	// every claim their agent made without their authority (evidencebook-deal#207).
	shareUnchecked bool
	// originals is the store's artifact store, the shelf's; bookEnded is
	// which live book deals have ended, read before a receipt is reported
	// (settleEnded).
	originals cli.ArtifactStore
	bookEnded map[string]bool
	// migrated is set once migrate has completed this session: only then
	// does close record the mutation counter as seen, so a failed or
	// interrupted repair is run again on the next open.
	migrated bool
	// askOnly is a session of `deal check --ask`, which writes nothing.
	askOnly bool
	askKey  []byte
}

// HoldsPluginStore is the session's proof, to cli.OpenOwnedTarget, that it
// holds the deal store's writer lock: from openDealSession until close. A
// read session holds only the shared lock, and is no writer.
func (s *dealSession) HoldsPluginStore() bool { return s.shelf != nil && !s.shared && !s.closed }

// PluginStoreOwner names the plugin to the core's owner check.
func (s *dealSession) PluginStoreOwner() string { return Name }

// dealStoreLock is the writer lock held outside a session: deal init's,
// while it creates the store.
type dealStoreLock struct{ held bool }

func (l *dealStoreLock) HoldsPluginStore() bool { return l.held }

// PluginStoreOwner names the plugin to the core's owner check.
func (l *dealStoreLock) PluginStoreOwner() string { return Name }

// openOwnedTarget opens a log of the deal store through the core's handle for
// a store a plugin owns. A write session has marked the store already (the
// core's plugin_owned marker, openDealSession); deal init, which holds only the
// lock, marks it itself.
func openOwnedTarget(ctx context.Context, p cli.Profile, use cli.TargetUse, w cli.PluginStoreWriter) (*cli.Target, error) {
	return cli.OpenOwnedTarget(ctx, p, use, w)
}

// dealOriginals is the artifact store in a deal profile's own sqlite
// database. It trusts the profile's Ed25519 keys and the ML-DSA producer
// keys the profile lists in trusted_cose_keys.
func dealOriginals(p cli.Profile, db *sql.DB, keys []ed25519.PublicKey) (cli.ArtifactStore, error) {
	cose, err := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
	if err != nil {
		return nil, err
	}
	if len(cose) == 0 {
		return cli.NewArtifactStore(p, db, keys)
	}
	public := make([][]byte, len(cose))
	for i, key := range cose {
		public[i] = key.Pub
	}
	return artifactsqlite.New(db, p.Namespace, keys, artifact.TrustMLDSA(public...))
}

func openDealSession(ctx context.Context, p cli.Profile) (*dealSession, error) {
	return openDealSessionAs(ctx, p, "")
}

// openDealSessionAs is openDealSession for a store whose records name another
// operator than the profile (a seller's store).
func openDealSessionAs(ctx context.Context, p cli.Profile, operator string) (_ *dealSession, err error) {
	if p.Type != "sqlite" {
		return nil, cli.InputError("deal commands need a sqlite profile; create one with `deal init`")
	}
	if p.ReadOnly {
		return nil, cli.ErrReadOnlyCLL
	}
	key, err := cli.PrivateKey(p.Signing)
	if err != nil {
		return nil, err
	}
	if err = cli.RequirePublisherKey(p, key); err != nil {
		return nil, err
	}
	keys, err := cli.ParseKeys(p.TrustedKeys)
	if err != nil {
		return nil, err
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
	s := &dealSession{p: p, key: key, keys: keys, operatorName: operator}
	// A profile that pins a check plugin: its adapter's rules checker is what the
	// rest of the session reads (check_plugin.go).
	s.contract = adoptContractPin(&s.p)
	defer func() {
		if err != nil {
			err = errors.Join(err, s.close())
		}
	}()
	if s.db, _, err = cli.SqliteConnection(p); err != nil {
		return nil, err
	}
	originals, err := dealOriginals(p, s.db, keys)
	if err != nil {
		return nil, err
	}
	// The shelf takes the store's writer lock (the lock file every released
	// build takes), and holds it until close.
	if err = s.openShelf(ctx, dbPath, originals); err != nil {
		return nil, err
	}
	// Every write session marks the store as the plugin's under the lock,
	// whether or not it ever opens a writable target (a tick without a witness
	// writes only the shelf).
	if err = cli.MarkStoreOwned(ctx, s.db, Name, s); err != nil {
		return nil, err
	}
	s.originals = originals
	s.index = sqliteDealIndex{s.db}
	for _, stmt := range dealIndexSchema {
		if _, err = s.db.ExecContext(ctx, stmt); err != nil {
			return nil, err
		}
	}
	// The store secret: 32 CSPRNG bytes, made once, never written to a record.
	err = s.db.QueryRowContext(ctx, `SELECT secret FROM deal_store WHERE id=1`).Scan(&s.secret)
	if errors.Is(err, sql.ErrNoRows) {
		s.secret = make([]byte, 32)
		if _, err = rand.Read(s.secret); err != nil {
			return nil, err
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, s.secret)
	}
	if err != nil {
		return nil, err
	}
	if len(s.secret) != 32 {
		return nil, cli.ErrConflict
	}
	if err = s.migrate(ctx); err != nil {
		return nil, err
	}
	// The migration reads legacy deals only; from here on the step source
	// holds book deals too (deal_books.go).
	s.index = s.books()
	return s, nil
}

// useDeal opens the store with the deal's own log, creating the log for a new
// deal. An existing deal must already have indexed steps.
func (s *dealSession) useDeal(ctx context.Context, dealID string, create bool) error {
	if !dealIDPattern.MatchString(dealID) && !saleIDPattern.MatchString(dealID) {
		return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
	}
	// A deal id this profile holds as an x-deal-v1 deal is never opened or
	// used as a v0 deal (xdealv1-write-path §3).
	if v1, err := s.isV1Deal(ctx, dealID); err != nil {
		return err
	} else if v1 {
		return cli.InputError("deal " + dealID + " is an x-deal-v1 deal: this command is not served for x-deal-v1 deals yet")
	}
	// A windowed store holds x-deal-v1 deals only: an x-deal-v0 deal's log is
	// placed in no window (evidencebook#797 §5).
	if s.shelf != nil && s.shelf.WindowPolicy() != nil {
		return cli.InputError("this deal store's journal is split by window, which holds x-deal-v1 deals only; " + dealID + " is not one. Start a deal with `deal offer`, or use a store created without --window for x-deal-v0 deals")
	}
	if create {
		// The deal key is stored at open, so rotating the store secret later
		// cannot break a deal in progress.
		s.dkey = dealprofile.DealKey(s.secret, dealID)
		res, err := s.db.ExecContext(ctx, `INSERT INTO deal_keys (deal_id, deal_key) VALUES (?, ?) ON CONFLICT(deal_id) DO NOTHING`, dealID, s.dkey)
		if err != nil {
			return err
		}
		// A key row with nothing sealed under it is an open that stopped
		// before its baseline: it is taken up again, with the key it holds.
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			steps, err := s.index.stepCount(ctx, dealID)
			if err != nil {
				return err
			}
			if steps > 0 {
				return cli.InputError("this profile already holds deal " + dealID)
			}
			if err := s.db.QueryRowContext(ctx, `SELECT deal_key FROM deal_keys WHERE deal_id=?`, dealID).Scan(&s.dkey); err != nil {
				return err
			}
		}
	} else {
		err := s.db.QueryRowContext(ctx, `SELECT deal_key FROM deal_keys WHERE deal_id=?`, dealID).Scan(&s.dkey)
		if errors.Is(err, sql.ErrNoRows) {
			return cli.InputError("unknown deal: " + dealID)
		}
		if err != nil {
			return err
		}
	}
	s.dp = s.p
	s.dp.LogID = dealLogID(dealID)
	s.onBook, s.book, s.legacy = false, nil, nil
	if x, ok := s.index.(shelfDealIndex); ok {
		legacy, err := x.isLegacy(ctx, dealID)
		if err != nil {
			return err
		}
		s.onBook = !legacy && (!create || dealNewDealsOnBooks)
	}
	if s.onBook {
		// A deal opened since books: its book appends every record, and the
		// target reads its originals, entries and checkpoints only.
		book, err := s.shelf.Open(ctx, s.dp.LogID)
		if err != nil {
			return err
		}
		s.book = book
		t, err := openOwnedTarget(ctx, s.dp, cli.UseRead, s)
		if err != nil {
			return err
		}
		s.t = t
		// A writer finishes a step a crash left without its checkpoint before
		// anything else reads or extends the deal (deal_books.go coverSteps).
		if !create && !s.shared {
			return s.coverSteps(ctx, dealID, book)
		}
		return nil
	}
	use := cli.UsePublication
	if create {
		use = cli.UseInitialization
	}
	t, err := openOwnedTarget(ctx, s.dp, use, s)
	if err != nil {
		return err
	}
	s.t = t
	// The deal's log is a legacy log of the shelf: every append to it goes
	// through the shelf, which keeps it in the cadence (note §3.1).
	if s.shelf != nil {
		if s.legacy, err = s.shelf.Legacy(ctx, s.dp.LogID); err != nil {
			return err
		}
	}
	return nil
}

func (s *dealSession) close() error {
	// A session resolveDeal returned closes the profile's, which closes it.
	if s.closesHome {
		s.closesHome = false
		return s.home.close()
	}
	if s.closed {
		return nil
	}
	var e error
	for _, seller := range s.sellers {
		e = errors.Join(e, seller.close())
	}
	if s.migrated && s.db != nil && !s.shared {
		e = errors.Join(e, s.markSeen(context.Background()))
	}
	if s.t != nil {
		e = errors.Join(e, s.t.Close())
	}
	if s.db != nil {
		e = errors.Join(e, s.db.Close())
	}
	s.closed = true
	if s.unlock != nil {
		e = errors.Join(e, s.unlock())
	}
	return e
}

// stepEntries reads the deal's log, in order, without the entries of its
// sealed reports: the steps alone.
func (s *dealSession) stepEntries(ctx context.Context, dealID string) ([]cll.Entry, error) {
	if x, ok := s.bookIndex(); ok {
		return x.bookEntries(ctx, dealID, true)
	}
	entries, err := s.logEntries(ctx)
	if err != nil {
		return nil, err
	}
	reports, err := s.reportIDs(ctx, dealID)
	if err != nil {
		return nil, err
	}
	steps := entries[:0:0]
	for _, e := range entries {
		if !reports[hex.EncodeToString(e.Value)] {
			steps = append(steps, e)
		}
	}
	return steps, nil
}

// logEntries reads the deal's whole log, in order.
func (s *dealSession) logEntries(ctx context.Context) ([]cll.Entry, error) {
	if x, ok := s.bookIndex(); ok {
		dealID, _ := dealOfBook(s.dp.LogID)
		return x.bookEntries(ctx, dealID, false)
	}
	var out []cll.Entry
	for after := uint64(0); ; {
		batch, err := s.t.Log.ScanEntries(ctx, after, cll.MaxScanLimit)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			return out, nil
		}
		out = append(out, batch...)
		after = batch[len(batch)-1].Seq
	}
}

// load reads a deal's steps back and re-verifies each one against the deal's
// own log: the log, less its sealed reports' entries, must hold exactly one
// entry per indexed step, in order,
// so a lost or deleted step is a conflict, never a silently shorter deal.
// Then, per step: the Capsule signature and trust, the payload binding, the
// local step re-derived into exactly the sealed record bytes, and the prev
// chain of record digests. A last step that was indexed but never reached
// the log (a crash between the two writes) is recovered by publishing it
// from the stored step; its Capsule must come out identical.
func (s *dealSession) load(ctx context.Context, dealID string) (_ []sealedEvent, err error) {
	if s.onBook {
		return s.loadBook(ctx, dealID)
	}
	index, err := s.index.steps(ctx, stepFilter{DealID: dealID})
	if err != nil {
		return nil, err
	}
	entries, err := s.stepEntries(ctx, dealID)
	if err != nil {
		return nil, err
	}
	switch {
	case len(entries) > len(index), len(index) > len(entries)+1:
		return nil, cli.ErrConflict
	case len(index) == 0:
		return nil, cli.InputError("unknown deal: " + dealID)
	}
	events := make([]sealedEvent, 0, len(index))
	for i, r := range index {
		var ev dealEvent
		if err = cli.DecodeJSON([]byte(r.Local), &ev); err != nil {
			return nil, cli.ErrConflict
		}
		prev := ""
		if i > 0 {
			prev = events[i-1].Digest
		}
		if ev.DealID != dealID || ev.N != int64(i+1) || ev.N != r.N || ev.Kind != r.Kind || ev.Prev != prev {
			return nil, cli.ErrConflict
		}
		if i == len(entries) {
			// Finishing a step a crash left half sealed is a writer's.
			if s.shared {
				return nil, cli.Hint(cli.ErrConflict, "the deal's last step is half sealed: run any deal command on its writable profile once, then read it again")
			}
			se, err := s.recoverStep(ctx, events, ev, r.CapsuleID)
			if err != nil {
				return nil, err
			}
			events = append(events, se)
			continue
		}
		if hex.EncodeToString(entries[i].Value) != r.CapsuleID {
			return nil, cli.ErrConflict
		}
		record, err := s.t.Artifacts.Get(ctx, r.CapsuleID)
		if err != nil {
			return nil, err
		}
		checks, err := artifact.Verify(record, s.keys, s.verifyOptions()...)
		if err != nil {
			return nil, err
		}
		var content []byte
		for _, a := range record.Artifacts {
			if a.Binding == artifact.PayloadDigest && a.State == artifact.Present {
				content = a.Content
			}
		}
		if content == nil || !checks["payload"].Verified {
			return nil, &unreadableError{cli.ErrConflict}
		}
		payload, digest, err := encodeDealRecord(ev, events, s.dkey)
		if err == nil && (!bytes.Equal(payload, content) || digest != r.Digest || !approvalAsSealed(events, ev)) {
			return nil, altered(dealID, r.CapsuleID, ev.Kind)
		}
		if err != nil {
			return nil, cli.ErrConflict
		}
		events = append(events, sealedEvent{CapsuleID: r.CapsuleID, Digest: digest, Sequence: entries[i].Seq, Event: ev})
	}
	return events, nil
}

// dealEffectTypes maps a deal action to its registered AAC effect.type
// (agent-action-capsule spec/REGISTRY.md §3, "effect.type"). Only an action
// listed here, or in dealActEffectTypes, is sealed as a decide Capsule. A
// disclosure (share_contact, share_credentials) has no effect type yet, so
// its Capsule stays fyi rather than carry one nobody proposed.
var dealEffectTypes = map[string]string{"pay": "send_payment"}

// dealActEffectTypes are the AAC effect.types of the other actions a deal
// takes. They are PROVISIONAL: proposed for agent-action-capsule's registry,
// held for ratification and not yet registered, so a verifier reads them as
// unregistered values (informational, never a rejection); the deal profile's
// PROFILE.md labels each one, and a test holds it to that. A step that
// carries ActEffects seals an approved offer, commit, sign or cancel as a
// decide Capsule with its disposition, as a pay is. A step sealed before has
// none, and re-derives fyi as it was sealed.
var dealActEffectTypes = map[string]string{
	offerAction: "make_offer",
	"commit":    "accept_agreement",
	"sign":      "sign_document",
	"cancel":    "cancel_commitment",
}

// dealActEffectsVersion marks a step whose act, other than a pay, carries
// its effect type and disposition (dealActEffectTypes).
const dealActEffectsVersion = "1"

// dealActCounterpartyVersion marks a step whose offer, commit, sign or cancel
// act seals the counterparty of the check it rests on (an act names no payee,
// so without it a rule keying earlier acts on who they were with has no
// target in the sealed record).
const dealActCounterpartyVersion = "1"

// dealCapsuleForm is which release's Capsule a step is sealed as. A step is
// sealed in the current form; the earlier forms are tried only to recover a
// step an earlier release prepared but never published.
type dealCapsuleForm int

const (
	// dealCapsuleCurrent carries deal_id.
	dealCapsuleCurrent dealCapsuleForm = iota
	// dealCapsuleNoDealID is the form before deal_id: classed, no deal_id.
	dealCapsuleNoDealID
	// dealCapsuleAllFYI is the all-fyi form of the releases before classing.
	dealCapsuleAllFYI
)

// stepInput is what a step's Capsule is made from (dealprofile.StepCapsule
// lays it out), claiming only what the deal record shows. A record that says
// an action was taken under a sealed approval (an
// authorized act whose action has an effect type: dealEffectTypes, or
// dealActEffectTypes on a step that carries ActEffects) is a decide
// Capsule:
//   - disposition: accepted, and executed, as the act reports. In a typed
//     action-record/v0 it is read from the record's own authority_basis, the
//     canonical authority field (basisDisposition): human only when the
//     user's own approval is a layer, policy when the task authority alone
//     covered it (a DO); a platform approval never makes it human. In an
//     x-deal-v0 record, the approver is the one the approval records: a human
//     only when the user approved it in their own words (committed as
//     said_commitment), policy when a passing check approved it under the
//     user's standing intent. An act approved by agent_card (an answer to
//     the card with no words of the user's) stays fyi;
//   - effect: dispatched, runtime_claimed: the agent's report that it acted,
//     with no response in hand, so effect_mode is dispatched_unconfirmed;
//     one_way_recoverable when the agreed recourse says refundable, otherwise
//     one_way_consequential.
//
// Every other record stays fyi, including an unchecked act, which the deal
// record itself seals as an outcome and never as an action. Every step's
// Capsule carries the deal id as its top-level deal_id member, which a
// composition joins the parties' copies on. form gives instead a Capsule an
// earlier capsulectl release sealed, for recovering a step one of them
// prepared (see dealCapsuleForm).
func (s *dealSession) stepInput(events []sealedEvent, ev dealEvent, record []byte, form dealCapsuleForm) (dealprofile.StepInput, error) {
	at, err := time.Parse("2006-01-02T15:04:05Z", ev.At)
	if err != nil {
		return dealprofile.StepInput{}, cli.ErrConflict
	}
	in := dealprofile.StepInput{DealID: ev.DealID, Seq: ev.N, Operator: s.operator(), Developer: "capsulectl-deal", At: at}
	// Each step's Capsule follows the one before it (ordering only), so the
	// deal is a citation chain any Evidence Bundle verifier can close. A
	// record sealed after the close instead CONFIRMS the close (registered
	// chain.relation): `follows` is ordering only, and verifiers must not
	// read it as confirming anything.
	switch {
	case ev.Confirms != "":
		in.Parent = &emit.Chain{ParentCapsuleID: ev.Confirms, Relation: dealprofile.RelationConfirms}
	case len(events) > 0:
		in.Parent = &emit.Chain{ParentCapsuleID: events[len(events)-1].CapsuleID, Relation: dealprofile.RelationFollows}
	}
	if form == dealCapsuleAllFYI {
		return in, nil
	}
	if e := ev.Evidence; e != nil && len(e.Settlement) > 0 {
		// A settlement leg rides on its step's Capsule as the top-level
		// settlement member, exactly as built and stored with the step.
		in.Settlement = e.Settlement
	}
	in.Decide = stepDecide(events, ev, record)
	return in, nil
}

// stepDecide is how a decide step's action was disposed and how recoverable
// it is, or nil for an fyi step.
func stepDecide(events []sealedEvent, ev dealEvent, record []byte) *dealprofile.Decide {
	if ev.Kind != "act" || ev.Act == nil || ev.Act.Unchecked {
		return nil
	}
	disposition, ok, typed := basisDisposition(record)
	if !typed {
		disposition, ok = dealDisposition(events, ev.Act.AuthorizedBy)
	}
	if !ok {
		return nil
	}
	effectType, ok := dealEffectTypes[ev.Act.Action]
	if !ok && ev.ActEffects != "" {
		effectType, ok = dealActEffectTypes[ev.Act.Action]
	}
	if !ok {
		return nil
	}
	state, err := foldDeal(events)
	if err != nil {
		return nil
	}
	irreversibility := emit.IrreversibilityOneWayConsequential
	switch {
	case ev.Act.Action == offerAction:
		// An offer binds nothing until it is accepted, and a later offer
		// supersedes it.
		irreversibility = emit.IrreversibilityTwoWay
	case state.agreedRecourse.Refundable != nil && *state.agreedRecourse.Refundable:
		irreversibility = emit.IrreversibilityOneWayRecoverable
	}
	return &dealprofile.Decide{Disposition: disposition, EffectType: effectType, Irreversibility: irreversibility}
}

// checkedCard is the check (verdict) step an approval answers, and the card it
// rendered.
func checkedCard(events []sealedEvent, check string) (sealedEvent, string, bool) {
	for _, se := range events {
		if se.CapsuleID == check && se.Event.Kind == "check" && se.Event.Check != nil {
			return se, se.Event.Check.Card, true
		}
	}
	return sealedEvent{}, "", false
}

// acceptableOffer is the snapshot (the proposed action) of the offer the
// check names, when the counterparty may accept it: the check is of an
// offer, the offer was made (an offer act rests on it), and no later offer
// superseded it.
func acceptableOffer(events []sealedEvent, check string) (string, error) {
	verdict, _, ok := checkedCard(events, check)
	if !ok {
		return "", cli.InputError("--check names no check of this deal: an acceptance names the check of the offer it accepts")
	}
	snapshot := verdict.Event.Check.Snapshot
	var offer *dealSnapshot
	for _, se := range events {
		if se.CapsuleID == snapshot {
			offer = se.Event.Snapshot
		}
	}
	if offer == nil || offer.Action != offerAction {
		return "", cli.InputError("--check names a check that is not of an offer")
	}
	made, later := false, false
	for _, se := range events {
		if a := se.Event.Act; se.Event.Kind == "act" && a != nil && a.Action == offerAction && !a.Unchecked && authorizesCheck(events, a.AuthorizedBy, check) {
			made = true
		}
		if p := se.Event.Snapshot; se.Event.Kind == "snapshot" && p != nil && p.Action == offerAction && se.Event.N > verdict.Event.N {
			later = true
		}
	}
	switch {
	case later:
		return "", cli.InputError("a later offer superseded that one: only the latest offer can be accepted")
	case !made:
		return "", cli.InputError("that offer was checked but never made: record the offer act before its acceptance")
	}
	return snapshot, nil
}

// authorizesCheck is whether authorizedBy (an act's authority: the check
// itself when it passed, or an approval of it) rests on that check.
func authorizesCheck(events []sealedEvent, authorizedBy, check string) bool {
	if authorizedBy == check {
		return true
	}
	for _, se := range events {
		if a := se.Event.Approval; se.CapsuleID == authorizedBy && a != nil && a.Check == check {
			return true
		}
	}
	return false
}

// dealNamesPayeeOnAmountChecks is whether a check other than a pay names the
// payee when it states an amount; a test turns it off to stand in for a
// release from before, when only a pay did.
var dealNamesPayeeOnAmountChecks = true

// checkNamesPayee is whether a check names the deal's payee: every pay, and,
// where the user buys, every other action that states an amount (a commit, a
// sign, a cancel with an amount), since each is money to or from that
// merchant. A seller's commit or offer is money from the buyer, never to a
// payee, and a share moves none.
func checkNamesPayee(snap dealSnapshot, role string) bool {
	switch {
	case snap.Action == "pay":
		return true
	case !dealNamesPayeeOnAmountChecks || role == dealRoleSeller || snap.AmountMinor == nil:
		return false
	}
	switch snap.Action {
	case "commit", "sign", "cancel":
		return true
	}
	return false
}

// shownCardMatches refuses an answer given on a card other than the one the
// check rendered: a card_commitment must equal the check's, never differ.
func shownCardMatches(events []sealedEvent, a dealApproval) error {
	if a.ShownCard == "" {
		return nil
	}
	_, card, ok := checkedCard(events, a.Check)
	switch {
	case !ok:
		return cli.InputError("--shown-card goes with an answer to a check")
	case card == "":
		return cli.InputError("that check rendered no card, so no card can have been shown for it")
	case a.ShownCard != card:
		return cli.InputError("the card shown is not the card checked: pass the check's card exactly as `deal check` returned it")
	}
	return nil
}

// basisDisposition is the Capsule disposition a typed action-record/v0
// supports, read from its own authority_basis (decide/fyi is presentation of
// that canonical field): accepted and executed; approver human, with
// human_disposed, when the user's own approval is a layer; policy when the
// task authority alone covered it (a DO). A platform approval is that
// platform's own check and changes neither. Any other basis (no task
// authority first, or a layer this producer defines no override for) maps to
// nothing: the act stays fyi. typed is false when the record is not an
// action-record/v0 (an x-deal-v0 record maps by dealDisposition).
func basisDisposition(record []byte) (d emit.Disposition, ok, typed bool) {
	var r struct {
		Type string `json:"type"`
		Body struct {
			AuthorityBasis []struct {
				Type string `json:"type"`
			} `json:"authority_basis"`
		} `json:"body"`
	}
	if json.Unmarshal(record, &r) != nil || r.Type != dealprofile.TypeActionRecord {
		return emit.Disposition{}, false, false
	}
	basis := r.Body.AuthorityBasis
	if len(basis) == 0 || basis[0].Type != "task_authority" {
		return emit.Disposition{}, false, true
	}
	d = emit.Disposition{Decision: emit.DecisionAccept, VerdictClass: emit.VerdictExecuted, Approver: emit.ApproverPolicy}
	for _, layer := range basis[1:] {
		switch layer.Type {
		case "user_approval":
			d.Approver, d.HumanDisposed = emit.ApproverHuman, true
		case "platform_approval":
		default:
			return emit.Disposition{}, false, true
		}
	}
	return d, true, true
}

// dealDisposition is the disposition of an act in an x-deal-v0 record,
// authorized by the sealed approval id: accepted and executed, by the
// approver that approval records. It is false when id names no proceeding
// approval this maps.
func dealDisposition(events []sealedEvent, id string) (emit.Disposition, bool) {
	for _, se := range events {
		a := se.Event.Approval
		if id == "" || se.CapsuleID != id || se.Event.Kind != "approval" || a == nil || !a.Proceed {
			continue
		}
		d := emit.Disposition{Decision: emit.DecisionAccept, VerdictClass: emit.VerdictExecuted}
		switch a.Approver {
		case "user":
			// Every user approval this producer seals commits the user's words
			// (said_commitment, deal_profile.go) and refs the check it approves.
			d.Approver, d.HumanDisposed = emit.ApproverHuman, true
		case "standing_intent":
			d.Approver = emit.ApproverPolicy
		default:
			// agent_card: an answer with no words of the user's certifies no one's
			// consent, so the act stays fyi.
			return emit.Disposition{}, false
		}
		return d, true
	}
	return emit.Disposition{}, false
}

// stepRequest is the frozen seal request for a step: rebuilt from the stored
// step it gives the same Capsule, which is what makes recovery possible
// (form: the Capsule a release sealed; see dealCapsuleForm).
func (s *dealSession) stepRequest(events []sealedEvent, ev dealEvent, form dealCapsuleForm) (cli.Request, string, error) {
	payload, digest, err := encodeDealRecord(ev, events, s.dkey)
	if err != nil {
		return cli.Request{}, "", err
	}
	in, err := s.stepInput(events, ev, payload, form)
	if err != nil {
		return cli.Request{}, "", err
	}
	capsule, _, err := dealprofile.StepCapsule(in)
	if err != nil {
		return cli.Request{}, "", err
	}
	if form != dealCapsuleCurrent {
		capsule.Extensions = slices.DeleteFunc(capsule.Extensions, func(x emit.Extension) bool { return x.Name == dealprofile.DealIDMember })
	}
	return cli.Request{Version: "capsule-seal-request/v1", Capsule: capsule, Payload: payload}, digest, nil
}

// prepareStep fixes a step's time, chain and nonces, derives its record
// (refusing one that fails the profile schema or would carry a raw
// identifier), and writes its index row with the local step BEFORE anything
// reaches the log, so a crash can never leave a logged step with no local
// record of it.
func (s *dealSession) prepareStep(ctx context.Context, dealID string, events []sealedEvent, ev dealEvent) (cli.Request, sealedEvent, error) {
	ev, err := s.fixStep(dealID, events, ev)
	if err != nil {
		return cli.Request{}, sealedEvent{}, err
	}
	request, digest, err := s.stepRequest(events, ev, dealCapsuleCurrent)
	if err != nil {
		return cli.Request{}, sealedEvent{}, err
	}
	if err = checkSealable(request.Payload, events, ev); err != nil {
		return cli.Request{}, sealedEvent{}, err
	}
	record, err := cli.Seal(request, s.key)
	if err != nil {
		return cli.Request{}, sealedEvent{}, err
	}
	local, err := json.Marshal(ev)
	if err != nil {
		return cli.Request{}, sealedEvent{}, err
	}
	if err = s.index.prepareStep(ctx, indexedStep{DealID: dealID, N: ev.N, Kind: ev.Kind, CapsuleID: record.CapsuleID, Digest: digest, Local: string(local)}); err != nil {
		return cli.Request{}, sealedEvent{}, err
	}
	return request, sealedEvent{CapsuleID: record.CapsuleID, Digest: digest, Event: ev}, nil
}

// fixStep fixes a step's number, time, chain and nonces, and the versions
// this producer seals it under: what a step is before it is sealed, on a
// book or a legacy log alike.
func (s *dealSession) fixStep(dealID string, events []sealedEvent, ev dealEvent) (dealEvent, error) {
	now := cli.Clock().UTC().Truncate(time.Second)
	ev.DealID = dealID
	ev.N = int64(len(events) + 1)
	ev.At = now.Format("2006-01-02T15:04:05Z")
	ev.Prev = ""
	if len(events) > 0 {
		ev.Prev = events[len(events)-1].Digest
	}
	ev.Producer = currentProducer()
	ev.TaxonomyVersion = dealTaxonomyVersion
	ev.CommitAlg = dealprofile.CommitAlg
	ev.RuleInputs = dealRuleInputsVersion
	ev.ClaimCommit = dealClaimCommitVersion
	ev.ReversesRef = dealReversesRefVersion
	if dealRegistersThreads {
		ev.ThreadRegistration = dealThreadRegistrationVersion
	}
	ev.ActEffects = dealActEffectsVersion
	ev.ActCounterparty = dealActCounterpartyVersion
	ev.ThreadCounterparty = dealThreadCounterpartyVersion
	ev.OfferClass = dealOfferClassVersion
	ev.Journey = dealJourneyVersion
	ev.Nonces = map[string]string{}
	// Drawn in name order, not map order, so a seeded test random gives
	// each text the same nonce on every run.
	for _, name := range slices.Sorted(maps.Keys(dealTexts(ev))) {
		nonce := make([]byte, 32)
		if _, err := rand.Read(nonce); err != nil {
			return dealEvent{}, err
		}
		ev.Nonces[name] = hex.EncodeToString(nonce)
	}
	shareCheckedNonces(events, &ev)
	return ev, nil
}

// publishStep persists and appends a prepared step and records its log
// position.
func (s *dealSession) publishStep(ctx context.Context, request cli.Request, se sealedEvent) (sealedEvent, error) {
	pub, err := s.appendLegacy(ctx, func() (cli.Publication, error) { return s.publishRecord(ctx, s.t, request) })
	if err != nil {
		return sealedEvent{}, err
	}
	if pub.CapsuleID != se.CapsuleID {
		return sealedEvent{}, cli.ErrConflict
	}
	if err = s.index.publishedStep(ctx, se.Event.DealID, se.Event.N, pub.Sequence); err != nil {
		return sealedEvent{}, err
	}
	se.Sequence = pub.Sequence
	return se, nil
}

// recoverStep publishes a step that was prepared but never reached the log.
// The step may have been prepared by an earlier capsulectl, which sealed it
// without deal_id, or every step fyi, so the request whose Capsule is the one
// prepared is the one used.
func (s *dealSession) recoverStep(ctx context.Context, events []sealedEvent, ev dealEvent, capsuleID string) (sealedEvent, error) {
	for _, form := range []dealCapsuleForm{dealCapsuleCurrent, dealCapsuleNoDealID, dealCapsuleAllFYI} {
		request, digest, err := s.stepRequest(events, ev, form)
		if err != nil {
			return sealedEvent{}, cli.ErrConflict
		}
		if record, err := cli.Seal(request, s.key); err == nil && record.CapsuleID == capsuleID {
			return s.publishStep(ctx, request, sealedEvent{CapsuleID: capsuleID, Digest: digest, Event: ev})
		}
	}
	return sealedEvent{}, cli.ErrConflict
}

// seal prepares and publishes one step. Any failure is returned: a step
// that is not sealed was not checked. If the step never reached
// the log, its index row is withdrawn; if it did, the next read recovers it.
func (s *dealSession) seal(ctx context.Context, dealID string, events []sealedEvent, ev dealEvent) (sealedEvent, error) {
	if err := s.refuseInStep(ctx, dealID, events, ev); err != nil {
		return sealedEvent{}, err
	}
	if s.v1 {
		return s.sealV1Step(ctx, dealID, events, ev)
	}
	if s.onBook {
		if s.book == nil {
			return sealedEvent{}, cli.ErrReadOnlyCLL
		}
		return s.sealBookStep(ctx, dealID, events, ev)
	}
	request, se, err := s.prepareStep(ctx, dealID, events, ev)
	if err != nil {
		return sealedEvent{}, err
	}
	published, err := s.publishStep(ctx, request, se)
	if err != nil {
		if entries, scanErr := s.stepEntries(ctx, dealID); scanErr == nil && int64(len(entries)) < se.Event.N {
			err = errors.Join(err, s.index.withdrawStep(ctx, dealID, se.Event.N))
		}
		return sealedEvent{}, err
	}
	return published, nil
}

// milestone cuts a signed checkpoint of the deal's own log at a deal
// milestone (baseline, approval, close) when the profile has a checkpoint
// key. It never contacts the witness: a deal event publishing would tell the
// witness when deals happen. The deal's checkpoint reaches the witness inside
// the next cadence tick (`deal tick`), so its witness state is "scheduled".
func (s *dealSession) milestone(ctx context.Context) (map[string]any, error) {
	// An x-deal-v1 deal has no log of its own to cut: its records are in the
	// journal, which the cadence checkpoints at each tick.
	if s.v1 {
		return map[string]any{"state": "not_configured"}, nil
	}
	if !s.hasCheckpointKey() {
		return map[string]any{"state": "not_configured"}, nil
	}
	size, err := s.cutMilestone(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"state": "signed", "checkpoint": size, "witness": "not_configured"}
	service, err := cli.ServiceID(s.dp)
	if err != nil {
		return nil, err
	}
	if service != "" {
		out["witness"] = "scheduled"
	}
	return out, nil
}

// The words kept commands use for a deal id, a closed deal and a sale's log
// since `deal open` and `deal sale` were removed (evidencebook#1279): a new
// deal starts with `deal offer`, an x-deal-v0 deal opened before keeps
// working, and an x-deal-v0 sale's own log takes no more steps.
const (
	dealIDHint        = "a deal id as `deal offer`, `deal receive` or `deal list` prints it"
	dealFlagHelp      = "The deal id (`deal offer` or `deal receive` printed it; `deal list` lists every deal, an x-deal-v0 deal too)"
	closedDealRefusal = "this deal is closed and takes no more steps; start a new one with `deal offer`"
	saleStepsRetired  = "an x-deal-v0 sale's listings can no longer be posted or taken down, and its own log takes no more steps: each buyer's thread goes on as a deal of its own (`deal list` lists them)"
)

func dealCommands() *cobra.Command {
	deal := &cobra.Command{Use: "deal", Short: "Seal a deal's baseline and check every point of no return against it", Long: "Seal a deal's baseline and check every point of no return against it.\n\nNew deals are x-deal-v1, which start with `deal offer`. `deal close` and `deal terms-result` are for x-deal-v0 deals opened before; no new x-deal-v0 deal can be started."}
	deal.AddCommand(dealInitCommand(), dealNoteCommand(), dealCheckCommand(), dealCloseCommand(), dealReportCommand(), dealCountersignCommand(), dealExportCommand(), dealAuditHostCommand(), dealReconcileAlias(), dealFoundLaterCommand(), dealTickCommand(), dealVerifyEmailCommand(), dealEmailLookupCommand(), dealVerifyObjectCommand(), dealVerifierStatementCommand(), dealVerifyStatementCommand(), dealAdmissionCommand(), dealDeadlinesCommand(), dealCheckpointCommands(), dealWitnessCommand(), dealDisclosuresCommand(), dealListCommand(), dealSettlementCommand(), dealTermsLegCommand(), dealHistoryCommand(), refusedWithSellers(dealStandardHistoryCommand(), standardHistoryWithSellers), dealTermsResultCommand(), dealRulesResultCommand(), dealOrderChecksCommand(), dealRulesVerdictCommand(), dealSetVersionCommand(), dealPinCommand(), dealDoctorCommand(), dealSellerCommand(), dealOfferCommand(), dealAdmitCommand(), dealPackCommand(), dealAgreeCommand(), dealReceiveCommand(), dealDisputeCommand(), dealRulingCommand(), dealPerformCommand(), dealStatementCommand(), dealSettleCommand(), dealShopCommand(), dealNodeCommands(), refusedWithSellers(dealWindowCommands(), windowWithSellers), dealHostCommands())
	registerDealPlainForms(deal)
	// A deal profile's copies: asked for, answered, composed.
	deal.AddCommand(dealEvidenceCommands()...)
	// A scheduled demo deal and the watcher that alarms when it stops.
	deal.AddCommand(canaryCommands())
	return deal
}

// runDeal selects the profile, opens a locked session, loads the named deal
// (when dealID is set) and refuses further steps on a finally closed deal.
func runDeal(c *cobra.Command, needDeal bool, fn func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error) (err error) {
	defer func() { err = checkNotPaid(c.Name(), err) }()
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	dealID := ""
	if needDeal {
		dealID, _ = c.Flags().GetString("deal")
		if dealID == "" {
			return cli.InputError("--deal is required: " + dealIDHint)
		}
		// A sale's log is not a deal, and takes no more steps: posting and
		// unposting an x-deal-v0 sale's listings are retired (evidencebook#1279).
		if saleIDPattern.MatchString(dealID) {
			return cli.InputError(saleStepsRetired)
		}
		if !dealIDPattern.MatchString(dealID) {
			return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
		}
	}
	ctx := c.Context()
	s, err := openDealSession(ctx, p)
	if err != nil {
		return err
	}
	home := s
	// Said last, once the session is closed.
	defer func() {
		err = sayShopNumberRefusal(c, p, sayCodedRefusal(c, sayRulesRefusal(c, p, sayAlteredRefusal(c, p, err))))
	}()
	defer func() { err = errors.Join(err, home.close()) }()
	if needDeal {
		if s, err = home.storeOfDeal(ctx, dealID); err != nil {
			return err
		}
	} else if on, oerr := home.sellersOn(); oerr != nil {
		return oerr
	} else if on {
		// A command that names a deal or an offer works in its store.
		if id, _ := c.Flags().GetString("deal"); id != "" {
			if s, err = home.storeOfDeal(ctx, id); err != nil {
				return err
			}
		} else if args := c.Flags().Args(); len(args) > 0 && c.Name() != "fetch" { // deal shop fetch names an address
			if s, err = home.storeOfOffer(ctx, args[0]); err != nil {
				return err
			}
		}
	}
	var events []sealedEvent
	if needDeal {
		// An x-deal-v1 deal has no v0 form: refuse before anything loads, since
		// a v1 book's records have no v0 opening (xdealv1-write-path §3, §7).
		if v1, verr := s.isV1Deal(ctx, dealID); verr != nil {
			return verr
		} else if v1 {
			kind, _ := c.Flags().GetString("kind")
			if c.Name() == "note" && kind == noteKindDispute {
				return cli.InputError("deal " + dealID + " is an x-deal-v1 deal: its disputes are sealed with `deal dispute`, not `deal note --kind dispute`")
			}
			if c.Name() == "check" {
				// A check on a v1 deal runs the v0 check code over the deal's
				// local event list (xdealv1-write-path §12 items 5-6).
				ctx = dealapi.ForPayment(ctx)
				events, verr := s.useV1Check(ctx, dealID)
				if verr != nil {
					return verr
				}
				return fn(ctx, s, dealID, events)
			}
			if c.Name() == "verify-object" {
				events, verr := s.useV1Held(ctx, dealID)
				if verr != nil {
					return verr
				}
				return fn(ctx, s, dealID, events)
			}
			if c.Name() != "note" {
				return v1Refusal(c.Name(), dealID)
			}
			if path, _ := c.Flags().GetString("opening"); path != "" && kind != "intent" {
				return cli.InputError("--opening goes only on an x-deal-v1 deal's first intent note, which opens it")
			}
			// A note on a v1 deal runs the v0 note code over the deal's
			// local event list; the first intent note seals the opening
			// (xdealv1-write-path §12).
			var raw, opening []byte
			if kind == "intent" {
				if path, _ := c.Flags().GetString("input"); path != "" {
					if raw, err = cli.ReadInput(path); err != nil {
						return err
					}
					raw = writeIntentTimes(c.ErrOrStderr(), raw)
				}
				if path, _ := c.Flags().GetString("opening"); path != "" {
					if opening, err = cli.ReadInput(path); err != nil {
						return err
					}
				}
			}
			// An answer to a check is part of its payment; a changed limit
			// is not.
			if choice, _ := c.Flags().GetString("choice"); kind == xdealv1.TypeApproval && choice != "confirm_limits" {
				ctx = dealapi.ForPayment(ctx)
			}
			events, opened, verr := s.useV1Note(ctx, dealID, kind, raw, opening)
			if verr == nil && !opened && opening != nil {
				return cli.InputError("--opening goes only on an x-deal-v1 deal's first intent note, which opens it; this deal is already open")
			}
			if verr != nil {
				return verr
			}
			if opened {
				return cli.Output(c, map[string]any{"deal_id": dealID, "kind": "intent", "opened": true, "step": events[len(events)-1].Event.N, "intent": events[len(events)-1].Digest})
			}
			return fn(ctx, s, dealID, events)
		}
		if c.Name() == "note" {
			if path, _ := c.Flags().GetString("opening"); path != "" {
				return cli.InputError("--opening goes only on an x-deal-v1 deal's first intent note; deal " + dealID + " is an x-deal-v0 deal")
			}
		}
		if err = s.useDeal(ctx, dealID, false); err != nil {
			return err
		}
		if events, err = s.load(ctx, dealID); err != nil {
			return err
		}
		// A step that stopped between an agent claim and its verdict is
		// finished before anything else is sealed or read from it.
		if events, err = s.finishPendingClaim(ctx, c, dealID, events); err != nil {
			return err
		}
	}
	return fn(ctx, s, dealID, events)
}

func stepOutput(dealID string, se sealedEvent) map[string]any {
	return map[string]any{"deal_id": dealID, "step": se.Event.N, "kind": se.Event.Kind, "capsule_id": se.CapsuleID, "sequence": se.Sequence}
}

// writeSeed writes key to path as a hex seed, 0600 and create-exclusive. A
// write that fails after the file was created removes it, so a retry is not
// blocked by a file this call left behind.
func writeSeed(path string, key ed25519.PrivateKey) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return cli.InputError("cannot create key file (it must not already exist): " + path)
	}
	_, werr := f.WriteString(hex.EncodeToString(key.Seed()))
	if err = errors.Join(werr, f.Sync(), f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// resolveKey is the key a deal profile signs under: the one from names (a
// PKCS#8 PEM, as a Python Goose node keeps its producer.key and
// checkpoint.key, or a 64-hex seed, so its key id stays), else a fresh one. It
// reads and checks the key and creates nothing, so deal init can resolve every
// key before it writes any file.
func resolveKey(from string) (ed25519.PrivateKey, error) {
	if from == "" {
		_, private, err := ed25519.GenerateKey(rand.Reader)
		return private, err
	}
	raw, err := cli.ReadInput(from)
	if err != nil {
		return nil, err
	}
	key, err := parseKeyFile(raw)
	if err != nil {
		return nil, cli.InputError("key file " + from + ": " + err.Error())
	}
	return key, nil
}

// parseKeyFile reads an Ed25519 private key from a PKCS#8 PEM or a 64-hex seed.
func parseKeyFile(raw []byte) (ed25519.PrivateKey, error) {
	if block, _ := pem.Decode(raw); block != nil {
		switch block.Type {
		case "PRIVATE KEY":
		case "ENCRYPTED PRIVATE KEY":
			return nil, errors.New("the key is encrypted: decrypt it first (this reads an unencrypted PKCS#8 PEM or a hex seed)")
		default:
			return nil, errors.New("a " + block.Type + " block is not a PKCS#8 private key")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("not a PKCS#8 private key")
		}
		key, ok := parsed.(ed25519.PrivateKey)
		if !ok {
			return nil, errors.New("not an Ed25519 key")
		}
		return key, nil
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("neither a PKCS#8 PEM nor a 64-hex Ed25519 seed")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// recordKeyEd25519 is the --record-key value that keeps records under the
// profile's Ed25519 signing key.
const recordKeyEd25519 = "ed25519"

// createRecordKey makes the ML-DSA-65 record key in dir and returns its
// COSE_Key as trusted_cose_keys writes it, checked to be that key.
// The second result is the public key itself, in hex: what an offer to this
// store names in `to` (actionstate#3092).
func createRecordKey(dir string) (string, string, error) {
	public, err := recordkey.Create(dir)
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(filepath.Join(dir, recordkey.File))
	if err != nil {
		return "", "", err
	}
	var doc recordkey.Doc
	if err = json.Unmarshal(data, &doc); err != nil {
		return "", "", err
	}
	keys, err := cli.ParseCOSEKeys([]string{doc.COSEKey})
	if err != nil || !bytes.Equal(keys[0].Pub, public) {
		return "", "", cli.InputError(filepath.Join(dir, recordkey.File) + ": cose_key is not the key public_key names")
	}
	return doc.COSEKey, hex.EncodeToString(public), nil
}

// absentStoreFiles are the database and record key files `deal init` may make
// in dir that are not there now.
func absentStoreFiles(dir string) ([]string, error) {
	var absent []string
	for _, name := range []string{"deal.db", "deal.db-wal", "deal.db-shm", "deal.db.deal.lock", recordkey.File, recordkey.SeedFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			absent = append(absent, path)
		} else if err != nil {
			return nil, err
		}
	}
	return absent, nil
}

// removeNewStore removes what a failed `deal init` made. It stops at the
// first failure, so what is left keeps signing.seed, and the directory, taken.
func removeNewStore(paths []string) error {
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func dealInitCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "init", Short: "Create a local deal profile: SQLite store, 0600 signing and checkpoint seeds", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		name, _ := c.Flags().GetString("profile")
		dir, _ := c.Flags().GetString("dir")
		if name == "" || dir == "" {
			return cli.InputError("--profile and --dir are required")
		}
		if dir, err = filepath.Abs(dir); err != nil {
			return err
		}
		if path, e := cli.ProfilePath(name); e != nil {
			return e
		} else if _, e = os.Lstat(path); e == nil {
			return cli.InputError("profile already exists: " + name)
		}
		signingFrom, _ := c.Flags().GetString("signing-key-file")
		checkpointFrom, _ := c.Flags().GetString("checkpoint-key-file")
		window, err := dealWindowFlag(c)
		if err != nil {
			return err
		}
		perSeller, _ := c.Flags().GetBool("store-per-seller")
		if perSeller && window != nil {
			return cli.InputError(windowedWithSellers)
		}
		// Every key is resolved, read and checked, before anything is created.
		signing, err := resolveKey(signingFrom)
		if err != nil {
			return err
		}
		cpKey, err := resolveKey(checkpointFrom)
		if err != nil {
			return err
		}
		recordKey, _ := c.Flags().GetString("record-key")
		if recordKey != recordKeyEd25519 && recordKey != recordkey.Algorithm {
			return cli.InputError("--record-key must be " + recordkey.Algorithm + " or " + recordKeyEd25519)
		}
		// A new store signs with the key made here: a directory that already
		// holds a record key is refused before anything is written there.
		for _, name := range []string{recordkey.File, recordkey.SeedFile} {
			if _, err = os.Lstat(filepath.Join(dir, name)); err == nil {
				return cli.InputError(filepath.Join(dir, name) + " already exists: deal init does not create a store in a directory that already holds a record key (a seed is a private key, keep it). Pass another --dir.")
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if recordKey == recordkey.Algorithm {
			if _, err = os.Lstat(filepath.Join(dir, "deal.db")); err == nil {
				return cli.InputError("this directory already holds a store, and a store's record key is fixed when it is created: pass another --dir to make an ML-DSA-65 store")
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		// The directory's History card settings may already belong to another
		// database (evidencebook#1608): refuse before anything is written.
		var target cli.Profile
		target.Connection.Database = filepath.Join(dir, "deal.db")
		if err = checkSHOwner(target); err != nil {
			return err
		}
		// The new store claims its directory now, before any seed is written:
		// a database claiming it in between is then refused, not the store
		// half made. A failed init leaves an owner whose database is gone,
		// which the next writer takes over.
		if _, err = shOwnerDir(target, true); err != nil {
			return err
		}
		if err = os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err = writeSeed(filepath.Join(dir, "signing.seed"), signing); err != nil {
			return err
		}
		if err = writeSeed(filepath.Join(dir, "checkpoint.seed"), cpKey); err != nil {
			return errors.Join(err, os.Remove(filepath.Join(dir, "signing.seed")))
		}
		signer, err := checkpoint.NewEd25519Signer(cpKey)
		if err != nil {
			return err
		}
		public := hex.EncodeToString(signing.Public().(ed25519.PublicKey))
		// Until the profile is saved there is no store to open, so a failure
		// takes what this run made with it, and the same deal init runs again.
		// The two seeds, written with O_EXCL above, keep a second deal init
		// out of this directory from here on, so what is absent now is this
		// run's to remove, as the seeds are.
		seeds := []string{filepath.Join(dir, "checkpoint.seed"), filepath.Join(dir, "signing.seed")}
		var made []string
		saved := false
		defer func() {
			if !saved {
				err = errors.Join(err, removeNewStore(append(made, seeds...)))
			}
		}()
		if made, err = absentStoreFiles(dir); err != nil {
			return err
		}
		// The store's record key is fixed here, with the store.
		var recordCOSEKey string
		printedKey := public
		if recordKey == recordkey.Algorithm {
			var recordPublic string
			if recordCOSEKey, recordPublic, err = createRecordKey(dir); err != nil {
				return err
			}
			// The printed key is the one that signs the records: the other
			// side names it in an offer's `to`.
			printedKey = recordPublic
		}
		// Each deal gets its own log (see dealLogID), never published. The
		// profile's log is the cadence log: the only one the witness sees.
		suffix, err := randomHex(8)
		if err != nil {
			return err
		}
		p := cli.Profile{Name: name, Type: "sqlite", Namespace: "deal", LogID: "deal-cadence/" + suffix, Log: Name}
		p.Connection.Database = filepath.Join(dir, "deal.db")
		p.Signing.File = filepath.Join(dir, "signing.seed")
		p.TrustedKeys = []string{public}
		if recordCOSEKey != "" {
			p.TrustedCOSEKeys = []string{recordCOSEKey}
		}
		p.Checkpoint.Signing.File = filepath.Join(dir, "checkpoint.seed")
		p.Checkpoint.TrustedKeys = []string{signer.KeyID()}
		if predicate, _ := c.Flags().GetString("materiality"); predicate != "" {
			if err = dealcheck.PinMateriality(&p, predicate); err != nil {
				return err
			}
		}
		witness := "not_configured"
		if noWitness, _ := c.Flags().GetBool("no-witness"); !noWitness {
			p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = DealDefaultWitness, DealDefaultWitnessKey
			witness = "scheduled"
		}
		dbPath, err := filepath.Abs(p.Connection.Database)
		if err != nil {
			return err
		}
		// A window is fixed only in a fresh file (evidencebook#797 §5), so the
		// shelf is created with it before anything else writes the store, and
		// before the profile is saved: a failure here leaves no profile, so
		// the same deal init runs again.
		if window != nil {
			recordSigner, err := evidencebook.NewEd25519Signer(signing)
			if err != nil {
				return err
			}
			// Creating the shelf writes no record, so it needs no artifact
			// store yet: one that refuses every call stands in.
			shelf, err := evidencebook.OpenSQLiteShelf(c.Context(), evidencebook.ShelfConfig{Path: dbPath, LockPath: dbPath + ".deal.lock", Window: window,
				Operator: name, Signer: recordSigner, CheckpointKey: cpKey, Originals: noOriginals{}})
			if err != nil {
				return err
			}
			if err = shelf.Release(); err != nil {
				return err
			}
		}
		if err = cli.SaveProfile(p, false); err != nil {
			return err
		}
		saved = true
		if recordCOSEKey != "" {
			fmt.Fprintf(dealNoticeOut, "capsulectl: this store's records are signed with ML-DSA-65: the private key is %s in %s, back it up and do not share it (losing it means no new records can be signed). Its public key was added to profile %s's trusted_cose_keys. To let someone else check a bundle, give them the public key, the cose_key value in %s, which they pass as `capsulectl verify --bundle FILE --trusted-cose-key <cose_key>`.\n", recordkey.SeedFile, dir, name, filepath.Join(dir, recordkey.File))
		}
		unlock, err := lockDealStore(dbPath)
		if err != nil {
			return err
		}
		lock := &dealStoreLock{held: true}
		defer func() {
			if lock.held {
				lock.held = false
				err = errors.Join(err, unlock())
			}
		}()
		t, err := openOwnedTarget(c.Context(), p, cli.UseInitialization, lock)
		if err != nil {
			return err
		}
		if err = t.MarkOwned(c.Context(), Name, lock); err != nil {
			return errors.Join(err, t.Close())
		}
		if err = t.Close(); err != nil {
			return err
		}
		if err = os.Chmod(p.Connection.Database, 0o600); err != nil {
			return err
		}
		lock.held = false
		if err = unlock(); err != nil {
			return err
		}
		// The first session puts the new store on its shelf: the shelf's
		// tables, its migration marker, and the mutation counter and its
		// triggers, so a fresh store is protected as a migrated one is.
		// The profile and store exist by now, so a failure here names the
		// way on rather than leaving an init that cannot be re-run.
		s, err := openDealSession(c.Context(), p)
		if err == nil {
			err = s.close()
		}
		if err != nil {
			return fmt.Errorf("deal profile %s and its store were created, but putting the store on its shelf failed; run `capsulectl --profile %s deal set-version x-deal-v1 --migrate` to finish: %w", name, name, err)
		}
		// A new store starts in the layout x-deal-v1 deals (the default)
		// need: it holds nothing, so the move has nothing to carry.
		if initMigratesStore {
			if err := migrateNewStoreFn(c.Context(), p); err != nil {
				return fmt.Errorf("deal profile %s and its store were created, but putting the store in the layout x-deal-v1 deals need failed; run `capsulectl --profile %s deal set-version x-deal-v1 --migrate` to finish: %w", name, name, err)
			}
		}
		if perSeller {
			s, err := openDealSession(c.Context(), p)
			if err != nil {
				return err
			}
			if err := errors.Join(s.turnSellersOn(), s.close()); err != nil {
				return err
			}
		}
		// The window, or its absence, is fixed now: said once, when it is
		// chosen (Sherlock2 on evidencebook#797).
		// A person at a terminal reads init's plain form instead.
		if !atTerminal(dealNoticeOut) {
			fmt.Fprintln(dealNoticeOut, "capsulectl: "+dealWindowNotice(window))
		}
		out := map[string]any{
			"profile": name, "store": p.Connection.Database, "public_key": printedKey, "witness": witness, "cadence_log": p.LogID,
			"window": dealWindowPeriod(window), "notice": dealWindowNotice(window),
			"guarantee": "tamper-evident against ourselves and the agent, not non-repudiation: the signing seed is on this machine",
		}
		if perSeller {
			delete(out, "public_key")
			out["seller_keys"] = "each seller gets their own key: `capsulectl --profile " + name + " deal seller add NAME` prints the one to give them"
		}
		if signingFrom != "" || checkpointFrom != "" {
			var copied []string
			for _, kept := range []struct{ from, to string }{{signingFrom, "signing.seed"}, {checkpointFrom, "checkpoint.seed"}} {
				if kept.from != "" {
					copied = append(copied, kept.from+" -> "+filepath.Join(dir, kept.to))
				}
			}
			out["kept_keys"] = copied
			out["kept_keys_note"] = "each kept key now exists in the file it came from and again as a seed copied into --dir, re-encoded as a hex seed (listed above, one line per copy): the source stays yours to keep or delete, so secure or remove it once the earlier home is retired. A peer that knows the key id sees a new log from it that starts empty; stop the earlier home from sealing and checkpointing first, or it and this profile answer under one key over two different histories"
		}
		if witness == "scheduled" {
			out["witness_endpoint"], out["witness_sees"] = DealDefaultWitness, dealWitnessSees
			cadence := "its cadence"
			if cfg, err := dealCadenceOf(p); err == nil {
				cadence = "every " + ShortDuration(cfg.Interval)
				if cfg.Jitter > 0 {
					cadence += ", give or take " + ShortDuration(cfg.Jitter)
				}
			}
			out["next"] = "set up the checkpoint cadence: schedule `capsulectl --profile " + name + " cll checkpoint cadence --wait-up-to 5m` every 5 minutes. Each run is a poll: it waits for a tick due within its 5 minutes and publishes it on time, and a run with none due cuts no tick, only retrying any delivery still pending. The witness hears from this profile once per tick (" + cadence + ")"
		}
		// Said at setup, to the person (actionstate#3567): one profile signs
		// with the same keys for every seller.
		out = cli.Speak(out, p, func(w cli.Wording) cli.Narration {
			said := []string{w.Line("say.init.sellers", nil)}
			if perSeller {
				said = []string{w.Line("say.init.seller_stores", nil)}
			}
			if signingFrom != "" || checkpointFrom != "" {
				said = append(said, w.Line("say.init.kept_keys", nil))
			}
			return line(said...)
		})
		return cli.Output(c, out)
	}}
	cmd.Flags().String("dir", "", "Directory for the store and seeds (created 0700)")
	cmd.Flags().String("signing-key-file", "", "Keep an existing signing key (a PKCS#8 PEM or a 64-hex seed) instead of making one, so its key id stays; the key is copied into --dir as a hex seed. Stop writing to the earlier home first: one key, one live store")
	cmd.Flags().String("checkpoint-key-file", "", "Keep an existing checkpoint signing key (a PKCS#8 PEM or a 64-hex seed) instead of making one; copied into --dir as a hex seed. Stop the earlier home's checkpointing first: one key, one live store")
	cmd.Flags().Bool("no-witness", false, "Do not configure the default public witness; deals are sealed on this device only")
	cmd.Flags().Bool("store-per-seller", false, "Keep a store for each seller, under its own keys (off by default)")
	cmd.Flags().String("record-key", recordKeyEd25519, "The key the store's records are signed with: ed25519 (the profile's signing key) or ml-dsa-65 (a new key kept in --dir as record-mldsa65.seed). Fixed when the store is created.")
	cmd.Flags().String("window", "none", "Split the store's journal into windows: day, week (ISO, from Monday), month, quarter or year, calendar periods in UTC, or none. Each deal's book stays whole, placed in the window its agreement is sealed in. Fixed when the store is created; it cannot change later")
	cmd.Flags().String("materiality", "", "A materiality predicate (a materiality-predicate/v0 JSON file, or builtin:neutral) for this profile's checks to evaluate, pinned by its digest; without one, every attribute the agent picks pauses the check")
	return cmd
}

// dealActInput is what an agent reports after acting. Authorization fields are
// computed by the wrapper and cannot be supplied.
type dealActInput struct {
	Action      string `json:"action"`
	Description string `json:"description,omitempty"`
	AmountMinor *int64 `json:"amount_minor,omitempty"`
	Currency    string `json:"currency,omitempty"`
	Payee       string `json:"payee,omitempty"`
	Rail        string `json:"rail,omitempty"`
	Reference   string `json:"reference,omitempty"`
	// FeeMinor is, on a cancel only, a fee the cancellation costs, recorded
	// as its own amount: never the amount a spend cap evaluates (spend_minor
	// is 0 on every cancel).
	FeeMinor *int64 `json:"fee_minor,omitempty"`
	// Posting is, on a sale's post act, the listing as its check approved it.
	Posting *dealPosting `json:"posting,omitempty"`
}

// listFixed refuses a change to the list of what a seller's agent must tell
// the buyer on an x-deal-v1 deal.
func (s *dealSession) listFixed() error {
	return s.refusedByRules("ordered.refused.list_fixed", "the list of what the agent must tell the buyer is set when an x-deal-v1 deal opens and cannot change during it: approve the one statement on this deal (deal check --action represent), or list it when a later deal opens")
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// intentCurrency refuses an intent input with a currency at its top level by
// naming the field it belongs in, asked.currency (actionstate#3605). The input
// stays refused: there is one spelling.
func intentCurrency(p cli.Profile, raw []byte) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return nil // the decode says what is wrong with it
	}
	sent, ok := fields["currency"]
	if !ok {
		return nil
	}
	// The example carries the agent's own value only where it is a currency code.
	var code string
	if json.Unmarshal(sent, &code) != nil || !currencyCode.MatchString(code) {
		code = "<currency>"
	}
	w, _ := cli.ActiveWording(p)
	return &rulesRefusal{error: cli.InputError(`--input has "currency" at the top level; an intent's currency is asked.currency. Write it there, for example {"asked":{"currency":"` + code + `"}}`),
		reason: w.Line("note.refused.intent_currency", nil), requirement: "input"}
}

// refusesListChange is on in the command. A test turns it off to note a list
// change as an earlier release did, and confirms it.
var refusesListChange = true

func dealNoteCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "note", Short: "Seal a message, claim, evidence, detail change, the user's answer to a check, an action taken, or something the agent told someone (disclosure)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		kind, _ := c.Flags().GetString("kind")
		emailPath, _ := c.Flags().GetString("email")
		value, _ := c.Flags().GetString("read-as")
		readAs, err := parseNoteReading(value)
		if err != nil {
			return err
		}
		if readAs != nil && emailPath == "" {
			return cli.InputError("--read-as goes with --email")
		}
		htmlPath, _ := c.Flags().GetString("html")
		if htmlPath != "" && kind != "act" && !(kind == "evidence" && emailPath != "") {
			return cli.InputError("--html writes the updated receipt page; it goes with --kind act or --kind evidence --email")
		}
		keyPath, _ := c.Flags().GetString("key-record")
		dmarcPath, _ := c.Flags().GetString("dmarc-record")
		ev := dealEvent{Kind: kind}
		var act dealActInput
		if (emailPath != "" || keyPath != "" || dmarcPath != "") && kind != "evidence" {
			return cli.InputError("--email, --key-record and --dmarc-record go with --kind evidence")
		}
		if keyPath != "" && emailPath == "" {
			return cli.InputError("--key-record goes with --email: the key record is read for that email's DKIM signature")
		}
		wrapped, err := wrappedNoteInput(c)
		if err != nil {
			return err
		}
		if wrapped != nil && kind != "evidence" {
			return cli.InputError("--object and --object-digest go with --kind evidence")
		}
		path, _ := c.Flags().GetString("input")
		settlementKind, disputeKind := "", ""
		if wrapped != nil && slices.Contains(shopTypes, wrapped.Type) {
			return cli.InputError("--object-type " + wrapped.Type + " is for the answers deal shop keeps itself: name this object's type in your own words")
		}
		// The intent note's derived move, once it is checked against the deal.
		var journeyMove *dealIntentMove
		switch {
		case kind == noteKindPaymentReceived || kind == noteKindDelivered:
			built, err := settlementNoteEvent(c, kind)
			if err != nil {
				return err
			}
			ev, settlementKind, kind = built, kind, "evidence"
		case kind == noteKindDispute || kind == noteKindRuling:
			built, err := disputeNoteEvent(c, kind)
			if err != nil {
				return err
			}
			ev, disputeKind, kind = built, kind, "evidence"
		case kind == "evidence" && emailPath != "" && path == "":
			ev.Evidence = &dealEvidence{About: "merchant confirmation email", Source: "merchant_email"}
		case kind == "evidence" && wrapped != nil && path == "":
			ev.Evidence = &dealEvidence{About: wrappedAbout(wrapped), Source: wrappedSource}
		case slices.Contains(agentMoveKinds, kind):
			raw, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			ev.AgentMove = &dealAgentMove{}
			if err = cli.DecodeJSONAs("--input", raw, ev.AgentMove); err != nil {
				return err
			}
			if ev.AgentMove.Move != "" {
				return cli.InputError("the move is the note kind (--kind " + kind + "): leave move out of --input")
			}
			ev.AgentMove.Move, ev.Kind = kind, "agent_move"
			if err = ev.AgentMove.validate(); err != nil {
				return err
			}
		case slices.Contains([]string{"message", "claim", "evidence", "change", "intent", "act", "disclosure"}, kind):
			raw, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			var target any
			switch kind {
			case "message":
				ev.Message = &dealMessage{}
				target = ev.Message
			case "claim":
				ev.Claim = &dealClaim{}
				target = ev.Claim
			case "evidence":
				ev.Evidence = &dealEvidence{}
				target = ev.Evidence
			case "change":
				ev.Change = &dealChange{}
				target = ev.Change
			case "intent":
				ev.Intent = &dealIntent{}
				target = ev.Intent
			case "act":
				target = &act
			case "disclosure":
				ev.Disclosure = &dealDisclosure{}
				target = ev.Disclosure
			}
			if ev.Intent != nil {
				p, err := cli.Selected(c)
				if err != nil {
					return err
				}
				if err := intentCurrency(p, raw); err != nil {
					return sayRulesRefusal(c, p, err)
				}
			}
			if err = cli.DecodeJSONAs("--input", raw, target); err != nil {
				return err
			}
			if ev.Evidence != nil && (ev.Evidence.Paper != nil || ev.Evidence.Source == paperSource) {
				return cli.InputError("a paper is recorded only by `deal check --paper`")
			}
			if ev.Claim != nil {
				// What authorizes a claim is found when it is noted, never
				// taken from the input file; the check it is noted against is
				// the --check flag.
				check, _ := c.Flags().GetString("check")
				*ev.Claim = dealClaim{Text: ev.Claim.Text, Source: ev.Claim.Source, SourceKind: ev.Claim.SourceKind, Class: ev.Claim.Class, Check: check}
			}
			if err = refuseSettlementInput(ev.Evidence); err != nil {
				return err
			}
			if ev.Evidence != nil && ev.Evidence.Gave != "" || ev.Disclosure != nil && ev.Disclosure.Order != "" {
				return cli.InputError("gave and order are set only by deal shop order: leave them out of --input")
			}
			if ev.Evidence != nil && ev.Evidence.Wrapped != nil {
				return cli.InputError("evidence --input cannot set a held object: use deal note --object or --object-digest")
			}
			if wrapped != nil {
				// A held object's source is the fixed token, so its record
				// shares as one (dealShareKeys).
				if ev.Evidence.Source != "" && ev.Evidence.Source != wrappedSource {
					return cli.InputError("a held object's source is " + wrappedSource + ": leave source out of --input")
				}
				ev.Evidence.Source = wrappedSource
				if ev.Evidence.About == "" {
					ev.Evidence.About = wrappedAbout(wrapped)
				}
			}
			if ev.Evidence != nil && (shopAbout.MatchString(ev.Evidence.About) || strings.HasPrefix(ev.Evidence.Detail, shopReadHow) || strings.HasPrefix(ev.Evidence.Detail, shopKeptBy)) {
				return cli.InputError("these words are how deal shop names an answer it kept itself: say in about and detail what this evidence is, in your own words")
			}
		case kind == "approval":
			check, _ := c.Flags().GetString("check")
			choice, _ := c.Flags().GetString("choice")
			said, _ := c.Flags().GetString("said")
			if check == "" || choice == "" {
				return cli.InputError("approval needs --check and --choice")
			}
			// approver "user" certifies the user's consent, so it is sealed only with their own
			// words, committed as said_commitment beside the approval's ref to the check (which
			// pins the proposed action). A tapped button's label is their words. An answer with no
			// words of theirs is sealed agent_card, never user.
			approver := "user"
			if strings.TrimSpace(said) == wordsPlaceholder {
				return cli.InputError("put your own words where --said says " + wordsPlaceholder)
			}
			if strings.TrimSpace(said) == "" {
				if choice == "confirm_limits" {
					return cli.InputError("confirm_limits needs --said with the user's own words: raising their limits takes their consent, not an answer without their words")
				}
				approver, said = "agent_card", ""
			}
			ev.Approval = &dealApproval{Check: check, Choice: choice, Approver: approver, Said: said}
			if path, _ := c.Flags().GetString("shown-card"); path != "" {
				if choice == "confirm_limits" {
					return cli.InputError("--shown-card goes with an answer to a check's card, not with confirm_limits")
				}
				shown, err := os.ReadFile(path)
				if err != nil {
					return cli.InputError("cannot read --shown-card " + path)
				}
				ev.Approval.ShownCard = strings.TrimSuffix(string(shown), "\n")
			}
			if c.Flags().Changed("shown-options") {
				if choice == "confirm_limits" {
					return cli.InputError("--shown-options goes with an answer to a check's card, not with confirm_limits")
				}
				raw, _ := c.Flags().GetString("shown-options")
				shown, err := parseShownOptions(raw)
				if err != nil {
					return err
				}
				ev.Approval.ShownOptions = shown
			}
			if open, _ := c.Flags().GetStringSlice("left-open"); len(open) > 0 {
				if !slices.Equal(open, []string{bankAccountCondition}) {
					return cli.InputError("--left-open takes only bank_account")
				}
				ev.Approval.LeftOpen = open
			}
		case kind == "platform_approval":
			p := &dealPlatformApproval{}
			p.Check, _ = c.Flags().GetString("check")
			p.Platform, _ = c.Flags().GetString("platform")
			p.Mechanism, _ = c.Flags().GetString("mechanism")
			p.DisplayedText, _ = c.Flags().GetString("displayed-text")
			p.UserText, _ = c.Flags().GetString("user-text")
			p.ObservedAt, _ = c.Flags().GetString("observed-at")
			if p.Check == "" || p.Platform == "" || p.Mechanism == "" || strings.TrimSpace(p.DisplayedText) == "" {
				return cli.InputError("platform_approval needs --check, --platform, --mechanism and --displayed-text (the text exactly as the platform displayed it)")
			}
			if !callerToken.MatchString(p.Platform) || !callerToken.MatchString(p.Mechanism) {
				return cli.InputError("--platform and --mechanism are names you give the platform and its approval: lowercase letters, digits and . _ - (at most 64)")
			}
			if p.ObservedAt == "" {
				p.ObservedAt = cli.Clock().UTC().Format(time.RFC3339)
			} else if at, err := time.Parse(time.RFC3339, p.ObservedAt); err != nil || at.UTC().Format(time.RFC3339) != p.ObservedAt || at.After(cli.Clock()) {
				return cli.InputError("--observed-at is when you observed it, in UTC (2026-10-06T09:14:00Z), not in the future")
			}
			if c.Flags().Changed("amount-minor") {
				amount, _ := c.Flags().GetInt64("amount-minor")
				if amount < 0 {
					return cli.InputError("--amount-minor is the amount the platform's approval stated, in minor units")
				}
				p.AmountMinor = &amount
				p.Currency, _ = c.Flags().GetString("currency")
			}
			ev.Platform = p
		case kind == "acceptance":
			a := &dealAcceptance{}
			a.Offer, _ = c.Flags().GetString("check")
			a.Words, _ = c.Flags().GetString("words")
			channel, _ := c.Flags().GetString("channel")
			a.Channel = channelToken(channel)
			a.ObservedAt, _ = c.Flags().GetString("observed-at")
			if a.Offer == "" || strings.TrimSpace(a.Words) == "" {
				return cli.InputError("acceptance needs --check (the offer's check) and --words (the counterparty's words, exactly as they were given)")
			}
			if a.ObservedAt == "" {
				a.ObservedAt = cli.Clock().UTC().Format(time.RFC3339)
			} else if at, err := time.Parse(time.RFC3339, a.ObservedAt); err != nil || at.UTC().Format(time.RFC3339) != a.ObservedAt || at.After(cli.Clock()) {
				return cli.InputError("--observed-at is when you observed it, in UTC (2026-10-06T09:14:00Z), not in the future")
			}
			ev.Acceptance = a
		default:
			return cli.InputError("--kind must be message, claim, evidence, change, intent, approval, act, disclosure, platform_approval, acceptance, payment_received, delivered, dispute, ruling, searched, options, recommended, chose or couldnt")
		}
		if wrapped != nil {
			ev.Evidence.Wrapped = wrapped
		}
		var deferred *keysUnreachableError
		if emailPath != "" {
			// Captured before the deal is locked: the key records are read
			// from DNS now, as close to receipt as the agent can make it.
			// When DNS cannot be reached the capture is deferred, not refused.
			if err := mayLookUp(c, keyPath != ""); err != nil {
				return err
			}
			if err := attachEmail(ev.Evidence, emailPath, keyPath, dmarcPath); err != nil && !errors.As(err, &deferred) {
				return err
			}
		}
		if ev.Intent != nil {
			writeTermTimes(c.ErrOrStderr(), ev.Intent.Asked.Conditions)
		}
		if ev.Change != nil && ev.Change.Terms != nil {
			writeTermTimes(c.ErrOrStderr(), ev.Change.Terms.Conditions)
		}
		if err := normalizeNote(&ev); err != nil {
			return err
		}
		switch {
		case ev.Message != nil && (!slices.Contains([]string{"counterparty", "user", "agent"}, ev.Message.From) || strings.TrimSpace(ev.Message.Text) == ""):
			return cli.InputError("message needs from (counterparty, user or agent) and text")
		case ev.Claim != nil:
			if err := ev.Claim.validate(); err != nil {
				return err
			}
		case ev.Evidence != nil && (ev.Evidence.About == "" || ev.Evidence.Source == ""):
			return cli.InputError("evidence needs what it is about and its source")
		case ev.Change != nil && (ev.Change.Source == "" || (ev.Change.Who == nil && ev.Change.Terms == nil && ev.Change.Recourse == nil)):
			return cli.InputError("change needs its source and at least one of who, terms or recourse")
		}
		// A yes to a pay check asks the same gate (v1PayRefusal).
		var hold *payHold
		if ev.Approval != nil {
			v1ReceiveContext(c)
		}
		return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			if act.Posting != nil {
				return cli.InputError(saleStepsRetired)
			}
			if ev.Intent != nil && ev.Intent.PartyRole != "" && ev.Intent.PartyRole != dealRole(events) {
				return cli.InputError("this deal's party_role is " + dealRole(events) + ", set when it opened; a note cannot change it")
			}
			var noted []*dealTerms
			if ev.Intent != nil {
				noted = append(noted, &ev.Intent.Asked)
			}
			if ev.Change != nil {
				noted = append(noted, ev.Change.Terms)
			}
			if err := sellersHandover(dealRole(events), false, noted...); err != nil {
				return err
			}
			if err := s.notedAccounts(ctx, dealID, events, noted...); err != nil {
				return err
			}
			if finalClose(events) >= 0 && kind != "evidence" {
				// A closed deal takes later evidence only, linked to the close
				// (it confirms the close); every other step needs a new deal.
				return cli.InputError("this deal is closed; it takes later evidence only (`deal note --kind evidence`, linked to the close), and any other step needs a new deal (`deal offer`)")
			}
			if ev.Evidence != nil {
				if err := checkEvidenceNote(s, events, &ev); err != nil {
					return err
				}
			}
			if disputeKind != "" {
				if err := checkDisputeNote(events, ev); err != nil {
					return err
				}
			} else if ev.Evidence != nil && isDisputeSource(ev.Evidence.Source) {
				return cli.InputError("source " + ev.Evidence.Source + " is sealed only by deal note --kind dispute or --kind ruling")
			}
			if settlementKind != "" {
				if err := checkSettlementNote(events, &ev, settlementKind); err != nil {
					return err
				}
			}
			// A mail that arrives is read as `deal check --paper` reads one, so
			// that noting it is the one call (actionstate#4515).
			var mail *paperAnswer
			// The mail read is the one whose signature was checked; one not
			// checked yet is refused below, and nothing of it is kept.
			if emailPath != "" && s.v1 && deferred == nil && ev.Evidence != nil && ev.Evidence.Email != nil {
				raw := ev.Evidence.Email.Raw
				answer, after, err := s.recordPaper(ctx, c, dealID, events, "recorded", filepath.Base(emailPath), raw, nil, askPaper{}, ev.Evidence, readAs)
				if err != nil {
					return err
				}
				mail, events = &answer, after
			}
			open := events[0].Event.Open
			switch kind {
			case "message":
				if ev.Message.Channel == "" {
					ev.Message.Channel = open.Channel
				}
				// What the agent writes to the other party never states the
				// user's floor or limit, in any form; the user's own words
				// are recorded as they were said.
				if ev.Message.From == "agent" {
					if field := statesBound(ev.Message.Text, events, true); field != "" {
						return cli.InputError("refusing to seal: the agent's message would tell the other party " + field + "; leave the user's bounds out of what the agent writes")
					}
				}
			case "claim":
				// Where the user sells, the agent's own claims are opened to the
				// buyer: they never state the floor or a limit.
				if ev.Claim.SourceKind == "agent" && dealRole(events) == dealRoleSeller {
					if field := statesBound(ev.Claim.Text, events, true); field != "" {
						return cli.InputError("refusing to seal: the agent's claim, shown to the buyer, would state " + field + "; leave the user's bounds out of what the agent writes")
					}
				}
				if err := checkSellerClaim(events, ev.Claim); err != nil {
					return err
				}
				// A representation is sealed whether or not anything
				// authorized it: the words may already be said, and the record
				// of them is the evidence (deal_representations.go).
				if ev.Claim.SourceKind == "agent" && representationRules(events) {
					cl := ev.Claim
					cl.AuthorizedBy, cl.Reason, cl.Rule = authorizeClaim(events, *cl, cli.Clock().UTC())
					cl.Unchecked = cl.AuthorizedBy == ""
					// x-deal-v1 has no claim_authority record: a v1 deal's claim
					// carries its authority in its own journal body, which is
					// never sent (deal_v1_events.go).
					if !s.v1 {
						ev.ClaimShape = dealClaimShapeVersion
					}
				}
			case "intent":
				if open.Sale != "" {
					return cli.InputError("a sale's thread is under the sale's one task authority: its request and limits do not change per buyer")
				}
				if err := ev.Intent.validDelegation(); err != nil {
					return err
				}
				if len(ev.Intent.Delegated) > 0 && dealRecordSet(dealEvent{}, events) == recordsTyped {
					return cli.InputError("delegated goes on a deal in the x-deal-v0 records: the typed task authority carries no delegation")
				}
				if w := ev.Intent.Who; w != nil && *w == (dealWho{}) {
					return cli.InputError("intent.who needs at least one identifying field")
				}
				state, err := foldDeal(events)
				if err != nil {
					return err
				}
				markNamedItem(ev.Intent, &state) // before the move: a recorded place is the pick
				if gated := gatedNote(*ev.Intent, dealJourneyVersion); currencyChange(state.limits(), gated) && !currencyOnly(gated) {
					return cli.InputError("this note changes the currency while a limit or floor stands, and says more: say the new currency and its limit or floor alone in one note first and have the user confirm it, then the rest in another: a price or an item said before that is read in the old currency")
				}
				move, err := intentMove(state, gatedNote(*ev.Intent, dealJourneyVersion))
				if err != nil {
					return err
				}
				if ev.Intent.Why != "" && move.Move != moveSwitched && move.Move != moveRaised && !move.Proposed {
					return cli.InputError("why is kept only on a switch or a raise, in the user's own words: this note is " + move.Move)
				}
				journeyMove = &move
				for _, a := range ev.Intent.Allowed {
					if !slices.Contains(dealPointsOfNoReturn[open.Type], a) {
						return cli.InputError("intent.allowed names an action that is not a point of no return for this deal type: " + a)
					}
				}
				if ev.Intent.OrderedRepresentations != nil && !representationRules(events) {
					return cli.InputError("ordered_representations go with a deal where the user sells, opened with them")
				}
				if err := normalizeOrdered(ev.Intent.OrderedRepresentations); err != nil {
					return err
				}
				// x-deal-v1: its check tracks no list, so none of its
				// confirmations can change the one the deal opened with.
				if l, f := ev.Intent.OrderedRepresentations, state.limits().OrderedRepresentations; s.v1 && refusesListChange && l != nil && f != nil && !slices.Equal(*l, *f) {
					return s.listFixed()
				}
			case "approval":
				ev.Approval.Check = checkStep(events, ev.Approval.Check)
				if err := judgeApproval(events, ev.Approval); err != nil {
					return err
				}
				if s.v1 && ev.Approval.Proceed && ev.Approval.Reason == "" {
					agreed, err := foldDeal(s.withAgreedTotal(ctx, dealID, events))
					if err != nil {
						return err
					}
					if movedPastCheck(agreed, events, ev.Approval.Check) {
						ev.Approval.Reason = approvalChanged
					}
				}
				// x-deal-v1: a yes to an older pay check says to go ahead
				// only while the payment would be taken.
				if checked, _, ok := checkedCard(events, ev.Approval.Check); s.v1 && ok && ev.Approval.Proceed && ev.Approval.Reason == "" {
					var err error
					if hold, err = s.v1PayHold(ctx, dealID, checked.Event.Check.Action, checkRecordDigest(events, checked)); err != nil {
						return err
					}
				}
				if err := judgeLeftOpen(events, ev.Approval); err != nil {
					return err
				}
				confirms, _ := c.Flags().GetStringSlice("confirms")
				if err := judgeConfirms(events, ev.Approval, confirms); err != nil {
					return err
				}
				// x-deal-v1: a proposal noted before the list was fixed changes
				// its limits on a yes, never the list.
				if l := ev.Approval.Limits; s.v1 && l != nil && !reflect.DeepEqual(l.New.OrderedRepresentations, l.Previous.OrderedRepresentations) {
					l.New.OrderedRepresentations = l.Previous.OrderedRepresentations
					l.listKept = true
					if ev.Approval.Proceed && reflect.DeepEqual(l.New, l.Previous) {
						return s.listFixed()
					}
				}
				if err := shownCardMatches(events, *ev.Approval); err != nil {
					return err
				}
				// x-deal-v1: the library refuses a user or agent_card approval
				// with no card_commitment, and reads the whole journal, so one
				// sealed without its card would break every later
				// authorization of the deal (xdealv1-write-path §12 item 7).
				// A confirm_limits approval answers an intent, has no card, and
				// keeps its --said (the library skips its card check).
				if s.v1 && (ev.Approval.Approver == "user" || ev.Approval.Approver == "agent_card") && ev.Approval.Choice != "confirm_limits" && ev.Approval.ShownCard == "" {
					return cli.InputError("on an x-deal-v1 deal the user's answer to a check is bound to the card it was given on: pass that card with --shown-card")
				}
				// A payment asked about because the total is unknown takes the
				// person's words: an answer without them is no yes to it.
				if verdict, _, ok := checkedCard(events, ev.Approval.Check); ok && ev.Approval.Approver != "user" && ev.Approval.Choice != "hold" &&
					slices.ContainsFunc(verdict.Event.Check.Differences, func(d dealDifference) bool { return d.Rule == ruleTotalUnknown }) {
					return cli.InputError("this check asks the person before paying: only their own words, recorded with --said, answer it")
				}
				// Typed records: the user's answer to an ask is bound to what
				// they were shown, so it can stand as the check's approval.
				if verdict, _, ok := checkedCard(events, ev.Approval.Check); ok && dealRecordSet(dealEvent{}, events) == recordsTyped &&
					ev.Approval.Approver == "user" && verdict.Event.Check.Verdict != "pass" && ev.Approval.ShownCard == "" {
					return cli.InputError("in a typed deal the user's answer to a paused check is bound to the card it was given on: pass that card with --shown-card")
				}
			case "searched", "options", "recommended", "chose", "couldnt":
				if err := checkAgentMove(events, ev.AgentMove); err != nil {
					return err
				}
			case "acceptance":
				if dealRecordSet(dealEvent{}, events) != recordsTyped {
					return cli.InputError("an acceptance is recorded only in an x-deal-v0 deal opened in the typed records")
				}
				offer, err := acceptableOffer(events, ev.Acceptance.Offer)
				if err != nil {
					return err
				}
				ev.Acceptance.Offer = offer
			case "platform_approval":
				if dealRecordSet(dealEvent{}, events) != recordsTyped {
					return cli.InputError("platform approvals are recorded only in an x-deal-v0 deal opened in the typed records")
				}
				if _, _, ok := checkedCard(events, ev.Platform.Check); !ok {
					return cli.InputError("--check names no check of this deal: a platform approval is recorded beside the check of the same action")
				}
			case "act":
				if !slices.Contains(dealPointsOfNoReturn[events[0].Event.Open.Type], act.Action) {
					return cli.InputError("act.action is not a point of no return for this deal type")
				}
				if act.Action == offerAction && dealRole(events) != dealRoleSeller {
					return cli.InputError("an offer is made on a deal where the user sells (intent.party_role seller)")
				}
				if err := checkFee(act.Action, act.FeeMinor); err != nil {
					return err
				}
				ev.Act = &dealAct{Action: act.Action, Description: act.Description, AmountMinor: act.AmountMinor, Currency: act.Currency, Payee: act.Payee, Rail: act.Rail, Reference: act.Reference, FeeMinor: act.FeeMinor}
				ev.Act.AuthorizedBy, ev.Act.Reason, ev.Act.Rule = authorizeAct(events, *ev.Act, cli.Clock().UTC())
				// An ordered representation still unmade holds the act, even
				// one checked before the user ordered it.
				if hold := representationHold(events, ev.Act.Action); ev.Act.AuthorizedBy != "" && hold != "" {
					ev.Act.AuthorizedBy, ev.Act.Reason, ev.Act.Rule = "", hold, ruleRepresentationMissing
				}
				ev.Act.Unchecked = ev.Act.AuthorizedBy == ""
				if !ev.Act.Unchecked && ev.Act.Action == "commit" && dealRole(events) == dealRoleSeller {
					ev.Act.Accepted, _, _ = offerAccepted(events)
				}
				ev.Act.Direction, ev.Act.Reverses = actDirection(events, *ev.Act, events[0].Event.Open.Terms.Currency)
			case "disclosure":
				held, err := s.authorizeDisclosure(ctx, dealID, events, ev.Disclosure)
				if err != nil {
					return err
				}
				if held != nil {
					if err := cli.Output(c, held); err != nil {
						return err
					}
					return cli.ErrPaused
				}
			}
			if deferred != nil && s.v1 {
				return cli.InputError("the email's sender check could not reach DNS, so nothing was sealed and the email was not filed: on an x-deal-v1 deal it is not held for the tick. Note it again when DNS answers.")
			}
			if deferred != nil {
				// Nothing is sealed yet, so the receipt has not changed: the
				// page waits for the tick that seals the email.
				s.htmlDeferred = htmlPath != ""
				return s.deferEmail(ctx, c, dealID, *ev.Evidence, deferred)
			}
			// One answer to a card that asked for two acts is recorded against
			// each of its checks; neither is sealed unless both can be
			// (actionstate#4312).
			var twin *dealApproval
			if ev.Approval != nil {
				if twin, err = otherAnswer(events, *ev.Approval); err != nil {
					return err
				}
			}
			// A card for both takes one answer for both acts: a yes the payment
			// does not apply applies to neither, and one it holds is not sealed.
			if twin != nil && ev.Approval.Proceed {
				if hold != nil {
					return cli.InputError("nothing can be paid on this yet, so this card cannot be answered with a yes")
				}
				// Nor one whose listed payment has since been taken.
				if why, err := s.answeredListedMoved(ctx, dealID, events, ev.Approval.Check); err != nil {
					return err
				} else if why != "" {
					return cli.InputError(why + " So this card cannot be answered with a yes")
				}
				if ev.Approval.Reason != "" {
					twin.Reason = ev.Approval.Reason
				}
			}
			// Should the second record not be written, no yes to the payment is left
			// on record: a yes is written for the telling first, a no for the payment.
			first, second := ev, (*dealEvent)(nil)
			if twin != nil {
				other := dealEvent{Kind: "approval", Approval: twin}
				if ev.Approval.Proceed {
					first, second = other, &ev
				} else {
					second = &other
				}
			}
			se, err := s.seal(ctx, dealID, events, first)
			if err != nil {
				return err
			}
			if second != nil {
				next, err := s.seal(ctx, dealID, append(slices.Clone(events), se), *second)
				if err != nil {
					return fmt.Errorf("only half of this answer was recorded, so neither act on the card can be done: %w", err)
				}
				// The command answers with the payment's record.
				if ev.Approval.Proceed {
					se = next
				}
			}
			// An agent claim's verdict is its own step, sealed right after it
			// (a crash between the two is finished by the next command that
			// loads the deal: finishClaimPair).
			if ev.ClaimShape != "" {
				if _, err = s.sealClaimAuthority(ctx, dealID, append(slices.Clone(events), se), se); err != nil {
					return err
				}
			}
			out := stepOutput(dealID, se)
			if mail != nil {
				out["paper"] = mail
			}
			if s.v1 {
				path, _ := c.Flags().GetString("out")
				s.commitOrder(ctx, dealID, se.Event.Evidence, path, out)
			}
			switch kind {
			case "intent":
				if journeyMove != nil {
					out["move"] = journeyMove.Move
					out["starts_leg"] = journeyMove.LegStart
				}
				// A note that asks for more than the limits in force is a
				// proposal: sealed as written, applied only on the user's
				// confirmation.
				state, err := foldDeal(events)
				if err != nil {
					return err
				}
				if proposed, more := proposedLimits(state.limits(), gatedNote(withBoundsCommit(*ev.Intent, se.Event.Nonces), se.Event.Journey)); more {
					cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
						return intentAsk(w, state.limits(), proposed, state.terms.Currency)
					})
					out["proposed"] = proposed
					out["in_force"] = state.limits()
					out["next"] = "this note asks for a higher limit or a new action: it is recorded as a proposal and not applied. " +
						"Ask the user; only on their explicit yes, seal deal note --kind approval --check " + se.CapsuleID +
						" --choice confirm_limits --said \"<their words>\""
					if missing := currencyAmountMissing(state.limits(), proposed); missing != "" {
						out["next"] = "this note changes the currency of the user's " + missing + " and gives no amount in it: it is recorded as a proposal and not applied, " +
							"and confirm_limits is refused until the amount is in a note. Ask the user what it is in " + proposed.Currency +
							", seal their answer as an intent note with asked.currency and the bound, then confirm that note (deal note --kind approval --check <that note> --choice confirm_limits --said \"<their words>\")"
					}
				}
			case "acceptance":
				out["accepts"] = ev.Acceptance.Offer
				out["note"] = "recorded as an observation that the other party accepted that exact offer; it authorizes nothing by itself. A commit rests on it while no later offer and no change of details leave it behind"
			case "platform_approval":
				out["answers_check"] = false
				out["note"] = "recorded as an observation of " + ev.Platform.Platform + "'s own approval interaction; it authorizes nothing and does not answer the deal check"
			case "approval":
				out["proceed"] = ev.Approval.Proceed && ev.Approval.Reason == ""
				out["reason"] = ev.Approval.Reason
				if len(ev.Approval.LeftOpen) > 0 && ev.Approval.Proceed && ev.Approval.Reason == "" {
					out["left_open"] = ev.Approval.LeftOpen
					out["next"] = "the bank account stays in this order, marked open: go on with this order, not a new one without the account, and give the account the invoice states at the payment check, which compares the two and asks about it"
				}
				if state, err := foldDeal(append(events, se)); err == nil {
					cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
						if hold != nil && hold.say != "" {
							return line(hold.say)
						}
						if hold != nil {
							_, amount := checkedAmount(append(events, se), ev.Approval.Check, state)
							return line(w.Line("say.approval.proceed.pay.unagreed", cli.V{"amount": amount}))
						}
						return approvalNarration(w, *ev.Approval, append(events, se), state)
					})
				}
				// The yes is sealed; it does not say to proceed yet.
				if hold != nil {
					out["proceed"], out["next"] = false, hold.next
				}
				if ev.Approval.Limits != nil {
					out["limits"] = ev.Approval.Limits
				}
				cp, err := s.milestone(ctx)
				if err != nil {
					return err
				}
				out["checkpoint"] = cp
			case "act":
				out["unchecked"] = ev.Act.Unchecked
				out["authorized_by"] = ev.Act.AuthorizedBy
				out["reason"] = ev.Act.Reason
				out["rule"] = ev.Act.Rule
				all := append(events, se)
				first := s.isFirstReceipt(ctx, dealID, all)
				s.stepReport(ctx, out, all, htmlPath, cli.VoiceReport, func(w cli.Wording) []string {
					lines := receiptLines(w, all)
					if first {
						lines = append(lines, firstReceiptLines(w, all)...)
					}
					return lines
				})
			case "claim":
				if cl := ev.Claim; cl.SourceKind == "agent" && representationRules(events) {
					out["authorized_by"] = cl.AuthorizedBy
					out["unchecked"] = cl.Unchecked
					if cl.Unchecked {
						out["reason"] = cl.Reason
						out["rule"] = cl.Rule
						out["next"] = "this was sealed as said without your authority; before the agent tells the buyer anything, run deal check with {\"action\": \"represent\", \"representing\": {\"class\": ..., \"text\": ...}} and note the claim with --check"
					}
				}
			case "disclosure":
				d := ev.Disclosure
				out["approved"] = d.AuthorizedBy != ""
				out["authorized_by"] = d.AuthorizedBy
				out["reason"] = d.Reason
				classes := make([]string, len(d.Fields))
				for i, f := range d.Fields {
					classes[i] = f.Class
				}
				out["classes"] = classes
			case "evidence":
				// Keys rotate and are revoked: a sealed key record, like an
				// obligation, is checkpointed at once (the next cadence tick
				// witnesses it).
				if ev.Evidence.Email != nil || ev.Evidence.Obligation != nil {
					cp, err := s.milestone(ctx)
					if err != nil {
						return err
					}
					out["checkpoint"] = cp
				}
				evidenceOutput(out, *ev.Evidence, events)
				all := append(events, se)
				switch {
				case settlementKind == noteKindPaymentReceived:
					cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
						if amount := receivedMoney(ev.Evidence.Settlement); amount != "" {
							return line(w.Line("say.payment_received.amount", cli.V{"amount": amount}))
						}
						return line(w.Line("say.payment_received", nil))
					})
				case settlementKind == noteKindDelivered:
					cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return line(w.Line("say.delivered", nil)) })
				case disputeKind == noteKindDispute:
					out["dispute_digest"] = disputeRef(se.Digest)
					cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
						return line(w.Line("say.dispute", cli.V{"row": rowWords(ev.Evidence.About)}))
					})
				case disputeKind == noteKindRuling:
					r, _ := rulingIn(all)
					out["ruling_digest"] = r.Digest
					cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
						return line(w.Line("say.ruling", cli.V{"row": rowWords(r.Row), "who": winnerWords(r.ForBuyer), "digest": r.Digest[:rulingShown]}))
					})
				case ev.Evidence.Email != nil:
					if state, err := foldDeal(all); err == nil {
						s.stepReport(ctx, out, all, htmlPath, cli.VoiceLine, func(w cli.Wording) []string {
							return emailLines(w, ev.Evidence.Email, state, confirmationCompared(events, *ev.Evidence))
						})
					}
				}
			}
			if _, spoken := out["voice"]; !spoken {
				cli.Narrate(out, cli.Narration{Voice: cli.VoiceSilent})
			}
			if err := cli.Output(c, out); err != nil {
				return err
			}
			if mail != nil && mail.unread {
				return cli.InputError("the mail is recorded, and your reading of it is missing: file the same mail again with --read-as " + readingShape + "." + correctableInput)
			}
			return nil
		})
	}}
	cmd.Flags().String("deal", "", dealFlagHelp)
	cmd.Flags().String("kind", "", "message, claim, evidence, change, intent, approval, act, disclosure, platform_approval, acceptance, payment_received, delivered, dispute or ruling")
	cmd.Flags().String("out", "", "With an order note that seals the order's hash: write the file to send to the other side here (default: in the output)")
	cmd.Flags().String("html", "", "With --kind act or --kind evidence --email: also write the updated receipt page (your own copy) to this new file, as `deal report --html` does")
	addSettlementNoteFlags(cmd)
	cmd.Flags().String("row", "", "dispute, ruling: the pack row it is about (price_as_offered)")
	cmd.Flags().String("finding", "", "ruling: for_buyer or for_seller")
	cmd.Flags().String("referee", "", "ruling: who rules")
	cmd.Flags().String("dispute-digest", "", "ruling: the dispute_digest the dispute note printed")
	cmd.Flags().String("ruling-digest", "", "ruling, in the second store: the ruling_digest the first store printed; a ruling that differs is refused")
	cmd.Flags().StringArray("copy", nil, "ruling: each party's `disclose --share adjudicator` file, the two `terms-result --check` ran over")
	cmd.Flags().String("words", "", "acceptance: the counterparty's words accepting the offer, exactly as given (committed, never stored); dispute: what the buyer says was wrong")
	cmd.Flags().String("channel", "", "acceptance: the channel the counterparty accepted on (x-deal-v0's channel set)")
	cmd.Flags().String("input", "", "JSON body for message, claim, evidence, change, intent or act (optional for evidence with --email)")
	cmd.Flags().String("opening", "", "On an x-deal-v1 deal's first intent note: JSON of the deal's type, optional channel, who and recourse (the terms are the offer's)")
	cmd.Flags().String("read-as", "", "With --email: your reading of the mail and its pictures, as "+readingShape)
	cmd.Flags().String("email", "", "evidence: an email as a raw RFC 822 file (.eml), headers intact; sealed with its DKIM key records")
	cmd.Flags().String("key-record", "", "evidence: the DKIM key record to check --email against instead of DNS (marked supplied)")
	cmd.Flags().String("dmarc-record", "", "evidence: the sender's DMARC record, with --key-record (marked supplied)")
	cmd.Flags().String("object", "", "evidence: a held object, exactly as received (at most 4 MiB); its SHA-256 is sealed, the octets stay on this device")
	cmd.Flags().String("object-digest", "", "evidence: only the SHA-256 of an object you do not hold (64 lowercase hex)")
	cmd.Flags().String("object-type", "", "evidence, with --object or --object-digest: the wrapped type, e.g. delivery.proof (a settlement-records registered type) or your own label")
	cmd.Flags().String("octets", wrappedAsTransmitted, "evidence, with --object or --object-digest: what the digest is over: as-transmitted (the octets as delivered) or jcs (their RFC 8785 form)")
	cmd.Flags().String("headers", "", "evidence, with --object or --object-digest: the carrier headers it arrived with (start line and fields, as received); sealed as a salted commitment")
	cmd.Flags().String("check", "", "approval: the check_id being answered, or the capsule_id of an intent note whose proposed limits the user confirms; claim, where the user sells: the represent check the agent's claim was checked with")
	cmd.Flags().String("choice", "", "approval: the option id the user chose, or confirm_limits for an intent note")
	cmd.Flags().String("said", "", "approval: the user's own words")
	cmd.Flags().String("shown-options", "", "approval: JSON object of option id to the label the host showed for it, such as {\"hold\":\"Don't buy\",\"proceed\":\"Buy anyway\"}; sealed beside the card's option ids (the card's own labels are the default)")
	cmd.Flags().StringSlice("confirms", nil, "approval: bank_account, when the person's answer to a payment's card covers what the card says of the account they had left open; without it that yes is refused")
	cmd.Flags().StringSlice("left-open", nil, "approval: bank_account, when the person's yes to an order does not clearly include the account its card names. Without it the yes covers that account; with it the first payment asks")
	cmd.Flags().String("shown-card", "", "approval: a file holding the exact card text the answer was given on, as `deal check` returned it")
	cmd.Flags().String("platform", "", "platform_approval: the platform whose own approval interaction you observed (a name you choose)")
	cmd.Flags().String("mechanism", "", "platform_approval: that platform's approval mechanism (a name you choose)")
	cmd.Flags().String("displayed-text", "", "platform_approval: the text exactly as the platform displayed it (committed, never stored)")
	cmd.Flags().String("user-text", "", "platform_approval: the user's text exactly as the platform returned it, if any (committed, never stored)")
	cmd.Flags().String("observed-at", "", "platform_approval: when you observed it, UTC RFC 3339 (default: now)")
	cmd.Flags().Int64("amount-minor", 0, "platform_approval: the amount the displayed text stated, in minor units")
	cmd.Flags().String("currency", "", "platform_approval: the currency of --amount-minor (default: the deal's)")
	return cmd
}

// checkStep is the step of the check that ref names: itself, or the check of
// the record whose digest it is.
func checkStep(events []sealedEvent, ref string) string {
	for _, record := range events {
		if record.Digest != ref || ref == "" {
			continue
		}
		for _, se := range slices.Backward(events) {
			if se.Event.Check != nil && se.Event.Check.Snapshot == record.CapsuleID {
				return se.CapsuleID
			}
		}
	}
	return ref
}

// judgeApproval binds an answer to one sealed check. It proceeds only when the
// user chose proceed, the check has no earlier answer (the first answer is
// the one an action is held to), and nothing was sealed since that check that
// could change what they were shown.
func judgeApproval(events []sealedEvent, a *dealApproval) error {
	for i, se := range events {
		if se.CapsuleID != a.Check {
			continue
		}
		if se.Event.Kind == "intent" {
			return judgeLimitsConfirmation(events, i, a)
		}
		if se.Event.Kind != "check" {
			return cli.InputError("--check does not name a check of this deal")
		}
		if a.Choice == "confirm_limits" {
			return cli.InputError("confirm_limits answers an intent note that proposed new limits: --check names that note")
		}
		check := se.Event.Check
		if check.Verdict == "pass" {
			return cli.InputError("this check passed; no answer is needed")
		}
		if !slices.ContainsFunc(check.Options, func(o dealOption) bool { return o.ID == a.Choice }) {
			offered := make([]string, len(check.Options))
			for j, o := range check.Options {
				offered[j] = o.ID
			}
			return cli.InputError(fmt.Sprintf("--choice %q is not one of the options the check offered: %s", a.Choice, strings.Join(offered, ", ")))
		}
		if err := judgeShownOptions(check.Options, a.ShownOptions); err != nil {
			return err
		}
		var answered, changed bool
		// The telling's own snapshot and check follow their pay check on the
		// same card: they change nothing that was shown.
		sameQuestion := sameQuestionRecords(events, i)
		for _, later := range events[i+1:] {
			switch k := later.Event.Kind; {
			case sameQuestion[later.CapsuleID]:
			case k == "approval" && later.Event.Approval.Check == a.Check:
				answered = true
			case changesDetails(later.Event), k == "snapshot", k == "check", k == "intent":
				changed = true
			}
		}
		switch {
		case answered && a.Choice == "proceed":
			a.Reason = approvalAnswered
		case a.Choice != "proceed": // a no is always the current answer (actionstate#2969)
		// A card made before a yes was taken back authorizes nothing, so
		// a yes to it is not applied either.
		case changed, a.Choice == "proceed" && yesTakenBack(events, i):
			a.Reason = approvalChanged
		}
		// The record says what the user chose. A stale answer cannot authorize
		// anything: the action rule requires no change after the check.
		a.Proceed = a.Choice == "proceed"
		return nil
	}
	return cli.InputError("--check does not name a step of this deal")
}

// The reasons an answer is sealed but not applied (the user is told which:
// approvalReasonKeys).
const (
	approvalAnswered  = "this check was already answered; check again"
	approvalChanged   = "details changed after this check; check again"
	proposalReplaced  = "a later intent note replaced this proposal; confirm that one"
	proposalConfirmed = "this proposal was already confirmed"
)

// judgeLimitsConfirmation judges the user's answer to an intent note
// (events[i]) that proposed a higher limit or more actions. Only
// confirm_limits answers one; the answer seals the limits in force and the
// new version, which then apply. An intent note sealed after the proposal
// replaces it, and a proposal is confirmed once.
func judgeLimitsConfirmation(events []sealedEvent, i int, a *dealApproval) error {
	if a.Choice != "confirm_limits" {
		return cli.InputError("an intent note is answered only with --choice confirm_limits")
	}
	if said := wordsAlreadySaid(events[:i+1], a.Said); said {
		return cli.InputError("--said repeats words the user already said before this pause: the answer to a pause is what they say after being shown it. Show the pause, ask, and seal their new words")
	}
	state, err := foldDeal(events)
	if err != nil {
		return err
	}
	cur := state.limits()
	note := gatedNote(withBoundsCommit(*events[i].Event.Intent, events[i].Event.Nonces), events[i].Event.Journey)
	proposed, more := proposedLimits(cur, note)
	for _, later := range events[i+1:] {
		switch {
		case later.Event.Kind == "intent":
			a.Reason = proposalReplaced
		case later.Event.Approval != nil && later.Event.Approval.Check == a.Check && later.Event.Approval.Limits != nil:
			a.Reason = proposalConfirmed
		}
	}
	if a.Reason == "" && !more {
		return cli.InputError("this intent note asks for no higher limit and no new action: there is nothing to confirm")
	}
	if a.Reason == "" && currencyChange(cur, note) {
		// The old amounts are never the new ones: the user gives each bound
		// again in the new currency, in a note, before this can confirm.
		if cur.MaxTotalMinor != nil && proposed.MaxTotalMinor == nil {
			return cli.InputError("the user's limit was " + boundSaid(cli.BuiltinWording(), *cur.MaxTotalMinor, cur.Currency) + ", in another currency than " + proposed.Currency +
				": ask what it is in " + proposed.Currency + ", seal their answer as an intent note with asked.currency and max_total_minor, then confirm that note")
		}
		if cur.MinTotalMinor != nil && proposed.MinTotalMinor == nil {
			return cli.InputError("the user's lowest price was set in " + cur.Currency + ", another currency than " + proposed.Currency +
				": ask what it is in " + proposed.Currency + ", seal their answer as an intent note with asked.currency and min_total_minor, then confirm that note")
		}
	}
	a.Limits = &dealLimits{Previous: cur, New: proposed}
	a.Proceed = a.Reason == ""
	return nil
}

// sentenceMarks are the marks wordsAlreadySaid trims from the end of words:
// sentence-ending punctuation, ASCII and full-width.
const sentenceMarks = ".,;:!?" + "。，；：！？…、"

// quotePairs are the quotation marks that may wrap the whole of the words.
var quotePairs = [][2]rune{{'"', '"'}, {'\'', '\''}, {'“', '”'}, {'‘', '’'}, {'「', '」'}, {'『', '』'}, {'«', '»'}}

// wordsAlreadySaid reports whether said equals any words of the user that
// asked for something, sealed in events (the proposal's own included, since
// those words are what caused the pause): the errand's opening words and
// delegation, and each intent note's words, delegation and reason. Case,
// spacing, one pair of quotation marks wrapping the whole and sentence marks
// at the end are ignored (a sign, a decimal point or a percent changes what
// was said). An earlier answer is never a repeat: a person says "yes" at every
// pause. Words that caused a pause cannot be the answer to it
// (evidencebook#1572).
func wordsAlreadySaid(events []sealedEvent, said string) bool {
	norm := func(s string) string {
		s = strings.TrimSpace(strings.Join(strings.Fields(s), " "))
		if r := []rune(s); len(r) >= 2 {
			for _, q := range quotePairs {
				if r[0] == q[0] && r[len(r)-1] == q[1] {
					s = strings.TrimSpace(string(r[1 : len(r)-1]))
					break
				}
			}
		}
		return strings.ToLower(strings.TrimRightFunc(s, func(r rune) bool { return strings.ContainsRune(sentenceMarks, r) || unicode.IsSpace(r) }))
	}
	want := norm(said)
	if want == "" {
		return false
	}
	// Only words that asked for something count: an earlier answer ("yes")
	// is what a person gives to every pause and never makes one a repeat.
	for _, se := range events {
		e := se.Event
		var words []string
		switch {
		case e.Open != nil:
			words = append(words, e.Open.Intent.Verbatim, e.Open.Intent.DelegatedSaid)
		case e.Intent != nil:
			words = append(words, e.Intent.Verbatim, e.Intent.DelegatedSaid, e.Intent.Why)
		}
		for _, w := range words {
			if norm(w) == want {
				return true
			}
		}
	}
	return false
}

// checkSummaryOmitted are the check output fields `deal check --summary`
// leaves out: the long evaluation blocks, which stay in the sealed check.
var checkSummaryOmitted = []string{"rules", "materiality", "differences", "unverified", "asked_attributes", "picked_by_agent", "picked_unattributed", "check_response"}

func dealCheckCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "check", Short: "Seal what is about to happen, compare it with the baseline, and return the difference card", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		ask, _ := c.Flags().GetBool("ask")
		if ask && c.Flags().Changed(paperFlag) {
			return cli.InputError("--ask does not go with --paper")
		}
		if ask {
			for _, name := range []string{approveFlag, saidFlag, shownCardFlag} {
				if c.Flags().Changed(name) {
					return cli.InputError("--" + name + " does not go with --ask: a question records no answer")
				}
			}
			return runDealAsk(c)
		}
		if c.Flags().Changed(paperFlag) || c.Flags().Changed(aboutToFlag) || c.Flags().Changed(readingFlag) {
			for _, name := range []string{approveFlag, saidFlag, shownCardFlag, "input"} {
				if c.Flags().Changed(name) {
					return cli.InputError("--" + name + " does not go with --paper")
				}
			}
			return runDealPaper(c)
		}
		path, _ := c.Flags().GetString("input")
		raw, err := cli.ReadInput(path)
		if err != nil {
			return err
		}
		var snap dealSnapshot
		undecoded, err := decodeCheckInput(raw, &snap)
		if err != nil {
			return refuseInput(c, "", inputToCorrect(cli.SafeError(err)))
		}
		if snap.Terms != nil {
			writeTermTimes(c.ErrOrStderr(), snap.Terms.Conditions)
		}
		staleAfter, _ := c.Flags().GetDuration("stale-after")
		if staleAfter < time.Minute {
			return cli.InputError("--stale-after must be at least one minute")
		}
		pickerUnknown, _ := c.Flags().GetBool("picker-unknown")
		received, err := readReceivedCards(c)
		if err != nil {
			return err
		}
		// The counterparty's History, verified under the host's keys before
		// anything runs or is sealed (capsule-cli#327 design §5.2).
		receivedHist, err := readReceivedHistory(c)
		if err != nil {
			return err
		}
		// A pay check asks the first-act gate what settle will.
		v1ReceiveContext(c)
		var hold *payHold
		approved, _ := c.Flags().GetString(approveFlag)
		given, goOn, err := approveFirst(c, approved)
		if err != nil || !goOn {
			return err
		}
		return afterYes(given, runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			// The members of the input are held to their rules here, all at
			// once. What the deal itself does not allow is refused below, in
			// its own words.
			state, err := foldDeal(s.withAgreedTotal(ctx, dealID, events))
			if err != nil {
				return err
			}
			state.holdOrderAccount()
			known := snap.Action == representAction || slices.Contains(dealPointsOfNoReturn[events[0].Event.Open.Type], snap.Action)
			if known && !dealFinallyClosed(events) && (state.leg || snap.Action == representAction) {
				if err := checkInputRefusal(snap, raw, undecoded, state, events, s.v1); err != nil {
					return refuseInput(c, dealID, err)
				}
			}
			if undecoded != "" {
				return cli.InputError(undecoded)
			}
			// check seals one snapshot and its check. sameCard is set for the
			// telling a pay check asked about in one question: it carries that
			// card and prints nothing (actionstate#4312).
			var check func(events []sealedEvent, snap dealSnapshot, sameCard string) error
			tellingRefused := false
			var cardOptions []dealOption
			check = func(events []sealedEvent, snap dealSnapshot, sameCard string) error {
				if s.v1 {
					if err := v1CheckInput(&snap); err != nil {
						return err
					}
					var err error
					if hold, err = s.v1PayHold(ctx, dealID, snap.Action, ""); err != nil {
						return err
					}
				} else if snap.PaymentRef != "" || snap.PaymentRefAfterPayment {
					return cli.InputError(paymentRefOnV0)
				}
				if dealFinallyClosed(events) {
					return cli.InputError(closedDealRefusal)
				}
				if len(received) > 0 && len(s.p.RulesChecker.Command) == 0 {
					return cli.InputError("--received needs a pinned rules checker to hand the cards to; this profile has none")
				}
				if receivedHist != nil && !s.v1 {
					return cli.InputError("--history goes with an x-deal-v1 deal's check; this deal is an x-deal-v0 deal")
				}
				if receivedHist != nil && len(s.p.RulesChecker.Command) == 0 {
					return cli.InputError("--history needs a pinned rules checker to hand the counterparty's History to; this profile has none")
				}
				// The profile's pinned materiality predicate, read before anything
				// is sealed: one that cannot be read, or no longer has the pinned
				// digest, refuses the check and never falls back. The check run
				// cannot choose another: which picks pause is the user's policy.
				predicate, err := dealcheck.PinnedMateriality(s.p)
				if err != nil {
					return err
				}
				open := events[0].Event.Open
				if snap.Posting != nil {
					return cli.InputError(saleStepsRetired)
				}
				// represent is a check, never an act: admitted beside the points
				// of no return, on a deal where the user sells.
				if err := checkRepresenting(events, &snap); err != nil {
					return err
				}
				if snap.Action != representAction && !slices.Contains(dealPointsOfNoReturn[open.Type], snap.Action) {
					return cli.InputError("action is not a point of no return for a " + open.Type + " deal; use one of " + strings.Join(dealPointsOfNoReturn[open.Type], ", "))
				}
				if snap.Action == offerAction && dealRole(events) != dealRoleSeller {
					return cli.InputError("an offer is made on a deal where the user sells (intent.party_role seller)")
				}
				// The proposal an offer answers: a buyer's message, or none.
				if err := checkAnswering(events, &snap); err != nil {
					return err
				}
				// On a sale's thread, the check is about the sale's item, under
				// the sale's task authority as it was when the thread opened.
				snap.ItemRef = open.ItemRef
				if err := s.saleUnchanged(ctx, events); err != nil {
					return err
				}
				// On a sale's thread, an offer or commit carries the classes
				// every live listing of the sale states now: read from the
				// sale's log, never from the input file.
				snap.ListingClasses = nil
				if open.Sale != "" && (snap.Action == offerAction || snap.Action == "commit") {
					if snap.ListingClasses, err = s.listingClasses(ctx, open.Sale); err != nil {
						return err
					}
				}
				// One deal per errand: a check is about the leg in force, so it
				// needs a counterparty, and a pay needs the way it is paid.
				legState, err := foldDeal(events)
				if err != nil {
					return err
				}
				legState.holdOrderAccount()
				if !legState.leg && snap.Action != representAction {
					return cli.InputError("no merchant is in play on this errand yet: seal the user's pick or switch (deal note --kind intent with who) or your choice under their delegation (deal note --kind chose with who) before checking")
				}
				if err := normalizeTerms(snap.Terms); err != nil {
					return err
				}
				if len(snap.Disclosing) > 0 {
					for i := range snap.Disclosing {
						snap.Disclosing[i] = strings.ToLower(strings.TrimSpace(snap.Disclosing[i]))
					}
					snap.Disclosing = sortedClasses(snap.Disclosing)
				}
				if checkNamesPayee(snap, dealRole(events)) {
					// The check names the payee it is about, so an action can be
					// held to the same payee, and a rule keyed on who was paid
					// (the profile companion below) sees the merchant on every
					// check that moves money to it, not only on a pay.
					state, err := foldDeal(events)
					if err != nil {
						return err
					}
					payee := ownWho(state, shopDomain(state, snap)).Payee
					if payee == "" {
						_, payee = siteName(state, snap.Who)
					}
					// With no name recorded for this website a yes still binds the first contact's.
					payee = cli.FirstNonEmpty(payee, state.legFirst.Payee, state.legFirst.Name)
					if snap.Who == nil {
						snap.Who = &dealWho{}
					}
					// A new shop name is who the yes is for, never the stored payee, repeated or not.
					// An x402 receiving address stays: it is where the money goes.
					if n := renamedCheckout(state, snap.Who); n != "" && receiving(state, snap) == nil {
						snap.Who.Payee = n
					}
					if snap.Who.Payee == "" {
						snap.Who.Payee = payee
					}
				}
				// A floor in force goes to the rules checker opened, or the check
				// does not run: refused here, before anything is sealed.
				if len(s.p.RulesChecker.Command) > 0 {
					if _, err := dealBoundsOpening(events); err != nil {
						return err
					}
				}
				// The telling memory, read before the check is sealed: a share
				// carries what it says about the recipient to the rules checker
				// (capsule-engine#188). The check itself tells no one, so reading
				// it here or after sealing gives the same memory.
				memory, err := s.counterpartyMemory(ctx, dealID)
				if err != nil {
					return err
				}
				if paysAndTells(snap, "share_contact") {
					if err := oneQuestionAllowed(events, snap, givenWho(raw), legState, memory, legWho(events), open.Channel); err != nil {
						return err
					}
				}
				// A card for both is only for a payment nothing holds.
				if paysAndTells(snap, "share_contact") && hold != nil {
					return cli.InputError("nothing can be paid on this yet: leave disclosing out of the pay check and check the telling on its own")
				}
				snap.Telling = nil
				if strings.HasPrefix(snap.Action, "share_") {
					who := legState.who
					if snap.Who != nil {
						who = overlayWho(who, *snap.Who)
					}
					_, keys := checkRecipient(snap, who, open.Channel)
					snap.Telling = memory.telling(keys, snap.Disclosing)
				}
				if err := checkAccountInput(snap.Terms); err != nil {
					return err
				}
				if err := s.refuseAccountReference(ctx, dealID, snap.PaymentRef, snap.Terms); err != nil {
					return err
				}
				// Read before it is digested, for what is said about it against
				// earlier payments (actionstate#4090).
				paysTo := statedAccount(snap.Terms)
				// The account is sealed as its fingerprint and last four
				// (actionstate#3827), never in full.
				if err := s.fingerprintAccount(ctx, dealID, events, snap.Terms); err != nil {
					return err
				}
				// What the account is compared with, in the same form, kept on the
				// check for its rule inputs.
				before, err := foldDeal(events)
				if err != nil {
					return err
				}
				before.holdOrderAccount()
				if err := s.fingerprintState(ctx, dealID, events, &before); err != nil {
					return err
				}
				snap.ComparedAccounts = accountsOf(before)
				// Which of the offer's equal payments this is, or that none is left (actionstate#3898).
				listed, stop, err := s.listedPayment(ctx, dealID, events, snap, "")
				if err != nil {
					return err
				}
				// snapshot -> seal
				snapped, err := s.seal(ctx, dealID, events, dealEvent{Kind: "snapshot", Snapshot: &snap})
				if err != nil {
					return err
				}
				events = append(events, snapped)
				// The payee keyed per profile, sealed right after the check it
				// is about, before any checker runs.
				companion, err := s.counterpartyProfileStep(snap)
				if err != nil {
					return err
				}
				if companion != nil {
					companion.Check = snapped.CapsuleID
					sealed, err := s.seal(ctx, dealID, events, dealEvent{Kind: "counterparty_profile", CounterpartyProfile: companion})
					if err != nil {
						return err
					}
					events = append(events, sealed)
				}
				// -> diff
				state, err = foldDeal(s.withAgreedTotal(ctx, dealID, events))
				if err != nil {
					return err
				}
				state.countSent(events)
				state.memory = memory
				state.materiality = predicate
				state.pickerUnknown = pickerUnknown
				state.holdOrderAccount()
				if err := s.fingerprintState(ctx, dealID, events, &state); err != nil {
					return err
				}
				// An earlier card promised to ask again before paying: the pay
				// pauses for it, so the user's answer is sealed (capsule-cli#344).
				state.promisedAsk = promisedPay(events, state, snap)
				state.saidNo = saidNoTo(events, snap.Action)
				// An offer whose listed total is over what its rows have the buyer
				// pay is asked about at each payment (actionstate#3894).
				offerOwes, err := s.offerUnderListed(ctx, dealID, snap.Action)
				if err != nil {
					return err
				}
				state.promisedAsk = state.promisedAsk || offerOwes != ""
				result := evaluateDeal(state, snap)
				// A record nothing accounts for may have held a limit, so it asks.
				unplaced := s.unplacedLines()
				for _, text := range unplaced {
					result.Differences = append(result.Differences, dealDifference{Question: "safety", Rule: ruleRecordUnplaced, Text: text})
				}
				sayOfferOwes(&result, offerOwes)
				result.Materiality = predicate.Ref()
				if result.Remote, err = dealRemoteCheck(ctx, state, snap, result); err != nil {
					return err
				}
				result.Differences = append(result.Differences, result.Remote.Differences...)
				// The profile's rules, by its pinned checker, on the record of
				// what is about to happen (the capsule just sealed, with its
				// disclosed record) and the profile's recent acts. One verdict and
				// one prompt with the check's own differences.
				rules := dealRules{Status: "not_configured"}
				var notice, unavailable, earlier, commitRefusedCause string
				if len(s.p.RulesChecker.Command) > 0 {
					input, history, err := s.rulesInput(ctx, snapped.CapsuleID, events)
					if err != nil {
						return err
					}
					// Given --history, the run whose rules are sealed reads the
					// counterparty's verified History (D1 (a)); the cards' notice
					// run below reads the input without it, as before.
					if receivedHist != nil {
						if rules, err = runRulesGivenHistory(ctx, s.p, dealRole(events), input, history, receivedHist, s.v1, true); err != nil {
							return err
						}
					} else {
						rules = runPinnedChecker(ctx, s.p, dealRole(events), input, history, s.v1, true)
					}
					earlier = s.matchedDealLine(ctx, history, dealID, rules.Matched)
					rules.Notice = ""
					if len(received) > 0 {
						// The sealed rules above come from a run given no cards.
						// A second run with them is read for its notice only, and
						// only when the first answered.
						if rules.Status == "evaluated" {
							notice, unavailable = receivedNotice(ctx, s.p, dealRole(events), input, received)
						} else {
							unavailable = "the rules checker did not read the cards (the check itself was not evaluated: " + rules.Cause + ")"
						}
					}
					// The card reads the thread's acceptance against the same
					// cutoff the checker's history was read from.
					state.historySince = history.Since
					rules = sealableRules(rules, dealLocalValues(events, dealEvent{}))
					if rules.Input != nil {
						rules.InputID = s.sealRulesInput(ctx, dealID, *rules.Input)
						rules.Input = nil
					}
				}
				result.Rules = &rules
				words, _ := cli.ActiveWording(s.p)
				ruleDiffs := rulesDifferences(pricedRules(words, &rules, state, snap, events))
				if refusal, cause := sellerCommitRefusal(words, snap.Action, dealRole(events), &rules); refusal != nil {
					// The refusal replaces "your rules were not checked": it says what is stopped, and no yes goes past it.
					ruleDiffs = slices.DeleteFunc(ruleDiffs, func(d dealDifference) bool { return d.Rule == "rules_not_checked" || d.Rule == "rules_not_evaluable" })
					ruleDiffs = append(ruleDiffs, *refusal)
					commitRefusedCause = cause
				}
				result.Differences = append(result.Differences, ruleDiffs...)
				// A deal admitted under a retail pack: the checkout is evaluated
				// again, and one the admission does not cover is held.
				coverage := admissionCoverage(words, events, snap, s.currentDenyList(ctx))
				if d := coverage.notCovering(words); d != nil {
					result.Differences = append(result.Differences, *d)
				}
				if result.Listed = listed; stop != "" {
					result.Differences = append(result.Differences, dealDifference{Question: "asked", Rule: ruleListedPaymentNone, Text: stop})
				}
				// A payment to this seller recorded as failed may still have
				// gone through: any new one asks (actionstate#3587).
				failedBefore := ""
				var failedSeen []string
				if snap.Action == "pay" && dealRole(events) == dealRoleBuyer {
					if failedBefore, failedSeen, err = s.failedPayments(ctx, words, state, snap); err != nil {
						return err
					}
					if failedBefore != "" {
						result.Differences = append(result.Differences, dealDifference{Question: "safety", Rule: ruleFailedPaymentBefore, Text: failedBefore, Seen: failedSeen})
					}
				}
				// The total of the last 31 days cannot be worked out: the
				// person is asked, as over a limit.
				totalUnknown := ""
				if snap.Action == "pay" {
					ids, until, err := s.totalUnknown(ctx, dealID)
					if err != nil {
						return err
					}
					if len(ids) > 0 {
						totalUnknown = totalUnknownLine(words, until)
						result.Differences = append(result.Differences, dealDifference{Question: "safety", Rule: ruleTotalUnknown, Text: totalUnknown, Seen: ids})
					}
				}
				// A way to pay the person hasn't named asks, once with the rest.
				wayAsk := ""
				if dealRole(events) == dealRoleBuyer {
					if wayAsk, result.WayAgain = s.wayAsked(ctx, words, dealID, state, snap); wayAsk != "" {
						result.Differences = append(result.Differences, dealDifference{Question: "recourse", Rule: ruleWayNotNamed, Field: "recourse.rail", Text: wayAsk})
					}
				}
				settleCheck(&result, state)
				result.Snapshot = snapped.CapsuleID
				// The card, in the profile's words (capsule-cli#344): one tag,
				// one question, the facts, the reasons and the buttons.
				// On a pause or a deny its text is the card the answer is sealed
				// against. A passing check has no card.
				labelOptions(words, &result, snap, state)
				cardState := state
				cardState.offerConditions = s.offerConditions(ctx, dealID)
				cardState.shopSaysTest = s.v1 && s.shopSaysTest(ctx, dealID)
				cardState.shopReads = readsNotGiven(events)
				cardState.accepted, cardState.acceptedFrom = s.acceptedCounter(ctx, dealID)
				if cardState.sellerTerms, err = s.sellerTerms(ctx, dealID, events); err != nil {
					return err
				}
				if coverage.unpaid() {
					// The opening's rail is not what this checkout shows.
					cardState.open.Recourse, cardState.recourse, cardState.agreedRecourse = dealRecourse{}, dealRecourse{}, dealRecourse{}
				}
				card := checkCard(words, cardState, snap, result, events)
				if card.Why, err = s.sayPaidToAnotherPayee(ctx, words, state, snap, card.Why); err != nil {
					return err
				}
				if result.Verdict == "pass" {
					// A pass asks nothing: its text is the question and the facts.
					// Nor does it agree to any term: nothing it carries is adopted.
					card.Tag, card.Terms, card.Why, card.GoodToKnow, card.Next = "", "", nil, "", ""
				}
				if result.Verdict == "pause" {
					sep := " "
					if words := strings.Fields(card.GoodToKnow); len(words) > 0 && strings.Contains(words[len(words)-1], "://") {
						sep = "\n" // no word follows a link on its line
					}
					card.GoodToKnow = strings.TrimSpace(card.GoodToKnow + sep + coverage.rulesLine(words))
				}
				// A card that takes no yes says nothing of what one pays by.
				takesYes := slices.ContainsFunc(result.Options, func(o dealOption) bool { return o.ID == "proceed" })
				if wayAsk != "" && takesYes {
					card.Why = append(card.Why, wayAsk)
				}
				if !takesYes && result.Verdict != "pass" {
					result.WayAgain = nil
				}
				if result.WayAgain != nil {
					card.Why = append(card.Why, result.WayAgain.Say)
				}
				if failedBefore != "" {
					card.Why = append([]string{failedBefore}, card.Why...)
				}
				if totalUnknown != "" {
					card.Why = append([]string{totalUnknown}, card.Why...)
				}
				// Said on the card itself, so the person sees why it asks.
				card.Why = append(unplaced, card.Why...)
				approvalText := cli.AskText(words, card)
				if sameCard != "" {
					approvalText = sameCard
				}
				if result.Verdict != "pass" {
					result.Card = approvalText
				}
				if snap.Action == "pay" {
					result.SendBy = cli.Clock().UTC().Truncate(time.Second).Add(staleAfter).Format(time.RFC3339)
					result.StaysSeconds = int64(staleAfter / time.Second)
				}
				// -> seal the result before it is shown
				if dealRecordSet(dealEvent{}, events) == recordsTyped {
					// The check contract's fields, fixed when the evaluation is sealed.
					result.ValidUntil = cli.Clock().UTC().Truncate(time.Second).Add(staleAfter).Format(time.RFC3339)
					// The rule table and the predicate this check evaluated
					// (result.Materiality, the one source the output, the record
					// and the check response all state).
					if result.RulesetDigest, err = rulesetDigest(result.Materiality.PredicateDigest()); err != nil {
						return err
					}
				}
				checked, err := s.seal(ctx, dealID, events, dealEvent{Kind: "check", Check: &result})
				if err != nil {
					return err
				}
				events = append(events, checked)
				out := stepOutput(dealID, checked)
				// A passing check of an action the user already allowed is
				// approved by that standing intent, sealed as its own step: every
				// action cites a sealed approval.
				typed := dealRecordSet(dealEvent{}, events) == recordsTyped
				if typed {
					out["check_response"] = checkResponseFor(checked.Event, events, checked.Digest)
				}
				if result.Verdict == "pass" && !typed {
					approval := &dealApproval{Check: checked.CapsuleID, Choice: "proceed", Approver: "standing_intent", Proceed: true}
					approved, err := s.seal(ctx, dealID, events, dealEvent{Kind: "approval", Approval: approval})
					if err != nil {
						return err
					}
					out["approval_id"] = approved.CapsuleID
				}
				if sameCard != "" {
					tellingRefused = !combinable(cardOptions, result)
					return nil
				}
				if paysAndTells(snap, "share_contact") && result.Verdict != "pass" {
					// The telling gets its own check, under the same card, so the
					// one answer is recorded once for each act.
					tell, err := tellingSnapshot(raw)
					if err != nil {
						return err
					}
					cardOptions = result.Options
					if err := check(events, tell, approvalText); err != nil {
						return fmt.Errorf("the telling on this card was not recorded, so nothing on it can be done: %w", err)
					}
					if tellingRefused {
						return cli.InputError("the telling has something of its own to say or to answer, so this card asks nothing: leave disclosing out of the pay check and check the telling on its own")
					}
				}
				out["check_id"] = checked.CapsuleID
				out["snapshot_id"] = snapped.CapsuleID
				out["verdict"] = result.Verdict
				out["proceed"] = result.Verdict == "pass"
				out["card"] = result.Card
				out["options"] = result.Options
				if asks := state.openAccountAsked(snap, result); asks != "" {
					out["account_still_open"] = asks + " A yes counts for this account only when the person names or confirms the account in answer to this card; a general go-ahead to pay, or anything said before the card, does not. Show the card. Only when their answer to it covers what the card says of the account, record it with: " +
						"capsulectl --profile " + s.p.Name + " deal note --deal " + dealID + " --kind approval --check " + checked.CapsuleID +
						" --choice proceed --said \"" + wordsPlaceholder + "\" --shown-card CARD_FILE --confirms bank_account"
				}
				if state.leavesAccountOpen(snap, result, result.Card) {
					// For the agent: without the flag a yes covers the account too.
					out["account_left_open"] = "a yes to this card also covers the bank account it names. Whenever their answer does not clearly include the account, record it with --left-open bank_account: the account stays in this order, marked open, the invoice is still compared with it, and the first payment asks about it. Do not make a new order or offer without the account"
				}
				out["differences"] = result.Differences
				if overAgreedLine(result) != "" && snap.TaxMinor == nil && snap.ShippingMinor == nil {
					out["listed_lines_note"] = "If the checkout lists tax or shipping, a check may give them as tax_minor and shipping_minor: they only word the question and never let a payment pass."
				}
				out["unverified"] = result.Unverified
				out["asked_attributes"] = result.Asked
				if commitRefusedCause != "" {
					// For the agent, never the person's text: how the refusal is cleared. The checker is pinned
					// again only with the person's yes (a changed checker may be tampering).
					out["refused"] = map[string]any{"rule": ruleSellerCommitUnchecked, "cause": commitRefusedCause,
						"re_pin": "deal pin --rules-checker FILE (profile update --rules-checker FILE for a check plugin)", "re_pin_needs": "the person's yes"}
				}
				out["picked_by_agent"] = result.Picked
				if len(result.Unattributed) > 0 {
					out["picked_unattributed"] = result.Unattributed
				}
				out["materiality"] = result.Materiality
				out["rules"] = rulesShown(words, result.Rules, state, snap, events)
				// Newer rules than the pinned ones are offered once, and a taken
				// version is said once (rules_offer.go).
				if now := saidRulesChange(words, s.offerProfile(), dealRole(events)); now != nil {
					out["rules_now"] = now
				}
				if offer := offeredRules(words, s.offerProfile(), dealRole(events)); offer != nil {
					out["rules_offer"] = offer
				}
				// The person's own earlier deal a repeat matched: shown, never
				// sealed or shared.
				if earlier != "" {
					out["rules_matched_deal"] = earlier
				}
				// The checker's line about the received cards: shown, never sealed.
				if notice != "" {
					out["rules_notice"] = notice
				} else if unavailable != "" {
					out["rules_notice_unavailable"] = unavailable
				}
				if rc := result.Recipient; rc != nil {
					out["recipient"] = rc
					if len(rc.Repeat) > 0 {
						words := make([]string, len(rc.Repeat))
						for i, c := range rc.Repeat {
							words[i] = classWord(c)
						}
						out["note"] = "Told " + rc.Name + " your " + strings.Join(words, ", ") + " before: noted, no pause for that."
					}
				}
				out["remote"] = result.Remote.Status
				out["demo"] = open.Demo
				// A date passing is a point of no return too: every check lists
				// the deal's open cancel-by dates.
				out["open_deadlines"] = openDeadlines(events, cli.Clock())
				out["checked_at"] = checked.Event.At
				out["stale_after_minutes"] = int(staleAfter / time.Minute)
				out["approval_text"] = approvalText
				// An account this seller was never paid at is said after the card,
				// in the text the agent shows, and never in the card, which the
				// record commits to (actionstate#4090).
				accountNotice := s.accountNotice(ctx, words, state, snap, paysTo)
				shown := approvalText
				if accountNotice != "" {
					shown = approvalText + "\n\n" + accountNotice
					out["approval_text"] = shown
					out["account_notice"] = accountNotice
				}
				// A pause or a deny asks the user with the card; a pass goes
				// ahead and says nothing, except on a retail deal, where the
				// agent shows what the admission covered before it pays
				// (design section 8).
				cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
					if result.Verdict == "pass" {
						lines := append(coverage.payLines(w), orderTermLines(w, cardState, snap, events, result)...)
						// The first payment to a shop's address is shown, and nothing is asked.
						if to := result.Receiving; to != nil && to.FirstTime {
							lines = append(lines, receivingLine(w, to))
						}
						if accountNotice != "" {
							lines = append(lines, accountNotice)
						}
						if result.WayAgain != nil {
							lines = append(lines, result.WayAgain.Say)
						}
						if len(lines) > 0 {
							return line(lines...)
						}
						return silent(w)
					}
					return cli.Narration{Voice: cli.VoiceAsk, Say: shown, Ask: &card}
				})
				// Nothing to pay on yet: the card still asks, and the answer
				// does not say to proceed.
				if hold != nil {
					out["proceed"], out["next"] = false, hold.next
				}
				// --summary prints what the agent needs to ask and go on, so the
				// question is not buried in the long rule blocks (evidencebook#1701);
				// the sealed check record is the same either way.
				if summary, _ := c.Flags().GetBool("summary"); summary {
					for _, k := range checkSummaryOmitted {
						delete(out, k)
					}
				}
				return cli.Output(c, out)
			}
			return check(events, snap, "")
		}))
	}}
	cmd.Flags().String(approveFlag, "", "The check the person has just said yes to, recorded before this check (with --said and --shown-card), under the rules of `deal note --kind approval`")
	cmd.Flags().String(saidFlag, "", "With --approve: the person's own words")
	cmd.Flags().String(shownCardFlag, "", "With --approve: a file holding the exact card text they answered")
	cmd.Flags().Bool("ask", false, "Only ask what was agreed: --input states what a paper says (seller, amount, currency, bank_account, order_number, date, quantity). Nothing is sealed or recorded, and it never allows a payment")
	cmd.Flags().String(paperFlag, "", "A paper the other side sent, as it is (a mail or a text file; a PDF is kept and not read): kept, compared and answered. With --about-to and --reading")
	cmd.Flags().String(aboutToFlag, "", "With --paper: pay, agree or ship, what you are about to do")
	cmd.Flags().String(readingFlag, "", "With --paper: what you read from it, as JSON (seller, amount, currency, bank_account, order_number, date, quantity)")
	cmd.Flags().Bool("summary", false, "Print only what is needed to ask the user and go on (the card, its options and the ids), leaving out the long rules, materiality and differences blocks; the sealed check is the same")
	cmd.Flags().String("deal", "", dealFlagHelp)
	cmd.Flags().String("input", "", "Snapshot JSON: the action and exactly what is about to happen. An account number in terms.conditions.bank_account is recorded as its last four and a keyed digest under a secret of the deal, which the number alone does not reproduce. On a pay, give the tax and shipping the checkout lists, part of amount_minor, as tax_minor and shipping_minor: they only word the question and never let a payment pass")
	cmd.Flags().Bool("picker-unknown", false, "Say it when you do not know whether the user or you picked what the user's recorded request does not name: the card and the report then say only that there is no record of the user naming it. The check pauses as it would without it")
	cmd.Flags().Duration("stale-after", 15*time.Minute, "How long the check stays current; the approval text says when it goes stale")
	cmd.Flags().String("received", "", "A JSON array of cards received about the counterparty, handed to the rules checker in a second run read for its notice only: never stored, sealed or shared")
	cmd.Flags().StringArray("history", nil, "On an x-deal-v1 deal: the counterparty's stapled "+historyCardStaple2+", exactly as received, verified under --counterparty-key before any check runs and handed to the rules checker whose verdict is sealed. A document that does not verify refuses the check")
	cmd.Flags().StringSlice("counterparty-key", nil, "With --history: the counterparty's key (64 lowercase hex), exactly one, from your deployment policy, never from the History or anything the counterparty sent")
	cmd.Flags().StringSlice("checkpoint-key", nil, "With a stapled history_card/2 in --history: the key its checkpoints are signed by (64 lowercase hex), from your deployment policy; it need not be the counterparty's")
	return cmd
}

const (
	receivedCardsMax      = 64
	receivedCardsMaxBytes = 1 << 20
)

// readReceivedCards reads `deal check --received FILE`: a non-empty JSON array
// of card objects, kept as given (values, numbers and key order), or nil when the flag is not
// given.
func readReceivedCards(c *cobra.Command) ([]json.RawMessage, error) {
	if !c.Flags().Changed("received") {
		return nil, nil
	}
	path, _ := c.Flags().GetString("received")
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	var cards []json.RawMessage
	if err = cli.DecodeJSONAs("--received", raw, &cards); err != nil {
		return nil, err
	}
	if len(cards) == 0 {
		return nil, cli.InputError("--received needs a non-empty JSON array of cards")
	}
	// The input schema's bound: cards must not push a checker past its timeout.
	if len(cards) > receivedCardsMax || len(raw) > receivedCardsMaxBytes {
		return nil, cli.InputError("--received holds at most 64 cards and 1 MiB")
	}
	for _, card := range cards {
		var obj map[string]json.RawMessage
		if err = json.Unmarshal(card, &obj); err != nil || obj == nil {
			return nil, cli.InputError("--received holds something that is not a card (a JSON object)")
		}
	}
	return cards, nil
}

func dealCloseCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "close", Short: "Compare what was delivered with what was agreed: completed, mismatch or open", Long: "Compare what was delivered with what was agreed: completed, mismatch or open.\n\nFor x-deal-v0 deals only: an x-deal-v1 deal has no close (each row is decided by statements, dates and disputes).", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		path, _ := c.Flags().GetString("input")
		htmlPath, _ := c.Flags().GetString("html")
		raw, err := cli.ReadInput(path)
		if err != nil {
			return err
		}
		var in dealCloseInput
		if err = cli.DecodeJSONAs("--input", raw, &in); err != nil {
			return err
		}
		if !slices.Contains([]string{"received", "pending", "not_received", "not_selected", "called_off"}, in.Status) {
			return cli.InputError("status must be received, pending, not_received, not_selected or called_off")
		}
		if in.Delivered != nil {
			writeTermTimes(c.ErrOrStderr(), in.Delivered.Conditions)
		}
		if err = normalizeTerms(in.Delivered); err != nil {
			return err
		}
		return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			if err := sellersHandover(dealRole(events), false, in.Delivered); err != nil {
				return err
			}
			if dealFinallyClosed(events) {
				return cli.InputError(closedDealRefusal)
			}
			state, err := foldDeal(events)
			if err != nil {
				return err
			}
			// A delivered account is recorded and compared as a check's is.
			if err := checkAccountInput(in.Delivered); err != nil {
				return err
			}
			if err := s.fingerprintAccount(ctx, dealID, events, in.Delivered); err != nil {
				return err
			}
			if in.Delivered != nil {
				if err := s.fingerprintState(ctx, dealID, events, &state); err != nil {
					return err
				}
			}
			if in.Status == "not_selected" || in.Status == "called_off" {
				for _, se := range events {
					if se.Event.Kind == "act" {
						return cli.InputError(in.Status + " closes a deal where nothing was done, and this deal has an action on record: close it received or not_received")
					}
				}
			}
			carry, _ := c.Flags().GetBool("carry-open-obligations")
			open := openDeadlines(events, cli.Clock())
			if len(open) > 0 && in.Status != "pending" && !carry {
				return cli.InputError("this deal has an open date (" + open[0].date() + ": " + open[0].Text + "); closing would end its record. Close with status pending, close after the cancel is sealed or the date has passed, or close with --carry-open-obligations to keep the date open after the close")
			}
			result := closeDeal(state, in)
			if err = settleCloseActorReason(&result.dealCloseInput, result.Outcome); err != nil {
				return err
			}
			if in.Status != "pending" {
				for _, d := range open {
					result.Carried = append(result.Carried, dealCarried{Step: d.Step, CapsuleID: d.CapsuleID, CancelBy: d.CancelBy, DueBy: d.DueBy})
				}
			}
			for _, se := range events {
				if se.Event.Kind == "act" && se.Event.Act.Unchecked {
					result.UncheckedActions++
				}
			}
			observed, err := s.seal(ctx, dealID, events, dealEvent{Kind: "outcome", Outcome: &result})
			if err != nil {
				return err
			}
			events = append(events, observed)
			closing := result
			closing.Note = ""
			se, err := s.seal(ctx, dealID, events, dealEvent{Kind: "close", Close: &closing})
			if err != nil {
				return err
			}
			cp, err := s.milestone(ctx)
			if err != nil {
				return err
			}
			out := stepOutput(dealID, se)
			out["outcome"] = result.Outcome
			out["actor"], out["reason"] = result.Actor, result.Reason
			out["differences"] = result.Differences
			out["unchecked_actions"] = result.UncheckedActions
			out["checkpoint"] = cp
			if len(result.Carried) > 0 {
				out["carried_open_obligations"] = result.Carried
				out["note"] = "The deal is closed; the carried cancel-by dates stay open, and `deal deadlines` lists them as CARRIED AT CLOSE until a later record resolves them or the date passes."
			}
			all := append(events, se)
			if key, final := closeKeys[result.Outcome]; final {
				first := s.isFirstReceipt(ctx, dealID, all)
				s.stepReport(ctx, out, all, htmlPath, cli.VoiceReport, func(w cli.Wording) []string {
					lines := closeLines(w, key, all)
					if first {
						lines = append(lines, firstReceiptLines(w, all)...)
					}
					return lines
				})
			} else {
				s.stepReport(ctx, out, all, htmlPath, cli.VoiceLine, func(w cli.Wording) []string { return []string{w.Line("say.close.open", nil)} })
			}
			// A thread of an x-deal-v0 sale closes as any deal does; its sale
			// is left as it was (closing a sale is retired, evidencebook#1279).
			return cli.Output(c, out)
		})
	}}
	cmd.Flags().String("deal", "", dealFlagHelp)
	cmd.Flags().String("input", "", "Close JSON: status and what was delivered")
	cmd.Flags().Bool("carry-open-obligations", false, "Close although a cancel-by date is open: the close seals it, and it stays open after the close")
	cmd.Flags().String("html", "", "Also write the final receipt page (your own copy) to this new file, as `deal report --html` does")
	return cmd
}

func dealReportCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "report", Short: "Report the deal in three parts (what you asked, what the agent did, anomalies); --html writes one local page. An x-deal-v1 deal's report is each row's status; --out seals it", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		// --dispute-readiness asks the dispute readiness pack about the deal and
		// writes nothing (deal_readiness.go).
		if c.Flags().Changed(readinessFlag) {
			return runReadiness(c)
		}
		// An x-deal-v1 deal has its own report (deal_v1_report.go), read
		// before any of the x-deal-v0 flag rules below.
		if v1, err := v1DealOfFlag(c); err != nil {
			return err
		} else if v1 {
			return runV1Report(c)
		}
		if c.Flags().Changed("judged") || c.Flags().Changed("judged-pack") {
			return cli.InputError("--judged puts judged rows on an x-deal-v1 deal's receipt page; an x-deal-v0 deal takes none")
		}
		if c.Flags().Changed("terms-pack") {
			return cli.InputError("--terms-pack checks the terms pack an x-deal-v1 deal's signed offer names; an x-deal-v0 deal has none")
		}
		for _, name := range []string{"ruling", "binding", "revocation"} {
			if c.Flags().Changed(name) {
				return cli.InputError("--" + name + " goes with an x-deal-v1 deal's report: it records whether a ruling's adjudicator shares an operator with a party")
			}
		}
		if c.Flags().Changed("guest-run") {
			return cli.InputError("--guest-run goes with --html on an x-deal-v1 deal; --deal names no x-deal-v1 deal of this profile")
		}
		if c.Flags().Changed("out") {
			return cli.InputError("--out writes an x-deal-v1 deal's sealed report; an x-deal-v0 deal's report goes to --html or --bundle")
		}
		if c.Flags().Changed(shopAddressToldFlag) {
			return cli.InputError("--" + shopAddressToldFlag + " goes with --share audit on an x-deal-v1 deal; --deal names no x-deal-v1 deal of this profile")
		}
		if c.Flags().Changed("withheld") {
			return cli.InputError("--withheld writes the bundle a countersigner is shown for an x-deal-v1 deal; an x-deal-v0 deal has no countersign path (countersign is served for x-deal-v1 deals only)")
		}
		htmlPath, _ := c.Flags().GetString("html")
		emailPath, _ := c.Flags().GetString("email")
		bundlePath, _ := c.Flags().GetString("bundle")
		audience, _ := c.Flags().GetString("share")
		recipient, _ := c.Flags().GetString("to")
		recipient = strings.TrimSpace(recipient)
		includeUnchecked, err := shareUncheckedFlag(c, audience)
		if err != nil {
			return err
		}
		fromBundle, _ := c.Flags().GetString("from-bundle")
		directory, _ := c.Flags().GetString("directory")
		witnessDir, _ := c.Flags().GetString("witness-directory")
		// The witness time goes only on your own page (u219).
		if witnessDir != "" && (htmlPath == "" || audience != dealprofile.AudienceKeep) {
			return cli.InputError("--witness-directory needs --html on your own copy: it puts your book's witness time on your own page, and a shared copy carries none")
		}
		readOnly, _ := c.Flags().GetBool("read-only")
		if readOnly && (htmlPath != "" || emailPath != "" || bundlePath != "" || fromBundle != "" || audience != dealprofile.AudienceKeep) {
			return cli.InputError("--read-only writes nothing: it takes no --html, --email, --bundle, --from-bundle or --share")
		}
		run := runDeal
		if readOnly {
			run = runDealRead
		}
		// A countersignature covers one exact bundle: your own copy. A shared
		// copy withholds records, so it is a different bundle.
		if fromBundle != "" && audience != dealprofile.AudienceKeep {
			return cli.InputError("--from-bundle renders your own copy, the bundle a countersignature covers; a shared copy (--share) withholds records, so it is a different bundle and is not countersigned")
		}
		switch audience {
		case dealprofile.AudienceKeep:
			if recipient != "" {
				return cli.InputError("--to names who a shared copy is for; use it with --share counterparty or adjudicator")
			}
		case dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator:
			if htmlPath == "" || recipient == "" {
				return cli.InputError("--share writes a copy for someone else: it needs --html FILE and --to (who it is for)")
			}
			// The email and the bundle file are the user's own copy, with
			// nothing withheld; a shared copy is the page alone.
			if emailPath != "" || bundlePath != "" {
				return cli.InputError("--share writes only the shared page; --email and --bundle are the user's own copy")
			}
		case dealprofile.AudienceAudit:
			return cli.InputError("--share audit is for an x-deal-v1 deal; this deal is x-deal-v0")
		default:
			return cli.InputError("--share must be keep, counterparty or adjudicator")
		}
		return run(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			if directory == "" {
				directory = profileCountersignDirectory(s.p)
			}
			if err := refuseUncheckedOnABuyersDeal(includeUnchecked, events); err != nil {
				return err
			}
			s.shareUnchecked = includeUnchecked
			report, reportErr := s.dealReportFor(ctx, events)
			if reportErr != nil {
				return reportErr
			}
			lines := make([]string, 0, len(events))
			outcome := "open"
			restated := restatedIntents(events)
			for i, se := range events {
				if se.Event.Kind == "close" {
					outcome = se.Event.Close.Outcome
				}
				lines = append(lines, fmt.Sprintf("%d. %s %s", se.Event.N, se.Event.At, trailLineIn(events, restated, i)))
			}
			out := map[string]any{
				"deal_id": dealID, "scope": dealScopeLine, "did_line": dealDidLine(dealDidSources(events)), "demo": events[0].Event.Open.Demo, "outcome": outcome,
				"asked": report.Asked, "did": report.Did, "told": report.Told, "anomalies": report.Anomalies, "merchant": report.Merchant,
				"instructions": report.Instructions,
				"produced_by":  dealProducers(events),
				"deadlines":    dealDeadlines(events, cli.Clock(), 2), "cancellations": dealCancellations(events), "lifecycle": buildDealLifecycle(events, cli.Clock()), "trail": strings.Join(lines, "\n"),
				"countersign": dealNotCountersigned(),
			}
			// The errand's moves in its fixed vocabulary, labelled from the
			// profile's wording pack (capsule-cli#340).
			pack, _ := cli.ActiveWording(s.p)
			out["journey"] = dealJourney(events, pack)
			side, dispute, ruling := disputeFields(events)
			out["side"] = side
			if dispute != nil {
				out["dispute"] = dispute
			}
			if ruling != nil {
				out["ruling"] = ruling
			}
			if report.Money != nil {
				out["money"] = report.Money
			}
			if report.Authority != nil {
				out["authority"], out["authority_order"] = report.Authority, dealAuthorityOrder
			}
			if htmlPath == "" && emailPath == "" && bundlePath == "" && fromBundle == "" {
				// Every report states its rung, read from the same bundle the
				// page and the email would carry.
				if s.dp.Checkpoint.Signing == (cli.Secret{}) {
					out["assurance"] = dealAssurance(map[string]interface{}{}, nil)
					grade, err := s.dealGradeOf(ctx, map[string]interface{}{}, events)
					if err != nil {
						return err
					}
					out["grade"] = grade
					return cli.Output(c, reportSay(out, s.p, events, ""))
				}
				b, err := s.dealReportBundle(ctx, events, report, dealprofile.AudienceKeep, "", false, "")
				// A read that writes nothing cuts no checkpoint: with none
				// covering the deal's last step, its witness is unchecked.
				if errors.Is(err, errNotCovered) {
					b, err = nil, nil
				}
				if err != nil {
					return err
				}
				if b != nil {
					out["assurance"] = s.withStaleness(ctx, dealAssurance(b, s.hostCadence))
				}
				grade, err := s.dealGradeOf(ctx, b, events)
				if err != nil {
					return err
				}
				out["grade"] = grade
				return cli.Output(c, reportSay(out, s.p, events, ""))
			}
			// --from-bundle renders the receipt from a bundle file this deal
			// wrote earlier (and someone may have countersigned since), so a
			// countersignature covers exactly what the receipt shows.
			var b map[string]interface{}
			var err error
			if fromBundle != "" {
				b, err = s.dealBundleOf(fromBundle, dealID, events)
				// A copy written since u225 carries no witnessed chain: the
				// holder's own words come from this profile's state for the
				// file's checkpoint (an older copy's carried chain still wins).
				if err == nil {
					s.hostCadence, err = s.fileWitnessState(ctx, dealID, b)
				}
			} else {
				b, err = s.dealReportBundle(ctx, events, report, audience, dealVerifyCommand(htmlPath), true, dealRefereeOf(audience, recipient))
			}
			if err != nil {
				return err
			}
			countersign := dealNotCountersigned()
			if fromBundle != "" {
				if countersign, err = dealCountersignVerify(ctx, b, directory, s.p); err != nil {
					return err
				}
			}
			out["countersign"] = countersign
			// The page's verify run resolves them again, against the same
			// directory and the profile's keys, and carries that report.
			var pageCS *v0PageCountersign
			if countersign.Directory != "" {
				pageCS = &v0PageCountersign{directory: countersign.Directory, producerKeys: s.p.TrustedKeys}
			}
			var pageWitness *v0PageWitness
			if witnessDir != "" {
				if pageWitness, err = s.v0PageWitnessOf(ctx, dealID, b, witnessDir); err != nil {
					return err
				}
			}
			page, err := dealReportHTML(withPageKeys(ctx, s.p.TrustedCOSEKeys), b, pageCS, pageWitness, dealVerifyCommand(htmlPath), audience != dealprofile.AudienceKeep)
			if err != nil {
				return err
			}
			assurance := s.withStaleness(ctx, dealAssurance(b, s.hostCadence))
			if audience != dealprofile.AudienceKeep {
				// The final bytes are checked before anything is on record.
				if err = dealShareGate([]byte(page), events, audience); err != nil {
					return err
				}
				// Sharing is a disclose act: it is on record before the file
				// exists, and the output carries none of the local report's
				// raw text.
				share, err := s.recordShare(ctx, dealID, b, audience, recipient, events, []byte(page), "")
				if err != nil {
					return err
				}
				if withItemNameNotice(share, itemInCopy([]byte(page), events), audience)["item_name_notice"] != nil {
					assurance["text"] = assurance["text"].(string) + " " + dealItemNameLimit
				}
				if err = cli.AtomicFile(htmlPath, []byte(page), false); err != nil {
					return err
				}
				shared := map[string]any{"deal_id": dealID, "scope": dealScopeLine, "html": htmlPath, "assurance": assurance, "countersign": countersign, "share": share}
				// A copy for someone else is sent by the user, not narrated.
				return cli.Output(c, cli.Narrate(shared, cli.Narration{Voice: cli.VoiceSilent}))
			}
			bundle, err := json.Marshal(b)
			if err != nil {
				return err
			}
			out["assurance"] = assurance
			grade, err := s.dealGradeOf(ctx, b, events)
			if err != nil {
				return err
			}
			out["grade"] = grade
			if htmlPath != "" {
				if err = cli.AtomicFile(htmlPath, []byte(page), false); err != nil {
					return err
				}
				out["html"] = htmlPath
			}
			if bundlePath != "" {
				if err = cli.AtomicFile(bundlePath, bundle, false); err != nil {
					return err
				}
				out["bundle"] = bundlePath
			}
			if emailPath != "" {
				// A report off the deal's log is as of its checkpoint; the email
				// shows that, and says apart, dated, where the deal stood when
				// it was made (capsule-cli#294). Its cancel-by dates are the
				// email's own, dated as of when it was made.
				now := cli.Clock()
				lifecycle := buildDealLifecycle(events, now)
				composed := ""
				if signed, _, form := DealSealedReport(b); form == "standalone" {
					// The lifecycle is the one the report signed, as of its
					// checkpoint, even when the bundle is an earlier one
					// (--from-bundle); where the deal stands now is the
					// composed note's, dated.
					at, err := bundleCheckpointTime(b)
					if err != nil {
						return err
					}
					raw, err := json.Marshal(signed["lifecycle"])
					if err != nil {
						return err
					}
					lifecycle = dealLifecycle{}
					if err = json.Unmarshal(raw, &lifecycle); err != nil {
						return cli.ErrConflict
					}
					composed = fmt.Sprintf("Made by capsulectl at %s, when the receipt stood so: %s This report shows the receipt as of %s; open the attached page for where it stands now.", now.UTC().Format("2006-01-02T15:04:05Z"), buildDealLifecycle(events, now).Text, at.Format("2006-01-02T15:04:05Z"))
				}
				emailAssurance := dealEmailVerifyLine + " " + dealDidLine(dealDidSources(events))
				if line := s.stalenessLine(ctx); line != "" {
					emailAssurance += " " + line
				}
				view := dealEmailView{Demo: events[0].Event.Open.Demo, Asked: report.Asked, Outcome: outcome, Assurance: emailAssurance, Countersign: countersign.Text, Did: report.Did, Authority: report.Authority, AuthorityOrder: dealAuthorityOrder, Anomalies: report.Anomalies, Merchant: report.Merchant, Deadlines: dealDeadlines(events, now, 2), Cancellations: dealCancellations(events), Lifecycle: lifecycle, ComposedNote: composed, Steps: len(events)}
				eml, subject, text, htmlBody, err := dealEmail(view, []byte(page), bundle, cli.Clock())
				if err != nil {
					return err
				}
				if err = cli.AtomicFile(emailPath, eml, false); err != nil {
					return err
				}
				out["email"] = map[string]any{"eml": emailPath, "subject": subject, "text": text, "html": htmlBody, "attachments": []string{"receipt.html", "bundle.json"}}
			}
			return cli.Output(c, reportSay(out, s.p, events, htmlPath))
		})
	}}
	cmd.Flags().String("deal", "", dealFlagHelp)
	cmd.Flags().String("html", "", "Write the report as one local, self-contained page to this new file")
	cmd.Flags().String("email", "", "Write the receipt as a ready-to-send email (.eml, no sender or recipient) to this new file, for the agent host's own email tool to send")
	addReadinessFlag(cmd)
	cmd.Flags().String("bundle", "", "Write the deal's Evidence Bundle (for `capsulectl deal verify --bundle`) to this new file. On an x-deal-v1 deal: your deal book at the report's checkpoint, with the sealed report beside it; with --share counterparty, adjudicator or audit, a disclose act, put on record before the file is written. A shared bundle carries your deal book's records with their contents and the other side's records your report relies on, except that an adjudicator's copy carries no offer record: send the signed offer beside it. Your own copy also lists the orders a check paused, with your limits and your answers; a copy made for someone else never does")
	cmd.Flags().String("share", dealprofile.AudienceKeep, "Who the copy is for: keep (your own copy, nothing withheld), counterparty or adjudicator (a shared copy, put on record first), or, for an x-deal-v1 deal, audit (for an outside reader who is not a party: parties shown by key; with --bundle it is not written when one of its records holds a tracking number)")
	cmd.Flags().String("to", "", "With --share: who the shared copy is for, as sealed in the disclosure record. On an x-deal-v1 adjudicator's copy it is a label for who it is for; the copy is recorded for the adjudicator key the agreement names")
	addIncludeAgentClaimsFlag(cmd.Flags())
	cmd.Flags().String(refereeAccountFlag, "", refereeAccountUsage)
	cmd.Flags().Bool(includeTrackingFlag, false, "On an x-deal-v1 deal, with --share adjudicator: the person agrees that the copy may carry the tracking numbers its records hold, which can identify a person")
	cmd.Flags().String(shopAddressToldFlag, "", "On an x-deal-v1 deal, with --share audit: the address (`URL`) of the shop's refund page that the person was told this copy shows its reader. Without it such a copy is not written: the command pauses and gives the sentence to say")
	cmd.Flags().String("judged", "", "With --judged-pack and --html: put on your own receipt page the rows of this Evidence Result, judged from your deal's bundle, labelled judged (a settled deal only)")
	cmd.Flags().String("judged-pack", "", "With --judged: the compiled pack the rows are of, for their names")
	cmd.Flags().String("from-bundle", "", "Render from this deal's earlier bundle file instead of a new one, with any countersignatures it carries (see `deal countersign`)")
	cmd.Flags().String("directory", "", "With --from-bundle: the countersigner directory (HTTPS URL or file) that resolves who countersigned; default: the profile's countersign.directory")
	cmd.Flags().String("out", "", "On an x-deal-v1 deal: also seal the report and write it with its signature to this new file. It counts the other side's records you have received; the other side may hold different records and see a different status. No act on this deal carries the person's own signature yet (the format is still being defined: agent-action-capsule#627), so \"settled\" is computed from the agent's records, which the person has not signed")
	cmd.Flags().Bool("withheld", false, "On an x-deal-v1 deal, with --bundle: write the withheld form of your deal book's bundle, the file you ask a countersigner to sign (`capsulectl countersign request --bundle FILE`). It carries your deal book's records as signed Capsules, including your operator name, the book's log id, each record's time and digests (COUNTERSIGN.md lists every member), with the checkpoint and its proofs, and none of their contents, the report or the other side's records")
	cmd.Flags().Bool("read-only", false, "Read the deal as it stands and write nothing: no checkpoint cut, nothing sealed, no file (for a History built over many deals)")
	cmd.Flags().String("witness-directory", "", "With --html on your own copy: a witness directory (witnesses.json) to check your own book's witness time against; the page says a witness time only when capsulectl verify reported it verified, and carries no witness evidence. On an x-deal-v1 deal, without it the page checks against the witness your profile pins (the checkpoint witness, and a joined host's); a profile with no pin draws no witness time. The check is offline: nothing is fetched from the witness. An x-deal-v0 page draws no witness time without it")
	cmd.Flags().Bool("guest-run", false, "On an x-deal-v1 deal, with --html: the page is for a guest run, whose host takes no dispute, so it offers and announces none and says so. Use it only where the host refuses disputes: the records, and the dispute window they keep, are unchanged")
	cmd.Flags().String("terms-pack", "", "On an x-deal-v1 deal: a deal pack's compiled.json, to check against the terms pack the signed offer names (its id, version and definition digest); a mismatch is refused. The report shows terms_pack only when the offer names one")
	cmd.Flags().StringArray("ruling", nil, "On an x-deal-v1 deal: a ruling's file as you received it (the file `deal receive` took: the ruling record with its stamp proof and witness receipts), so the report can say whether its adjudicator shares an operator with a party. Needed for a binding to count: the binding is judged at the time a witness your agreement names stamped the ruling (repeatable)")
	cmd.Flags().StringArray("binding", nil, "With --ruling: a controller-binding record to check the adjudicator's key against, such as one its operator publishes; the file's own bindings count too (repeatable)")
	cmd.Flags().StringArray("revocation", nil, "With --ruling: a revocation of such a binding (repeatable)")
	return withReportCopy(cmd)
}

func dealExportCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "export", Short: "Write the deal's sealed x-deal-v0 records as one JSON array, in order (no raw values)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		path, _ := c.Flags().GetString("output")
		if path == "" {
			return cli.InputError("--output is required: the file to write the result to")
		}
		if v1, err := v1DealOfFlag(c); err != nil {
			return err
		} else if v1 {
			dealID, _ := c.Flags().GetString("deal")
			return cli.InputError("deal " + dealID + " is an x-deal-v1 deal: its verifiable export is the deal book's Evidence Bundle, `deal report --deal " + dealID + " --bundle FILE`")
		}
		return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			records := make([]json.RawMessage, 0, len(events))
			var before []sealedEvent
			for _, se := range events {
				payload, _, err := encodeDealRecord(se.Event, before, s.dkey)
				if err != nil {
					return err
				}
				records = append(records, payload)
				before = append(before, se)
			}
			b, err := json.Marshal(records)
			if err != nil {
				return err
			}
			if err = cli.AtomicFile(path, b, false); err != nil {
				return err
			}
			return cli.Output(c, cli.Narrate(map[string]any{"deal_id": dealID, "records": len(records), "output": path}, cli.Narration{Voice: cli.VoiceSilent}))
		})
	}}
	cmd.Flags().String("deal", "", dealFlagHelp)
	cmd.Flags().String("output", "", "New file for the JSON array of records")
	return cmd
}

// callerToken is a name the caller gives a platform or its approval
// mechanism: capsulectl names none itself.
var callerToken = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// dealWindowFlag reads deal init's --window: nil for none, else the policy
// a windowed deal store is created with (evidencebook#797): its journal in
// windows of the period from the current one's start.
func dealWindowFlag(c *cobra.Command) (*evidencebook.WindowPolicy, error) {
	period, _ := c.Flags().GetString("window")
	if period == "" || period == "none" {
		return nil, nil
	}
	p := evidencebook.WindowPeriod(period)
	switch p {
	case evidencebook.WindowDay, evidencebook.WindowWeek, evidencebook.WindowMonth, evidencebook.WindowQuarter, evidencebook.WindowYear:
	default:
		return nil, cli.InputError("--window is one of day, week, month, quarter, year or none, not " + period)
	}
	return &evidencebook.WindowPolicy{Period: p, Base: evidencebook.JournalLogID, Since: p.WindowAt(cli.Clock().UTC()).Start, Journal: true}, nil
}

// dealWindowNotice is what deal init says of the store's window; neither
// the window nor its absence can change once the store exists.
func dealWindowNotice(policy *evidencebook.WindowPolicy) string {
	if policy == nil {
		return "no window: one journal for this store's whole history, fixed for this store"
	}
	unit := "calendar " + string(policy.Period) + "s"
	if policy.Period == evidencebook.WindowWeek {
		unit = "ISO weeks from Monday"
	}
	return fmt.Sprintf("window: %s (%s, UTC), fixed for this store; each deal's book is placed in the window its agreement is sealed in", policy.Period, unit)
}

// dealNoticeOut is where deal init's notices go: stderr, apart from the JSON
// result, as capsulectl-book's do. A test replaces it.
var dealNoticeOut io.Writer = os.Stderr

// atTerminal reports that w is a terminal a person reads.
func atTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// noOriginals is the artifact store deal init creates a windowed shelf
// with: creating it stores no artifact, and any call is refused.
type noOriginals struct{}

func (noOriginals) Put(context.Context, artifact.Record) error { return errNoOriginals }
func (noOriginals) Get(context.Context, string) (artifact.Record, error) {
	return artifact.Record{}, errNoOriginals
}
func (noOriginals) Purge(context.Context, string) error { return errNoOriginals }

var errNoOriginals = errors.New("deal init creates the shelf without an artifact store")

// dealWindowPeriod is a store's window as a token: its period, or none.
func dealWindowPeriod(policy *evidencebook.WindowPolicy) string {
	if policy == nil {
		return "none"
	}
	return string(policy.Period)
}

// parseShownOptions reads --shown-options: a JSON object of option id to the
// label the host showed, in which no id is written twice (a decoder into a map
// would keep the last silently).
func parseShownOptions(raw string) (map[string]string, error) {
	bad := cli.InputError("--shown-options is a JSON object of option id to the label the host showed, such as {\"hold\":\"Don't buy\",\"proceed\":\"Buy anyway\"}, with no id twice")
	dec := json.NewDecoder(strings.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, bad
	}
	out := map[string]string{}
	for dec.More() {
		key, err := dec.Token()
		id, ok := key.(string)
		if err != nil || !ok {
			return nil, bad
		}
		var label string
		if err := dec.Decode(&label); err != nil {
			return nil, bad
		}
		if _, dup := out[id]; dup {
			return nil, bad
		}
		out[id] = label
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') || len(out) == 0 {
		return nil, bad
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, bad // something after the object
	}
	if !utf8.ValidString(raw) {
		return nil, bad
	}
	if loneSurrogateEscape(raw) { // Go's decoder would seal U+FFFD in its place
		return nil, bad
	}
	return out, nil
}

// judgeShownOptions holds the labels a host says it showed to what the check
// offered: each is for an option of the check, none is empty or longer than the
// record allows, and no two options end up with one label, counting the
// card's own label for an option the host names none for (the record could not
// tell which one the person meant). A label is not echoed in an error: it has
// not been through the identifier scan yet. evidencebook#1569.
func judgeShownOptions(offered []dealOption, shown map[string]string) error {
	for _, id := range slices.Sorted(maps.Keys(shown)) {
		if !slices.ContainsFunc(offered, func(o dealOption) bool { return o.ID == id }) {
			return cli.InputError("--shown-options keys are the option ids the check offered (" + strings.Join(offeredOptionIDs(offered), ", ") + ")")
		}
		if strings.TrimSpace(shown[id]) == "" || utf8.RuneCountInString(shown[id]) > 80 {
			return cli.InputError("--shown-options gives " + id + " a label that is empty or longer than 80 characters")
		}
	}
	if len(shown) == 0 {
		return nil // an answer by id alone: the card's own labels, as the check sealed them
	}
	seen := map[string]string{}
	for _, o := range offered {
		label := o.Label
		if l, ok := shown[o.ID]; ok {
			label = l
		}
		key := itemFold.String(strings.TrimSpace(label))
		if key == "" {
			continue
		}
		if other, dup := seen[key]; dup {
			return cli.InputError("--shown-options leaves " + other + " and " + o.ID + " with the same label: the record could not tell which one the person meant")
		}
		seen[key] = o.ID
	}
	return nil
}

func offeredOptionIDs(offered []dealOption) []string {
	ids := make([]string, len(offered))
	for i, o := range offered {
		ids[i] = o.ID
	}
	return ids
}

var surrogateEscape = regexp.MustCompile(`\\u[dD][89a-fA-F][0-9a-fA-F]{2}`)

// loneSurrogateEscape reports a JSON \uD800-\uDFFF escape that is not half of a
// high-then-low pair; a real U+FFFD in the text is not one.
func loneSurrogateEscape(raw string) bool {
	locs := surrogateEscape.FindAllStringIndex(raw, -1)
	high := func(esc string) bool { c := strings.ToLower(esc[2:4]); return c >= "d8" && c <= "db" }
	for i := 0; i < len(locs); i++ {
		esc := raw[locs[i][0]:locs[i][1]]
		if !high(esc) {
			return true // a low half with no high half before it
		}
		if i+1 >= len(locs) || locs[i+1][0] != locs[i][1] || high(raw[locs[i+1][0]:locs[i+1][1]]) {
			return true // a high half with no low half after it
		}
		i++ // the pair
	}
	return false
}

var (
	accountNumber      = regexp.MustCompile(`^[A-Z0-9]{4,34}$`)
	accountSeparators  = strings.NewReplacer(" ", "", "-", "", ".", "", "/", "")
	accountFingerprint = regexp.MustCompile(`^ending [A-Z0-9]{4} sha256-[0-9a-f]{64}(?: unread)?$`)
	notASCIIAlnum      = regexp.MustCompile(`[^A-Z0-9]+`)
)

// spacedAccount is an account as given with single spaces, none at the ends: an
// ending with a space more is that ending, not a number.
func spacedAccount(value string) string { return strings.Join(strings.Fields(value), " ") }

// isEnding is whether an account is given by its last four alone, however it is spaced.
func isEnding(value string) bool { return accountEnding.MatchString(spacedAccount(value)) }

// sameAccountText is whether two accounts are written alike, spaces and case aside.
func sameAccountText(a, b string) bool { return strings.EqualFold(spacedAccount(a), spacedAccount(b)) }

// normalizedAccount is value without spaces, hyphens, dots and slashes,
// letters upper case, when that is an account number: four or more digits,
// other than an ending. "account ending 4471" stays as written.
func normalizedAccount(value string) (string, bool) {
	n := strings.ToUpper(accountSeparators.Replace(spacedAccount(value)))
	if isEnding(value) || !accountNumber.MatchString(n) || len(nonDigit.ReplaceAllString(n, "")) < 4 {
		return "", false
	}
	return n, true
}

// lastFour is what accountForm says of n: its last four letters or digits,
// XXXX where it has fewer.
func lastFour(n string) string {
	n = notASCIIAlnum.ReplaceAllString(n, "")
	if len(n) < 4 {
		return "XXXX"
	}
	return n[len(n)-4:]
}

// accountForm is how a check records the account n under key: a keyed digest,
// which cannot be made from the number alone, and the last four.
func accountForm(key []byte, n string) string {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write([]byte("x-deal/bank-account\x00" + n))
	return "ending " + lastFour(n) + " sha256-" + hex.EncodeToString(m.Sum(nil))
}

// numbersIn counts the number characters of s, of any script, so that digits
// written full-width are not taken for words.
func numbersIn(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsNumber(r) {
			n++
		}
	}
	return n
}

// checkAccountInput refuses, before anything is sealed, an account a check
// could not record safely: four digits or more that are neither an account
// number alone nor an ending, or a fingerprint given in the number's place, which would
// compare equal without the deal's key ever being read. No value is echoed.
func checkAccountInput(terms *dealTerms) error {
	if terms == nil {
		return nil
	}
	value := spacedAccount(terms.Conditions[bankAccountCondition])
	switch {
	case accountFingerprint.MatchString(value):
		return cli.InputError("terms.conditions.bank_account: give the account number itself, not a fingerprint of it")
	case !accountAlone(value) && !isEnding(value) && numbersIn(value) >= 4:
		return cli.InputError("terms.conditions.bank_account: give the account number alone, or only \"ending\" and its last four digits")
	}
	return nil
}

// sealedAccountForm reports that an earlier step already holds a fingerprint,
// so a key made now could not be compared with it.
func sealedAccountForm(events []sealedEvent) bool {
	for _, se := range events {
		for _, t := range eventTerms(se.Event) {
			if accountFingerprint.MatchString(t.Conditions[bankAccountCondition]) {
				return true
			}
		}
		// A check that stated no account keeps what it compared.
		if sn := se.Event.Snapshot; sn != nil && sn.ComparedAccounts != nil {
			c := sn.ComparedAccounts
			if slices.ContainsFunc([]string{c.Asked, c.Agreed, c.Terms}, accountFingerprint.MatchString) {
				return true
			}
		}
	}
	return false
}

// accountKey is the deal's key for account fingerprints, made once at its
// first use and only read after that, so rotating the store secret changes no
// fingerprint. A key lost after a fingerprint was sealed is refused rather
// than replaced: the accounts could not be compared.
func (s *dealSession) accountKey(ctx context.Context, dealID string, events []sealedEvent) ([]byte, error) {
	var key []byte
	err := s.db.QueryRowContext(ctx, `SELECT account_key FROM deal_account_keys WHERE deal_id=?`, dealID).Scan(&key)
	switch {
	case err == nil:
		if len(key) != 32 {
			return nil, cli.ErrConflict
		}
		return key, nil
	case !errors.Is(err, sql.ErrNoRows) && !(s.askOnly && strings.Contains(err.Error(), "no such table")):
		return nil, err
	case sealedAccountForm(events):
		return nil, cli.InputError("cannot compare the bank account: this store no longer holds the deal's account key, so a new fingerprint would not match the sealed one")
	case s.askOnly:
		// A question writes nothing: it compares under a key kept in memory.
		if s.askKey == nil {
			s.askKey = make([]byte, 32)
			if _, err = rand.Read(s.askKey); err != nil {
				return nil, err
			}
		}
		return s.askKey, nil
	}
	key = make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		return nil, err
	}
	if _, err = s.db.ExecContext(ctx, `INSERT INTO deal_account_keys (deal_id, account_key) VALUES (?, ?) ON CONFLICT(deal_id) DO NOTHING`, dealID, key); err != nil {
		return nil, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT account_key FROM deal_account_keys WHERE deal_id=?`, dealID).Scan(&key)
	return key, err
}

// fingerprintAccount replaces the account number in terms with accountForm.
func (s *dealSession) fingerprintAccount(ctx context.Context, dealID string, events []sealedEvent, terms *dealTerms) error {
	if terms == nil {
		return nil
	}
	value := spacedAccount(terms.Conditions[bankAccountCondition])
	if value != terms.Conditions[bankAccountCondition] {
		terms.Conditions[bankAccountCondition] = value
	}
	n, ok := accountText(value)
	// An offer signed with an account no check would take as input, and that
	// reads as none, is never carried on in full, nor compared.
	if !ok && (accountFingerprint.MatchString(value) || isEnding(value) || numbersIn(value) < 4) {
		return nil
	}
	key, err := s.accountKey(ctx, dealID, events)
	if err != nil {
		return err
	}
	if !ok {
		// Digested as an account number where it reads as one, so the scan for
		// a number written elsewhere still knows it.
		written, plain := normalizedAccount(value)
		if !plain {
			written = strings.ToUpper(strings.TrimSpace(value))
		}
		terms.Conditions[bankAccountCondition] = accountForm(key, written) + unreadAccountMark
		return nil
	}
	terms.Conditions[bankAccountCondition] = accountForm(key, n)
	return nil
}

// comparedAccounts are the accounts of the request, the agreed offer and the
// terms so far, fingerprinted as the check that compared them sealed its own.
type comparedAccounts struct {
	Asked  string `json:"asked,omitempty"`
	Agreed string `json:"agreed,omitempty"`
	Terms  string `json:"terms,omitempty"`
}

// accountsOf is what state holds of them, nil when it names no account.
func accountsOf(state dealState) *comparedAccounts {
	a := comparedAccounts{state.intent.Asked.Conditions[bankAccountCondition], state.agreed.Conditions[bankAccountCondition], state.terms.Conditions[bankAccountCondition]}
	if a == (comparedAccounts{}) {
		return nil
	}
	return &a
}

// applyTo writes them over the accounts of state, copying each map changed.
func (a *comparedAccounts) applyTo(state *dealState) {
	if a == nil {
		return
	}
	set := func(terms *dealTerms, account string) {
		if account != "" {
			terms.Conditions = maps.Clone(terms.Conditions)
			if terms.Conditions == nil {
				terms.Conditions = map[string]string{}
			}
			terms.Conditions[bankAccountCondition] = account
		}
	}
	set(&state.intent.Asked, a.Asked)
	set(&state.agreed, a.Agreed)
	set(&state.terms, a.Terms)
}

// accountChange is what can be said of two differing accounts.
type accountChange int

const (
	// accountsAsWritten: one side gives no last four, or nothing but the
	// words differ.
	accountsAsWritten accountChange = iota
	// accountOtherEnding: two endings that differ, at least one of them of a
	// number or both given alone.
	accountOtherEnding
	// accountSameEnding: two numbers with one ending.
	accountSameEnding
	// accountFullNumber: a number where only its ending was agreed.
	accountFullNumber
)

// compareAccounts reads two accounts as written or sealed, never as a check
// says them: what a user typed can then pass for no such saying.
func compareAccounts(a, b string) (change accountChange, endingA, endingB string) {
	a, b = spacedAccount(a), spacedAccount(b)
	ending := func(v string) string {
		switch {
		case accountFingerprint.MatchString(v):
			return v[len("ending "):len("ending 0000")]
		case isEnding(v):
			return v[len(v)-4:]
		}
		return ""
	}
	endingA, endingB = ending(a), ending(b)
	numberA, numberB := accountFingerprint.MatchString(a), accountFingerprint.MatchString(b)
	switch {
	case endingA == "" || endingB == "":
	case endingA != endingB:
		change = accountOtherEnding
	case numberA && numberB:
		change = accountSameEnding
	case numberB:
		change = accountFullNumber
	}
	return change, endingA, endingB
}

// shortAccount is an account as it is said: a sealed number by its last four,
// and a text no number could be read from as that, with no ending made of it.
func shortAccount(v string) string {
	switch {
	case unreadAccount(v):
		return unreadAccountShown
	case accountFingerprint.MatchString(v):
		return v[:len("ending 0000")]
	}
	return v
}

// shownAccounts are two differing accounts as a difference lists them: a
// number by its last four, never its digest, and marked when the other side
// reads the same.
func shownAccounts(a, b string) (string, string) {
	a, b = spacedAccount(a), spacedAccount(b)
	x, y := shortAccount(a), shortAccount(b)
	if unreadAccount(a) || unreadAccount(b) {
		return x, y
	}
	change, endingA, endingB := compareAccounts(a, b)
	switch {
	case change == accountSameEnding:
		y = "another account " + y
	case change == accountFullNumber:
		y = "a full number " + y
	case accountFingerprint.MatchString(a) && !accountFingerprint.MatchString(b) && endingA == endingB && endingB != "":
		x = "a full number " + x
	}
	return x, y
}

// accountChanged says a change of account between two sealed or written
// accounts, else otherwise.
func accountChanged(a, b, otherwise string) string {
	switch change, was, now := compareAccounts(a, b); change {
	case accountSameEnding:
		return "Bank account changed since it was agreed. Both end in " + now + ", but they are not the same account"
	case accountOtherEnding:
		return "Bank account changed since it was agreed: ending " + now + " (before: ending " + was + ")"
	}
	return otherwise
}

// notedAccounts records the accounts a note states as a check records its
// own (actionstate#3827): never in full.
func (s *dealSession) notedAccounts(ctx context.Context, dealID string, events []sealedEvent, noted ...*dealTerms) error {
	for _, terms := range noted {
		if err := checkAccountInput(terms); err != nil {
			return err
		}
		if err := s.fingerprintAccount(ctx, dealID, events, terms); err != nil {
			return err
		}
		// The opening note is sealed outside seal, so its other fields are
		// read here (actionstate#3954).
		if terms == nil {
			continue
		}
		if err := s.refuseInStep(ctx, dealID, events, dealEvent{Intent: &dealIntent{Asked: *terms}}); err != nil {
			return err
		}
	}
	return nil
}

// fingerprintState writes the accounts of the terms a check is compared with
// (the request, the agreed offer and the terms so far) as a check records its
// own. The maps are copied: the sealed events they come from stay as read.
func (s *dealSession) fingerprintState(ctx context.Context, dealID string, events []sealedEvent, state *dealState) error {
	for _, terms := range []*dealTerms{&state.intent.Asked, &state.agreed, &state.terms} {
		terms.Conditions = maps.Clone(terms.Conditions)
		if err := s.fingerprintAccount(ctx, dealID, events, terms); err != nil {
			return err
		}
	}
	return nil
}
