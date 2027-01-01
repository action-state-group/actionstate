// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
)

// v1Opening is the opening member of a holder's stand-alone keep copy
// (evidencebook#1174; Steven's u561 item 3, ops u565): the buyer's opening
// intent that its agreement cites, and the openings of the seller's name
// (and domain) commitments from the holder's local store, so the receipt can
// name the seller the buyer recorded. Nil, and no member, when the copy is
// for another reader (the intent holds the buyer's own limits in the clear,
// which u499 keeps from any other reader), when the holder is the seller,
// or when the agreement's intent names no seller or its openings are not
// held. A book with Records is a full adjudicator copy's (xdealv1.ReportBook),
// never the holder's stand-alone keep copy, so it is excluded here as well as
// by its audience. VerifyReportBundle then checks it as every reader does.
func (s *dealSession) v1Opening(ctx context.Context, dealID string, audience string, book xdealv1.ReportBook) (*xdealv1.ReportOpening, error) {
	if audience != dealprofile.AudienceKeep || book.Records != nil {
		return nil, nil
	}
	first, err := xdealv1.VerifyBook(book.Agreement)
	if err != nil {
		return nil, err
	}
	ag, ok := agreeOf(first.Record)
	if !ok || ag.Role != xdealv1.RoleBuyer || ag.Intent == nil {
		return nil, nil
	}
	events, err := s.v1StoredEvents(ctx, dealID)
	if err != nil {
		return nil, err
	}
	var held *dealEvent
	for i := range events {
		if e := events[i]; e.Event.Kind == "intent" && e.Event.Seller != nil && e.Digest == ag.Intent.Digest {
			held = &events[i].Event
		}
	}
	if held == nil {
		return nil, nil
	}
	intent, err := s.recordInJournal(ctx, ag.Intent.Digest)
	if err != nil || intent == nil {
		return nil, err
	}
	raw, err := json.Marshal(*intent)
	if err != nil {
		return nil, err
	}
	op := &xdealv1.ReportOpening{Intent: raw, Seller: xdealv1.OpeningTexts{
		Name: xdealv1.Opened{Nonce: held.Nonces["seller_name"], Text: held.Seller.Name},
	}}
	if held.Seller.Domain != "" {
		op.Seller.Domain = &xdealv1.Opened{Nonce: held.Nonces["seller_domain"], Text: held.Seller.Domain}
	}
	return op, nil
}

// recordInJournal is the journal's x-deal-v1 record of that digest, nil where it
// holds none or its contents were withheld or deleted. No other record's contents
// are read: another deal's damaged record is no reason to refuse this one.
func (s *dealSession) recordInJournal(ctx context.Context, digest string) (*xdealv1.Record, error) {
	journals, err := s.journalBooks(ctx)
	if err != nil {
		return nil, err
	}
	for _, j := range journals {
		records, err := j.Query(ctx, evidencebook.Filter{})
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			if !slices.Contains(r.Header.PayloadCommitments, digest) {
				continue
			}
			payload, err := j.ResolvePayload(ctx, r.RecordID, digest)
			if errors.Is(err, evidencebook.ErrUnavailable) {
				continue
			}
			if err != nil {
				return nil, unmatched.Own(r.RecordID, err)
			}
			rec, err := xdealv1.Decode(payload)
			if err != nil {
				return nil, err
			}
			return &rec, nil
		}
	}
	return nil, nil
}

