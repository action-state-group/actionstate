package book

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// The record types `book record append` seals. record_type is open
// vocabulary (agent-action-capsule treats it as a free string); these names
// are the ones capsule-viewer's report views read (docs/design/report-views.md
// sections 1 and 5, and the calendar's adjudication lane) and report/charts.go
// reads (runRecordType). They are not the `case_bundle` and `case_set` rows of
// `book case set seal`. An `adjudication` row is not AAC's adjudication/v1
// record (judge-record-family-v1 section 6): its epistemic_type is
// producer_claim, and it indexes a human-rating/v1 capsule (section 5).
const (
	recordTypeDailyRun     = "daily_run"
	recordTypeCaseRow      = "case"
	recordTypeAdjudication = "adjudication"
)

// reportRowTypes are the record types `book record append` writes, which
// `result build --plan` cites from a Result when its dataset selects them.
// The set is closed (evidencebook#1217, widened to adjudication by
// evidencebook#1283): each type is a public surface.
var reportRowTypes = []string{recordTypeDailyRun, recordTypeCaseRow, recordTypeAdjudication}

// humanRatingVersion is the record_version of the rating an adjudication row
// indexes (agent-action-capsule spec/judge-record-family-v1.md section 5).
const humanRatingVersion = "human-rating/v1"

// countedLabels are the labels and verdicts an agreement compares.
var countedLabels = []string{"met", "not_met"}

// The agreement values: the calendar's adjudication lane counts concur as
// good and differs as bad (evidencebook-skills scripts/chart_views.py).
const (
	agreementConcur  = "concur"
	agreementDiffers = "differs"
)

// capsuleIDPattern is the form of a Capsule id: a SHA-256, 64 lowercase hex.
var capsuleIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// dailyRunStatement is a daily_run record's statement: what the day's run
// judged (chart-spec.md reads it as statement.judgment), when it states one.
// Pack names the pack a run belongs to: a dataset plan's filter selects on
// statement.pack, and runs of two packs on one day stay two records.
type dailyRunStatement struct {
	Judgment string `json:"judgment,omitempty"`
	Pack     string `json:"pack,omitempty"`
}

// caseRowStatement is a case row's statement: the verdict (statement.verdict)
// and, when the row is about one requirement, the requirement
// (statement.requirement). Case names the conversation or session the row
// is about, so two cases with one verdict on one day stay two records; Pack
// is as in dailyRunStatement.
type caseRowStatement struct {
	Verdict     string `json:"verdict"`
	Requirement string `json:"requirement,omitempty"`
	Case        string `json:"case,omitempty"`
	Pack        string `json:"pack,omitempty"`
}

// adjudicationStatement is an adjudication row's statement: a calendar index
// of one human re-grade. ReportDigest is the judged report the rating rates
// (its case.digest), RatingCapsuleID the human-rating/v1 capsule, and
// Agreement whether the rating's label equals the report's verdict (concur)
// or not (differs), which the append works out from the two capsules and the
// caller never states. Pack is required: a pack-filtered dataset plan refuses
// a row in its window that has no statement.pack. No rater, label or verdict
// member is carried; the agreement discloses whether the label equals the
// verdict, so a bundle that discloses the row discloses that one bit with the day, the
// pack, the two digests and the agreement.
type adjudicationStatement struct {
	ReportDigest    string `json:"report_digest"`
	RatingCapsuleID string `json:"rating_capsule_id"`
	Agreement       string `json:"agreement"`
	Pack            string `json:"pack"`
}

type recordAppendResult struct {
	RecordType      string `json:"record_type"`
	EventTimeClaim  string `json:"event_time_claim"`
	RecordID        string `json:"record_id"`
	Seq             uint64 `json:"seq"`
	Book            string `json:"book_id"`
	AlreadyRecorded bool   `json:"already_recorded,omitempty"`
}

// requiredPack reads --pack of a daily-run or case append.
func requiredPack(c *cobra.Command) (string, error) {
	pack, _ := c.Flags().GetString("pack")
	return requirePack(pack)
}

