package book

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// Case books (evidencebook#1209, docs/design/1209-case-books.md): one book
// per source case (a support ticket), each about the person its source
// names. They live in book/cases.db, an ordinary shelf beside the profile's
// own store, as the deal plugin keeps one book per deal on its shelf
// (Shelf.Open per book). The profile's own store (book/log.jsonl, or a
// windowed book/shelf.db) is never touched by them.
//
// A case book's log id is "<log_id>/case/<case id>". Its first record is a
// log subject_root of kind "case" naming the case id; when the source names
// the person the case is about, that root carries the person as the
// committed field counterparty_ref (the opening stays in the holder's
// artifact store). The case shelf also holds one pass book,
// "<log_id>/case-import", which keeps every pass's source-wide import record:
// the watermark across cases.

const (
	caseSegment    = "/case/"
	casePassSuffix = "/case-import"
	// caseSubjectKind is the subject_kind of a case book's root.
	caseSubjectKind = "case"
	// caseCounterpartyField is the committed field naming the person a case
	// is about: the counterparty concept of the record header
	// (counterparty_ref), committed rather than in clear (Sherlock2 and the
	// coordinator's non-stop decision on #1209).
	caseCounterpartyField = "counterparty_ref"
)

// caseIDPattern is a case id: the core's log name alphabet without "/", so
// a case log id parses back to its case id.
var caseIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:-]*$`)

// casesFile is a profile's case shelf.
func casesFile(p cli.Profile) string {
	return filepath.Join(p.Connection.Database, "book", "cases.db")
}

// hasCaseShelf reports whether the profile has a case shelf.
func hasCaseShelf(p cli.Profile) (bool, error) {
	_, err := os.Stat(casesFile(p))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	}
	return false, err
}

// caseBase refuses a profile log id a case log id could not be told apart
// from.
func caseBase(p cli.Profile) error {
	if strings.Contains(p.LogID, caseSegment) || strings.HasSuffix(p.LogID, casePassSuffix) {
		return cli.InputError(fmt.Sprintf("profile %s's log_id %q holds %q or ends in %q, so its case books could not be told apart from it", p.Name, p.LogID, caseSegment, casePassSuffix))
	}
	return nil
}

// caseLogID is the log id of case caseID's book on p's case shelf.
func caseLogID(p cli.Profile, caseID string) (string, error) {
	if err := caseBase(p); err != nil {
		return "", err
	}
	if !caseIDPattern.MatchString(caseID) {
		return "", cli.InputError(fmt.Sprintf("case %q: a case id is lowercase letters, digits and . _ : - (no /), starting with a letter or digit", caseID))
	}
	id := p.LogID + caseSegment + caseID
	if !cli.LogName.MatchString(id) {
		return "", cli.InputError(fmt.Sprintf("case %q: its book's log id %q is longer than a log id may be (191 bytes)", caseID, id))
	}
	return id, nil
}

// passLogID is the log id of p's pass book.
func passLogID(p cli.Profile) string { return p.LogID + casePassSuffix }

// caseViews are the case shelf views caseProfile made in this process, by
// profile name and log id. A view is told from a profile by this record of
// how it was made, never by the shape of its log id: a profile's own log id
// may hold "/case/" (the core allows it), and its book stays its own.
var caseViews sync.Map

type caseViewKey struct{ name, logID string }

// onCaseShelf reports whether p is a view caseProfile made of one of its
// profile's case shelf books.
func onCaseShelf(p cli.Profile) bool {
	_, ok := caseViews.Load(caseViewKey{p.Name, p.LogID})
	return ok
}

// caseIDOf is the case id of a case book's log id under base.
func caseIDOf(base, logID string) (string, bool) {
	id, ok := strings.CutPrefix(logID, base+caseSegment)
	return id, ok && caseIDPattern.MatchString(id)
}

// ownsCaseLogID reports whether logID is the pass book's or a case book's
// log id under p's own log id.
func ownsCaseLogID(p cli.Profile, logID string) bool {
	if caseBase(p) != nil {
		return false
	}
	_, isCase := caseIDOf(p.LogID, logID)
	return isCase || logID == passLogID(p)
}

// caseProfile is p as a view of one of its case shelf's books (the way
// windowProfile views a window book): every verb that opens p's book then
// opens that one.
func caseProfile(p cli.Profile, logID string) cli.Profile {
	p.LogID = logID
	caseViews.Store(caseViewKey{p.Name, logID}, true)
	return p
}

// caseWitnessStore keeps a case shelf book's witness deliveries apart from
// every other log's: the core keys delivery state by checkpoint size, which
// repeats across logs. The file is named by the log id's digest, since a
// case id may hold ":".
func caseWitnessStore(p cli.Profile) bookWitnessStore {
	sum := sha256.Sum256([]byte(p.LogID))
	return bookWitnessStore{path: filepath.Join(p.Connection.Database, "book", "witness", "cases", hex.EncodeToString(sum[:16])+".json")}
}

// caseShelfConfig is the case shelf's configuration.
func caseShelfConfig(p cli.Profile, signer evidencebook.Signer, checkpointKey ed25519.PrivateKey, artifacts cli.ArtifactStore, clock *monotonicClock) evidencebook.ShelfConfig {
	operator := p.Operator
	if operator == "" {
		operator = "unset" // as windowedConfig: a reading verb writes nothing
	}
	return evidencebook.ShelfConfig{Path: casesFile(p), Operator: operator, Signer: signer, CheckpointKey: checkpointKey, Originals: artifacts, Now: clock.now, AllowPlacement: true}
}

// openCaseShelfBook opens the case shelf (creating its file when create is
// set) and returns the book p.LogID names, which must hold records unless
// create is set: a read never creates a case book.
func openCaseShelfBook(ctx context.Context, p cli.Profile, signer evidencebook.Signer, identity *emit.SigningIdentity, checkpointKey ed25519.PrivateKey, artifacts cli.ArtifactStore, ephemeral, create bool) (openedBook, error) {
	var err error
	if artifacts == nil {
		if artifacts, err = bookOriginals(ctx, p); err != nil {
			return openedBook{}, err
		}
	} else if artifacts, err = durableOriginals(p, artifacts); err != nil {
		return openedBook{}, err
	}
	exists, err := hasCaseShelf(p)
	if err != nil {
		return openedBook{}, err
	}
	// publish --person may create the one case book it names; it is not
	// create, so the refusals of a signing verb still apply.
	creating := mayCreateCaseBook(ctx, p)
	if !exists && !create && !creating {
		return openedBook{}, noCaseBookError(p)
	}
	if !create {
		if _, reproduced, err := reproductionAt(); err != nil {
			return openedBook{}, err
		} else if reproduced && !ephemeral {
			return openedBook{}, cli.InputError(SourceDateEpochEnv + " is set, but this is a case shelf: only a JSONL book is reproduced")
		}
	}
	if err = os.MkdirAll(filepath.Dir(casesFile(p)), 0o700); err != nil {
		return openedBook{}, err
	}
	clock := &monotonicClock{}
	// The artifact store indexes its file when it is opened, and the core
	// opens its own before this open takes the shelf's writer lock, so it
	// may not hold what a process waited for wrote (evidencebook#1516).
	late := &lockedOriginals{ArtifactStore: artifacts}
	cfg := caseShelfConfig(p, signer, checkpointKey, late, clock)
	cfg.RecordIdentity = identity
	shelf, err := evidencebook.OpenSQLiteShelf(ctx, cfg)
	if err != nil {
		return openedBook{}, bookError(err)
	}
	fail := func(err error) (openedBook, error) { return openedBook{}, errors.Join(err, shelf.Release()) }
	if _, none := artifacts.(noOriginals); !none {
		// Under the lock, which no other writer of this shelf now holds.
		if late.ArtifactStore, err = openBookOriginals(ctx, p, false); err != nil {
			return fail(err)
		}
	}
	if !create && !creating && !strings.HasSuffix(p.LogID, casePassSuffix) {
		// The pass book opens empty (no pass yet); a case book only once
		// a pass or a publish --person created it.
		held, err := shelf.Books(ctx)
		if err != nil {
			return fail(err)
		}
		if !slices.Contains(held, p.LogID) {
			return fail(noCaseBookError(p))
		}
	}
	book, err := shelf.Open(ctx, p.LogID)
	if err != nil {
		return fail(bookError(err))
	}
	if err = clock.floorAtLastRecord(ctx, book); err != nil {
		return fail(err)
	}
	if !ephemeral {
		if err = clock.refuseIfAhead(p); err != nil {
			return fail(err)
		}
	}
	return openedBook{book: book, store: sealedStore{book: book}, caseShelf: shelf, caseClock: clock, originals: late, lastCommit: clock.floor}, nil
}

// lockedOriginals is the case shelf's artifact store, replaced once the
// shelf's writer lock is held.
type lockedOriginals struct{ cli.ArtifactStore }

// createCaseKey marks, on one open's context, the case book log id that
// open may create. It is never on caseViews, which every open in the process
// shares.
type createCaseKey struct{}

func allowCaseBookCreation(ctx context.Context, p cli.Profile) context.Context {
	return context.WithValue(ctx, createCaseKey{}, p.LogID)
}

func mayCreateCaseBook(ctx context.Context, p cli.Profile) bool {
	id, ok := ctx.Value(createCaseKey{}).(string)
	return ok && id == p.LogID
}

// noCaseBookError says that the case named holds no book.
func noCaseBookError(p cli.Profile) error {
	if strings.HasSuffix(p.LogID, casePassSuffix) {
		return cli.Hint(cli.ErrInput, "this profile has no case books yet: `book case publish --case ID --person ID` creates one, and `book backfill run --case-books` places them from a source")
	}
	return cli.Hint(cli.ErrInput, fmt.Sprintf("no case book %q on this profile's case shelf (`book case list` lists them): `book case publish --case ID --person ID` creates it (without --backfilled, which never creates a book), with the source's own id for the person; a case whose source names no person is created only by `book backfill run --case-books`", p.LogID))
}

// caseBook opens (creating on first use) the book of logID on the case
// shelf the opened book belongs to, its clock floored at its last record.
func (o openedBook) caseBook(ctx context.Context, logID string) (*evidencebook.Book, error) {
	if o.caseShelf == nil {
		return nil, fmt.Errorf("%w: not a case shelf book", evidencebook.ErrInvalid)
	}
	book, err := o.caseShelf.Open(ctx, logID)
	if err != nil {
		return nil, bookError(err)
	}
	return book, o.caseClock.floorAtLastRecord(ctx, book)
}

// scratchSigner is a throwaway signing key, for opening a store that is
// only created or read.
func scratchSigner() (evidencebook.Signer, ed25519.PrivateKey, error) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, nil, err
	}
	signer, err := evidencebook.NewEd25519Signer(key)
	return signer, key, err
}

// caseFlag is the flag a one-book verb takes to act on one case book.
const caseFlag = "case"

// addCaseFlag gives a one-book verb --case.
func addCaseFlag(c *cobra.Command) {
	if c.Flags().Lookup(caseFlag) == nil {
		c.Flags().String(caseFlag, "", "Act on this case's book on the profile's case shelf (book case list lists them) instead of the profile's own book")
	}
}

// selectedProfile is cli.Selected, viewed on the case book --case names when
// the verb has the flag and it is set.
func selectedProfile(c *cobra.Command) (cli.Profile, error) {
	p, err := cli.Selected(c)
	if err != nil {
		return p, err
	}
	return caseView(c, p)
}

// caseView is p viewed on the case book --case names, when the verb has the
// flag and it is set: for a callback the core hands its own selection.
func caseView(c *cobra.Command, p cli.Profile) (cli.Profile, error) {
	f := c.Flags().Lookup(caseFlag)
	if f == nil || f.Value.String() == "" {
		return p, nil
	}
	if !isBook(p) {
		return p, cli.InputError("--case needs a book profile")
	}
	logID, err := caseLogID(p, f.Value.String())
	if err != nil {
		return p, err
	}
	return caseProfile(p, logID), nil
}

// checkCaseBookBackfillOnly refuses, before anything is sealed, a Result over
// one case book that reads backfill-only (the viewer's BackfillOnly, the
// page's Imported line) when the book holds no record whose Capsule is marked
// backfilled (evidencebook#1519): the case set's rule (evidencebook#1227),
// under which the holder's own records may sit beside the imported ones. It
// reads no backfilled_entry: only `book migrate` writes those, into the
// profile's own book, and it takes no --case.
func checkCaseBookBackfillOnly(ctx context.Context, p cli.Profile, book *evidencebook.Book, artifacts cli.ArtifactStore, result []byte) error {
	if !onCaseShelf(p) || !presentation.BackfillOnly(result) {
		return nil
	}
	// One imported record is enough, so a record whose Capsule cannot be read
	// is reported only when none is found.
	var unread error
	for _, kind := range []string{recordTypeOwn, recordTypePublished} {
		records, err := book.Query(ctx, evidencebook.Filter{RecordType: kind})
		if err != nil {
			return err
		}
		for _, r := range records {
			capsuleID, ok := capsuleIDOf(r)
			if !ok {
				continue
			}
			raw, err := publishedCapsule(ctx, book, artifacts, r, capsuleID)
			if err != nil {
				unread = errors.Join(unread, fmt.Errorf("record %s: its Capsule: %w", r.RecordID, err))
				continue
			}
			var capsule struct {
				ProvenanceMode *struct {
					Mode string `json:"mode"`
				} `json:"provenance_mode"`
			}
			if err = json.Unmarshal(raw, &capsule); err != nil {
				unread = errors.Join(unread, fmt.Errorf("record %s: its Capsule: %w", r.RecordID, err))
				continue
			}
			if capsule.ProvenanceMode != nil && capsule.ProvenanceMode.Mode == "backfilled" {
				return nil
			}
		}
	}
	if unread != nil {
		return unread
	}
	return cli.InputError("the Result's coverage_report reads backfill-only, but this case book holds no record whose Capsule is marked backfilled, so nothing was sealed: correct the coverage_report so it does not read backfill-only, or import the case's rows first (`book backfill run --case-books`)")
}

// publishedCapsule is the Capsule record r publishes: its own, which the book
// holds sealed, or the one it names, from the artifact store.
func publishedCapsule(ctx context.Context, book *evidencebook.Book, artifacts cli.ArtifactStore, r evidencebook.Record, capsuleID string) ([]byte, error) {
	if r.Header.RecordType == recordTypeOwn {
		sealed, err := book.Sealed(ctx, r.RecordID)
		return sealed.Capsule, err
	}
	held, err := artifacts.Get(ctx, capsuleID)
	return held.Capsule, err
}

// caseEntry is one case book as `book case list` lists it.
type caseEntry struct {
	Case   string      `json:"case"`
	LogID  string      `json:"log_id"`
	Size   uint64      `json:"records"`
	Person *casePerson `json:"person"`
}

// casePerson is what the holder's own opening says about the person a case
// is about. Named is false when the case's root commits no person (its
// import records say why).
type casePerson struct {
	Named bool   `json:"named"`
	ID    string `json:"id,omitempty"`
	// Purged is a named person whose opening retention removed.
	Purged bool `json:"purged,omitempty"`
}

// listCases reads every case book of the opened case shelf: its root, and
// the holder's own opening of the person it commits. person, when set,
// keeps the cases whose opening names that person.
func listCases(ctx context.Context, o openedBook, base, person string) ([]caseEntry, error) {
	held, err := o.caseShelf.Records(ctx)
	if err != nil {
		return nil, err
	}
	out := []caseEntry{}
	seen := map[string]int{}
	for _, r := range held.Records {
		caseID, ok := caseIDOf(base, r.BookID)
		if !ok {
			continue
		}
		i, ok := seen[r.BookID]
		if !ok {
			i = len(out)
			seen[r.BookID] = i
			out = append(out, caseEntry{Case: caseID, LogID: r.BookID})
		}
		out[i].Size = r.Seq
		if r.Seq != 1 || r.Header.RecordType != evidencebook.RecordTypeSubjectRoot {
			continue
		}
		named := casePerson{}
		if _, committed := r.Header.FieldCommitments[caseCounterpartyField]; committed {
			book, err := o.caseBook(ctx, r.BookID)
			if err != nil {
				return nil, err
			}
			opening, err := book.Opening(ctx, r.RecordID, caseCounterpartyField)
			var unavailable *evidencebook.UnavailableError
			switch {
			case errors.As(err, &unavailable):
				// Retention purged the opening: the case still names a
				// person, whom this holder can no longer list it under.
				named = casePerson{Named: true, Purged: true}
			case err != nil:
				return nil, fmt.Errorf("case %s: the opening of its person: %w", caseID, err)
			default:
				named = casePerson{Named: true, ID: opening.Text}
			}
		}
		out[i].Person = &named
	}
	if person == "" {
		return out, nil
	}
	kept := []caseEntry{}
	for _, e := range out {
		if e.Person != nil && e.Person.Named && e.Person.ID == person {
			kept = append(kept, e)
		}
	}
	return kept, nil
}
