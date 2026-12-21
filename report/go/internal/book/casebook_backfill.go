package book

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// `backfill run --case-books` (evidencebook#1209, docs/design/1209-case-books.md
// §3): each source case is its own book on the case shelf, with its own
// import record (its rows' Tier A, its window and the gaps declared for its
// sources) and its own Tier B Capsules. The pass's source-wide import record,
// whose Tier A holds every row of every case, goes to the shelf's pass book:
// it carries the watermark across cases, so a late row or a horizon gap is
// seen whichever case it belongs to. Every record is plain backfill-import/v0.
//
// Order, all under the case shelf's one writer lock: for each case its root
// (the first time), its Tier B Capsules and its import record; the pass
// record last. The watermark moves only with the pass record, so a pass
// interrupted before it is read again in full by the next: rows a case book
// already pins are re-read there, not digested twice, and a case with
// nothing new keeps its earlier import record.

// caseImport is one case's part of a case-books pass.
type caseImport struct {
	Case  string `json:"case"`
	LogID string `json:"log_id"`
	// ImportRecordID is the case's import record for this pass, or its
	// latest one when the pass found nothing new for it (Written false).
	ImportRecordID string `json:"import_record_id"`
	Written        bool   `json:"written"`
	Summary        string `json:"summary"`
	// Person says whether the source names the person the case is about;
	// the id itself is committed on the case's root, never printed here.
	PersonNamed bool `json:"person_named"`
	// ThisPass is what this pass found for the case when it wrote no
	// record (Written false): the embedded record is then the earlier one
	// ImportRecordID names, batch and all.
	ThisPass *caseFindings `json:"this_pass,omitempty"`
	backfillImport
}

// caseFindings is what a pass found for a case it wrote no record for.
type caseFindings struct {
	Gaps      []backfillGap     `json:"gaps"`
	Refused   []backfillRefused `json:"refused"`
	Anomalies []backfillAnomaly `json:"anomalies"`
}

type caseBackfillResult struct {
	Summary        string       `json:"summary"`
	ImportRecordID string       `json:"import_record_id"`
	PassLogID      string       `json:"pass_log_id"`
	Cases          []caseImport `json:"cases"`
	backfillImport
}

// partial reports whether the pass, or any case's part, declares a gap, a
// refused row or an anomaly.
func (r caseBackfillResult) partial() bool {
	if len(r.Gaps) > 0 || len(r.Refused) > 0 || len(r.Anomalies) > 0 {
		return true
	}
	for _, c := range r.Cases {
		found := caseFindings{Gaps: c.Gaps, Refused: c.Refused, Anomalies: c.Anomalies}
		if c.ThisPass != nil {
			found = *c.ThisPass
		}
		if len(found.Gaps) > 0 || len(found.Refused) > 0 || len(found.Anomalies) > 0 {
			return true
		}
	}
	return false
}

// ensureCaseShelf creates the profile's case shelf file when it has none. It
// writes no record and needs no signing key.
func ensureCaseShelf(ctx context.Context, p cli.Profile) error {
	if exists, err := hasCaseShelf(p); err != nil || exists {
		return err
	}
	signer, key, err := scratchSigner()
	if err != nil {
		return err
	}
	opened, err := openCaseShelfBook(ctx, caseProfile(p, passLogID(p)), signer, nil, key, noOriginals{profile: p.Name}, true, true)
	if err != nil {
		return err
	}
	return opened.release()
}

func runCaseBackfillCommand(c *cobra.Command, src backfillSource, opt backfillOptions) (err error) {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	if p.Type != "jsonl" || !isBook(p) {
		return cli.InputError("backfill --case-books needs a book profile: its case books live on the profile's case shelf")
	}
	if p.ReadOnly {
		// Before the case shelf is created: a refused profile gains nothing.
		return cli.ErrReadOnlyCLL
	}
	if err = caseBase(p); err != nil {
		return err
	}
	for _, caseID := range src.caseOrder {
		if _, err = caseLogID(p, caseID); err != nil {
			return err
		}
	}
	// Before the case shelf is created, as for a read-only profile: a store
	// that cannot take the pass gains nothing (evidencebook#1276).
	if err = requireArtifactStore(p); err != nil {
		return err
	}
	if err = ensureCaseShelf(c.Context(), p); err != nil {
		return err
	}
	t, err := openBackfillTargetFor(c, caseProfile(p, passLogID(p)), cli.UsePublication)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, t.Close()) }()
	result, err := runCaseBackfill(c.Context(), t, p, src, opt)
	if err != nil {
		return err
	}
	if err = cli.Output(c, result); err != nil {
		return err
	}
	if result.partial() {
		// Exit 3: every record is committed, and one declares a gap, a
		// refused row or an anomaly.
		return cli.ErrPartial
	}
	return nil
}