// requirePack refuses a missing or blank pack: a row without statement.pack
// makes every pack-filtered plan over its day refuse (evidencebook#1284). The
// pack is sealed as given, not trimmed, so a repeat of a row sealed before
// this check still finds it.
func requirePack(pack string) (string, error) {
	if strings.TrimSpace(pack) == "" {
		return "", cli.InputError("--pack is required: the pack the row belongs to; a pack-filtered dataset plan refuses a row without statement.pack")
	}
	return pack, nil
}

// newDailyRunRow is the one place a daily-run row is checked and stated, for
// the flag verb and the batch alike.
func newDailyRunRow(judgment, pack string) (rowSpec, error) {
	pack, err := requirePack(pack)
	if err != nil {
		return rowSpec{}, err
	}
	return rowSpec{recordType: recordTypeDailyRun, stated: dailyRunStatement{Judgment: judgment, Pack: pack}}, nil
}

// newCaseRow is newDailyRunRow's counterpart for a case row.
func newCaseRow(verdict, requirement, caseID, pack string) (rowSpec, error) {
	if strings.TrimSpace(verdict) == "" {
		return rowSpec{}, cli.InputError("--verdict is required: the case's verdict, such as met, not_met, out_of_scope or not_yet_in_force")
	}
	pack, err := requirePack(pack)
	if err != nil {
		return rowSpec{}, err
	}
	return rowSpec{recordType: recordTypeCaseRow, stated: caseRowStatement{Verdict: verdict, Requirement: requirement, Case: caseID, Pack: pack}}, nil
}

// newAdjudicationRow is newDailyRunRow's counterpart for an adjudication row.
// A repeat is found by what the flags state: the agreement follows from the
// two capsules, which a repeat names again, so the held row is returned
// without reading them (they may be in an earlier window by then).
func newAdjudicationRow(report, rating, pack string) (rowSpec, error) {
	for _, flag := range []struct{ name, value, what string }{{"report-digest", report, "the judged report's capsule id"}, {"rating-capsule-id", rating, "the human-rating/v1 capsule's id"}} {
		if strings.TrimSpace(flag.value) == "" {
			return rowSpec{}, cli.InputError("--" + flag.name + " is required: " + flag.what + ", 64 lowercase hex characters")
		}
		if !capsuleIDPattern.MatchString(flag.value) {
			return rowSpec{}, cli.InputError(fmt.Sprintf("--%s %q is not %s: 64 lowercase hex characters", flag.name, flag.value, flag.what))
		}
	}
	if strings.TrimSpace(pack) == "" {
		return rowSpec{}, cli.InputError("--pack is required: the pack the re-grade belongs to; a pack-filtered dataset plan refuses a row without statement.pack")
	}
	stated := map[string]string{"report_digest": report, "rating_capsule_id": rating, "pack": pack}
	return rowSpec{recordType: recordTypeAdjudication, stated: stated, derived: "agreement", build: func(ctx context.Context, p cli.Profile, opened openedBook, at time.Time) (interface{}, error) {
		agreement, err := regradeAgreement(ctx, p, opened, report, rating, at)
		if err != nil {
			return nil, err
		}
		return adjudicationStatement{ReportDigest: report, RatingCapsuleID: rating, Agreement: agreement, Pack: pack}, nil
	}}, nil
}

