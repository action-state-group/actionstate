package book

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// rowSpec is one calendar row before its --at is read: its record type, the
// statement the caller states, and, for an adjudication, the member the
// append works out itself (derived) and the build that does it. The flag
// verbs and `record append rows` make the same specs, so one row is checked
// and sealed the same way whichever way it arrives.
type rowSpec struct {
	recordType string
	stated     interface{}
	derived    string
	build      rowStatement
}

// pendingRow is a rowSpec with its time; line is its 1-based position in a
// batch, 0 for the single-row verbs.
type pendingRow struct {
	spec rowSpec
	at   time.Time
	line int
}

// parseRowAt reads and checks one row's --at, as every record verb of this
// file states it.
func parseRowAt(raw string) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return time.Time{}, cli.InputError("--at is required: when the row happened, RFC 3339 such as 2026-09-03T00:00:00Z")
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, cli.InputError("--at is not an RFC 3339 time (such as 2026-09-03T00:00:00Z): " + err.Error())
	}
	if now := bookNow(); at.After(now) {
		return time.Time{}, cli.InputError(fmt.Sprintf("--at %s is later than now (%s): a row cannot be claimed for a time that has not happened", at.UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339)))
	}
	if at.IsZero() {
		return time.Time{}, cli.InputError("--at is the zero time, which a record cannot carry as its event time; give the day the row is about")
	}
	return at, nil
}

// appendRow seals one row dated by the command's --at, or returns the record
// this book already holds for the same type, time and stated statement.
func appendRow(c *cobra.Command, spec rowSpec) error {
	p, err := writableProfile(c)
	if err != nil {
		return err
	}
	raw, _ := c.Flags().GetString("at")
	at, err := parseRowAt(raw)
	if err != nil {
		return err
	}
	results, _, _, err := writeRows(c, p, []pendingRow{{spec: spec, at: at}})
	if err != nil {
		return err
	}
	return cli.Output(c, results[0])
}

// writableProfile is the selected profile, which must be a writable book.
func writableProfile(c *cobra.Command) (cli.Profile, error) {
	p, err := selectedProfile(c)
	if err != nil {
		return p, err
	}
	if !isBook(p) || p.ReadOnly {
		return p, cli.InputError("book record append applies to a writable book profile")
	}
	return p, nil
}

// rowKey is what makes two rows the same row: the record type, the instant
// and the statement as a JSON value, without the member the append derives
// (so the order of members and the zone an instant is written in do not
// matter).
func rowKey(recordType string, at time.Time, statement []byte, derived string) (string, error) {
	var value interface{}
	if err := json.Unmarshal(statement, &value); err != nil {
		return "", err
	}
	if object, ok := value.(map[string]interface{}); ok && derived != "" {
		delete(object, derived)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return recordType + "\x00" + at.UTC().Format(time.RFC3339Nano) + "\x00" + string(canonical), nil
}

// heldRows indexes the records of the given types this profile already
// holds, by rowKey; on a windowed store, from every window and the JSONL book
// it was converted from, so a repeat after a roll or the conversion adds
// nothing. The first record of a key wins, as a repeat returns it.
func heldRows(ctx context.Context, p cli.Profile, opened openedBook, rows []pendingRow) (map[string]evidencebook.Record, error) {
	derived := map[string]string{}
	for _, r := range rows {
		derived[r.spec.recordType] = r.spec.derived
	}
	held := map[string]evidencebook.Record{}
	for recordType, member := range derived {
		records, err := profileQuery(ctx, p, opened, evidencebook.Filter{RecordType: recordType})
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			at, err := time.Parse(time.RFC3339Nano, record.Header.EventTimeClaim)
			if err != nil {
				continue
			}
			key, err := rowKey(recordType, at, record.Header.Statement, member)
			if err != nil {
				continue
			}
			if _, ok := held[key]; !ok {
				held[key] = record
			}
		}
	}
	return held, nil
}

