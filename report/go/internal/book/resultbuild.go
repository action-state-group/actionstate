package book

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/envelope"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// `result build` seals a caller-supplied Evidence Result v0 into the
// profile's book as one record the report is rooted on (2026-09-26:
// the Result is sealed into the book as a record that cites the daily
// reports and closes by digest; `bundle --disclose` roots on it). The book
// has no judging engine, so v0 seals what it can check and refuses what it
// cannot: the document must satisfy the core's Result gate (the schema and its cross-checks, capsule-cli#473); its headline values
// must recompute from its claims; every digest a claim cites must resolve to
// a record this book holds; a close claim's close_ref must be in its
// evidence and its close_state must be what the counterparty's links to that
// Close read (checkCloseClaim); a reconcile claim's tallies must be what
// the Close it cites recorded; a calibration claim must cite exactly one
// calibration-summary/v1 record and otherwise only human-rating/v1 records
// (the core's gate, over the records resultrecords.go gives it). The record's header carries the document as
// its statement -- the member the book seals as the record capsule's
// agent_input_digest -- and a `cites` link to every resolved record, which
// is what the book's closure walk follows when a bundle is built on it.

type resultBuildResult struct {
	RecordID        string   `json:"record_id"`
	Seq             uint64   `json:"seq"`
	ContractRef     string   `json:"contract_ref,omitempty"`
	ContractRefs    []string `json:"contract_refs"`
	Claims          int      `json:"claims"`
	Cites           []string `json:"cites"`
	StatementDigest string   `json:"statement_digest"`
	AlreadyBuilt    bool     `json:"already_built"`
	Checkpoint      uint64   `json:"checkpoint,omitempty"`
	Result          string   `json:"result,omitempty"`
	Capsule         string   `json:"capsule,omitempty"`
	// PlanRef and DatasetRef are the digests --plan bound the Result to,
	// and Rows the number of rows its dataset has.
	PlanRef    string `json:"plan_ref,omitempty"`
	DatasetRef string `json:"dataset_ref,omitempty"`
	Rows       *int   `json:"rows,omitempty"`
}

// resolveRecord finds the book record a cited digest names: the record that
// carries a published capsule of that id, or the record with that id. An own
// capsule is cited by its record id; the sealed id its subject_ref names is
// refused with the id to cite, so a claim never reads as unsupported in the
// report or the viewer.
func resolveRecord(ctx context.Context, book *evidencebook.Book, digest string) (evidencebook.Record, bool, error) {
	if record, ok, err := publishedRecord(ctx, book, digest); err != nil || ok {
		if ok && record.Header.RecordType == recordTypeOwn && record.RecordID != digest {
			return record, false, &sealedIDError{sealed: digest, record: record.RecordID}
		}
		return record, ok, err
	}
	record, err := book.Get(ctx, digest)
	if errors.Is(err, evidencebook.ErrNotFound) {
		return evidencebook.Record{}, false, nil
	}
	return record, err == nil, err
}

// sealedIDError is a citation of an own capsule by its sealed id; the
// caller names the claim and the id to cite.
type sealedIDError struct{ sealed, record string }

func (e *sealedIDError) Error() string { return "sealed id " + e.sealed + " of record " + e.record }

// recordStore is the part of the book's store the close walk reads: a
// record's sealed capsule and its Producer Envelope.
type recordStore interface {
	GetRecord(ctx context.Context, recordID string) (evidencebook.StoredRecord, error)
}

// errUnverifiedSigner marks a record whose Producer Envelope does not verify
// under its key_id; the walk refuses rather than read the key as stated.
var errUnverifiedSigner = errors.New("producer envelope does not verify under its key_id")

// keyedStore is a recordStore with the ML-DSA keys its records may be signed
// with: an ML-DSA envelope names its key only by thumbprint.
type keyedStore struct {
	recordStore
	keys []cosekey.Key
}