// recordCommands is `book record`: the producers of the rows a report's
// calendar and by-period views read. The set of record types is closed on
// purpose: an append of any record type would be a new public surface.
func recordCommands() *cobra.Command {
	group := &cobra.Command{Use: "record", Short: "Put the rows a report's calendar reads in this book: a daily run, a case row with its verdict, a blind re-grade", Long: "`book record append daily-run`, `book record append case` and `book record append adjudication` seal one record each, dated by --at (event_time_claim, the day the row is about; committed_at stays the time it was written), signed as a producer claim. The same row repeated adds nothing. `book result build --plan` over such a book gives the dataset a report's calendar reads, from the rows of the book's current window."}
	appendCmd := &cobra.Command{Use: "append", Short: "Append one daily-run, case or adjudication row, or many with `rows`", Long: "`daily-run`, `case` and `adjudication` append one row each. To append many rows in one call, `rows` takes the same rows, with the same flags per row, as JSON Lines: `book record append rows --help`."}

	daily := &cobra.Command{Use: "daily-run", Short: "Append a daily_run row: the time --at a run happened, with the --judgment it states, if any (signs; a repeat adds nothing)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		judgment, _ := c.Flags().GetString("judgment")
		pack, _ := c.Flags().GetString("pack")
		spec, err := newDailyRunRow(judgment, pack)
		if err != nil {
			return err
		}
		return appendRow(c, spec)
	}}
	daily.Flags().String("at", "", "When the run happened, RFC 3339 (required; not later than now); the report puts the row on this UTC day")
	daily.Flags().String("judgment", "", "What the run judged, sealed as statement.judgment; none states none")
	daily.Flags().String("pack", "", "The pack the run belongs to (required), sealed as statement.pack; a plan's filter selects on it and runs of two packs on one day stay two records")

	caseRow := &cobra.Command{Use: "case", Short: "Append a case row: the --verdict of one case (a conversation or session), as of --at (signs; a repeat adds nothing)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		verdict, _ := c.Flags().GetString("verdict")
		requirement, _ := c.Flags().GetString("requirement")
		caseID, _ := c.Flags().GetString("case-id")
		pack, _ := c.Flags().GetString("pack")
		spec, err := newCaseRow(verdict, requirement, caseID, pack)
		if err != nil {
			return err
		}
		return appendRow(c, spec)
	}}
	caseRow.Flags().String("at", "", "When the case was judged, RFC 3339 (required; not later than now); the report puts the row on this UTC day")
	caseRow.Flags().String("verdict", "", "The verdict (required), sealed as statement.verdict")
	caseRow.Flags().String("requirement", "", "The one requirement the row is about, sealed as statement.requirement; none for a case's rolled-up verdict")
	caseRow.Flags().String("case-id", "", "The conversation or session the row is about, sealed as statement.case (--case is the case-book flag every book verb takes); tells two cases with one verdict on one day apart")
	caseRow.Flags().String("pack", "", "The pack the row belongs to (required), sealed as statement.pack; a plan's filter selects on it")

	adjudication := &cobra.Command{Use: "adjudication", Short: "Append an adjudication row: the day --at the judged report --report-digest was blind re-graded, in the rating --rating-capsule-id this book holds (signs; a repeat adds nothing)", Long: "Seals a calendar index of one blind re-grade: a human-rating/v1 capsule this profile publishes (in its book, any window of it, or a case book), rating a judged report it publishes. --at is the rating's rated_at, so the report puts the row on the re-grade day, not the day the case was judged. The append reads both capsules' retained bodies and refuses, sealing no row, unless the rating is a blind human-rating/v1 with a rater_ref whose rated_case digest is --report-digest and whose rated_at is --at, and the report states a verdict; a withheld or purged body refuses it. It seals statement.agreement itself: concur when the rating's label equals the report's verdict, differs when it does not, and only when both are met or not_met (any other pair is neither, and is refused); no flag states it. The row carries no rater, label or verdict member; its agreement says whether the label equals the verdict, so a bundle citing the row discloses that one bit with the day, the pack and the two digests. Two ratings of one report are two rows. A repeat returns the row already sealed without reading the capsules again; it is not a re-check.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		if c.Flags().Changed("agreement") {
			return cli.InputError("--agreement is not a flag: the append works the agreement out from the rating and the judged report")
		}
		report, _ := c.Flags().GetString("report-digest")
		rating, _ := c.Flags().GetString("rating-capsule-id")
		pack, _ := c.Flags().GetString("pack")
		spec, err := newAdjudicationRow(report, rating, pack)
		if err != nil {
			return err
		}
		return appendRow(c, spec)
	}}
	adjudication.Flags().String("at", "", "The rating's rated_at, RFC 3339 (required; not later than now; must equal the rating's own); the report puts the row on this UTC day, the re-grade day")
	adjudication.Flags().String("report-digest", "", "The judged report's capsule id (required), as the rating's case.digest cites it, sealed as statement.report_digest")
	adjudication.Flags().String("rating-capsule-id", "", "The human-rating/v1 capsule's id (required), published by this profile, sealed as statement.rating_capsule_id")
	adjudication.Flags().String("pack", "", "The pack the re-grade belongs to (required), sealed as statement.pack; a plan's filter selects on it")
	// Registered only to refuse it with its reason, hidden from the help.
	adjudication.Flags().String("agreement", "", "")
	_ = adjudication.Flags().MarkHidden("agreement")

	appendCmd.AddCommand(daily, caseRow, adjudication, rowsCommand())
	group.AddCommand(appendCmd)
	return group
}

