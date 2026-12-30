// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"errors"
	"math"
	"sort"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// DealJournal is a deal's journal records, in journal order: those carrying
// its deal id, and those its local steps bind (deal_v1_events), which carry
// none: an intent, a disclosure, a confirm_limits approval (PROFILE §3). It
// is the subset x-deal-v1's authorization reads for the deal's acts
// (Authorize), and the one a card over the same steps reads, so the two
// never read different records. A withheld or deleted payload is skipped,
// and the journal then is not the whole one: a reader that must know takes
// DealJournalView instead. Any other read error is returned.
func (s *Store) DealJournal(ctx context.Context, dealID string) ([]xdealv1.Record, error) {
	v, err := s.DealJournalView(ctx, dealID)
	return v.Records, err
}

// JournalView is a deal's journal records (DealJournal) and the records it
// lacks.
type JournalView struct {
	Records []xdealv1.Record
	// Gaps are the records the view lacks, each placed among Records
	// (xdealv1.Gap.After), in journal order: a step of the deal's own that
	// the journal does not hold yet, one whose payload is withheld or
	// deleted (known as the deal's by its local digest, whatever its
	// pending payload was cleared of), one out of its step order, and a
	// withheld record no deal's step names. A record of another deal's step
	// is no gap. A step that is local only, and so names no journal
	// record, is none either.
	Gaps []xdealv1.Gap
}

// DealJournalView is DealJournal and the records of the deal's journal it
// lacks, so a reader of "the latest" of something can say it could not
// check instead of reading an older one (xdealv1.CheckActsGaps). It appends
// no step's pending payload to the journal: a step whose append is pending
// is reported as missing (Steps appends it). Reading the shelf's journal
// may itself finish a record the shelf stored but did not log (Shelf.Journal).
func (s *Store) DealJournalView(ctx context.Context, dealID string) (JournalView, error) {
	steps, pending, types, err := s.storedSteps(ctx, dealID)
	if err != nil {
		return JournalView{}, err
	}
	own := map[string]Step{}
	bound := map[string]bool{}
	for _, st := range steps {
		if _, dup := own[st.Digest]; !dup {
			own[st.Digest] = st
		}
		if st.Kind != "open" {
			bound[st.Digest] = true
		}
	}
	other, err := s.stepsOfOtherDeals(ctx, dealID)
	if err != nil {
		return JournalView{}, err
	}
	leaveOut := func(digest string) bool {
		_, mine := own[digest]
		return !mine && other[digest]
	}
	all, unread, err := s.journalV1Gap(ctx, func(digest string) bool { return IsForPayment(ctx) && leaveOut(digest) })
	if err != nil {
		return JournalView{}, err
	}
	var v JournalView
	var places []int // each returned record's place in the journal
	for _, jr := range all {
		if jr.rec.Block.DealID == dealID || bound[jr.digest] {
			v.Records = append(v.Records, jr.rec)
			places = append(places, jr.pos)
		}
	}
	// after is how many returned records stand before journal place pos.
	after := func(pos int) int { return sort.SearchInts(places, pos) }
	type placed struct {
		pos int
		gap xdealv1.Gap
	}
	var gaps []placed
	// The records and the payloads the scan could not read, by digest in
	// journal order. A digest may stand in the journal more than once (two
	// identical records sealed in one second), so each step of the deal takes
	// the next place of its digest, whether that record was readable or not.
	type entry struct {
		pos      int
		readable bool
		withheld bool
	}
	byDigest := map[string][]entry{}
	for _, jr := range all {
		byDigest[jr.digest] = append(byDigest[jr.digest], entry{pos: jr.pos, readable: true})
	}
	for _, g := range unread {
		byDigest[g.digest] = append(byDigest[g.digest], entry{pos: g.pos, withheld: g.withheld})
	}
	for _, es := range byDigest {
		sort.Slice(es, func(i, j int) bool { return es[i].pos < es[j].pos })
	}
	stored := map[int64]bool{} // the steps whose record is stored but not yet appended
	for _, p := range pending {
		stored[p.step.N] = true
	}
	// The records of the deal's steps stand in the journal in the steps'
	// order.
	last := -1
	for _, st := range steps {
		es := byDigest[st.Digest]
		if len(es) == 0 {
			if stored[st.N] || types[st.N] != "" {
				// The journal's next record: the scan above holds none for it. A
				// step with a record type had a record to seal, so a payload an
				// earlier run cleared by digest does not hide it. (A step sealed before
				// the record_type column has none, so it stays unknowable.)
				gaps = append(gaps, placed{math.MaxInt, xdealv1.Gap{State: xdealv1.GapMissing, Kind: st.Kind, RecordType: types[st.N], N: st.N, Digest: st.Digest}})
			}
			continue
		}
		e := es[0]
		byDigest[st.Digest] = es[1:]
		switch {
		case !e.readable:
			gaps = append(gaps, placed{e.pos, xdealv1.Gap{State: xdealv1.GapUnreadable, Kind: st.Kind, RecordType: types[st.N], N: st.N, Digest: st.Digest}})
		case e.pos < last:
			gaps = append(gaps, placed{e.pos, xdealv1.Gap{State: xdealv1.GapMisordered, Kind: st.Kind, RecordType: types[st.N], N: st.N, Digest: st.Digest}})
			continue
		}
		last = max(last, e.pos)
	}
	// What no step took: a withheld record that no deal's step names may be
	// this deal's.
	for d, es := range byDigest {
		if _, mine := own[d]; mine || other[d] {
			continue
		}
		for _, e := range es {
			if !e.readable && e.withheld {
				gaps = append(gaps, placed{e.pos, xdealv1.Gap{State: xdealv1.GapUnknownOwner, Digest: d}})
			}
		}
	}
	sort.SliceStable(gaps, func(i, j int) bool { return gaps[i].pos < gaps[j].pos })
	for _, g := range gaps {
		g.gap.After = after(g.pos)
		v.Gaps = append(v.Gaps, g.gap)
	}
	return v, nil
}