// verifiedKeyID is the key a book record is signed under, VERIFIED
// (2026-09-29: "verify the signature under
// key_id ... and don't let it pass the check"). The CLI holds the record's
// Producer Envelope, so it checks it: the sealed capsule recomputes to the
// record id (canonical.ComputeCapsuleID drops the local-only signature and
// key_id), envelope.VerifyWithKeys -- the aac module's own verifier -- accepts the
// envelope over that id, and the key_id is the envelope's kid, the raw
// Ed25519 public key in hex (evidencebook.KeyID's convention). Anything
// else is errUnverifiedSigner.
func verifiedKeyID(ctx context.Context, store recordStore, recordID string) (string, error) {
	stored, err := store.GetRecord(ctx, recordID)
	if err != nil {
		return "", err
	}
	decoder := json.NewDecoder(bytes.NewReader(stored.Capsule))
	decoder.UseNumber()
	var capsule map[string]interface{}
	if decoder.Decode(&capsule) != nil {
		return "", errUnverifiedSigner
	}
	if id, err := canonical.ComputeCapsuleID(capsule); err != nil || id != recordID || stored.RecordID != recordID {
		return "", errUnverifiedSigner
	}
	var candidates []cosekey.Key
	if keyed, ok := store.(keyedStore); ok {
		candidates = keyed.keys
	}
	verified := envelope.VerifyWithKeys(recordID, stored.Envelope, candidates)
	if !verified.OK || len(verified.PublicKey) == 0 {
		return "", errUnverifiedSigner
	}
	return hex.EncodeToString(verified.PublicKey), nil
}

// counterpartyReason says why a record linking to a Close is NOT its
// counterparty, or "" when it is (2026-09-29:
// "neither book_id nor signer alone is enough, since a producer can mint a
// second book or a second key equally easily"). A link counts only when
// the linking record (1) is from another book than the Close's, (2) that
// book is the claim's named peer, and (3) it is signed under another
// verified key than the Close. Both keys reach here verified. Until the
// contract pins the peer's key, a second book named as the peer and signed
// under a second key still passes this check.
func counterpartyReason(closeBook, closeKey, peer, linkBook, linkKey string) string {
	switch {
	case closeBook == "":
		return "the Close names no book, so nothing can be its counterparty"
	case linkBook == closeBook:
		return "it is from this book, the Close's own (a producer cannot agree with itself; the named peer's links are in the peer's book)"
	case peer == "":
		return "the claim names no peer, so no book can be the counterparty"
	case linkBook != peer:
		// The claim's peer is the Result file's text and is not repeated.
		return fmt.Sprintf("its book %q is not the claim's named peer", linkBook)
	case linkKey == closeKey:
		return "it is signed under the Close's own key"
	}
	return ""
}

// closeLinker is one record linking to a Close, and why it made no state
// when it did not.
type closeLinker struct {
	recordID string
	link     evidencebook.LinkType
	ignored  string
}

// closeLinkRecord is a record carrying an acknowledges or rebuts link to a
// Close: its id, the link, its book and its (verified) signer.
type closeLinkRecord struct {
	recordID string
	link     evidencebook.LinkType
	book     string
	key      string
}

// readCloseState is the walk itself (#140 section 4.1): of the records
// linking to a Close, only a counterparty's count (counterpartyReason); a
// counted rebuts makes it CONTESTED, else a counted acknowledges AGREED,
// else UNILATERAL. It never reads a state field. linker is the record whose
// link decided the state; ignored lists every other linker with its reason.
// closeStateInBook feeds it the book's records, and the upstream walk
// vectors feed it their record sidecars, so both run the same rules.
func readCloseState(closeBook, closeKey, peer string, linkers []closeLinkRecord) (state, linker string, ignored []closeLinker) {
	state = string(evidencebook.Unilateral)
	for _, typ := range []evidencebook.LinkType{evidencebook.Rebuts, evidencebook.Acknowledges} {
		for _, record := range linkers {
			if record.link != typ {
				continue
			}
			if reason := counterpartyReason(closeBook, closeKey, peer, record.book, record.key); reason != "" {
				ignored = append(ignored, closeLinker{recordID: record.recordID, link: typ, ignored: reason})
				continue
			}
			if linker == "" {
				linker = record.recordID
				state = string(evidencebook.Contested)
				if typ == evidencebook.Acknowledges {
					state = string(evidencebook.Agreed)
				}
			}
		}
	}
	return state, linker, ignored
}