// writeRows seals rows in order and returns one receipt per row written or
// found held. Everything that can refuse a row (an adjudication's capsules
// included) is checked before the first append, so a refusal writes nothing;
// failed is then the 1-based index of the refused row in rows, or 0 when the
// error is not about one row; started is whether the first append was reached: before that, nothing was written. An error after the first append returns the
// receipts so far with failed naming the row that did not seal. A repeat of a
// run that wrote its rows but died before the checkpoint checkpoints them now,
// as the other book verbs do.
func writeRows(c *cobra.Command, p cli.Profile, rows []pendingRow) (results []recordAppendResult, failed int, started bool, err error) {
	ctx := c.Context()
	opened, err := openBook(ctx, p, false)
	if err != nil {
		return nil, 0, false, err
	}
	defer func() { err = errors.Join(err, opened.release()) }()
	held, err := heldRows(ctx, p, opened, rows)
	if err != nil {
		return nil, 0, false, err
	}
	bodies := make([][]byte, len(rows))
	keys := make([]string, len(rows))
	built := map[string][]byte{}
	for i, row := range rows {
		body, err := json.Marshal(row.spec.stated)
		if err != nil {
			return nil, i + 1, false, err
		}
		key, err := rowKey(row.spec.recordType, row.at, body, row.spec.derived)
		if err != nil {
			return nil, i + 1, false, err
		}
		keys[i], bodies[i] = key, body
		if _, ok := held[key]; ok || row.spec.build == nil {
			continue
		}
		// One build per distinct row: a duplicate inside the batch reuses it.
		if sealed, ok := built[key]; ok {
			bodies[i] = sealed
			continue
		}
		statement, err := row.spec.build(ctx, p, opened, row.at)
		if err != nil {
			return nil, i + 1, false, err
		}
		if built[key], err = json.Marshal(statement); err != nil {
			return nil, i + 1, false, err
		}
		bodies[i] = built[key]
	}

	unsure := false
	started = true
	for i, row := range rows {
		record, ok := held[keys[i]]
		var late error
		if !ok {
			record, err = rowAppend(ctx, &opened, evidencebook.Entry{RecordType: row.spec.recordType, EpistemicType: evidencebook.ProducerClaim, EventTimeClaim: row.at, Statement: bodies[i]})
			if err != nil {
				if record.RecordID == "" {
					// Not committed, or not known to be: no receipt, and no
					// checkpoint below that could commit it unreported.
					failed, err, unsure = i+1, bookError(err), true
					break
				}
				// Committed, then a later step failed: the row is sealed.
				late, err = bookError(err), nil
			}
			held[keys[i]] = record
		}
		results = append(results, recordAppendResult{RecordType: row.spec.recordType, EventTimeClaim: row.at.UTC().Format(time.RFC3339Nano), RecordID: record.RecordID, Seq: record.Seq, Book: record.Header.BookID, AlreadyRecorded: ok})
		if late != nil {
			failed, err = i+1, late
			break
		}
	}
	// A record of an earlier window is under that window's boundary
	// checkpoint already: only the newest seq in the current book is checked.
	current, _ := opened.book.Info()
	var newest uint64
	for _, r := range results {
		if r.Book == current && r.Seq > newest {
			newest = r.Seq
		}
	}
	if newest > 0 && !unsure {
		if covered, cerr := opened.book.CheckpointCovers(ctx, newest); cerr != nil {
			err = errors.Join(err, bookError(cerr))
		} else if !covered {
			if _, cerr = opened.book.Checkpoint(ctx); cerr != nil {
				err = errors.Join(err, bookError(cerr))
			}
		}
	}
	return results, failed, started, err
}

// rowAppend appends one row; a test replaces it to fail an append after the
// book accepted or lost the record, which no input can: every check a row can
// fail runs before the first append.
var rowAppend = appendWithRoll