// caseOwners is, for every row a case book's import record digested, the
// case it belongs to, read from the case books' own import records.
func caseOwners(ctx context.Context, shelf *evidencebook.Shelf, base string) (map[string]string, error) {
	held, err := shelf.Records(ctx)
	if err != nil {
		return nil, err
	}
	// A record stored but not yet in its book's log (a crash between the
	// two) is not listed: opening its book recovers it first, so an import
	// record a crash left pending still claims its rows.
	recovered := false
	for bookID, n := range held.Pending {
		if n == 0 {
			continue
		}
		if _, err = shelf.Open(ctx, bookID); err != nil {
			return nil, bookError(err)
		}
		recovered = true
	}
	if recovered {
		if held, err = shelf.Records(ctx); err != nil {
			return nil, err
		}
	}
	owners := map[string]string{}
	for _, r := range held.Records {
		caseID, ok := caseIDOf(base, r.BookID)
		if !ok || r.Header.RecordType != recordTypeBackfillImport {
			continue
		}
		var st backfillImport
		if err = json.Unmarshal(r.Header.Statement, &st); err != nil {
			return nil, fmt.Errorf("backfill import record %s: %w", r.RecordID, err)
		}
		for _, e := range st.TierA {
			owners[backfillKey(e.Source, e.ID)] = caseID
		}
	}
	return owners, nil
}

// runCaseBackfill commits one case-books pass. t is open on the pass book;
// base is the profile itself.
func runCaseBackfill(ctx context.Context, t *cli.Target, base cli.Profile, src backfillSource, opt backfillOptions) (caseBackfillResult, error) {
	opened := bookOf(t).opened
	importedAt := opt.now.UTC().Truncate(time.Second)
	owners, err := caseOwners(ctx, opened.caseShelf, base.LogID)
	if err != nil {
		return caseBackfillResult{}, err
	}
	// A row belongs to the first case that digested it, for good; within
	// this file, to the first case a line places it in.
	var kept []backfillSourceRecord
	var moved []backfillRefused
	inFile := map[string]string{}
	for _, r := range src.rows {
		key := backfillKey(r.Source, r.ID)
		reason := ""
		if owner, ok := owners[key]; ok && owner != r.Case {
			reason = fmt.Sprintf("this row belongs to case %s, whose book digested it first; it is not placed in case %s", owner, r.Case)
		} else if first, ok := inFile[key]; ok && first != r.Case {
			reason = fmt.Sprintf("this file places the same row in case %s first; it is not placed in case %s too", first, r.Case)
		}
		if reason != "" {
			digest, err := r.sourceDigest()
			if err != nil {
				return caseBackfillResult{}, err
			}
			moved = append(moved, backfillRefused{Source: r.Source, ID: r.ID, Digest: digest, Reason: reason})
			continue
		}
		inFile[key] = r.Case
		kept = append(kept, r)
	}

	passImports, err := backfillImports(ctx, opened.book)
	if err != nil {
		return caseBackfillResult{}, err
	}
	pass, _, err := planBackfill(loadBackfillState(passImports), len(passImports), kept, src.gaps, src.horizons, opt, importedAt)
	if err != nil {
		return caseBackfillResult{}, err
	}
	pass.Refused = append(pass.Refused, moved...)

	// Every case is planned, and its stated time and its book checked, before
	// any case is written: one refused case writes nothing of the pass.
	var plans []*casePlan
	for _, caseID := range src.caseOrder {
		plan, err := planCase(ctx, t, base, src, caseID, kept, opt, importedAt)
		if err != nil {
			return caseBackfillResult{}, fmt.Errorf("case %s: %w", caseID, err)
		}
		plans = append(plans, plan)
	}
	result := caseBackfillResult{PassLogID: passLogID(base), Cases: []caseImport{}}
	for _, plan := range plans {
		part, err := plan.commit(ctx, t, opt, importedAt)
		if err != nil {
			return caseBackfillResult{}, fmt.Errorf("case %s: %w", plan.caseID, err)
		}
		if part.LogID == "" {
			// No row of the case was taken: it has no book yet.
			pass.Notes = append(pass.Notes, fmt.Sprintf("case %s: no row taken, so its book is not created", plan.caseID))
		} else {
			pass.Notes = append(pass.Notes, fmt.Sprintf("case %s: book %s, import record %s", plan.caseID, part.LogID, part.ImportRecordID))
		}
		result.Cases = append(result.Cases, part)
	}
	committed, err := appendBackfillImport(ctx, opened.book, pass, time.Time{})
	if err != nil {
		return caseBackfillResult{}, err
	}
	result.ImportRecordID, result.backfillImport = committed.ImportRecordID, committed.backfillImport
	written := 0
	for _, c := range result.Cases {
		if c.Written {
			written++
		}
	}
	result.Summary = fmt.Sprintf("%d cases, %d with a new import record in their own book. Pass: %s", len(result.Cases), written, passSummary(committed.backfillImport))
	return result, nil
}