// closeStateInBook gathers the records in this book that link to a Close,
// each with its VERIFIED signer, and reads the Close's state from them. A
// linker whose signer does not verify refuses the build.
func closeStateInBook(ctx context.Context, book *evidencebook.Book, store recordStore, closeRecord evidencebook.Record, closeKey, peer string) (state, linker string, ignored []closeLinker, err error) {
	var linkers []closeLinkRecord
	for _, typ := range []evidencebook.LinkType{evidencebook.Rebuts, evidencebook.Acknowledges} {
		records, err := book.Query(ctx, evidencebook.Filter{LinkType: typ, LinkTarget: closeRecord.RecordID})
		if err != nil {
			return "", "", nil, err
		}
		for _, record := range records {
			key, err := verifiedKeyID(ctx, store, record.RecordID)
			if errors.Is(err, errUnverifiedSigner) {
				return "", "", nil, cli.Hint(cli.ErrInput, fmt.Sprintf("record %s %s Close %s, but its Producer Envelope does not verify under its key_id; an unverified signer is refused, never read as stated", record.RecordID, typ, closeRecord.RecordID))
			}
			if err != nil {
				return "", "", nil, err
			}
			linkers = append(linkers, closeLinkRecord{recordID: record.RecordID, link: typ, book: record.Header.BookID, key: key})
		}
	}
	state, linker, ignored = readCloseState(closeRecord.Header.BookID, closeKey, peer, linkers)
	return state, linker, ignored, nil
}

func containsDigest(digests []string, digest string) bool {
	for _, d := range digests {
		if d == digest {
			return true
		}
	}
	return false
}

// citedClose returns the one Close among a claim's resolved evidence, or
// refuses: a close or reconcile claim reports exactly one Close.
func citedClose(claim resultClaim, resolved map[string]evidencebook.Record) (evidencebook.Record, error) {
	var closes []evidencebook.Record
	for _, digest := range claim.Evidence {
		if record, ok := resolved[digest]; ok && record.Header.RecordType == evidencebook.RecordTypeClose {
			closes = append(closes, record)
		}
	}
	switch len(closes) {
	case 1:
		return closes[0], nil
	case 0:
		return evidencebook.Record{}, cli.Hint(cli.ErrInput, fmt.Sprintf("%s is a %s claim but cites no Close record in this book; its evidence must name the Close it reports", claim.Label(), claim.Type))
	default:
		return evidencebook.Record{}, cli.Hint(cli.ErrInput, fmt.Sprintf("%s cites %d Close records; a %s claim reports exactly one Close", claim.Label(), len(closes), claim.Type))
	}
}

// resolveResultCitations resolves every digest the Result cites and applies
// the checks that need the book. It returns the cites links in citation
// order, each record once.
func resolveResultCitations(ctx context.Context, book *evidencebook.Book, store recordStore, result resultDocument) ([]evidencebook.Link, error) {
	var links []evidencebook.Link
	linked := make(map[string]bool)
	resolved := make(map[string]evidencebook.Record)
	resolve := func(claim resultClaim, digest, role string) (evidencebook.Record, error) {
		if record, done := resolved[digest]; done {
			return record, nil
		}
		record, ok, err := resolveRecord(ctx, book, digest)
		var sealed *sealedIDError
		if errors.As(err, &sealed) {
			return evidencebook.Record{}, cli.Hint(cli.ErrInput, fmt.Sprintf("%s cites %s as %s, the sealed id of a capsule this book published as record %s; cite %s (the capsule_id publish reported)", claim.Label(), digest, role, sealed.record, sealed.record))
		}
		if err != nil {
			return evidencebook.Record{}, err
		}
		if !ok {
			return evidencebook.Record{}, cli.Hint(cli.ErrInput, fmt.Sprintf("%s cites %s as %s, which is not in this book (neither a published capsule nor a record id); a Result is sealed only over evidence the book holds", claim.Label(), digest, role))
		}
		resolved[digest] = record
		if !linked[record.RecordID] {
			linked[record.RecordID] = true
			links = append(links, evidencebook.Link{Type: evidencebook.Cites, Target: record.RecordID})
		}
		return record, nil
	}
	for _, claim := range result.claims {
		if len(claim.Evidence) == 0 {
			return nil, cli.Hint(cli.ErrInput, fmt.Sprintf("%s cites no evidence; every claim must trace to at least one record in this book", claim.Label()))
		}
		for _, digest := range claim.Evidence {
			if _, err := resolve(claim, digest, "evidence"); err != nil {
				return nil, err
			}
		}
		for _, digest := range claim.CarrierEvidence {
			if _, err := resolve(claim, digest, "presentation evidence"); err != nil {
				return nil, err
			}
		}
		if claim.ClosePeerRef != "" {
			if _, err := resolve(claim, claim.ClosePeerRef, "close.peer_close_ref"); err != nil {
				return nil, err
			}
		}
		switch claim.Type {
		case claimTypeClose:
			if err := checkCloseClaim(ctx, book, store, claim, resolved); err != nil {
				return nil, err
			}
		case claimTypeReconcile:
			if err := checkReconcileClaim(claim, resolved); err != nil {
				return nil, err
			}
		}
	}
	return links, nil
}

