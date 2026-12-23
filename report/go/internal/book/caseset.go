package book

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	report "github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// A case set (evidencebook#1210, docs/design/1210-case-set-result.md): one
// Result over many case books. `book case set seal` bundles each case book
// every record at a checkpoint covering it and seals, in the profile's own book, one
// case_bundle record per case (its payload that bundle) and one case_set
// listing them. An evaluator's Result cites those in-book records, so its
// bundle is an ordinary bundle of the profile's book; `result build` checks
// such a Result with report.CheckCaseSet before it seals it, and `report
// build` states the set on the page.

type caseSetSealResult struct {
	Set       string             `json:"set"`
	Selection string             `json:"selection"`
	Period    *report.CasePeriod `json:"period,omitempty"`
	Payloads  string             `json:"payloads"`
	Cases     []caseSetSealed    `json:"cases"`
	Reused    bool               `json:"reused"`
	Size      caseSetSizeCheck   `json:"size"`
}

type caseSetSealed struct {
	Case    string `json:"case"`
	LogID   string `json:"log_id"`
	Entries uint64 `json:"entries"`
	Record  string `json:"record"`
	Reused  bool   `json:"reused"`
}

// caseBundleRecordMargin is what a case_bundle record's Capsule and producer
// envelope take of the 8 MiB the artifact store allows it (the envelope is at
// most 65,535 octets).
const caseBundleRecordMargin = 128 << 10

// caseBundleRecordLimit is the most one case bundle may hold.
const caseBundleRecordLimit = evidencebook.MaxReplyBytes - caseBundleRecordMargin

// caseBundleOverRecordLimit reports whether one case's bundle is too large for
// its case_bundle record; a test replaces it.
var caseBundleOverRecordLimit = func(raw []byte) bool { return len(raw) > caseBundleRecordLimit }

// caseSetSizeLimit is the bundle size every reader verifies
// (evidencebook.MaxBundleBytes); a test lowers it.
var caseSetSizeLimit = evidencebook.MaxBundleBytes

// caseSetSizeCheck is the seal's precheck of the Result bundle's size: the
// case bundles as they will sit in it, base64. The bundle verb checks the
// real size when the bundle exists.
type caseSetSizeCheck struct {
	CaseBundles int `json:"case_bundles_bytes"`
	Limit       int `json:"limit_bytes"`
}

