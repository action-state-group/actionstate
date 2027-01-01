// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// unmatchedSays is the sentence for a deal whose received records are not all
// as they were received, or ownSays' for the person's own, "" for any other error: which record, and whose where
// that is known. It says what is known, never that someone changed it.
func (s *dealSession) unmatchedSays(ctx context.Context, d *v1Deal, err error) string {
	var found *unmatched.Error
	if !errors.As(err, &found) || len(found.Records) == 0 {
		return s.ownSays(ctx, d, err)
	}
	name, _ := s.v1CounterpartyName(ctx, d.DealID) // only a label
	name = cli.FirstNonEmpty(name, "the other side")
	from := func(r unmatched.Record) string {
		switch {
		case r.From == "":
			return ""
		case r.From == d.CounterpartyKey:
			return " from " + name
		case r.From == s.refereeOf(ctx, d):
			return " from the referee"
		}
		return ""
	}
	named := func(r unmatched.Record) string {
		if r.ID == "" || strings.HasPrefix(r.ID, "sha256:") {
			return r.ID
		}
		return "sha256:" + r.ID
	}
	first := found.Records[0]
	if len(found.Records) == 1 {
		id := ""
		if first.ID != "" {
			id = " (" + named(first) + ")"
		}
		if first.NotHeld {
			return "A record I received" + from(first) + " for this deal" + id + " isn't on this computer, though my records show it was received."
		}
		return "A record I received" + from(first) + " for this deal" + id + " no longer matches what I recorded when it arrived."
	}
	var each []string
	for _, r := range found.Records {
		if said := strings.TrimSpace(named(r) + from(r)); said != "" {
			each = append(each, said)
		}
	}
	which := ""
	if len(each) > 0 {
		which = " (" + strings.Join(each, ", ") + ")"
	}
	if first.NotHeld {
		return fmt.Sprintf("%d records I received for this deal%s aren't on this computer, though my records show they were received.", len(found.Records), which)
	}
	return fmt.Sprintf("%d records I received for this deal%s no longer match what I recorded when they arrived.", len(found.Records), which)
}

// ownDamaged is the record of the deal's own book, or its own offer, that is no
// longer as it was sealed, where err is about that; "" for any other error, also
// one of damage that isn't shown to be in this deal's own records.
func (s *dealSession) ownDamaged(ctx context.Context, d *v1Deal, err error) string {
	var said *dealapi.AlteredError
	var own *unmatched.OwnError
	switch {
	case d == nil || !isDamage(err) || errors.As(err, &said) || errors.Is(err, xdealv1.ErrReceivedChanged):
		return ""
	case errors.As(err, &own):
		return own.ID
	}
	return s.damagedRecord(ctx, d, s.ownAsSealed(ctx, d))
}

// ownAsSealed reads each record of the deal's own book and its signature, and
// names the first that is no longer as it was sealed (unmatched.OwnError). Reading
// for a conclusion finds the same, though not always with the record's name; this
// is for saying which one it was.
func (s *dealSession) ownAsSealed(ctx context.Context, d *v1Deal) error {
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return err
	}
	if journal, err := s.shelf.ExistingJournalView(ctx); err != nil || journal == nil {
		return err // the status reads no deal without one
	}
	recs, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: book.Size()})
	if err != nil {
		return err
	}
	for i, r := range recs {
		if len(r.Header.PayloadCommitments) != 1 {
			return nil // no x-deal-v1 record: the status reads the book up to here too
		}
		payload, err := book.ResolvePayload(ctx, r.RecordID, r.Header.PayloadCommitments[0])
		if errors.Is(err, evidencebook.ErrUnavailable) || errors.Is(err, evidencebook.ErrNotFound) {
			return nil
		}
		if err != nil {
			return unmatched.Own(r.RecordID, err)
		}
		if v, err := dealprofile.Version(payload); err != nil || v != xdealv1.Profile {
			return nil
		}
		rec, err := xdealv1.Decode(payload)
		if err != nil {
			return nil
		}
		if i == 0 {
			if a, ok := agreeOf(rec); !ok || a.Kind != xdealv1.KindAgreement {
				return nil
			}
		}
		sealed, err := book.Sealed(ctx, r.RecordID)
		if err != nil {
			return unmatched.Own(r.RecordID, err)
		}
		if payload, _, err = xdealv1.Encode(rec); err != nil {
			return err
		}
		if _, err := xdealv1.BookPair(sealed, payload, xdealv1.SignerKeys(s.shelf)...); err != nil {
			return &unmatched.OwnError{ID: r.RecordID, Err: err}
		}
	}
	return nil
}