// casePlan is one case's pass, read from its book and not yet written.
type casePlan struct {
	caseID     string
	logID      string
	book       *evidencebook.Book
	declared   backfillSourceRecord
	imports    []backfillImport
	st         backfillImport
	candidates []backfillCandidate
	// placedAt is the time the pass's records for the case are committed at;
	// zero commits them at the book's clock.
	placedAt time.Time
	// placing is --place-at-stated-time; without it nothing is placed and no
	// placement rule applies.
	placing bool
}

// planCase reads case caseID's book and plans its pass, writing nothing. The
// stated time of a placed case is the latest `at` of the rows the pass takes
// for it (never a row it refuses), and the book must accept it.
func planCase(ctx context.Context, t *cli.Target, base cli.Profile, src backfillSource, caseID string, rows []backfillSourceRecord, opt backfillOptions, importedAt time.Time) (*casePlan, error) {
	opened := bookOf(t).opened
	logID, err := caseLogID(base, caseID)
	if err != nil {
		return nil, err
	}
	book, err := opened.caseBook(ctx, logID)
	if err != nil {
		return nil, err
	}
	declared := src.cases[caseID]
	if book.Size() > 0 {
		if err = checkCaseRoot(ctx, book, caseID, declared); err != nil {
			return nil, err
		}
	}
	var caseRows []backfillSourceRecord
	sources := map[string]bool{}
	for _, r := range rows {
		if r.Case == caseID {
			caseRows = append(caseRows, r)
			sources[r.Source] = true
		}
	}
	var gaps []backfillSourceRecord
	for _, g := range src.gaps {
		if sources[g.Source] {
			gaps = append(gaps, g)
		}
	}
	imports, err := backfillImports(ctx, book)
	if err != nil {
		return nil, err
	}
	st, candidates, err := planBackfill(loadBackfillState(imports), len(imports), caseRows, gaps, nil, opt, importedAt)
	if err != nil {
		return nil, err
	}
	if declared.Person != "" {
		st.Notes = append(st.Notes, "the source names the person this case is about: the case book's first record commits the id (field "+caseCounterpartyField+"), whose opening only the holder keeps")
	} else {
		st.Notes = append(st.Notes, "the source names no person for this case: "+declared.NoPerson)
	}
	plan := &casePlan{caseID: caseID, logID: logID, book: book, declared: declared, imports: imports, st: st, candidates: candidates, placing: opt.placeAtStated}
	if !opt.placeAtStated {
		return plan, nil // as before #1325: everything at the book's clock, unmarked
	}
	if plan.placedAt, err = casePlacement(ctx, book, caseID, st.SourceTimeSpan, importedAt); err != nil {
		return nil, err
	}
	if book.Size() > 0 && plan.placedAt.IsZero() {
		// No row to place and no placed tail to follow: a pass that would still
		// write (a retrospective promotion, a gap, a refusal) would write live
		// into a placed book, which its day's Close then misses.
		if _, placed, err := rootPlacement(ctx, book); err != nil {
			return nil, err
		} else if placed && (len(st.Refused) > 0 || len(st.Anomalies) > 0 || len(st.Gaps) > 0) {
			_, err := refuseLiveInPlaced(caseID)(ctx, book)
			return nil, err
		}
	}
	return plan, nil
}

