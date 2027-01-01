// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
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
	return cli.FirstNonEmpty(s.damagedIn(ctx, d.OwnLogID, s.ownAsSealed(ctx, d)), s.damagedInJournal(ctx, d, err))
}

// damagedInJournal is the deal's record in the journal that damage names, where
// the journal itself doesn't open: "" for none, for another deal's record, or for
// any other error.
func (s *dealSession) damagedInJournal(ctx context.Context, d *v1Deal, damage error) string {
	own, err := s.ownDigests(ctx, d)
	if err != nil {
		return ""
	}
	// Its header names the contents by digest, and where the header is the damaged
	// part the stored contents still have it.
	rows, err := s.db.QueryContext(ctx, `SELECT r.record_id, CAST(r.header AS TEXT), a.content_bytes FROM book_records r
		LEFT JOIN capsule_store_artifacts a ON a.capsule_id = r.record_id AND a.name = 'payload-1'
		WHERE r.book_id = ?1 OR r.book_id LIKE ?1 || '/%'`, evidencebook.JournalLogID)
	if err != nil {
		return ""
	}
	found := ""
	for rows.Next() {
		var id, header string
		var contents []byte
		if err := rows.Scan(&id, &header, &contents); err != nil {
			_ = closeRows(rows, err) // only a name for what is said already
			return ""
		}
		if !strings.Contains(damage.Error(), id) {
			continue
		}
		for digest := range own {
			if digest != "" && (strings.Contains(header, digest) || digestBytesHex(contents) == digest) {
				found = id
			}
		}
	}
	if closeRows(rows, rows.Err()) != nil {
		return ""
	}
	return found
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
	signer := ""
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
		if signer == "" {
			signer, err = s.signedBy(sealed, payload)
			if err != nil {
				return &unmatched.OwnError{ID: r.RecordID, Err: err}
			}
		} else if err := s.signedAs(d, r.RecordID, sealed, payload, signer); err != nil {
			return err
		}
	}
	return nil
}

// signedBy is the public key that signed a sealed record of the person's own. It is
// an error where the signature doesn't verify.
func (s *dealSession) signedBy(sealed evidencebook.StoredRecord, payload []byte) (string, error) {
	raw, err := xdealv1.BookPair(sealed, payload, xdealv1.SignerKeys(s.shelf)...)
	if err != nil {
		return "", err
	}
	var pair struct {
		Record struct {
			KeyID string `json:"key_id"`
		} `json:"record"`
		// An ML-DSA signer's key_id is only its key's thumbprint.
		PublicKey string `json:"public_key"`
	}
	err = json.Unmarshal(raw, &pair)
	return cli.FirstNonEmpty(pair.PublicKey, pair.Record.KeyID), err
}

// signedAs refuses (unmatched.OwnError) the record id of the deal where its
// signature doesn't verify, or is another key's than the agreement's, signer ("" for
// any), and the profile doesn't trust both: a profile whose signing key was changed
// trusts the earlier one. Where only the record's is trusted, the agreement is the
// one to name.
func (s *dealSession) signedAs(d *v1Deal, id string, sealed evidencebook.StoredRecord, payload []byte, signer string) error {
	by, err := s.signedBy(sealed, payload)
	if err == nil && signer != "" && by != signer {
		trusted := s.trustsSigner(by)
		if trusted && s.trustsSigner(signer) {
			return nil
		}
		err = errors.New("the agreement and a record of its deal are signed with two keys")
		if trusted {
			id = d.OwnAgreementID
		}
	}
	if err != nil {
		return &unmatched.OwnError{ID: id, Err: err}
	}
	return nil
}

// trustsSigner is whether key, in hex, signs this store's records now or is one
// the profile trusts to have signed them.
func (s *dealSession) trustsSigner(key string) bool {
	return key == hex.EncodeToString(s.shelf.RecordKey().Pub) || slices.ContainsFunc(s.p.TrustedKeys, func(k string) bool { return strings.EqualFold(k, key) }) ||
		slices.ContainsFunc(s.coseKeys, func(k cosekey.Key) bool { return hex.EncodeToString(k.Pub) == key })
}

// agreementSigner is the key that signed the person's agreement, "" where they
// hold none yet.
func (s *dealSession) agreementSigner(ctx context.Context, d *v1Deal) (string, error) {
	books, err := s.shelf.Books(ctx)
	if err != nil || d.OwnAgreementID == "" || !slices.Contains(books, d.OwnLogID) {
		return "", err
	}
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return "", err
	}
	sealed, err := book.Sealed(ctx, d.OwnAgreementID)
	if err != nil {
		return "", unmatched.Own(d.OwnAgreementID, err)
	}
	signer, err := s.signedBy(sealed, nil)
	if err != nil {
		return "", &unmatched.OwnError{ID: d.OwnAgreementID, Err: err}
	}
	return signer, nil
}

