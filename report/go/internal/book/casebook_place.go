package book

import (
	"context"
	"fmt"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// Placed case records (evidencebook#1325, docs/design/1325-placed-case-records.md).
//
// A backfilled case's records are committed at the case's stated time: the
// latest `at` of the source rows the pass takes for the case. Each carries the
// header member `placement`, so committed_at never reads as the time the book
// committed it or the day anything was observed; the member carries the real
// commit time. Only `backfill run --case-books` and `book case publish
// --backfilled` set a time. The book's own clock keeps stamping everything
// else (the Close, checkpoints, a live publish).

// placer gives the time a record is placed at, or refuses; it is asked only
// when a new record is about to be appended.
type placer func(ctx context.Context, book *evidencebook.Book) (time.Time, error)

// placeAt places every record at at.
func placeAt(at time.Time) placer {
	return func(context.Context, *evidencebook.Book) (time.Time, error) { return at, nil }
}

func utcDay(t time.Time) string { return t.UTC().Format("2006-01-02") }

// casePlacement is the time a pass's records for a case are committed at. The
// pass's rows (span, nil for a pass that takes none) must lie on one UTC day
// (the daily skill gives a case the day of its first row, so a case spread over
// two days would leave one day's Close without its records), before now, on
// the day the case was placed on when its book exists, and not before the
// book's last record. A pass that takes no row but still writes into a placed
// book (a retrospective promotion, a gap) goes at the book's last placed time.
// A book that began live is not placed: the zero time.
func casePlacement(ctx context.Context, book *evidencebook.Book, caseID string, span *backfillSpan, now time.Time) (time.Time, error) {
	if span == nil {
		at, _, err := tailPlacement(ctx, book)
		return at, err
	}
	first, ok1 := parseBackfillTime(span.Earliest)
	at, ok2 := parseBackfillTime(span.Latest)
	if !ok1 || !ok2 {
		return time.Time{}, cli.InputError(fmt.Sprintf("case %s: a row has no readable time", caseID))
	}
	at = at.Truncate(time.Microsecond) // the book's own precision
	if utcDay(first) != utcDay(at) {
		return time.Time{}, cli.Hint(cli.ErrInput, fmt.Sprintf("case %s: its rows span more than one UTC day (%s and %s): its records are placed at its latest row, so the earlier day's Close would not cover them; split the case by day, or backfill without --case-books", caseID, utcDay(first), utcDay(at)))
	}
	if !at.Before(now) {
		return time.Time{}, cli.Hint(cli.ErrInput, fmt.Sprintf("case %s: its latest row is stamped %s, not before this pass's clock (%s): a placement is a past time", caseID, at.Format(time.RFC3339), now.Format(time.RFC3339)))
	}
	if book.Size() == 0 {
		return at, nil
	}
	rootDay, placed, err := rootPlacement(ctx, book)
	if err != nil {
		return time.Time{}, err
	}
	if !placed {
		// A case book begun before placement existed (or live) keeps taking its
		// records at the book's clock, as it always did: nothing is placed after
		// a live record.
		return time.Time{}, nil
	}
	if rootDay != utcDay(at) {
		return time.Time{}, cli.Hint(cli.ErrInput, fmt.Sprintf("case %s: this pass's latest row is on %s, but the case was placed on %s: a case stays on one UTC day", caseID, utcDay(at), rootDay))
	}
	tail, ok, err := tailPlacement(ctx, book)
	if err != nil {
		return time.Time{}, err
	}
	if !ok {
		return time.Time{}, cli.Hint(cli.ErrInput, fmt.Sprintf("case %s: its book's last record is committed at the book's clock (a Close or a live record), so nothing is placed after it: a placed record never follows a live one", caseID))
	}
	if at.Before(tail) {
		return time.Time{}, cli.Hint(cli.ErrInput, fmt.Sprintf("case %s: this pass's latest row (%s) is before the book's last record (%s): times in a case book only move forward", caseID, at.Format(time.RFC3339Nano), tail.Format(time.RFC3339Nano)))
	}
	return at, nil
}

// rootPlacement is the UTC day of a book's first record and whether it is
// placed.
func rootPlacement(ctx context.Context, book *evidencebook.Book) (day string, placed bool, err error) {
	first, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	if err != nil || len(first) != 1 {
		return "", false, err
	}
	if first[0].Header.Placement == nil {
		return "", false, nil
	}
	at, err := committedAt(first[0].Header)
	return utcDay(at), true, err
}

// tailPlacement is the time of a placed book's last record when that record is
// placed (ok), or the zero time: a book that began live, an empty book, and a
// book whose last record is committed at its clock (a Close, a live record)
// take no placed record.
func tailPlacement(ctx context.Context, book *evidencebook.Book) (at time.Time, ok bool, err error) {
	size := book.Size()
	if size == 0 {
		return time.Time{}, false, nil
	}
	if _, placed, err := rootPlacement(ctx, book); err != nil || !placed {
		return time.Time{}, false, err
	}
	last, err := book.Query(ctx, evidencebook.Filter{FromSeq: size, ToSeq: size})
	if err != nil || len(last) != 1 || last[0].Header.Placement == nil {
		return time.Time{}, false, err
	}
	at, err = committedAt(last[0].Header)
	return at, err == nil, err
}

// publishPlacer is the placer of `book case publish --backfilled`. The record
// goes at the case's current placement time (the committed_at of the book's
// last record, which must be a placed one, in a book that began placed), and
// only for a request that is a self-attested backfill of this case's own
// import: its ActionID is the case, its import batch and import time are one
// import record's of this book, and it cites nothing as corroborating the
// source time (the verifier would derive witnessed from it). The time is never
// the request's own: a request cannot choose when it is placed.
func publishPlacer(r cli.Request, caseID string) placer {
	return func(ctx context.Context, book *evidencebook.Book) (time.Time, error) {
		pm := r.Capsule.ProvenanceMode // ParseRequest folds the request-level form into it
		if pm == nil || string(pm.Mode) != "backfilled" || pm.ImportBatch == "" {
			return time.Time{}, cli.InputError("--backfilled needs a request whose provenance_mode is backfilled and names its import_batch")
		}
		if string(pm.TimeRung) != "self_attested" {
			return time.Time{}, cli.InputError(fmt.Sprintf("--backfilled places a record at a stated time, which stays self_attested: the request's time_rung is %q", pm.TimeRung))
		}
		for _, ref := range r.Capsule.References {
			if ref.CitationPurpose == "corroborates_source_time" {
				return time.Time{}, cli.InputError("--backfilled places a record at a stated time, which stays self_attested: the request cites a reference that corroborates the source time")
			}
		}
		if r.Capsule.ActionID != caseID {
			return time.Time{}, cli.InputError(fmt.Sprintf("--backfilled places the case's own conversation Capsule: its ActionID is %q, not the case %q", r.Capsule.ActionID, caseID))
		}
		imports, err := backfillImports(ctx, book)
		if err != nil {
			return time.Time{}, err
		}
		if !holdsImport(imports, pm.ImportBatch, pm.ImportedAt) {
			return time.Time{}, cli.InputError(fmt.Sprintf("this case book holds no import record of batch %q imported at %q that imported rows: --backfilled places only what a backfill pass imported into this book", pm.ImportBatch, pm.ImportedAt))
		}
		at, ok, err := tailPlacement(ctx, book)
		if err != nil {
			return time.Time{}, err
		}
		if !ok {
			return time.Time{}, cli.Hint(cli.ErrInput, "--backfilled needs a case book that `backfill run --case-books` placed at its case's stated time, whose last record is still placed: after a Close or a live record nothing is placed (a placed record never follows a live one)")
		}
		return at, nil
	}
}

// refuseLiveInPlaced is the placer of a write into a placed case book whose
// last record is committed at the book's clock: it would be a live record the
// case's day Close misses.
func refuseLiveInPlaced(caseID string) placer {
	return func(context.Context, *evidencebook.Book) (time.Time, error) {
		return time.Time{}, cli.Hint(cli.ErrInput, fmt.Sprintf("case %s: its book's last record is committed at the book's clock (a Close or a live record), so this pass cannot append to it at the case's stated time", caseID))
	}
}