// rowStatement builds a row's whole statement once the book is open and
// --at is read, from what the flags state and the one member the append
// works out itself; an error refuses the append before its row is sealed.
type rowStatement func(ctx context.Context, p cli.Profile, opened openedBook, at time.Time) (interface{}, error)

// regradeAgreement checks an adjudication row's claim against the two
// capsules it names and returns its agreement: the rating must be a blind
// human-rating/v1 this profile publishes, with a rater_ref, citing report as
// its rated_case, rated at at and stating a label; the report a capsule this
// profile publishes that states a verdict. concur when the label equals that
// verdict, else differs. Both bodies are read as retained and checked
// against their capsules' commitments, so a withheld or purged body refuses
// the row (the agreement would disclose a bit of it).
func regradeAgreement(ctx context.Context, p cli.Profile, opened openedBook, report, rating string, at time.Time) (string, error) {
	rated, err := retainedBody(ctx, p, opened, rating, "the rating")
	if err != nil {
		return "", err
	}
	refuse := func(why string) (string, error) {
		return "", cli.InputError(fmt.Sprintf("the rating %s %s; an adjudication row indexes a %s record", rating, why, humanRatingVersion))
	}
	if rated["record_version"] != humanRatingVersion {
		return refuse(fmt.Sprintf("has record_version %v", rated["record_version"]))
	}
	// The members a human-rating/v1 fixes (agent-action-capsule
	// spec/judge-record-family-v1.md section 5): blind is the constant true,
	// rater_ref an opaque reference, case a rated_case citation.
	if rated["blind"] != true {
		return refuse("is not blind (blind is not true)")
	}
	if ref, _ := rated["rater_ref"].(string); strings.TrimSpace(ref) == "" {
		return refuse("names no rater_ref")
	}
	ratedCase, _ := rated["case"].(map[string]interface{})
	if ratedCase["digest_alg"] != "SHA-256" {
		return refuse(fmt.Sprintf("cites its case with digest_alg %v, not SHA-256, the algorithm of a capsule id", ratedCase["digest_alg"]))
	}
	if ratedCase["citation_purpose"] != "rated_case" {
		return refuse(fmt.Sprintf("cites its case with citation_purpose %v, not rated_case", ratedCase["citation_purpose"]))
	}
	if ratedCase["digest"] != report {
		return "", cli.InputError(fmt.Sprintf("the rating %s rates %v, not --report-digest %s", rating, ratedCase["digest"], report))
	}
	ratedAtText, _ := rated["rated_at"].(string)
	if ratedAt, err := time.Parse(time.RFC3339, ratedAtText); err != nil || !ratedAt.Equal(at) {
		return "", cli.InputError(fmt.Sprintf("--at %s is not the rating's rated_at %q; the row is dated by the re-grade", at.UTC().Format(time.RFC3339Nano), ratedAtText))
	}
	label, _ := rated["label"].(string)
	if label == "" {
		return refuse("states no label")
	}
	judged, err := retainedBody(ctx, p, opened, report, "the judged report")
	if err != nil {
		return "", err
	}
	verdict, _ := judged["verdict"].(string)
	if verdict == "" {
		return "", cli.InputError(fmt.Sprintf("the judged report %s states no verdict, so the re-grade cannot be compared with it", report))
	}
	// Only a met or not_met on both sides is agreement or disagreement: a
	// not_evaluable or out_of_scope on either side counts as neither, as
	// evidencebook-skills scripts/human_rating.py counted_cases and AAC#488's
	// reader leave such pairs out of k and n (Sherlock2, evidencebook#1285).
	if !slices.Contains(countedLabels, label) || !slices.Contains(countedLabels, verdict) {
		return "", cli.InputError(fmt.Sprintf("the rating %s's label %q and the judged report %s's verdict %q are not both met or not_met; such a re-grade is neither agreement nor disagreement, so no adjudication row is sealed for it", rating, label, report, verdict))
	}
	if label == verdict {
		return agreementConcur, nil
	}
	return agreementDiffers, nil
}