// damagedRecord is the record ownAsSealed found damaged, "" for none.
func (s *dealSession) damagedRecord(ctx context.Context, d *v1Deal, damage error) string {
	var own *unmatched.OwnError
	if errors.As(damage, &own) {
		return own.ID
	}
	if !isDamage(damage) {
		return ""
	}
	// The book itself doesn't open: its error says at which record.
	ids, qerr := s.bookRecordIDs(ctx, d.OwnLogID)
	if i := slices.IndexFunc(ids, func(id string) bool { return strings.Contains(damage.Error(), id) }); qerr == nil && i >= 0 {
		return ids[i]
	}
	return ""
}

// ownSays is the sentence for it, "" for any other error.
func (s *dealSession) ownSays(ctx context.Context, d *v1Deal, err error) string {
	if id := s.ownDamaged(ctx, d, err); id != "" {
		return "A sealed record of this deal (record " + id + ") no longer matches what was sealed."
	}
	return ""
}

// isDamage is whether err says that something stored is not what was sealed.
func isDamage(err error) bool {
	var own *unmatched.OwnError
	return errors.As(err, &own) || errors.Is(err, evidencebook.ErrCorrupt) || errors.Is(err, artifact.ErrCorrupt) || errors.Is(err, artifact.ErrDigestMismatch)
}

// agreementsDamaged are those of the deals ids whose own agreement is no longer as
// it was sealed: a card counts over it, so none can be made.
func (s *dealSession) agreementsDamaged(ctx context.Context, ids []string) ([]string, error) {
	var out []string
	for _, id := range ids {
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			return nil, err
		}
		damaged, err := s.agreementDamaged(ctx, d, s.ownAsSealed(ctx, d))
		if err != nil {
			return nil, err
		}
		if damaged {
			out = append(out, id)
		}
	}
	return out, nil
}

// agreementDamaged is whether damage, what ownAsSealed found, is the deal's own
// agreement. It is an error where the read failed or which record it is can't be
// told: the agreement isn't known to be whole then.
func (s *dealSession) agreementDamaged(ctx context.Context, d *v1Deal, damage error) (bool, error) {
	if damage == nil {
		return false, nil
	}
	id := s.damagedRecord(ctx, d, damage)
	if id == "" {
		return false, damage
	}
	return id == d.OwnAgreementID, nil
}

// noCardSays is the word on n of them.
func noCardSays(n int) string {
	said := "1 deal couldn't be counted: a record of it"
	if n != 1 {
		said = fmt.Sprintf("%d deals couldn't be counted: a record of each", n)
	}
	return said + " no longer matches what was sealed. So no History card can be made now. Nothing was paid or changed by this."
}

// ownRecordStop says ownSays' sentence for a report that stopped on it; any
// other error is returned as it is.
func (s *dealSession) ownRecordStop(ctx context.Context, dealID string, err error) error {
	if !isDamage(err) {
		return err
	}
	d, derr := s.v1DealOf(ctx, dealID)
	if derr != nil {
		return err
	}
	said := s.ownSays(ctx, d, err)
	if said == "" {
		return err
	}
	return fmt.Errorf("%w: %w", cli.Hint(cli.ErrConflict, said+" A report with it could be wrong, so I made none. Nothing was paid or changed by this."), err)
}