func caseSetCommand() *cobra.Command {
	set := &cobra.Command{Use: "set", Short: "One Result over many case books: seal the set an evaluator's Result cites"}
	seal := &cobra.Command{
		Use:   "seal",
		Short: "Bundle every case book (or those whose source names one person), every record at a checkpoint covering it, and seal the case set a Result over them cites (signs; a repeat over unchanged books seals nothing new)",
		Long: "Seals, in the profile's own book, one case_bundle record per case book, whose payload is an Evidence Bundle of every record of that book (at its latest checkpoint when that covers the book, else at a new one signed now), and one case_set record listing them. " +
			"An evaluator's Result cites each case's case_bundle record (the case it judges) and the case_set; `result build` checks that every case is cited, and `report build --holder-checkpoint-key` states the set on the page. " +
			"--payloads none (the default) carries every record's Capsule and header and withholds every record's payload by digest: the judge reports and the conversation text alike; the page then says the payloads are withheld. --payloads selected carries every payload. " +
			"--cases person=<id> takes the case books whose source names that person (the id as the source gives it), from this holder's own openings; the set commits the person, never written to the book in clear text. " +
			"--from and --to (UTC dates, YYYY-MM-DD, both days included, given together) keep the case books of one period. The time that decides is the case's first source row: the earliest row time its import records carry (not when it was imported), so each case belongs to exactly one of any run of consecutive periods. A case with no timed row cannot be placed and refuses the seal. The set records the period, and a reader's check finds a case whose first source row is outside it.",
		Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) (err error) {
			p, err := cli.Selected(c)
			if err != nil {
				return err
			}
			if !isBook(p) {
				return cli.InputError("book case set seal needs a book profile")
			}
			if p.ReadOnly {
				return cli.ErrReadOnlyCLL
			}
			if err = caseBase(p); err != nil {
				return err
			}
			cases, _ := c.Flags().GetString("cases")
			payloads, _ := c.Flags().GetString("payloads")
			out, _ := c.Flags().GetString("out")
			person, err := caseSelection(cases)
			if err != nil {
				return err
			}
			from, _ := c.Flags().GetString("from")
			to, _ := c.Flags().GetString("to")
			period, err := casePeriod(from, to, c.Flags().Changed("from") || c.Flags().Changed("to"))
			if err != nil {
				return err
			}
			if payloads != report.CasePayloadsNone && payloads != report.CasePayloadsSelected {
				return cli.InputError(fmt.Sprintf("--payloads is %q or %q", report.CasePayloadsNone, report.CasePayloadsSelected))
			}
			if exists, err := hasCaseShelf(p); err != nil {
				return err
			} else if !exists {
				return noCaseBookError(caseProfile(p, passLogID(p)))
			}
			holderKey, err := holderCheckpointKey(p)
			if err != nil {
				return err
			}
			// The profile's own book takes the record; the case shelf's
			// books each take a checkpoint. The profile's store is locked
			// first, then the shelf, with one artifact store between them.
			profile, err := openBook(c.Context(), p, false)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, profile.release()) }()
			shelf, err := openBookWith(c.Context(), caseProfile(p, passLogID(p)), false, profile.originals)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, shelf.release()) }()
			// The same conduct packs every disclosure honours: a case
			// book's private conduct record never rides in a case bundle.
			conduct, err := conductPacks(p)
			if err != nil {
				return err
			}
			// The case books' records may be signed with ML-DSA, which an
			// envelope does not carry: the profile's trusted_cose_keys name it.
			producerKeys, err := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
			if err != nil {
				return err
			}
			result, err := sealCaseSet(c.Context(), profile, shelf, p.LogID, holderKey, person, period, payloads, conduct, producerKeys)
			if err != nil {
				return err
			}
			if out != "" {
				encoded, err := json.MarshalIndent(result, "", "  ")
				if err != nil {
					return err
				}
				if err = writeOutput("--out", out, append(encoded, '\n')); err != nil {
					return errors.Join(err, cli.Output(c, result))
				}
			}
			return cli.Output(c, result)
		},
	}
	seal.Flags().String("cases", report.CaseSetSelectionAll, "Which case books: all, or person=<id> (the case books whose source names that person)")
	seal.Flags().String("from", "", "With --to: keep the case books whose first source row is on or after this UTC date (YYYY-MM-DD)")
	seal.Flags().String("to", "", "With --from: keep the case books whose first source row is on or before this UTC date (YYYY-MM-DD, the whole day)")
	seal.Flags().String("payloads", report.CasePayloadsNone, "none: every record's Capsule and header, every payload withheld by digest (judge reports and conversation text alike); selected: every payload too")
	seal.Flags().String("out", "", "Also write what was sealed (the set and each case's record id) to this file, for the evaluator")
	set.AddCommand(seal)
	return set
}

// caseSelection reads --cases: "all", or "person=<id>" (the person returned).
func caseSelection(cases string) (person string, err error) {
	if cases == report.CaseSetSelectionAll {
		return "", nil
	}
	if id, ok := strings.CutPrefix(cases, "person="); ok && id != "" {
		return id, nil
	}
	return "", cli.InputError(fmt.Sprintf("--cases is %q or person=<id>; got %q", report.CaseSetSelectionAll, cases))
}

// casePeriod reads --from and --to: both or neither. given says either flag
// was passed, so an empty value (a script's unset variable) is refused
// rather than read as no period, which would seal every case.
func casePeriod(from, to string, given bool) (*report.CasePeriod, error) {
	if !given {
		return nil, nil
	}
	if from == "" || to == "" {
		return nil, cli.InputError("--from and --to are given together (UTC dates, YYYY-MM-DD, both days included)")
	}
	period := report.CasePeriod{From: from, To: to}
	if _, _, err := report.ParseCasePeriod(period); err != nil {
		return nil, cli.InputError("--from/--to: " + err.Error())
	}
	return &period, nil
}