// retainedBody is the retained body (agent_input original) of a capsule
// this profile publishes, decoded as a JSON object, or an input error naming
// what is missing. The capsule is looked for in this book, in each window of
// a windowed store (a rating sealed before a roll), and in each case book of
// the profile's case shelf (where a case set's judged reports are
// published); the book that publishes it decides its retention, for a
// wrapped capsule too.
func retainedBody(ctx context.Context, p cli.Profile, opened openedBook, capsuleID, what string) (map[string]interface{}, error) {
	var original []byte
	found := false
	read := func(book *evidencebook.Book, artifacts cli.ArtifactStore) error {
		record, ok, err := publishedRecord(ctx, book, capsuleID)
		if err != nil || !ok {
			return err
		}
		found = true
		state, err := book.Retention(ctx, record.RecordID)
		if err != nil {
			return err
		}
		if state == evidencebook.Withheld || state == evidencebook.Deleted {
			return nil
		}
		_, original, err = retainedInput(ctx, book, artifacts, record, capsuleID)
		return err
	}
	if err := read(opened.book, opened.originals); err != nil {
		return nil, err
	}
	if !found && opened.shelf != nil {
		windows, err := opened.shelf.Windows(ctx)
		if err != nil {
			return nil, err
		}
		for _, w := range windows {
			book, _, err := opened.shelf.WindowBook(ctx, w.Label)
			if err != nil {
				return nil, err
			}
			if err := read(book, opened.originals); err != nil || found {
				if err != nil {
					return nil, err
				}
				break
			}
		}
	}
	if !found {
		if err := readCaseBooks(ctx, p, opened, read, &found); err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, cli.InputError(fmt.Sprintf("%s %s is not published in this profile's book or case books; an adjudication row indexes a rating and a report this profile holds", what, capsuleID))
	}
	var decoded map[string]interface{}
	if original != nil {
		if err := cli.DecodeJSONPreserveNumbers(what+"'s body", original, &decoded); err != nil {
			return nil, cli.InputError(err.Error())
		}
	}
	if decoded == nil {
		return nil, cli.InputError(fmt.Sprintf("this profile retains no body for %s %s (withheld, purged or never retained), so the row cannot be checked against it", what, capsuleID))
	}
	return decoded, nil
}

// readCaseBooks runs read over each case book of the profile's case shelf,
// when it has one, until found; the shelf shares the profile's artifact
// store, as `book case set seal` opens it.
func readCaseBooks(ctx context.Context, p cli.Profile, opened openedBook, read func(*evidencebook.Book, cli.ArtifactStore) error, found *bool) (err error) {
	if exists, err := hasCaseShelf(p); err != nil || !exists {
		return err
	}
	shelf, err := openBookWith(ctx, caseProfile(p, passLogID(p)), false, opened.originals)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, shelf.release()) }()
	// The book ids alone: listCases would also open every case's private
	// opening, which the search does not need.
	books, err := shelf.caseShelf.Books(ctx)
	if err != nil {
		return bookError(err)
	}
	for _, logID := range books {
		if _, ok := caseIDOf(p.LogID, logID); !ok {
			continue
		}
		book, err := shelf.caseBook(ctx, logID)
		if err != nil {
			return err
		}
		if err := read(book, shelf.originals); err != nil || *found {
			return err
		}
	}
	return nil
}