// bookRecordIDs are the ids of the records stored for the book logID.
func (s *dealSession) bookRecordIDs(ctx context.Context, logID string) (ids []string, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT record_id FROM book_records WHERE book_id=? ORDER BY seq`, logID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, closeRows(rows, err)
		}
		ids = append(ids, id)
	}
	return ids, closeRows(rows, rows.Err())
}

// refereeOf is the key of the referee the holder's agreement names, "" when
// none is, or it can't be read.
func (s *dealSession) refereeOf(ctx context.Context, d *v1Deal) string {
	book, err := s.ownBookV1(ctx, d)
	if err != nil || len(book) == 0 {
		return ""
	}
	if ag, ok := agreeOf(book[0]); ok && ag.Adjudicator.V != nil {
		return ag.Adjudicator.V.KeyID
	}
	return ""
}

// reportError is v1ReportError, and for a deal with a received record that is
// no longer as it was received the sentence that says so.
func (s *dealSession) reportError(ctx context.Context, d *v1Deal, p cli.Profile, err error) error {
	if s.ownSays(ctx, d, err) != "" {
		return s.ownRecordStop(ctx, d.DealID, err)
	}
	said := s.unmatchedSays(ctx, d, err)
	if said == "" {
		return v1ReportError(d.DealID, p, err)
	}
	without := "it"
	var found *unmatched.Error
	if errors.As(err, &found) && len(found.Records) > 1 {
		without = "them"
	}
	return fmt.Errorf("%w: %w", cli.Hint(cli.ErrConflict, said+" A report without "+without+" could be wrong, so I made none. Nothing was paid or changed by this."), err)
}

// dealsUnmatched are the holder's x-deal-v1 deals (ids, in order) with a
// received record that is no longer as it was received, or a sealed one of their
// own no longer as it was sealed. A deal that can't be read for another reason is
// not among them.
func (s *dealSession) dealsUnmatched(ctx context.Context) ([]string, error) {
	ids, err := s.v1DealIDs(ctx)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	books, err := s.shelf.Books(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range ids {
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			return nil, err
		}
		if d == nil || d.OwnLogID == "" || !slices.Contains(books, d.OwnLogID) {
			continue
		}
		if _, err := s.statusProvider().Status(ctx, d.OwnLogID); s.unmatchedSays(ctx, d, err) != "" {
			out = append(out, id)
		}
	}
	return out, nil
}

// unmatchedEach is the sentence of each of the deals ids, naming its record.
func (s *dealSession) unmatchedEach(ctx context.Context, ids []string) string {
	var each []string
	for _, id := range ids {
		d, err := s.v1DealOf(ctx, id)
		if err != nil || d == nil {
			continue
		}
		_, err = s.statusProvider().Status(ctx, d.OwnLogID)
		if said := s.unmatchedSays(ctx, d, err); said != "" {
			each = append(each, id+": "+said)
		}
	}
	return strings.Join(each, " ")
}

// cardUnmatched adds to a card's answer the unmatched deals, and what the card
// says of them: it leaves one out, or counts it as an earlier checkpoint had it.
func (s *dealSession) cardUnmatched(ctx context.Context, unmatched []string, answer map[string]any) error { //nolint:antislop // the command's answer, as built in shCardCommand
	var out, stale int
	for _, id := range unmatched {
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			return err
		}
		if slices.Contains(s.cardCounted, d.OwnAgreementID) {
			stale++
		} else {
			out++
		}
	}
	var says []string
	if out > 0 {
		says = append(says, cardUnmatchedSays(out))
	}
	if stale > 0 {
		says = append(says, cardStaleSays(stale))
	}
	if len(says) > 0 {
		answer["deals_record_unmatched"], answer["record_note"] = unmatched, strings.Join(append(says, s.unmatchedEach(ctx, unmatched)), " ")
	}
	return nil
}

// cardUnmatchedSays is a History card's word on n deals it leaves out because a
// record of each is no longer as it was received.
func cardUnmatchedSays(n int) string {
	if n == 1 {
		return "1 deal couldn't be counted: a record of it no longer matches."
	}
	return fmt.Sprintf("%d deals couldn't be counted: a record of each no longer matches.", n)
}

// cardStaleSays is its word on n deals it counts as they stood before that.
func cardStaleSays(n int) string {
	if n == 1 {
		return "1 deal is counted as it stood at an earlier checkpoint: a record of it no longer matches."
	}
	return fmt.Sprintf("%d deals are counted as they stood at an earlier checkpoint: a record of each no longer matches.", n)
}