// appendWithRoll appends entry to the open book. When the store's window
// ended under a long batch the append is refused as not committed, so the
// current window's book is opened and the one row is tried again.
func appendWithRoll(ctx context.Context, opened *openedBook, entry evidencebook.Entry) (evidencebook.Record, error) {
	record, err := opened.book.Append(ctx, entry)
	if err == nil || !errors.Is(err, evidencebook.ErrWindowClosed) || opened.shelf == nil {
		return record, err
	}
	book, window, serr := opened.shelf.Current(ctx)
	if serr != nil {
		return evidencebook.Record{}, errors.Join(err, serr)
	}
	opened.book, opened.window = book, window
	return opened.book.Append(ctx, entry)
}

// rowsLine is one line of `record append rows`: the type names the row, and
// each other member is the flag of the single-row verb with the same name
// (case_id for --case-id). A member the type does not take is refused.
type rowsLine struct {
	Type            string `json:"type"`
	At              string `json:"at"`
	Pack            string `json:"pack"`
	Judgment        string `json:"judgment"`
	Verdict         string `json:"verdict"`
	Requirement     string `json:"requirement"`
	CaseID          string `json:"case_id"`
	ReportDigest    string `json:"report_digest"`
	RatingCapsuleID string `json:"rating_capsule_id"`
}

// spec checks a line as the single-row verb of its type checks its flags.
func (l rowsLine) spec(present map[string]bool) (rowSpec, error) {
	foreign := func(members ...[2]string) error {
		for _, m := range members {
			if present[m[0]] {
				return cli.InputError(fmt.Sprintf("%q is not a member of a %s row", m[0], l.Type))
			}
		}
		return nil
	}
	switch l.Type {
	case "daily-run":
		if err := foreign([2]string{"verdict", l.Verdict}, [2]string{"requirement", l.Requirement}, [2]string{"case_id", l.CaseID}, [2]string{"report_digest", l.ReportDigest}, [2]string{"rating_capsule_id", l.RatingCapsuleID}); err != nil {
			return rowSpec{}, err
		}
		return newDailyRunRow(l.Judgment, l.Pack)
	case "case":
		if err := foreign([2]string{"judgment", l.Judgment}, [2]string{"report_digest", l.ReportDigest}, [2]string{"rating_capsule_id", l.RatingCapsuleID}); err != nil {
			return rowSpec{}, err
		}
		return newCaseRow(l.Verdict, l.Requirement, l.CaseID, l.Pack)
	case "adjudication":
		if err := foreign([2]string{"judgment", l.Judgment}, [2]string{"verdict", l.Verdict}, [2]string{"requirement", l.Requirement}, [2]string{"case_id", l.CaseID}); err != nil {
			return rowSpec{}, err
		}
		return newAdjudicationRow(l.ReportDigest, l.RatingCapsuleID, l.Pack)
	}
	return rowSpec{}, cli.InputError(fmt.Sprintf("type %q is not daily-run, case or adjudication", l.Type))
}