// recordsAsSealed reads each of the person's own records of the deal: its book, and
// outside it, whatever its kind: what they asked, answered, noted and were told (the
// deal's steps), their offer and decision, and what they keep of an order.
// The first that is no longer as it was sealed is the error (unmatched.OwnError).
func (s *dealSession) recordsAsSealed(ctx context.Context, d *v1Deal) error {
	signer, err := s.agreementSigner(ctx, d)
	if err != nil {
		return err
	}
	if signer != "" {
		if err := s.ownAsSealed(ctx, d); err != nil {
			return err
		}
	}
	own, err := s.ownDigests(ctx, d)
	if err != nil {
		return err
	}
	// Asked first: reading the journal's books would create one.
	if journal, err := s.shelf.ExistingJournalView(ctx); err != nil {
		return err
	} else if journal != nil {
		journals, err := s.journalBooks(ctx)
		if err != nil {
			return err
		}
		for _, j := range journals {
			if err := s.asSealed(ctx, d, j, signer, func(digest string) bool { return own[digest] }); err != nil {
				return err
			}
		}
	}
	books, err := s.shelf.Books(ctx)
	orders := dealOrderLogID(d.DealID)
	if err != nil || !slices.Contains(books, orders) {
		return err
	}
	book, err := s.shelf.Open(ctx, orders)
	if err == nil {
		err = s.asSealed(ctx, d, book, signer, func(string) bool { return true })
	}
	if id := s.damagedIn(ctx, orders, err); id != "" {
		return unmatched.Own(id, err)
	}
	return err
}

// asSealed reads the records of book whose contents' digest is wanted: the
// contents, the record and its signature, which is signer's. Contents that were withheld or deleted
// are no damage.
func (s *dealSession) asSealed(ctx context.Context, d *v1Deal, book *evidencebook.Book, signer string, wanted func(digest string) bool) error {
	records, err := book.Query(ctx, evidencebook.Filter{})
	if err != nil {
		return err
	}
	for _, r := range records {
		for _, digest := range r.Header.PayloadCommitments {
			if !wanted(digest) {
				continue
			}
			payload, err := book.ResolvePayload(ctx, r.RecordID, digest)
			switch {
			case errors.Is(err, evidencebook.ErrUnavailable):
			case err != nil:
				return unmatched.Own(r.RecordID, err)
			case digestBytesHex(payload) != digest:
				return &unmatched.OwnError{ID: r.RecordID, Err: artifact.ErrDigestMismatch}
			}
			sealed, err := book.Sealed(ctx, r.RecordID)
			if err != nil {
				return unmatched.Own(r.RecordID, err)
			}
			if err := s.signedAs(d, r.RecordID, sealed, payload, signer); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownDigests are the digests of the deal's records in the journal: its steps, the
// offers under its id, the decision to agree and what was sent on its own.
func (s *dealSession) ownDigests(ctx context.Context, d *v1Deal) (_ map[string]bool, err error) {
	if _, err := s.dealStore(ctx); err != nil { // it creates the tables
		return nil, err
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT record_digest FROM deal_v1_events WHERE deal_id=?1
		UNION SELECT offer_digest FROM deal_v1_offers WHERE deal_id=?1
		UNION SELECT admit_digest FROM deal_v1_admits WHERE deal_id=?1
		UNION SELECT record_digest FROM deal_sent WHERE deal_id=?1`, d.DealID)
	if err != nil {
		return nil, err
	}
	own := map[string]bool{d.OfferDigest: true}
	// The agreement names the offer, request and decision it was made on.
	if len(book) > 0 {
		if ag, ok := agreeOf(book[0]); ok {
			own[ag.Offer.Digest] = true
			for _, ref := range []*xdealv1.Ref{ag.Intent, ag.Admit} {
				if ref != nil {
					own[ref.Digest] = true
				}
			}
		}
	}
	for rows.Next() {
		var digest string
		if err := rows.Scan(&digest); err != nil {
			return nil, closeRows(rows, err)
		}
		own[digest] = true
	}
	return own, closeRows(rows, rows.Err())
}

// damagedIn is the record of the book logID that damage names, where the book
// itself doesn't open: "" for none, or for any other error.
func (s *dealSession) damagedIn(ctx context.Context, logID string, damage error) string {
	var own *unmatched.OwnError
	if errors.As(damage, &own) {
		return own.ID
	}
	if !isDamage(damage) {
		return ""
	}
	ids, err := s.bookRecordIDs(ctx, logID)
	if i := slices.IndexFunc(ids, func(id string) bool { return strings.Contains(damage.Error(), id) }); err == nil && i >= 0 {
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
	id := s.damagedIn(ctx, d.OwnLogID, damage)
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