// v1Words is a stand-alone keep copy's words member (actionstate#3405): the
// deal's cited intent and its approvals, each with the holder's words, the
// journal record that commits to it and its inclusion proof. A record the
// journal does not hold, or a checkpoint another key than the agreement's
// signs, is left out; with no record left the member is absent.
func (s *dealSession) v1Words(ctx context.Context, dealID string, audience string, book xdealv1.ReportBook) (*xdealv1.ReportWords, error) {
	if audience != dealprofile.AudienceKeep || book.Records != nil {
		return nil, nil
	}
	first, err := xdealv1.VerifyBook(book.Agreement)
	if err != nil {
		return nil, err
	}
	ag, ok := agreeOf(first.Record)
	if !ok {
		return nil, nil
	}
	// A step written without this command line's local form keeps no words
	// here, and does not stop the copy (v1StoredEventsReadable).
	events, err := s.v1StoredEventsReadable(ctx, dealID)
	if err != nil {
		return nil, err
	}
	wanted := map[string]xdealv1.WordsOpening{}
	var order []string
	for _, e := range events {
		var o xdealv1.WordsOpening
		switch {
		case e.Event.Kind == "intent" && e.Event.Intent != nil && ag.Intent != nil && e.Digest == ag.Intent.Digest:
			o = xdealv1.WordsOpening{Member: xdealv1.WordsVerbatim, Nonce: e.Event.Nonces["verbatim"], Text: e.Event.Intent.Verbatim}
		case e.Event.Approval != nil:
			o = xdealv1.WordsOpening{Member: xdealv1.WordsSaid, Nonce: e.Event.Nonces["said"], Text: e.Event.Approval.Said}
		}
		if _, dup := wanted[e.Digest]; o.Text != "" && o.Nonce != "" && !dup {
			wanted[e.Digest] = o
			order = append(order, e.Digest)
		}
	}
	if len(order) == 0 {
		return nil, nil
	}
	journals, err := s.journalBooks(ctx)
	if err != nil {
		return nil, err
	}
	words := &xdealv1.ReportWords{}
	for _, j := range journals {
		if j.Size() == 0 {
			continue
		}
		records, err := j.Query(ctx, evidencebook.Filter{RecordType: "deal_step"})
		if err != nil {
			return nil, err
		}
		// The journal's latest checkpoint as it stands: making a report writes
		// nothing, and a new checkpoint would.
		checkpoints, err := j.Checkpoints(ctx)
		if err != nil {
			return nil, err
		}
		if len(checkpoints) == 0 {
			continue
		}
		cp := checkpoints[len(checkpoints)-1]
		if cp.KeyID != ag.CheckpointKey {
			continue
		}
		rawCheckpoint, err := json.Marshal(cp)
		if err != nil {
			return nil, err
		}
		at := map[string]evidencebook.Record{}
		for _, r := range records {
			if p := r.Header.PayloadCommitments; len(p) == 1 && r.Seq <= cp.Entries {
				at[p[0]] = r
			}
		}
		used := false
		for _, digest := range order {
			r, ok := at[digest]
			if _, open := wanted[digest]; !ok || !open {
				continue
			}
			payload, err := j.ResolvePayload(ctx, r.RecordID, digest)
			if errors.Is(err, evidencebook.ErrUnavailable) {
				continue // withheld or deleted: the holder's own choice
			}
			if err != nil {
				return nil, err
			}
			rec, err := xdealv1.Decode(payload)
			if err != nil {
				return nil, err
			}
			// An approval that is not this deal's (a yes to limits the
			// agreement does not rest on) is left out, as a reader refuses it.
			if _, _, err := xdealv1.WordsCommitment(rec, digest, first.Record.Block.DealID, *ag); err != nil {
				continue
			}
			sealed, err := j.Sealed(ctx, r.RecordID)
			if err != nil {
				return nil, err
			}
			inclusion, err := journalInclusion(ctx, j, cp, r.RecordID)
			if err != nil {
				return nil, err
			}
			// A proof in another leaf format is one no reader takes.
			if !slices.Contains(wordsLeafFormats, inclusion.Leaf) {
				continue
			}
			words.Lines = append(words.Lines, xdealv1.WordsLine{Checkpoint: len(words.Checkpoints), RecordID: digest, Record: payload,
				Header: sealed.Header, Capsule: sealed.Capsule, Inclusion: inclusion,
				Openings: []xdealv1.WordsOpening{wanted[digest]}})
			delete(wanted, digest)
			used = true
		}
		if used {
			words.Checkpoints = append(words.Checkpoints, rawCheckpoint)
		}
	}
	if len(words.Lines) == 0 {
		return nil, nil
	}
	return words, nil
}