// inPeriod keeps the entries whose case's first source row is in period. A
// case with no timed row cannot be placed, so the seal refuses rather than
// leave it out of a set that would then read as complete.
func inPeriod(ctx context.Context, shelf openedBook, entries []caseEntry, period report.CasePeriod) ([]caseEntry, error) {
	start, end, err := report.ParseCasePeriod(period)
	if err != nil {
		return nil, cli.InputError(err.Error())
	}
	kept := []caseEntry{}
	for _, e := range entries {
		book, err := shelf.caseBook(ctx, e.LogID)
		if err != nil {
			return nil, err
		}
		imports, err := book.Query(ctx, evidencebook.Filter{RecordType: recordTypeBackfillImport})
		if err != nil {
			return nil, err
		}
		var statements [][]byte
		for _, r := range imports {
			statements = append(statements, r.Header.Statement)
		}
		first, ok, err := report.CaseSourceStart(statements)
		if err != nil {
			return nil, fmt.Errorf("case %s: %w", e.Case, err)
		}
		if !ok {
			return nil, cli.InputError(fmt.Sprintf("case %s has no timed source row, so it cannot be placed in a period and a set of one period could not be shown complete: seal without --from/--to", e.Case))
		}
		if !first.Before(start) && first.Before(end) {
			kept = append(kept, e)
		}
	}
	return kept, nil
}

// holderCheckpointKey is the key id the profile's checkpoints are signed
// under, which every case book's checkpoints share.
func holderCheckpointKey(p cli.Profile) (string, error) {
	key, err := cli.PrivateKey(p.Checkpoint.Signing)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(key.Public().(ed25519.PublicKey)), nil
}