// readRowsInput reads a `record append rows` stream whole before anything is
// written: any bad line refuses the batch with its line number. Bytes are
// counted as read, CRLF included, so a file over the limit is refused rather
// than cut to a valid prefix.
func readRowsInput(in io.Reader) ([]pendingRow, error) {
	data, err := io.ReadAll(io.LimitReader(in, cli.MaxInput+1))
	if err != nil {
		return nil, cli.InputError("the rows could not be read")
	}
	if len(data) > cli.MaxInput {
		return nil, cli.InputError("the rows exceed the 12 MiB size limit")
	}
	var rows []pendingRow
	for n, raw := range bytes.Split(data, []byte("\n")) {
		raw = bytes.TrimSuffix(raw, []byte("\r"))
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		fail := func(err error) error {
			return cli.InputError(fmt.Sprintf("line %d: %s; nothing was written", n+1, strings.TrimPrefix(err.Error(), "invalid input: ")))
		}
		var line rowsLine
		// Member names are read exactly and once, as backfill reads its source.
		if jsonv2.Unmarshal(raw, &line, jsonv2.RejectUnknownMembers(true)) != nil {
			return nil, fail(errors.New("is not one JSON object of known string members"))
		}
		// Every member is a string, present or absent: null and a member of
		// another type are refused even when empty.
		var members map[string]json.RawMessage
		if json.Unmarshal(raw, &members) != nil {
			return nil, fail(errors.New("is not one JSON object of known string members"))
		}
		present := map[string]bool{}
		for name, value := range members {
			if !bytes.HasPrefix(bytes.TrimSpace(value), []byte(`"`)) {
				return nil, fail(fmt.Errorf("member %q is not a string", name))
			}
			present[name] = true
		}
		spec, err := line.spec(present)
		if err != nil {
			return nil, fail(err)
		}
		at, err := parseRowAt(line.At)
		if err != nil {
			return nil, fail(errors.New(strings.Replace(err.Error(), "--at", `"at"`, 1)))
		}
		rows = append(rows, pendingRow{spec: spec, at: at, line: n + 1})
	}
	if len(rows) == 0 {
		return nil, cli.InputError("the input holds no rows: one JSON object per line, each with a type and an at")
	}
	return rows, nil
}

type recordRowsResult struct {
	Rows []recordAppendResult `json:"rows"`
}

type recordRowsFailure struct {
	Rows   []recordAppendResult `json:"rows"`
	Failed *recordRowsFailed    `json:"failed"`
}

type recordRowsFailed struct {
	Line  int    `json:"line"`
	Error string `json:"error"`
}

// rowsCommand is `book record append rows`: many rows in one call, for a
// caller that would run one append per row.
func rowsCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "rows", Short: "Append many daily-run, case and adjudication rows from JSON Lines (a repeat adds nothing)", Long: "`record append rows` appends many daily-run, case and adjudication rows in one call: one JSON object per line of --file (or of standard input), with `type` (daily-run, case or adjudication), `at`, and the row's flags by name, underscores for hyphens (`case_id` for --case-id). daily-run: `pack`, `judgment`; case: `pack`, `verdict`, `requirement`, `case_id`; adjudication: `pack`, `report_digest`, `rating_capsule_id`. Each row is checked and sealed exactly as its single-row verb would, and the same row again adds nothing. Every line is checked before the first row is written, so a refused line writes nothing and the error names its line. The result is one JSON object, `rows`, with the receipt of each row in input order (record_id, seq, book_id, already_recorded). If a row fails after others were written, the exit is non-zero and the result lists the rows written and the line that failed; run the same input again to finish.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		path, _ := c.Flags().GetString("file")
		var in io.Reader = c.InOrStdin()
		if path != "" && path != "-" {
			f, err := os.Open(path)
			if err != nil {
				return cli.InputError("--file could not be opened")
			}
			defer f.Close()
			in = f
		}
		p, err := writableProfile(c)
		if err != nil {
			return err
		}
		rows, err := readRowsInput(in)
		if err != nil {
			return err
		}
		results, failed, started, err := writeRows(c, p, rows)
		if err != nil {
			line := 0
			if failed >= 1 && failed <= len(rows) {
				line = rows[failed-1].line
			}
			// What is shown is what the CLI shows for the error, never its raw text.
			shown := cli.SafeError(err)
			if results == nil {
				results = []recordAppendResult{}
			}
			if !started && line != 0 {
				if shown == "" {
					return err
				}
				return cli.InputError(fmt.Sprintf("line %d: %s; nothing was written", line, strings.TrimPrefix(shown, "invalid input: ")))
			}
			if oerr := cli.Output(c, recordRowsFailure{Rows: results, Failed: &recordRowsFailed{Line: line, Error: shown}}); oerr != nil {
				return errors.Join(err, oerr)
			}
			return err
		}
		return cli.Output(c, recordRowsResult{Rows: results})
	}}
	cmd.Flags().String("file", "", "The rows, JSON Lines, one row per line (omit, or give -, to read standard input)")
	return cmd
}