// checkCloseClaim applies #140's walk rules (section 4.1) to a close claim:
// close_ref -- and peer_close_ref, when present -- is among the claim's
// evidence[]; close_ref names a Close in this book; the claim's peer is the
// Close's counterparty; the Close's own signer verifies; close_state is what
// the counterparty's links to the Close read (counterpartyReason), never
// asserted; and when a counterparty record decided that state,
// peer_close_ref names it.
func checkCloseClaim(ctx context.Context, book *evidencebook.Book, store recordStore, claim resultClaim, resolved map[string]evidencebook.Record) error {
	closeRecord := resolved[claim.CloseRef]
	if err := checkCloseRefs(claim, closeRecord.Header.RecordType); err != nil {
		return err
	}
	if claim.ClosePeer != "" && closeRecord.Header.CounterpartyRef != claim.ClosePeer {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s names a peer other than the one Close %s was sealed against, %q", claim.Label(), closeRecord.RecordID, closeRecord.Header.CounterpartyRef))
	}
	closeKey, err := verifiedKeyID(ctx, store, closeRecord.RecordID)
	if errors.Is(err, errUnverifiedSigner) {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s: Close %s's Producer Envelope does not verify under its key_id, so no signer can be shown to differ from its own", claim.Label(), closeRecord.RecordID))
	}
	if err != nil {
		return err
	}
	sealed, err := citedV1Close(claim, closeRecord)
	if err != nil {
		return err
	}
	if err := checkClaimPeriod(claim, "close", closeRecord.RecordID, sealed); err != nil {
		return err
	}
	state, linker, ignored, err := closeStateInBook(ctx, book, store, closeRecord, closeKey, claim.ClosePeer)
	if err != nil {
		return err
	}
	return checkCloseState(claim, closeRecord.RecordID, state, linker, ignored)
}

// closeProfilePeriod reads the period back out of a legacy Close this tool
// sealed: `close` stated its profile as closeProfile(p) --
// "capsulectl-close/v1 day:YYYY-MM-DD ...", "... week:YYYY-Www ..." or
// "... month:YYYY-MM ..." -- so the period it closed is derivable from the
// Close itself. book close reads it to match a legacy peer Close to a
// period. ok is false for a profile not in that form (another producer's).
func closeProfilePeriod(profile string) (start, end time.Time, ok bool) {
	fields := strings.Fields(profile)
	if len(fields) < 2 || fields[0] != "capsulectl-close/v1" {
		return start, end, false
	}
	kind, value, found := strings.Cut(fields[1], ":")
	if !found {
		return start, end, false
	}
	switch kind {
	case "day":
		day, err := time.Parse(time.DateOnly, value)
		if err != nil {
			return start, end, false
		}
		return day, day.AddDate(0, 0, 1), true
	case "week":
		var year, week int
		if n, err := fmt.Sscanf(value, "%04d-W%02d", &year, &week); err != nil || n != 2 {
			return start, end, false
		}
		// ISO week 1 holds January 4th; its Monday starts the week.
		jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
		monday := jan4.AddDate(0, 0, -((int(jan4.Weekday()) + 6) % 7))
		start = monday.AddDate(0, 0, 7*(week-1))
		return start, start.AddDate(0, 0, 7), true
	case "month":
		month, err := time.Parse("2006-01", value)
		if err != nil {
			return start, end, false
		}
		return month, month.AddDate(0, 1, 0), true
	}
	return start, end, false
}

// citedV1Close reads the Close a claim cites. Result v0 section 4.1 makes a
// claim's close_ref cite a close/v1 Close, so a legacy one, which book close
// and since-last still read, is refused here. book close returns a period's
// legacy Close as a repeat and never supersedes it (#201), so such a period
// cannot back a claim.
func citedV1Close(claim resultClaim, record evidencebook.Record) (*evidencebook.CloseStatement, error) {
	sealed, err := readSealedClose(record)
	if err != nil {
		return nil, err
	}
	if sealed.v1 == nil {
		return nil, cli.Hint(cli.ErrInput, fmt.Sprintf("%s cites Close %s, a legacy Close sealed before close/v1, but a claim must cite a close/v1 Close; book close returns that legacy Close for its period and cannot supersede it yet, so this period cannot back a claim", claim.Label(), record.RecordID))
	}
	return sealed.v1, nil
}