func sealCaseSet(ctx context.Context, profile, shelf openedBook, base, holderKey, person string, period *report.CasePeriod, payloads string, conduct []string, producerKeys []cosekey.Key) (caseSetSealResult, error) {
	all, err := listCases(ctx, shelf, base, "")
	if err != nil {
		return caseSetSealResult{}, err
	}
	var entries []caseEntry
	for _, e := range all {
		switch {
		case person == "":
			entries = append(entries, e)
		case e.Person != nil && e.Person.Purged:
			// Whose it is can no longer be read, so a person's set could
			// silently leave it out.
			return caseSetSealResult{}, cli.InputError(fmt.Sprintf("case %s names a person whose opening retention removed, so no set of one person's cases can be shown complete: seal --cases all", e.Case))
		case e.Person != nil && e.Person.Named && e.Person.ID == person:
			entries = append(entries, e)
		}
	}
	if period != nil && len(entries) > 0 {
		if entries, err = inPeriod(ctx, shelf, entries, *period); err != nil {
			return caseSetSealResult{}, err
		}
		if len(entries) == 0 {
			return caseSetSealResult{}, cli.InputError(fmt.Sprintf("no case book's first source row is on %s to %s (UTC): nothing was sealed", period.From, period.To))
		}
	}
	if len(entries) == 0 {
		if person != "" {
			return caseSetSealResult{}, cli.InputError("no case book's source names that person (`book case list --person` lists them)")
		}
		return caseSetSealResult{}, cli.InputError("this profile's case shelf holds no case book yet: `book case publish --case ID --person ID` creates one, and `book backfill run --case-books` places them from a source")
	}
	slices.SortFunc(entries, func(a, b caseEntry) int { return strings.Compare(a.LogID, b.LogID) })
	selection := report.CaseSetSelection{Kind: report.CaseSetSelectionAll, Period: period}
	if person != "" {
		selection.Kind = report.CaseSetSelectionPerson
	}
	result := caseSetSealResult{Selection: selection.Kind, Period: period, Payloads: payloads, Cases: []caseSetSealed{}, Size: caseSetSizeCheck{Limit: caseSetSizeLimit}}
	type prepared struct {
		statement report.CaseBundleStatement
		raw       []byte
		existing  string
	}
	var items []prepared
	held, err := heldCaseBundles(ctx, profile.book)
	if err != nil {
		return caseSetSealResult{}, err
	}
	for _, e := range entries {
		book, err := shelf.caseBook(ctx, e.LogID)
		if err != nil {
			return caseSetSealResult{}, err
		}
		statement, raw, err := bundleCaseBook(ctx, book, e, payloads, holderKey, conduct)
		if err != nil {
			return caseSetSealResult{}, fmt.Errorf("case %s: %w", e.Case, err)
		}
		// A case bundle is held whole in one case_bundle record, which the
		// artifact store bounds at 8 MiB with its Capsule and envelope; the
		// reader's larger bundle limit does not lift that, and it is checked
		// here before any case is written (evidencebook#1224).
		if caseBundleOverRecordLimit(raw) {
			return caseSetSealResult{}, cli.InputError(fmt.Sprintf("case %s: its bundle is %s, and one case_bundle record holds at most %s. Nothing was sealed: the case has too many records or too much text; carry headers only with --payloads none", e.Case, mib(len(raw)), mib(caseBundleRecordLimit)))
		}
		if _, findings := report.CheckCaseBundleWithKeys(statement, raw, holderKey, producerKeys); len(findings) > 0 {
			return caseSetSealResult{}, cli.InputError("case " + e.Case + " cannot be sealed into a set: " + strings.Join(findings, "; "))
		}
		existing, err := reusableCaseBundle(ctx, profile.book, held[caseBundleKey(statement)], statement)
		if err != nil {
			return caseSetSealResult{}, err
		}
		items = append(items, prepared{statement: statement, raw: raw, existing: existing})
		result.Size.CaseBundles += (len(raw) + 2) / 3 * 4
	}
	if result.Size.CaseBundles > result.Size.Limit {
		narrower := "seal one person's cases with --cases person=<id>"
		switch {
		case payloads == report.CasePayloadsSelected:
			narrower += ", or carry headers only with --payloads none"
		case person != "":
			narrower = "this person's cases do not fit one bundle even with headers only"
		}
		return caseSetSealResult{}, cli.InputError(fmt.Sprintf("%s (the case bundles alone, inside the Result's bundle). Nothing was sealed: %s",
			tooManyCases(len(items), result.Size.CaseBundles, result.Size.Limit), narrower))
	}
	statement := report.CaseSetStatement{RecordVersion: report.CaseSetVersion, Base: base, Selection: selection}
	var links []evidencebook.Link
	for _, item := range items {
		record := item.existing
		if record == "" {
			body, err := json.Marshal(item.statement)
			if err != nil {
				return caseSetSealResult{}, err
			}
			sealed, err := profile.book.Append(ctx, evidencebook.Entry{RecordType: report.RecordTypeCaseBundle, EpistemicType: evidencebook.ObservedEvent, Links: []evidencebook.Link{}, Statement: body, Payloads: [][]byte{item.raw}})
			if err != nil {
				return caseSetSealResult{}, bookError(err)
			}
			record = sealed.RecordID
		}
		statement.Cases = append(statement.Cases, report.CaseSetEntry{Case: item.statement.Case, LogID: item.statement.LogID, Entries: item.statement.Entries, Root: item.statement.Root, Record: record})
		links = append(links, evidencebook.Link{Type: evidencebook.Cites, Target: record})
		result.Cases = append(result.Cases, caseSetSealed{Case: item.statement.Case, LogID: item.statement.LogID, Entries: item.statement.Entries, Record: record, Reused: item.existing != ""})
	}
	body, err := json.Marshal(statement)
	if err != nil {
		return caseSetSealResult{}, err
	}
	if prior, ok, err := heldCaseSet(ctx, profile.book, body, person); err != nil {
		return caseSetSealResult{}, err
	} else if ok {
		result.Set, result.Reused = prior, true
		return result, nil
	}
	entry := evidencebook.Entry{RecordType: report.RecordTypeCaseSet, EpistemicType: evidencebook.ObservedEvent, Links: links, Statement: body}
	if person != "" {
		entry.Fields = map[string]string{report.PersonField: person}
	}
	sealed, err := profile.book.Append(ctx, entry)
	if err != nil {
		return caseSetSealResult{}, bookError(err)
	}
	result.Set = sealed.RecordID
	return result, nil
}