// wordsLeafFormats are the leaf formats a reader takes in an inclusion proof of
// the words: cll-02, which a proof may leave unnamed, and mmr-profile-01.
var wordsLeafFormats = []string{"", string(mmr.LeafFormatCLL02), string(mmr.LeafFormatMMR01)}

// pageSlots are the marks the page writer (report/viewer's emitter) fills,
// and refuses a bundle for holding.
var pageSlots = []string{"__CSP_SLOT__", "__TITLE_SLOT__", "__THEME_SLOT__", "__BUNDLE_SLOT__",
	"__CORE_RUNTIME_SLOT__", "__MODULE_SLOT__", "__BOOTSTRAP_SLOT__"}

// pageWords is the words a page's bundle carries. A record is free text, so
// a line that holds one of pageSlots is left off the page, which could not be
// written with it; a --bundle file carries it.
func pageWords(words *xdealv1.ReportWords) (*xdealv1.ReportWords, error) {
	if words == nil {
		return nil, nil
	}
	kept := &xdealv1.ReportWords{Checkpoints: words.Checkpoints}
	for _, line := range words.Lines {
		raw, err := json.Marshal(line)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(pageSlots, func(slot string) bool { return bytes.Contains(raw, []byte(slot)) }) {
			kept.Lines = append(kept.Lines, line)
		}
	}
	if len(kept.Lines) == 0 {
		return nil, nil
	}
	return kept, nil
}

// journalBooks are the books that are the shelf's journal, oldest first: the
// journal itself, or on a windowed store (evidencebook#797) each window's.
func (s *dealSession) journalBooks(ctx context.Context) ([]*evidencebook.Book, error) {
	if p := s.shelf.WindowPolicy(); p == nil || !p.Journal {
		j, err := s.shelf.Journal(ctx)
		if err != nil {
			return nil, err
		}
		return []*evidencebook.Book{j}, nil
	}
	windows, err := s.shelf.Windows(ctx)
	if err != nil {
		return nil, err
	}
	books := make([]*evidencebook.Book, 0, len(windows))
	for _, w := range windows {
		book, _, err := s.shelf.WindowBook(ctx, w.Label)
		if err != nil {
			return nil, err
		}
		books = append(books, book)
	}
	return books, nil
}

// journalInclusion is one journal record's inclusion proof under cp, taken
// from a bundle of it that writes nothing and of which only the proof is
// kept: a bundle names every Capsule of its interval.
func journalInclusion(ctx context.Context, j *evidencebook.Book, cp evidencebook.Checkpoint, recordID string) (xdealv1.WordsInclusion, error) {
	b, err := j.Bundle(ctx, evidencebook.BundleRequest{Root: recordID, ClosureDepth: 1, WithholdPayloads: true,
		At: &cp, DisclosureRecordedElsewhere: true})
	if err != nil {
		return xdealv1.WordsInclusion{}, err
	}
	var doc struct {
		Certificate struct {
			Leaf        string `json:"leaf"`
			Memberships map[string]struct {
				Proof xdealv1.WordsInclusion `json:"inclusion_proof"`
			} `json:"memberships"`
		} `json:"completeness_certificate"`
	}
	if err := json.Unmarshal(b.JSON, &doc); err != nil {
		return xdealv1.WordsInclusion{}, err
	}
	member, ok := doc.Certificate.Memberships[recordID]
	if !ok {
		return xdealv1.WordsInclusion{}, fmt.Errorf("the journal bundle proves no inclusion of %s", recordID)
	}
	member.Proof.Leaf = doc.Certificate.Leaf
	return member.Proof, nil
}