// checkClaimPeriod: a claim's period is the period the cited Close sealed
// (Result v0 section 4.1).
func checkClaimPeriod(claim resultClaim, body, closeID string, c *evidencebook.CloseStatement) error {
	start, end := c.Period.Start, c.Period.End
	claimStart, errStart := time.Parse(time.RFC3339, claim.PeriodStart)
	claimEnd, errEnd := time.Parse(time.RFC3339, claim.PeriodEnd)
	if errStart != nil || errEnd != nil || !claimStart.Equal(start) || !claimEnd.Equal(end) {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s states a %s.period other than the one Close %s was sealed for, %s to %s; a claim reports the period its Close sealed", claim.Label(), body, closeID, start.Format(time.RFC3339), end.Format(time.RFC3339)))
	}
	return nil
}

// checkCloseRefs: close_ref -- and peer_close_ref, when present -- is among
// the claim's evidence[], and close_ref names a Close.
func checkCloseRefs(claim resultClaim, closeRecordType string) error {
	if !containsDigest(claim.Evidence, claim.CloseRef) {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s: close.close_ref %s is not among its evidence[]; a claim reports only on a Close it puts in evidence", claim.Label(), claim.CloseRef))
	}
	if claim.ClosePeerRef != "" && !containsDigest(claim.Evidence, claim.ClosePeerRef) {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s: close.peer_close_ref %s is not among its evidence[]; a claim cites only a state-making record it puts in evidence", claim.Label(), claim.ClosePeerRef))
	}
	if closeRecordType != evidencebook.RecordTypeClose {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s: close.close_ref %s is a %s record, not a Close; close_ref names the Close the claim reports", claim.Label(), claim.CloseRef, closeRecordType))
	}
	return nil
}

// checkCloseState: the claim's close_state is the state the walk read, and
// when a counterparty record decided it, peer_close_ref names that record.
func checkCloseState(claim resultClaim, closeID, state, linker string, ignored []closeLinker) error {
	if claim.CloseState != state {
		reason := "no counterparty record acknowledges or rebuts it"
		switch state {
		case string(evidencebook.Agreed):
			reason = "record " + linker + " acknowledges it"
		case string(evidencebook.Contested):
			reason = "record " + linker + " rebuts it"
		}
		for _, l := range ignored {
			reason += fmt.Sprintf("; record %s %s it but is ignored: %s", l.recordID, l.link, l.ignored)
		}
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s states close_state %s, but the counterparty's links to Close %s read %s (%s); close_state is read from the named peer's links, never asserted", claim.Label(), claim.CloseState, closeID, state, reason))
	}
	if linker != "" && claim.ClosePeerRef != linker {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s cites peer_close_ref %s, but the record whose link makes Close %s %s is %s", claim.Label(), claim.ClosePeerRef, closeID, state, linker))
	}
	return nil
}