// dealJournalGap is DealJournal and whether a record it lacks stands after
// the deal's latest options step that it can read, or the deal has none it
// can read while the view lacks a record. A withheld payload gives no deal,
// so any such record counts: it may be a newer list than the one a pick by
// place would be checked against.
func (s *Store) dealJournalGap(ctx context.Context, dealID string) ([]xdealv1.Record, bool, error) {
	v, err := s.DealJournalView(ctx, dealID)
	if err != nil {
		return nil, false, err
	}
	latestOptions := -1
	for i, r := range v.Records {
		if m, ok := r.Body.(*dealprofile.AgentMoveBody); ok && m.Move == "options" {
			latestOptions = i
		}
	}
	for _, g := range v.Gaps {
		if g.State != xdealv1.GapMisordered && g.After > latestOptions {
			return v.Records, true, nil
		}
	}
	return v.Records, false, nil
}

// journalGapAt is a journal record whose payload cannot be read: its place
// in the journal and its payload commitment (its record digest), and whether
// it is withheld or deleted (else it is no x-deal-v1 record).
type journalGapAt struct {
	pos      int
	digest   string
	withheld bool
}

type forPayment struct{}

// ForPayment marks ctx as a payment's: its check, the person's answer to it,
// and the send and leg that pay it. A journal read under it leaves out a record
// lost outside the store that is certainly another deal's, which does not stop
// this payment. Every other read refuses it.
func ForPayment(ctx context.Context) context.Context {
	return context.WithValue(ctx, forPayment{}, true)
}

// IsForPayment reports whether ForPayment marked ctx.
func IsForPayment(ctx context.Context) bool {
	marked, _ := ctx.Value(forPayment{}).(bool)
	return marked
}

// journalRecordV1 is one x-deal-v1 record of the journal and its digest.
type journalRecordV1 struct {
	digest string
	rec    xdealv1.Record
	pos    int // its place in the journal, counting records that cannot be read
}

// journalV1Gap reads the journal's x-deal-v1 records in order, each with its
// place in the journal, and the payloads it cannot read: withheld or deleted
// ones and ones that are no x-deal-v1 record. One changed or lost outside the
// store is an error, unless it is lost and notOurs says to leave it out: under ForPayment,
// for a record that is certainly another deal's (actionstate#4319).
func (s *Store) journalV1Gap(ctx context.Context, notOurs func(digest string) bool) ([]journalRecordV1, []journalGapAt, error) {
	j, records, err := s.journalRecords(ctx)
	if err != nil {
		return nil, nil, err
	}
	var gaps []journalGapAt
	var out []journalRecordV1
	for i, r := range records {
		for _, c := range r.Header.PayloadCommitments {
			payload, err := j.ResolvePayload(ctx, r.RecordID, c)
			var gone *evidencebook.UnavailableError
			if errors.As(err, &gone) {
				gaps = append(gaps, journalGapAt{pos: i, digest: c, withheld: true})
				continue
			}
			if errors.Is(err, evidencebook.ErrCorrupt) && notOurs(c) {
				gaps = append(gaps, journalGapAt{pos: i, digest: c})
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			rec, err := xdealv1.Decode(payload)
			if err != nil {
				gaps = append(gaps, journalGapAt{pos: i, digest: c})
				continue
			}
			out = append(out, journalRecordV1{digest: c, rec: rec, pos: i})
		}
	}
	return out, gaps, nil
}

// certainlyOthers is whether a record digest is certainly another deal's: a
// step of another deal sealed it and no step of dealID did.
func (s *Store) certainlyOthers(ctx context.Context, dealID string) (func(digest string) bool, error) {
	steps, _, _, err := s.storedSteps(ctx, dealID)
	if err != nil {
		return nil, err
	}
	other, err := s.stepsOfOtherDeals(ctx, dealID)
	if err != nil {
		return nil, err
	}
	for _, st := range steps {
		delete(other, st.Digest)
	}
	return func(digest string) bool { return other[digest] }, nil
}

// stepsOfOtherDeals is the set of record digests that other deals' steps
// sealed: a withheld record among them is known not to be this deal's.
func (s *Store) stepsOfOtherDeals(ctx context.Context, dealID string) (map[string]bool, error) {
	rows, err := s.cfg.DB.QueryContext(ctx, `SELECT record_digest FROM deal_v1_events WHERE deal_id != ?`, dealID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out[d] = true
	}
	return out, errors.Join(rows.Err(), rows.Close())
}