// bundleCaseBook bundles every record of a case book (seq 1 to a covering checkpoint),
// rooted at its subject_root, and returns its case_bundle statement and the
// bundle's bytes. The bundle records no disclosure in the case book: the
// case_bundle record in the profile's book is that record.
func bundleCaseBook(ctx context.Context, book *evidencebook.Book, e caseEntry, payloads, holderKey string, conduct []string) (report.CaseBundleStatement, []byte, error) {
	// The latest checkpoint is reused when it covers every record, so a
	// repeat over an unchanged book bundles the same tree (a new checkpoint
	// can write index records and grow the book).
	cp, err := latestCoveringCheckpoint(ctx, book, holderKey)
	if err != nil {
		return report.CaseBundleStatement{}, nil, bookError(err)
	}
	records, err := book.Query(ctx, evidencebook.Filter{})
	if err != nil {
		return report.CaseBundleStatement{}, nil, err
	}
	req := evidencebook.BundleRequest{At: &cp, DisclosureRecordedElsewhere: true, Payloads: evidencebook.PayloadsSelected, WithholdPayloads: payloads == report.CasePayloadsNone, ConductPacks: conduct}
	for _, r := range records {
		if r.Seq > cp.Entries {
			continue
		}
		if r.Seq == 1 {
			req.Root = r.RecordID
		}
		req.Include = append(req.Include, r.RecordID)
	}
	if req.Root == "" {
		return report.CaseBundleStatement{}, nil, fmt.Errorf("%w: the case book holds no root", evidencebook.ErrInvalid)
	}
	built, err := book.Bundle(ctx, req)
	if err != nil {
		return report.CaseBundleStatement{}, nil, bookError(err)
	}
	verified, err := evidencebook.VerifyBundle(built.JSON)
	if err != nil {
		return report.CaseBundleStatement{}, nil, err
	}
	return report.CaseBundleStatement{RecordVersion: report.CaseBundleVersion, Case: e.Case, LogID: e.LogID, Entries: cp.Entries, Root: cp.Root, Payloads: payloads, BundleDigest: verified.Digest}, built.JSON, nil
}

// caseBundleKey is what makes two case_bundle records the same: the tree
// and the payloads mode. A bundle of the other mode is never reused.
func caseBundleKey(st report.CaseBundleStatement) string {
	return fmt.Sprintf("%s\x00%d\x00%s\x00%s", st.LogID, st.Entries, st.Root, st.Payloads)
}

// heldCaseBundles is every case_bundle record the profile's book holds, by
// caseBundleKey.
func heldCaseBundles(ctx context.Context, book *evidencebook.Book) (map[string]string, error) {
	records, err := book.Query(ctx, evidencebook.Filter{RecordType: report.RecordTypeCaseBundle})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(records))
	for _, r := range records {
		var st report.CaseBundleStatement
		if json.Unmarshal(r.Header.Statement, &st) == nil {
			out[caseBundleKey(st)] = r.RecordID
		}
	}
	return out, nil
}

// heldCaseSet finds a case_set the book already holds with this statement
// (and, for a person's set, a person whose opening is person).
func heldCaseSet(ctx context.Context, book *evidencebook.Book, statement []byte, person string) (string, bool, error) {
	records, err := book.Query(ctx, evidencebook.Filter{RecordType: report.RecordTypeCaseSet})
	if err != nil {
		return "", false, err
	}
	want, err := canonicalJSON(statement)
	if err != nil {
		return "", false, err
	}
	for _, r := range records {
		held, err := canonicalJSON(r.Header.Statement)
		if err != nil || string(held) != string(want) {
			continue
		}
		if person == "" {
			return r.RecordID, true, nil
		}
		if opening, err := book.Opening(ctx, r.RecordID, report.PersonField); err == nil && opening.Text == person {
			return r.RecordID, true, nil
		}
	}
	return "", false, nil
}