// checkReconcileClaim: the claim's tallies are the ones the Close it cites
// sealed, state for state, and its peer is that Close's counterparty. A
// reconciliation is on record only as a Close (`reconcile` adds no record),
// so a reconcile claim that cites no Close has nothing to recompute from.
func checkReconcileClaim(claim resultClaim, resolved map[string]evidencebook.Record) error {
	closeRecord, err := citedClose(claim, resolved)
	if err != nil {
		return err
	}
	if closeRecord.Header.CounterpartyRef != claim.ReconcilePeer {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s names a peer other than the one Close %s was sealed against, %q", claim.Label(), closeRecord.RecordID, closeRecord.Header.CounterpartyRef))
	}
	sealed, err := citedV1Close(claim, closeRecord)
	if err != nil {
		return err
	}
	if err := checkClaimPeriod(claim, "reconcile", closeRecord.RecordID, sealed); err != nil {
		return err
	}
	if sealed.Reconcile == nil {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s is a reconcile claim, but Close %s sealed counts only: it cites no peer Close, so it holds no tallies to report", claim.Label(), closeRecord.RecordID))
	}
	sealedTallies := sealed.Reconcile.Tallies
	// The claim's keys are the Close's own lowercase keys (Result v0 and
	// close/v1 share them).
	for _, tally := range []struct {
		key string
		n   int
	}{
		{"matched", sealedTallies.Matched}, {"a_only", sealedTallies.AOnly}, {"b_only", sealedTallies.BOnly},
		{"conflicting", sealedTallies.Conflicting}, {"insufficient", sealedTallies.Insufficient}, {"unresolved", sealedTallies.Unresolved},
	} {
		if claim.ReconcileTallies[tally.key] != int64(tally.n) {
			return cli.Hint(cli.ErrInput, fmt.Sprintf("%s tallies %s=%d, but Close %s recorded %s=%d; tallies are what the Close sealed, never restated", claim.Label(), tally.key, claim.ReconcileTallies[tally.key], closeRecord.RecordID, tally.key, tally.n))
		}
	}
	// Sufficiency on a reconcile claim is derived from the two non-finding
	// counts only (Result v0 section 4): INSUFFICIENT > 0 is GAP, else
	// UNRESOLVED > 0 is UNKNOWN, else SATISFIED.
	want := "SATISFIED"
	switch {
	case sealedTallies.Insufficient > 0:
		want = "GAP"
	case sealedTallies.Unresolved > 0:
		want = "UNKNOWN"
	}
	if claim.Sufficiency != want {
		return cli.Hint(cli.ErrInput, fmt.Sprintf("%s states sufficiency %s, but Close %s's tallies make it %s (INSUFFICIENT > 0 is GAP, else UNRESOLVED > 0 is UNKNOWN, else SATISFIED)", claim.Label(), claim.Sufficiency, closeRecord.RecordID, want))
	}
	return nil
}

// priorResult finds an evidence_result record whose statement is this same
// document and that cites everything links names, so a repeat seals no
// second record. A record sealed by an earlier build that cited less (a
// Result over daily_run and case rows before their records were cited) is
// not reused: its bundle would not disclose what a report reads.
func priorResult(ctx context.Context, book *evidencebook.Book, digest string, links []evidencebook.Link) (evidencebook.Record, bool, error) {
	records, err := book.Query(ctx, evidencebook.Filter{RecordType: resultRecordType})
	if err != nil {
		return evidencebook.Record{}, false, err
	}
	for _, record := range records {
		statement, err := decodeResultDocument(record.Header.Statement)
		if err != nil {
			continue
		}
		encoded, err := canonical.JCS(statement)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(encoded)
		if hex.EncodeToString(sum[:]) == digest && containsAll(record.Header.Links, links) {
			return record, true, nil
		}
	}
	return evidencebook.Record{}, false, nil
}

// resultBuildLong is the verb's help: what it checks, what it takes as
// stated, and what it cannot reach yet.
const resultBuildLong = `Seal a caller-supplied Evidence Result v0 into the profile's book as one
evidence_result record, after checking it. Nothing is sealed when a check fails.

Checked: the core's evidence-result-v0 gate (schema and cross-checks; a close or
calibration claim is checked against the records it cites and every record
linking to a cited Close (this book's)); every headline count
recomputes from the claims (counts must be integer literals: 7, not 7.0 or
7e0); every cited digest resolves to a record in this book; a close claim's
close_state is read from the links to its Close (#140 section 4.1) and every
signer is verified; a reconcile claim's tallies equal what its Close sealed,
and its sufficiency is the one those tallies derive; a close or reconcile
claim's period equals the window its Close sealed, when the Close was sealed
by this tool's close verb (capsulectl-close/v1 profile).

Producer-asserted (sealed as stated, not checked): reconcile join_key and
state_of_record; the period of a claim whose Close another producer sealed;
a close claim's verdict and sufficiency beyond the schema's rule that a
CONTESTED Close is never met; requirement claims' verdicts, which are judged
against the contract outside this tool.

Only UNILATERAL close claims can be sealed end to end today. A link makes a
Close AGREED or CONTESTED only from the named peer's book under another
verified key, and a book holds only its own records: its own Acknowledge or
Rebut of its Close is ignored (a producer cannot agree with itself), where
evidencebook's own status reading would count it. Sealing AGREED or
CONTESTED needs the peer's record in this book, which no verb imports yet.

With --plan, the Result is bound to a dataset plan (aac Plan IR v0 section
5.1) run over this book's committed records: plan_ref and dataset_ref are set
to the digests of the plan and of the dataset it selects; when the document
already states them, digests that differ are refused. The plan must name this book and read no further than
its last record, so the same plan reproduces both digests however the book
grows. The plan and the dataset are sealed as evidence_plan and
evidence_dataset records, which the Result cites; the dataset cites the plan
and names its rows' records by seq and header digest. A Result that states plan_ref or
dataset_ref without --plan is refused.

A repeat with the same document returns the existing record; if that record
is not yet under a checkpoint, the repeat checkpoints it. --out and
--capsule-out are left alone when they already hold the same bytes, and
refused when they hold anything else.`

func resultBuildCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "build", Short: "Seal a validated Evidence Result v0 into the book as the record a report is rooted on (signs; a repeat seals no second record)", Long: resultBuildLong, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, e := selectedProfile(c)
		if e != nil {
			return e
		}
		resultPath, _ := c.Flags().GetString("result")
		out, _ := c.Flags().GetString("out")
		contract, _ := c.Flags().GetString("contract")
		planPath, _ := c.Flags().GetString("plan")
		if resultPath == "" || out == "" {
			return cli.InputError("--result and --out are required")
		}
		raw, e := cli.ReadInput(resultPath)
		if e != nil {
			return e
		}
		doc, e := decodeResultDocument(raw)
		if e != nil {
			return e
		}
		// A deal reconcile's evidence is two halves from two books, which no
		// book profile holds, and sealing it on the deal's own book would
		// show it to anyone a copy goes to (note §2.10 Decision 5). It is
		// refused here, before the book is opened or any citation resolved,
		// so this is the message its builder sees.
		if ids := dealReconcileClaimIDs(doc); len(ids) > 0 {
			return cli.InputError("result build does not seal a claim under " + evidencebook.DealReconcileContractRef + " (" + strconv.Itoa(len(ids)) + " claim(s)): its evidence is in a deal store and a recorded copy, not in a book; `deal terms-result` writes that Result, and `deal terms-result --check` checks it")
		}
		// Everything the document alone can be checked for (schema, headline
		// cross-checks, --contract) is checked before the book is opened, so
		// such a document never takes the lock; what needs the book --
		// citations, close state, tallies -- is checked once it is open,
		// before anything is appended.
		var planRaw []byte
		if planPath == "" {
			if e := bindPlan(doc, nil); e != nil {
				return e
			}
		} else if planRaw, e = cli.ReadInput(planPath); e != nil {
			return e
		}
		// The gate accepts a count spelled 2.0 or 2e0; the canonical form
		// does not, so a document that has none is refused here, before the
		// book is opened, locked or repaired.
		if _, _, e := statementDigest(doc); e != nil {
			return cli.Hint(cli.ErrInput, "the Result cannot be put in canonical (JCS) form: "+e.Error())
		}
		// A Result with a close or calibration claim is checked against the
		// records it cites, which are the book's, so its gate runs once the
		// book is open (resultrecords.go).
		inBook := needsRecords(doc)
		var checked resultDocument
		if !inBook {
			if checked, e = checkResult(doc, contract, nil); e != nil {
				return e
			}
		}
		opened, e := openBook(c.Context(), p, false)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, opened.release()) }()
		book := opened.book
		if inBook {
			if checked, e = checkResultInBook(c.Context(), book, opened.originals, doc, contract); e != nil {
				return e
			}
		}
		var run *planRun
		if planRaw != nil {
			ran, e := runPlan(c.Context(), book, opened.store, planRaw)
			if e != nil {
				return e
			}
			if e = bindPlan(doc, &ran); e != nil {
				return e
			}
			// The document now carries both digests: it is checked again,
			// and sealed in its canonical form.
			if _, e = checkResultInBook(c.Context(), book, opened.originals, doc, contract); e != nil {
				return e
			}
			run = &ran
		}
		encoded, digest, e := statementDigest(doc)
		if e != nil {
			return cli.Hint(cli.ErrInput, "the Result cannot be put in canonical (JCS) form: "+e.Error())
		}
		if run != nil {
			raw = encoded
		}
		// A record of a case book is cited through its case_bundle record
		// (evidencebook#1210); naming the right record beats "not in this book".
		if e := refuseCaseBookCitations(c.Context(), p, book, checked); e != nil {
			return e
		}
		producers, e := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
		if e != nil {
			return e
		}
		links, e := resolveResultCitations(c.Context(), book, keyedStore{opened.store, producers}, checked)
		if e != nil {
			return e
		}
		// A Result over case books is checked against its set before
		// anything is sealed (its plan run included): every case cited,
		// carried whole under the holder's key.
		if holderKey, e := holderCheckpointKey(p); e != nil {
			return e
		} else if e = checkCaseSetResult(c.Context(), book, holderKey, encoded, links, producers); e != nil {
			return e
		}
		// So is a Result over one case book that reads backfill-only
		// (evidencebook#1519).
		if e := checkCaseBookBackfillOnly(c.Context(), p, book, opened.originals, encoded); e != nil {
			return e
		}
		if run != nil {
			// Sealed only once every check has passed; a repeat finds the
			// records an earlier run sealed.
			planLinks, e := sealPlanRun(c.Context(), book, *run)
			if e != nil {
				return e
			}
			rowLinks, e := reportRowLinks(c.Context(), book, *run)
			if e != nil {
				return e
			}
			for _, link := range append(planLinks, rowLinks...) {
				if !slices.Contains(links, link) {
					links = append(links, link)
				}
			}
		}
		result := resultBuildResult{ContractRef: checked.contractRef, ContractRefs: checked.contracts, Claims: len(checked.claims), StatementDigest: digest, Cites: make([]string, 0, len(links))}
		if run != nil {
			rows := run.rows
			result.PlanRef, result.DatasetRef, result.Rows = run.planDigest, run.datasetDigest, &rows
		}
		for _, link := range links {
			result.Cites = append(result.Cites, link.Target)
		}
		// The statement is the document exactly as supplied (the book
		// canonicalizes the header it seals); a repeat of the same document
		// finds the record it sealed.
		sealed, already, checkpoint, e := book.SealResult(c.Context(), raw, checked.contractRef, links, func() (evidencebook.Record, bool, error) {
			return priorResult(c.Context(), book, digest, links)
		}, func(entry evidencebook.Entry) (evidencebook.Record, error) {
			// SealResult returns the append's error as it is; the book's
			// own refusals stay input errors here, as they were.
			record, err := book.Append(c.Context(), entry)
			return record, bookError(err)
		})
		if sealed.RecordID == "" {
			return e
		}
		result.AlreadyBuilt = already
		result.RecordID, result.Seq, result.Checkpoint = sealed.RecordID, sealed.Seq, checkpoint
		if e != nil {
			return errors.Join(e, cli.Output(c, result))
		}
		// The record is sealed from here on: a failure writing either file
		// still reports its record_id, so the caller never loses it. A
		// repeat with the same flags finds both files already holding these
		// bytes and rewrites nothing.
		if e = resultOutputs(c, opened, p, &result, sealed, encoded, out); e != nil {
			return errors.Join(e, cli.Output(c, result))
		}
		return cli.Output(c, result)
	}}
	cmd.Flags().String("result", "", "Evidence Result v0 document to seal (JSON)")
	cmd.Flags().String("contract", "", "The <contract_id>@<version> every claim must name (the record's subject); default: the one contract the claims name, if they name one")
	cmd.Flags().String("plan", "", "A dataset plan (aac Plan IR v0 section 5.1) to run over this book; sets the Result's plan_ref and dataset_ref and seals the plan and its dataset")
	cmd.Flags().String("out", "", "Write the sealed document in its canonical (JCS) form, the bytes the record's statement digest covers")
	cmd.Flags().String("capsule-out", "", "Also write the evidence_result record as an artifact.Record for `verify --capsule`")
	return cmd
}

func resultOutputs(c *cobra.Command, opened openedBook, p cli.Profile, result *resultBuildResult, sealed evidencebook.Record, encoded []byte, out string) error {
	if err := writeOutput("--out", out, encoded); err != nil {
		return err
	}
	result.Result = out
	if path, _ := c.Flags().GetString("capsule-out"); path != "" {
		if err := exportRecord(c.Context(), opened.store, p, sealed.RecordID, path); err != nil {
			return err
		}
		result.Capsule = path
	}
	return nil
}

// containsAll reports whether have holds every link in want.
func containsAll(have, want []evidencebook.Link) bool {
	for _, link := range want {
		if !slices.Contains(have, link) {
			return false
		}
	}
	return true
}