// commit writes the planned pass for the case: its root (the first time), its
// Tier B Capsules and its import record.
func (p *casePlan) commit(ctx context.Context, t *cli.Target, opt backfillOptions, importedAt time.Time) (caseImport, error) {
	book, st, imports := p.book, p.st, p.imports
	if book.Size() == 0 && st.SourceTimeSpan == nil && len(st.Retained) == 0 && len(p.candidates) == 0 {
		// No row of this case was taken: a book begun now would begin live
		// and could never take a placed record. It is created by the first
		// pass that brings a row.
		return caseImport{Case: p.caseID, PersonNamed: p.declared.Person != "", Summary: "no row of this case was taken: its book is created by the first pass that brings one, so it can be placed at its stated time"}, nil
	}
	if err := placeCase(ctx, book, p.caseID, p.declared, p.placedAt); err != nil {
		return caseImport{}, err
	}
	// A pass that still writes into a placed book whose last record is
	// committed at the book's clock (casePlacement gives the zero time) is
	// refused: it would be a live record its day's Close misses.
	at, place := p.placedAt, placer(nil)
	if !at.IsZero() {
		place = placeAt(at)
	} else if _, placed, err := rootPlacement(ctx, book); err != nil {
		return caseImport{}, err
	} else if placed && p.placing {
		place = refuseLiveInPlaced(p.caseID)
	}
	if err := retainBackfill(ctx, t, book, p.candidates, &st, opt, importedAt, listedRetained(imports), place); err != nil {
		return caseImport{}, err
	}
	part := caseImport{Case: p.caseID, LogID: p.logID, PersonNamed: p.declared.Person != ""}
	if len(imports) > 0 && len(st.TierA) == 0 && len(st.Retained) == 0 && len(st.Refused) == 0 && len(st.Anomalies) == 0 && len(st.Gaps) == 0 {
		// Nothing new for this case (a pass read again after an
		// interruption, or one that found no row of it): its latest import
		// record stands, and is what the result carries (its batch is the
		// one a conversation Capsule names). What this pass found is
		// ThisPass, which alone decides the exit status.
		records, err := book.Query(ctx, evidencebook.Filter{RecordType: recordTypeBackfillImport})
		if err != nil {
			return caseImport{}, err
		}
		part.ImportRecordID, part.backfillImport = records[len(records)-1].RecordID, imports[len(imports)-1]
		part.ThisPass = &caseFindings{Gaps: st.Gaps, Refused: st.Refused, Anomalies: st.Anomalies}
		part.Summary = "nothing new for this case: its latest import record stands"
		return part, nil
	}
	if !at.IsZero() {
		st.TimePlacement = &backfillPlacement{Mode: "backfilled", TimeRung: "self_attested", StatedAt: at.Format(time.RFC3339Nano),
			Note: "this case's records are committed at the case's stated time, the latest `at` of the source rows the case's pass took (a later pass without a row of its own follows the book's last placed time), which is the host's own claim: committed_at in each is that time, and each record's header member `placement` carries the time the book really committed it"}
	}
	committed, err := appendBackfillImport(ctx, book, st, at)
	if err != nil {
		return caseImport{}, err
	}
	part.ImportRecordID, part.Written, part.Summary, part.backfillImport = committed.ImportRecordID, true, committed.Summary, committed.backfillImport
	return part, nil
}

// placeCase seals a new case book's root (placed at placedAt when set) and
// leaves an existing one alone.
func placeCase(ctx context.Context, book *evidencebook.Book, caseID string, declared backfillSourceRecord, placedAt time.Time) error {
	if book.Size() > 0 {
		return nil // checked by planCase (checkCaseRoot)
	}
	entry := evidencebook.Entry{PlacedAt: placedAt}
	if declared.Person != "" {
		entry.Fields = map[string]string{caseCounterpartyField: declared.Person}
	}
	_, err := book.SealSubjectRoot(ctx, evidencebook.SubjectRootStatement{SubjectKind: caseSubjectKind, SubjectID: caseID, Membership: evidencebook.MembershipLog}, entry)
	return bookError(err)
}

// checkCaseRoot checks an existing case book against the case line: the same
// case, and the same person, or none.
func checkCaseRoot(ctx context.Context, book *evidencebook.Book, caseID string, declared backfillSourceRecord) error {
	first, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	if err != nil {
		return err
	}
	var root evidencebook.SubjectRootStatement
	if len(first) != 1 || first[0].Header.RecordType != evidencebook.RecordTypeSubjectRoot || json.Unmarshal(first[0].Header.Statement, &root) != nil ||
		root.SubjectKind != caseSubjectKind || root.SubjectID != caseID {
		return cli.InputError(fmt.Sprintf("the case book of %s does not begin with its root", caseID))
	}
	_, committed := first[0].Header.FieldCommitments[caseCounterpartyField]
	switch {
	case declared.Person == "" && committed:
		return cli.InputError("the source now names no person for this case, but its book commits one: a case's person is fixed once written")
	case declared.Person != "" && !committed:
		return cli.InputError("the source now names a person for this case, but its book was placed naming none: a case's person is fixed once written")
	case declared.Person != "":
		opening, err := book.Opening(ctx, first[0].RecordID, caseCounterpartyField)
		var unavailable *evidencebook.UnavailableError
		if errors.As(err, &unavailable) {
			return cli.InputError("this case's person was purged from the holder's store, so the source's person cannot be checked against it: the case takes no further rows")
		}
		if err != nil {
			return err
		}
		if opening.Text != declared.Person {
			return cli.InputError("the source names another person for this case than its book commits: a case's person is fixed once written")
		}
	}
	return nil
}