// canonicalJSON is raw re-encoded with sorted members, so two encodings of
// one statement compare equal.
func canonicalJSON(raw []byte) ([]byte, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// refuseCaseBookCitations refuses a Result that cites a record of a case
// book directly: it is not in the profile's book, and a Result over case
// books cites each case through its case_bundle record, so the page resolves
// every citation in the one bundle. The hint names what to cite.
func refuseCaseBookCitations(ctx context.Context, p cli.Profile, book *evidencebook.Book, doc resultDocument) error {
	if onCaseShelf(p) {
		// A Result built in a case book (--case) resolves in that book; the
		// shelf is the caller's, already locked.
		return nil
	}
	if exists, err := hasCaseShelf(p); err != nil || !exists {
		return err
	}
	var missing []string
	for _, claim := range doc.claims {
		for _, digest := range append(append([]string(nil), claim.Evidence...), claim.CarrierEvidence...) {
			if _, ok, err := resolveRecord(ctx, book, digest); err == nil && !ok && !slices.Contains(missing, digest) {
				missing = append(missing, digest)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	shelf, err := openBookForReading(ctx, caseProfile(p, passLogID(p)))
	if err != nil {
		return err
	}
	held, err := shelf.caseShelf.Records(ctx)
	err = errors.Join(err, shelf.release())
	if err != nil {
		return err
	}
	bundles, err := heldCaseBundlesByLog(ctx, book)
	if err != nil {
		return err
	}
	var cited []string
	for _, r := range held.Records {
		if !slices.Contains(missing, r.RecordID) {
			continue
		}
		caseID, ok := caseIDOf(p.LogID, r.BookID)
		if !ok {
			continue
		}
		what := "case " + caseID + "'s record " + r.RecordID + ": run `book case set seal` and cite the case_bundle record it prints for the case"
		if id, ok := bundles[r.BookID]; ok {
			what = "case " + caseID + "'s record " + r.RecordID + ": cite its case_bundle record " + id + " (and the case_set that lists it)"
		}
		cited = append(cited, what)
	}
	if len(cited) == 0 {
		return nil
	}
	return cli.Hint(cli.ErrInput, "the Result cites records of case books, not of this profile's book; a Result over case books cites each case through its case_bundle record, so its one bundle carries every citation: "+strings.Join(cited, "; "))
}

// heldCaseBundlesByLog is the newest case_bundle record of each case book
// the profile's book holds.
func heldCaseBundlesByLog(ctx context.Context, book *evidencebook.Book) (map[string]string, error) {
	records, err := book.Query(ctx, evidencebook.Filter{RecordType: report.RecordTypeCaseBundle})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(records))
	for _, r := range records {
		var st report.CaseBundleStatement
		if json.Unmarshal(r.Header.Statement, &st) == nil {
			out[st.LogID] = r.RecordID
		}
	}
	return out, nil
}

// checkCaseSetResult runs report.CheckCaseSet over a Result that cites a
// case_set or case_bundle record of the profile's book, with the records
// the book holds: exactly one set, every listed case cited and carried
// with every record under the holder's key, nothing cited outside the set, and the
// coverage_report's backfill-only reading backed by the records. A Result
// citing neither passes untouched.
func checkCaseSetResult(ctx context.Context, book *evidencebook.Book, holderKey string, result []byte, links []evidencebook.Link, producerKeys []cosekey.Key) error {
	in := report.CaseSetInput{Result: result, Sets: map[string]report.CaseSetRecord{}, Bundles: map[string]report.CaseBundleRecord{}, ProducerKeys: producerKeys}
	types := map[string]string{}
	var sets []evidencebook.Record
	for _, link := range links {
		record, err := book.Get(ctx, link.Target)
		if err != nil {
			continue
		}
		types[record.RecordID] = record.Header.RecordType
		switch record.Header.RecordType {
		case report.RecordTypeCaseSet:
			sets = append(sets, record)
		case report.RecordTypeCaseBundle:
			if err := addCaseBundle(ctx, book, record, in.Bundles); err != nil {
				return err
			}
		}
	}
	if !report.CitesCaseRecords(result, types) {
		return nil
	}
	for _, set := range sets {
		in.Sets[set.RecordID] = report.CaseSetRecord{Statement: set.Header.Statement, FieldCommitments: set.Header.FieldCommitments}
		for _, target := range set.Header.LinksTo(evidencebook.Cites) {
			if _, done := in.Bundles[target]; done {
				continue
			}
			if record, err := book.Get(ctx, target); err == nil && record.Header.RecordType == report.RecordTypeCaseBundle {
				if err := addCaseBundle(ctx, book, record, in.Bundles); err != nil {
					return err
				}
			}
		}
	}
	coverage, err := report.CheckCaseSet(in, holderKey)
	if err != nil {
		return cli.Hint(cli.ErrInput, "the Result over case books cannot be checked: "+err.Error())
	}
	if len(coverage.Findings) > 0 {
		return cli.Hint(cli.ErrInput, "the Result over case books does not cover its case set, so nothing was sealed: "+strings.Join(coverage.Findings, "; "))
	}
	return nil
}

// addCaseBundle adds a case_bundle record and its bundle bytes.
func addCaseBundle(ctx context.Context, book *evidencebook.Book, record evidencebook.Record, into map[string]report.CaseBundleRecord) error {
	entry := report.CaseBundleRecord{RecordID: record.RecordID, Statement: record.Header.Statement}
	if len(record.Header.PayloadCommitments) == 1 {
		payload, err := book.ResolvePayload(ctx, record.RecordID, record.Header.PayloadCommitments[0])
		if err != nil {
			return fmt.Errorf("case_bundle %s: its bundle: %w", record.RecordID, err)
		}
		entry.Payload = payload
	}
	into[record.RecordID] = entry
	return nil
}

// citesCaseSet reports whether the record is a Result citing a case_set,
// whether every case_bundle that set lists carries headers only, and how many
// cases it lists.
func citesCaseSet(ctx context.Context, book *evidencebook.Book, root string) (cites, headersOnly bool, cases int) {
	record, err := book.Get(ctx, root)
	if err != nil || record.Header.RecordType != resultRecordType {
		return false, false, 0
	}
	for _, target := range record.Header.LinksTo(evidencebook.Cites) {
		set, err := book.Get(ctx, target)
		if err != nil || set.Header.RecordType != report.RecordTypeCaseSet {
			continue
		}
		headersOnly = true
		cases = len(set.Header.LinksTo(evidencebook.Cites))
		for _, id := range set.Header.LinksTo(evidencebook.Cites) {
			var st report.CaseBundleStatement
			if cb, err := book.Get(ctx, id); err != nil || json.Unmarshal(cb.Header.Statement, &st) != nil || st.Payloads != report.CasePayloadsNone {
				headersOnly = false
			}
		}
		return true, headersOnly, cases
	}
	return false, false, 0
}

// casesThatFit estimates how many cases of the average size seen fit under
// limit: total cases took size octets. It is an estimate, never less than 0:
// the cases left may be larger or smaller than the average and the Result's
// own records add a fixed share.
func casesThatFit(total, size, limit int) int {
	if total <= 0 || size <= 0 {
		return 0
	}
	return int(int64(limit) * int64(total) / int64(size))
}

// tooManyCases is the sentence an over-limit refusal opens with when a set of
// cases makes the bundle too large: how many there are, how large each is on
// average, and about how many fit the limit (evidencebook#1224).
func tooManyCases(total, size, limit int) string {
	return fmt.Sprintf("too many cases: %d cases take %s (about %s each), and a reader verifies at most %s; at that size about %d cases fit",
		total, mib(size), mib(size/max(total, 1)), mib(limit), casesThatFit(total, size, limit))
}

// caseSetView is report build's View.CaseSet for a bundle whose Result
// cites a case set (nil otherwise): the holder's key is required, and a
// diagnostic page, a permalink and a witness directory do not apply.
func caseSetView(bundle []byte, holderKey, witnessDirectory string, diagnostic, permalink bool) (*report.CaseSet, error) {
	verified, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		// report.Build refuses it with the page gate's own reason.
		return nil, nil
	}
	types := map[string]string{}
	var result []byte
	for _, r := range verified.Records {
		if r.Header == nil || !r.HeaderVerified {
			continue
		}
		types[r.RecordID] = r.Header.RecordType
		if r.Header.RecordType == resultRecordType {
			result = r.Header.Statement
		}
	}
	if result == nil || !report.CitesCaseRecords(result, types) {
		return nil, nil
	}
	switch {
	case diagnostic:
		return nil, cli.InputError("--diagnostic does not apply to a report over case books whose bundle verifies")
	case permalink:
		return nil, cli.InputError("--permalink cannot be used with a report over case books: a permalink carries the bundle alone, so the page could not show that the cases were checked")
	case witnessDirectory != "":
		return nil, cli.InputError("--witness-directory applies to a report over a holder's windows, not over case books")
	case holderKey == "":
		return nil, cli.InputError("this is a report over case books: --holder-checkpoint-key is required, the holder's key obtained independently of the bundle")
	}
	// A key copied from a profile may be in upper case; it names the same key
	// (evidencebook#1278).
	return &report.CaseSet{HolderCheckpointKey: strings.ToLower(holderKey)}, nil
}

// latestCoveringCheckpoint is the book's latest checkpoint when it covers
// every record under the holder's current key, else a new one.
func latestCoveringCheckpoint(ctx context.Context, book *evidencebook.Book, holderKey string) (evidencebook.Checkpoint, error) {
	checkpoints, err := book.Checkpoints(ctx)
	if err != nil {
		return evidencebook.Checkpoint{}, err
	}
	if n := len(checkpoints); n > 0 && checkpoints[n-1].Entries == book.Size() && checkpoints[n-1].KeyID == holderKey {
		return checkpoints[n-1], nil
	}
	return book.Checkpoint(ctx)
}

// caseSetCoverageResult is what `report coverage` prints of a case set.
// Period is the set's UTC period beside its selection, as `case set seal`
// prints it, and absent for a set sealed without one (evidencebook#1268).
type caseSetCoverageResult struct {
	Covered      bool               `json:"covered"`
	Selection    string             `json:"selection"`
	Period       *report.CasePeriod `json:"period,omitempty"`
	Cases        []string           `json:"cases"`
	BackfillOnly bool               `json:"backfill_only"`
	TextWithheld bool               `json:"text_withheld"`
	// NotCarried is how many of Cases the holder left out by commitment
	// (their books are fetched by Evidence Request); covered does not mean
	// those books were read.
	NotCarried int      `json:"not_carried"`
	Findings   []string `json:"findings"`
	Limits     []string `json:"limits,omitempty"`
}

func caseSetCoverageOutput(c *cobra.Command, bundle []byte, holderKey string, producerKeys []cosekey.Key) error {
	coverage, err := report.VerifyCaseSet(bundle, report.CaseSetOptions{CheckpointKey: strings.ToLower(holderKey), ProducerKeys: producerKeys})
	if err != nil {
		return cli.Hint(cli.ErrInput, "the report over case books cannot be checked: "+err.Error())
	}
	printed := caseSetCoverageResult{Covered: len(coverage.Findings) == 0, Selection: coverage.Selection, Period: coverage.Period, Cases: []string{}, BackfillOnly: coverage.BackfillOnly, TextWithheld: coverage.TextWithheld, NotCarried: coverage.NotCarried, Findings: coverage.Findings}
	for _, line := range coverage.Cases {
		printed.Cases = append(printed.Cases, line.Line)
	}
	if !printed.Covered {
		return errors.Join(cli.InputError("the report does not cover its case set: "+strings.Join(coverage.Findings, "; ")), cli.Output(c, printed))
	}
	printed.Limits = []string{coverage.Limit}
	if extra := coverage.NotCarriedLimit(); extra != "" {
		printed.Limits = append(printed.Limits, extra)
	}
	return cli.Output(c, printed)
}

// reusableCaseBundle is id when that case_bundle record still carries its
// bundle, the one statement names: retention may have withheld or deleted
// it, and a set must never list a case its reader cannot open. "" seals a
// new one.
func reusableCaseBundle(ctx context.Context, book *evidencebook.Book, id string, statement report.CaseBundleStatement) (string, error) {
	if id == "" {
		return "", nil
	}
	record, err := book.Get(ctx, id)
	if err != nil || len(record.Header.PayloadCommitments) != 1 {
		return "", nil
	}
	held, err := book.ResolvePayload(ctx, id, record.Header.PayloadCommitments[0])
	if err != nil {
		return "", nil
	}
	if verified, err := evidencebook.VerifyBundle(held); err != nil || verified.Digest != statement.BundleDigest {
		return "", nil
	}
	return id, nil
}

// mib is a byte count in MiB, for a person reading a refusal.
func mib(n int) string { return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20)) }
