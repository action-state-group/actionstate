// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/internal/openedwith"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The x-deal-v1 bundle extension (design §9, "The bundle extension";
// PROFILE §10): what a bundle carrying a v1 report adds so a reader can
// verify the report and read the records its rows rely on, the payment
// legs PaymentCheck read included (Steven's ruling on #588). The host
// builds and seals the bundle; this package defines the extension and
// verifies it.

// ReportBook is the extension's book: the holder's deal book record at seq
// 1, the agreement VerifyReport reads the report against, and every record
// the report's rows rely on, by record id, each as its book pair
// {record, header, payload}. The relied-on records are those of every row
// the holder computed, so a copy whose rows are withheld (an adjudicator's)
// or not started carries the same records as one that lists them.
//
// A full adjudicator copy (evidencebook#861, report_full.go) also carries
// Records, every record of the holder's deal book by record id, and
// Received, the copy of the other side's book it holds (absent when it holds
// none), and, when the other side signed a second agreement for the offer,
// ReceivedOther, the other agreement books it holds.
//
// Offer is the offer the agreement cites, as its sent pair {record,
// agent_input} (Pair), byte for byte as the holder holds it: the pair it
// sent, else the one it received (the receipt view-model note, section 4
// item 1; Steven's u561). A keep or counterparty copy carries it when the
// holder holds the pair. An adjudicator's copy does not carry it: no ruling
// says whether it should (unruled), so the producer leaves it off, and a
// verifier refuses no copy for carrying it.
type ReportBook struct {
	Agreement json.RawMessage            `json:"agreement"`
	ReliedOn  map[string]json.RawMessage `json:"relied_on"`
	Offer     json.RawMessage            `json:"offer,omitempty"`
	Records   map[string]json.RawMessage `json:"records,omitempty"`
	Received  *ReportReceived            `json:"received,omitempty"`
	// ReceivedOther are the other agreement books of the counterparty the
	// holder holds, when it holds more than one (evidencebook#2240): the
	// counted book stays Received, so a holder whose own records name only
	// the other agreement still gives the referee both books. Absent when
	// there is no second agreement.
	ReceivedOther []ReportReceived `json:"received_other,omitempty"`
	Opening       *ReportOpening   `json:"opening,omitempty"`
	Words         *ReportWords     `json:"words,omitempty"`
	// Disclosure is the yes of a dispute copy, on that audience alone.
	Disclosure *ReportDisclosure `json:"disclosure,omitempty"`
	// Replacement is the records that show the report's replacement member,
	// carried exactly when the report has one (actionstate#3809).
	Replacement *ReportReplacementBook `json:"replacement,omitempty"`
}

// ReportReplacementBook is the signed records of a replacement: Offer the new
// offer as its sent pair; Replaced, only when the other side proposed it, the
// book pair of that side's agreement of this deal, the one replaces names
// (an offer of the holder's names book.agreement); and Agreements, only when
// replaced, the book pairs of both sides' agreements to the new offer.
type ReportReplacementBook struct {
	Offer      json.RawMessage   `json:"offer"`
	Replaced   json.RawMessage   `json:"replaced,omitempty"`
	Agreements []json.RawMessage `json:"agreements,omitempty"`
}

// HeldReplacement is a replacement offer as the holder holds it: its records,
// and Closed when it was declined or cancelled.
type HeldReplacement struct {
	ReportReplacementBook
	Closed bool
}

// replacementRead checks the records of a replacement against the deal's
// agreement as the holder sealed it (first, ag), and returns the member they
// show. Every party, link and time is read from a signed record.
func replacementRead(first BookRead, ag AgreeBody, x ReportReplacementBook) (ReportReplacement, error) {
	no := func(format string, args ...any) (ReportReplacement, error) {
		return ReportReplacement{}, fmt.Errorf("replacement: "+format, args...)
	}
	if ag.CounterpartyKey.V == nil {
		return no("the agreement names no other key, so no offer replaces it")
	}
	holder, other := first.KeyID, *ag.CounterpartyKey.V
	if holder == other {
		return no("the agreement's two parties are one key")
	}
	roles := map[string]string{holder: ag.Role, other: RoleBuyer}
	if ag.Role == RoleBuyer {
		roles[other] = RoleSeller
	}
	sent, err := VerifySent(x.Offer, nil)
	if err != nil {
		return no("the offer: %v", err)
	}
	of, ok := asPropose(sent.Record.Body)
	if !ok || sent.Record.Block.RecordType != TypePropose || of.Replaces == nil {
		return no("the offer is not a propose that replaces an agreement")
	}
	by, ok := roles[sent.KeyID]
	if !ok {
		return no("the offer is signed by no party of the agreement")
	}
	to := holder
	if sent.KeyID == holder {
		to = other
	}
	switch {
	case sent.Record.Block.DealID == first.Record.Block.DealID:
		return no("the offer is of the deal it would replace, not a new one")
	case of.To.V == nil || *of.To.V != to:
		return no("the offer is not addressed to the other side")
	case of.Role != by:
		return no("the offer's role is not the side of its signer")
	}
	target := first
	switch {
	case sent.KeyID == holder && x.Replaced != nil:
		return no("an offer of the holder's names the holder's own agreement, so replaced is not carried")
	case sent.KeyID == other:
		if x.Replaced == nil {
			return no("the other side's offer is read against its agreement, which is not carried")
		}
		if target, err = VerifyBook(x.Replaced); err != nil {
			return no("replaced: %v", err)
		}
		theirs, ok := asAgree(target.Record.Body)
		if !ok || theirs.Kind != KindAgreement || target.Seq != 1 || target.KeyID != other ||
			target.Record.Block.DealID != first.Record.Block.DealID || !sameAgreedDeal(&theirs, &ag) ||
			theirs.RowsDigest != ag.RowsDigest || theirs.Role != roles[other] || !namesCounterparty(theirs, holder) {
			return no("replaced is not the other side's agreement of this deal")
		}
	}
	if of.Replaces.Digest != target.Digest {
		return no("the offer replaces %s, not the proposer's agreement of this deal", of.Replaces.Digest)
	}
	m := ReportReplacement{State: ReplacementNotAgreed, Offer: sent.Digest, By: by, At: sent.Record.Block.At}
	if x.Agreements == nil {
		return m, nil
	}
	if len(x.Agreements) != 2 {
		return no("a replacement is agreed by both sides' agreements, or carries none")
	}
	var books []BookRead
	accepted := "" // the acceptor's agreement, which the offerer's names
	for _, pair := range x.Agreements {
		b, err := VerifyBook(pair)
		if err != nil {
			return no("a new agreement: %v", err)
		}
		a, ok := asAgree(b.Record.Body)
		if !ok || a.Kind != KindAgreement || b.Seq != 1 {
			return no("%s is not an agreement that opens a book", b.RecordID)
		}
		if a.Side == SideAcceptor {
			accepted = b.RecordID
		}
		books = append(books, b)
	}
	sides := map[string]bool{}
	for _, b := range books {
		a, _ := asAgree(b.Record.Body)
		if err := CheckAgreement(b.Record, sent.Record, accepted); err != nil {
			return no("%s: %v", b.RecordID, err)
		}
		// The check above asks this only of an agreement that states a layer.
		if seen := b.Record.Block.Seen.V; a.Side == SideOfferer && (seen == nil || *seen != accepted) {
			return no("%s: the offerer's agreement names the acceptor's agreement it holds in seen", b.RecordID)
		}
		signer, peer := sent.KeyID, to
		if a.Side == SideAcceptor {
			signer, peer = to, sent.KeyID
		}
		if b.KeyID != signer {
			return no("%s is not signed by the %s's party of this deal", b.RecordID, a.Side)
		}
		// And it is an agreement with the other side only when it names them.
		if !namesCounterparty(a, peer) {
			return no("%s does not name the other side's key in counterparty_key", b.RecordID)
		}
		sides[a.Side] = true
		m.Agreements = append(m.Agreements, b.RecordID)
		if m.State != ReplacementReplaced || utcAfter(b.Record.Block.At, m.At) {
			m.State, m.At = ReplacementReplaced, b.Record.Block.At
		}
	}
	if !sides[SideOfferer] || !sides[SideAcceptor] {
		return no("the two agreements are not the offerer's and the acceptor's")
	}
	slices.Sort(m.Agreements)
	return m, nil
}

// replacementOf is the replacement a report states, and its records: the one
// offer both sides agreed to; with none agreed, the one offer still open, else
// the latest of the declined or cancelled ones. Two agreed, or two open, count
// neither. An offer whose records do not check, or an open one with one
// agreement, is read as not agreed or left out.
func replacementOf(first BookRead, ag AgreeBody, held []HeldReplacement) (*ReportReplacement, *ReportReplacementBook) {
	type one struct {
		m      ReportReplacement
		b      ReportReplacementBook
		closed bool
	}
	// One offer held more than once is one offer: a read with both agreements
	// stands for it, and it is closed if any of them is.
	var offers []one
	at := map[string]int{}
	for _, h := range held {
		b := h.ReportReplacementBook
		if len(b.Agreements) != 2 {
			b.Agreements = nil
		}
		m, err := replacementRead(first, ag, b)
		if err != nil && b.Agreements != nil {
			b.Agreements = nil
			m, err = replacementRead(first, ag, b)
		}
		if err != nil {
			continue
		}
		i, ok := at[m.Offer]
		if !ok {
			at[m.Offer] = len(offers)
			offers = append(offers, one{m, b, h.Closed})
			continue
		}
		offers[i].closed = offers[i].closed || h.Closed
		if m.State == ReplacementReplaced && offers[i].m.State != ReplacementReplaced {
			offers[i].m, offers[i].b = m, b
		}
	}
	var agreed, open, closed []one
	for _, o := range offers {
		switch {
		case o.m.State == ReplacementReplaced:
			agreed = append(agreed, o)
		case o.closed:
			closed = append(closed, o)
		default:
			open = append(open, o)
		}
	}
	pick := func(o one) (*ReportReplacement, *ReportReplacementBook) { return &o.m, &o.b }
	switch {
	case len(agreed) == 1:
		return pick(agreed[0])
	case len(agreed) > 1 || len(open) > 1:
		return nil, nil
	case len(open) == 1:
		return pick(open[0])
	case len(closed) > 0:
		return pick(slices.MaxFunc(closed, func(a, b one) int {
			return cmp.Or(cmp.Compare(a.m.At, b.m.At), cmp.Compare(a.m.Offer, b.m.Offer))
		}))
	}
	return nil, nil
}

// ReportWords is the member only a holder's stand-alone keep copy may carry
// (actionstate#3405): the holder's own words, each with the journal record
// that commits to it and that record's inclusion under a checkpoint of the
// journal. Nothing of any other journal record is carried beyond the hashes
// a proof needs. The list is not said to be complete.
type ReportWords struct {
	Checkpoints []json.RawMessage `json:"checkpoints"`
	Lines       []WordsLine       `json:"lines"`
	// LimitChangedOutside is true or left out: a change the copy does not
	// carry helped set the limits this deal ran under (actionstate#3472).
	LimitChangedOutside json.RawMessage `json:"limit_changed_outside,omitempty"`
}

// WordsLine is one intent or approval record of the deal. RecordID is the
// record's digest; Header and Capsule are the journal record that commits to
// it; Inclusion is that Capsule's proof under Checkpoints[Checkpoint].
type WordsLine struct {
	Checkpoint int             `json:"checkpoint"`
	RecordID   string          `json:"record_id"`
	Record     json.RawMessage `json:"record"`
	Header     json.RawMessage `json:"header"`
	Capsule    json.RawMessage `json:"capsule"`
	Inclusion  WordsInclusion  `json:"inclusion"`
	Openings   []WordsOpening  `json:"openings"`
}

// WordsInclusion is an MMR inclusion proof as a bundle states it; Leaf is
// the leaf format, absent for the default.
type WordsInclusion struct {
	V          uint64   `json:"v"`
	Kind       string   `json:"kind"`
	Size       uint64   `json:"size"`
	LeafIndex  uint64   `json:"leaf_index"`
	Witness    []string `json:"witness"`
	PeaksLeft  []string `json:"peaks_left"`
	PeaksRight []string `json:"peaks_right"`
	Leaf       string   `json:"leaf,omitempty"`
}

// The words' objects state every member of theirs, none null, so that a
// reader in any language decides alike: a member left out is refused, never
// read as zero.

// UnmarshalJSON implements json.Unmarshaler.
func (w *ReportWords) UnmarshalJSON(data []byte) error {
	type plain ReportWords
	if err := statedMembers(data, "the words", "checkpoints", "lines"); err != nil {
		return err
	}
	return json.Unmarshal(data, (*plain)(w))
}

// UnmarshalJSON implements json.Unmarshaler.
func (w *WordsLine) UnmarshalJSON(data []byte) error {
	type plain WordsLine
	if err := statedMembers(data, "a line of the words", "checkpoint", "record_id", "record", "header", "capsule", "inclusion", "openings"); err != nil {
		return err
	}
	return json.Unmarshal(data, (*plain)(w))
}

// UnmarshalJSON implements json.Unmarshaler. The leaf format is left out
// (cll-02), or is a name: verifyWords checks cll-02 and mmr-profile-01, and
// reads another as one this version does not know.
func (w *WordsInclusion) UnmarshalJSON(data []byte) error {
	type plain WordsInclusion
	if err := statedMembers(data, "an inclusion proof of the words", "v", "kind", "size", "leaf_index", "witness", "peaks_left", "peaks_right"); err != nil {
		return err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return err
	}
	if raw, ok := members["leaf"]; ok {
		var leaf string
		if err := json.Unmarshal(raw, &leaf); err != nil || leaf == "" {
			return fmt.Errorf("an inclusion proof of the words is in a leaf format no reader takes")
		}
	}
	return json.Unmarshal(data, (*plain)(w))
}

// UnmarshalJSON implements json.Unmarshaler.
func (w *WordsOpening) UnmarshalJSON(data []byte) error {
	type plain WordsOpening
	if err := statedMembers(data, "an opening of the words", "member", "nonce", "text"); err != nil {
		return err
	}
	return json.Unmarshal(data, (*plain)(w))
}

// statedMembers is an error unless data is an object that states every one
// of members and none as null.
func statedMembers(data []byte, what string, members ...string) error {
	var stated map[string]json.RawMessage
	if err := json.Unmarshal(data, &stated); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	for _, m := range members {
		if v, ok := stated[m]; !ok || string(v) == "null" {
			return fmt.Errorf("%s does not state its %q", what, m)
		}
	}
	return nil
}

// WordsOpening opens one commitment of a line's record.
type WordsOpening struct {
	Member string `json:"member"`
	Nonce  string `json:"nonce"`
	Text   string `json:"text"`
}

// The members of a record a WordsOpening opens.
const (
	WordsVerbatim = "verbatim_commitment"
	WordsSaid     = "said_commitment"
)

// ReportOpening is the member only a holder's stand-alone keep copy may carry
// (evidencebook#1174; Steven's u561 item 3, door confirmed by Sherlock2, ops
// u565): the holder's opening intent record, as the journal holds it, and the
// openings of what it commits to: the seller's name (and domain, when the
// intent commits to one), and any of the values the deal was opened with
// (actionstate#4320). The intent is a journal record, so it
// is bound to the agreement by its digest only: the agreement's intent ref
// cites it. It holds the holder's own limits in the clear, which is why no
// copy for another reader, and no keep copy a settlement report carries,
// has it (u499, evidencebook#1058).
type ReportOpening struct {
	Intent json.RawMessage `json:"intent"`
	// Seller is carried exactly when the intent names a seller; its zero
	// value is left out.
	Seller OpeningTexts `json:"seller,omitzero"`
	// OpenedWith opens the intent's opened_with; a value it leaves out is
	// not in this copy.
	OpenedWith *openedwith.Texts[Opened] `json:"opened_with,omitempty"`
}

// OpeningTexts are the openings of an intent's seller commitments.
type OpeningTexts struct {
	Name   Opened  `json:"name"`
	Domain *Opened `json:"domain,omitempty"`
}

// Opened is an opening {nonce, text} of a sha256-jcs-nonce256 commitment.
type Opened struct {
	Nonce string `json:"nonce"`
	Text  string `json:"text"`
}

// ReportBundle is the x-deal-v1 bundle extension: the sealed report's
// Capsule id, as x-deal-v0's sealed_report, and the book.
type ReportBundle struct {
	SealedReport string     `json:"sealed_report"`
	Book         ReportBook `json:"book"`
}

// reportWithBook builds the report and gathers its book from pairs, the
// book pair of each record the snapshot read, by record id, and, for a full
// adjudicator copy, what the holder holds of the deal (fullInputs).
func reportWithBook(rb ReportBooks, c ReportCopy, pairs map[string][]byte, in fullInputs) (Report, ReportBook, error) {
	r, rows, err := buildReport(rb, c)
	if err != nil {
		return Report{}, ReportBook{}, err
	}
	pair := func(id string) (json.RawMessage, error) {
		p, ok := pairs[id]
		if !ok {
			return nil, fmt.Errorf("xdealv1: report: no book pair read for record %s", id)
		}
		return p, nil
	}
	book := ReportBook{ReliedOn: map[string]json.RawMessage{}}
	if book.Agreement, err = pair(rb.Books.Own[0].RecordID); err != nil {
		return Report{}, ReportBook{}, err
	}
	for _, row := range rows {
		for _, src := range row.ReliedOn {
			if book.ReliedOn[src.Record], err = pair(src.Record); err != nil {
				return Report{}, ReportBook{}, err
			}
		}
	}
	if in.offer != nil && c.Audience != dealprofile.AudienceAdjudicator {
		book.Offer = in.offer
	}
	if c.Audience == dealprofile.AudienceAudit && book.Offer != nil {
		if of, ok := asPropose(rb.Books.Offer.Body); !ok || of.Ask != nil {
			// The offer travels whole or not at all, and an ask names a
			// way to reach a party: an audit copy leaves out an offer that
			// has one (evidencebook#1058).
			book.Offer = nil
		}
	}
	// The new offer and agreements carry the new terms: only the two sides'
	// own copies, which hold them already, carry them.
	if len(rb.Replacements) > 0 && (c.Audience == dealprofile.AudienceKeep || c.Audience == dealprofile.AudienceCounterparty) {
		first, err := VerifyBook(book.Agreement)
		if err != nil {
			return Report{}, ReportBook{}, err
		}
		ag, _ := asAgree(first.Record.Body) // the holder's own seq 1
		r.Replacement, book.Replacement = replacementOf(first, ag, rb.Replacements)
	}
	if c.Full {
		if c.Audience != dealprofile.AudienceAdjudicator {
			return Report{}, ReportBook{}, fmt.Errorf("xdealv1: report: only an adjudicator's copy is full")
		}
		if book.Records, book.Received, book.ReceivedOther, err = fullBook(rb, pairs, in); err != nil {
			return Report{}, ReportBook{}, err
		}
	}
	return r, book, nil
}

// fullInputs is what a copy's book reads beyond the snapshot's book pairs:
// the offer's sent pair (nil when the holder holds none), and, for a full
// adjudicator copy, every record the holder holds for the deal and the stamp
// proofs held from the counterparty for its log.
type fullInputs struct {
	offer  []byte
	logID  string
	held   []evidencebook.HeldRecord
	proofs []evidencebook.HeldProof
	// others are the other agreement logs of the counterparty, in log id
	// order, with the stamp proofs held for each.
	others      []string
	otherProofs map[string][]evidencebook.HeldProof
}

// VerifyReportBundle checks a sealed v1 report (its pair, as VerifyReport
// reads it) with the x-deal-v1 bundle extension that carries it, ext, so
// every host and page applies one rule. ext is exactly {sealed_report,
// book: {agreement, relied_on}}, relied_on an object (empty when no row
// relies on a record), its book optionally also carrying offer (and, in a
// full adjudicator copy, records and received). It is refused unless:
//
//   - the report passes VerifyReport against book.agreement, and
//     sealed_report is the report Capsule's id;
//   - the copy's audience and rows agree: an adjudicator's copy is
//     withheld with no rows, no other copy is withheld, rows appear only
//     when listed, and a keep or counterparty copy is listed exactly when
//     its deal has started;
//   - each relied_on pair passes VerifyBook, is of the report's deal, has
//     its record id as its key, and is signed by a party of the agreement:
//     the agreement's own key (the holder), its counterparty_key, or its
//     adjudicator's key; the holder's sit in rests_on.own's log at a seq no
//     greater than its size, and, where the copy names
//     rests_on.counterparty, the counterparty's sit in that log at a seq no
//     greater than its counted; a keep or counterparty copy that names none
//     carries no counterparty record, and in an adjudicator's copy the
//     counterparty's records sit in one log;
//   - an adjudicator's copy, and only it, names a referee;
//   - when the rows are listed, the keys are exactly the records the rows
//     name in relied_on, each named with the side of its pair's signer;
//   - an offer, on any copy (the producer leaves it off an adjudicator's,
//     unruled), passes
//     VerifySent, is a propose of the report's deal whose record digest is
//     the offer the agreement cites, and is signed by the offerer: the
//     agreement's own key when the holder made the offer, else its
//     counterparty_key.
//
// A bundle that passes shows the records the holder says its rows rest on,
// signed by the deal's parties; like the report, it is not a recomputation.
// In a copy whose rows are not listed nothing ties the keys to rows; an
// adjudicator's records have no log bound, and in an adjudicator's copy,
// which names no counterparty prefix, the counterparty's records are bound
// only to one log.
//
// A full adjudicator copy, one whose book carries records, is also checked
// as VerifyFullCopy says.
func VerifyReportBundle(report, ext []byte) (ReportRead, error) {
	read, _, err := verifyReportBundle(report, ext, false)
	return read, err
}

// VerifyFullCopy is VerifyReportBundle for a full adjudicator copy
// (evidencebook#861): a copy whose book carries no records is refused, and
// what the copy shows is returned (FullCopy; verifyFullCopy gives the
// checks).
func VerifyFullCopy(report, ext []byte) (ReportRead, FullCopy, error) {
	read, full, err := verifyReportBundle(report, ext, false)
	if err != nil {
		return ReportRead{}, FullCopy{}, err
	}
	if full == nil {
		return ReportRead{}, FullCopy{}, stageErr(StageReport, "the x-deal-v1 extension: not a full adjudicator copy: its book carries no records")
	}
	return read, *full, nil
}

// verifyReportBundle checks a copy's report and extension. dispute says the
// caller is VerifyDisputeCopy, which alone reads a dispute copy.
func verifyReportBundle(report, ext []byte, dispute bool) (ReportRead, *FullCopy, error) {
	bad := func(format string, args ...any) (ReportRead, *FullCopy, error) {
		return ReportRead{}, nil, stageErr(StageReport, "the x-deal-v1 extension: "+format, args...)
	}
	if err := checkText(ext); err != nil {
		return ReportRead{}, nil, err
	}
	var x ReportBundle
	if err := strictUnmarshal(ext, &x); err != nil {
		return bad("%v", err)
	}
	if err := exactObject(ext, reflect.TypeOf(x), false, "the extension"); err != nil {
		return bad("%v", err)
	}
	if x.Book.Agreement == nil || x.Book.ReliedOn == nil {
		return bad("the book carries an agreement and a relied_on object")
	}
	if x.Book.Received != nil && x.Book.Records == nil {
		return bad("received is carried only with records, in a full adjudicator copy")
	}
	if x.Book.ReceivedOther != nil && x.Book.Records == nil {
		return bad("received_other is carried only with records, in a full adjudicator copy")
	}
	var u unknownValues
	read, err := VerifyReport(report, x.Book.Agreement)
	if err := u.passes(err); err != nil {
		return ReportRead{}, nil, err
	}
	r := read.Report
	if x.SealedReport != read.CapsuleID {
		return bad("sealed_report %q is not the report Capsule's id %s", x.SealedReport, read.CapsuleID)
	}
	adj := r.Audience == dealprofile.AudienceAdjudicator
	// An unknown rows_state says nothing of what the copy must list.
	_, _, refusedState := bad("rows_state %q is not one of listed, not_started, withheld", r.RowsState)
	unknownState := u.unknown(fieldRowsState, r.RowsState, refusedState)
	switch {
	case dispute != (r.Audience == dealprofile.AudienceDispute):
		return bad("audience %q: a dispute copy is read whole, by VerifyDisputeCopy, and it alone reads nothing else", r.Audience)
	case dispute != (x.Book.Disclosure != nil):
		return bad("a dispute copy, and only it, carries book.disclosure")
	case dispute && (x.Book.Records != nil || x.Book.Opening != nil || x.Book.Words != nil):
		return bad("a dispute copy carries no whole book, no opening and no words")
	case r.Audience != dealprofile.AudienceKeep && r.Audience != dealprofile.AudienceCounterparty &&
		r.Audience != dealprofile.AudienceAudit && !adj && !dispute:
		return bad("audience %q is not a copy audience", r.Audience)
	case adj != (r.Referee != ""):
		return bad("an adjudicator's copy, and only it, names a referee")
	case !unknownState && adj != (r.RowsState == RowsWithheld):
		return bad("an adjudicator's copy, and only it, is withheld; this %s copy is %q", r.Audience, r.RowsState)
	case !unknownState && r.RowsState != RowsListed && len(r.Rows) > 0:
		return bad("a %s copy lists no rows", r.RowsState)
	case !unknownState && !adj && (r.RowsState == RowsListed) != (r.Start.State == StateStarted):
		return bad("a keep, counterparty or audit copy is listed exactly when its deal has started; this one is %q at start %q", r.RowsState, r.Start.State)
	case !unknownState && !adj && r.RowsState != RowsListed && r.RowsState != RowsNotStarted:
		return bad("rows_state %q is not one of listed, not_started, withheld", r.RowsState)
	}

	if r.Audience == dealprofile.AudienceAudit && x.Book.Records != nil {
		return bad("an audit copy is not full")
	}

	first, err := VerifyBook(x.Book.Agreement)
	if err != nil {
		return ReportRead{}, nil, err
	}
	ag, _ := asAgree(first.Record.Body) // VerifyReport checked it is the agreement
	other := RoleBuyer
	if ag.Role == RoleBuyer {
		other = RoleSeller
	}
	if x.Book.Opening != nil {
		if err := verifyOpening(*x.Book.Opening, r.Audience, first.Record.Block.DealID, ag); err != nil {
			return bad("%v", err)
		}
	}
	if x.Book.Words != nil {
		if err := u.passes(verifyWords(*x.Book.Words, r.Audience, first.Record.Block.DealID, ag, first.Record.Block.At)); err != nil {
			return bad("%v", err)
		}
	}
	switch rep := x.Book.Replacement; {
	case (rep == nil) != (r.Replacement == nil):
		return bad("book.replacement is carried exactly when the report has a replacement")
	case rep == nil:
	case r.Audience != dealprofile.AudienceKeep && r.Audience != dealprofile.AudienceCounterparty:
		return bad("only a keep or counterparty copy states a replacement, not a %s copy", r.Audience)
	default:
		m, err := replacementRead(first, ag, *rep)
		if err != nil {
			return bad("%v", err)
		}
		want := *r.Replacement
		if m.State != want.State || m.Offer != want.Offer || m.By != want.By || m.At != want.At || !slices.Equal(m.Agreements, want.Agreements) {
			return bad("the report's replacement is not what its records show")
		}
	}
	var termNames map[string]Named // the terms', nil when the copy carries no offer
	sideOf := map[string]string{first.KeyID: ag.Role}
	if ag.CounterpartyKey.V != nil {
		sideOf[*ag.CounterpartyKey.V] = other
	}
	if a := ag.Adjudicator.V; a != nil {
		sideOf[a.KeyID] = SideAdjudicator
	}
	if x.Book.Offer != nil {
		sent, err := VerifySent(x.Book.Offer, nil)
		if err != nil {
			return bad("the offer: %v", err)
		}
		offerer := first.KeyID
		if ag.Side != SideOfferer {
			offerer = ""
			if ag.CounterpartyKey.V != nil {
				offerer = *ag.CounterpartyKey.V
			}
		}
		switch {
		case sent.Record.Block.RecordType != TypePropose:
			return bad("the offer is a %s record, not a propose", sent.Record.Block.RecordType)
		case sent.Record.Block.DealID != r.DealID:
			// The digest binds the offer to the agreement only once both
			// name one deal: VerifyReport never reads the offer.
			return bad("the offer is of deal %q, not the report's", sent.Record.Block.DealID)
		case sent.Digest != ag.Offer.Digest:
			return bad("the offer %s is not the offer %s the agreement cites", sent.Digest, ag.Offer.Digest)
		case sent.KeyID != offerer:
			return bad("the offer is not signed by the deal's offerer")
		}
		if of, ok := asPropose(sent.Record.Body); ok {
			if !sameReferees(&ag, &of) {
				return bad("the agreement's backup adjudicator and referee statements are not the offer's")
			}
			termNames = of.TermsRows.Named
			if termNames == nil {
				termNames = map[string]Named{}
			}
		}
		if of, _ := asPropose(sent.Record.Body); r.Audience == dealprofile.AudienceAudit && of.Ask != nil {
			// The offer travels whole, and an ask is a way to reach the
			// offerer: an audit copy never carries such an offer
			// (evidencebook#1058).
			return bad("an audit copy carries no offer that names an ask")
		}
	}
	sides := map[string]string{}
	carried := map[string]BookRead{} // record digest -> its pair
	counterpartLog := ""
	for _, id := range slices.Sorted(maps.Keys(x.Book.ReliedOn)) {
		b, err := VerifyBook(x.Book.ReliedOn[id])
		if err != nil {
			return ReportRead{}, nil, err
		}
		if b.RecordID != id {
			return bad("relied_on %s holds the record %s", id, b.RecordID)
		}
		if b.Record.Block.DealID != r.DealID {
			return bad("relied_on %s is of deal %q, not the report's", id, b.Record.Block.DealID)
		}
		side, ok := sideOf[b.KeyID]
		if !ok {
			return bad("relied_on %s is signed by no party of the agreement", id)
		}
		switch {
		case side == ag.Role && (b.LogID != r.RestsOn.Own.LogID || b.Seq > r.RestsOn.Own.Size):
			return bad("relied_on %s is not in the holder's book the report rests on", id)
		case side == other && r.RestsOn.Counterparty != nil &&
			(b.LogID != r.RestsOn.Counterparty.LogID || b.Seq > r.RestsOn.Counterparty.Counted):
			return bad("relied_on %s is not in the counterparty's prefix the report rests on", id)
		case side == other && r.RestsOn.Counterparty == nil && !adj:
			return bad("relied_on %s is the counterparty's, and the report counted none of its book", id)
		case side == other && counterpartLog != "" && b.LogID != counterpartLog:
			// An adjudicator's copy names no counterparty prefix: its
			// records sit in one book at least.
			return bad("relied_on %s is in another counterparty book than %s", id, counterpartLog)
		}
		// By key, not side: a counterparty that is also the adjudicator signs
		// with one key.
		if theirs, ok := asAgree(b.Record.Body); ok && theirs.Kind == KindAgreement && b.KeyID != first.KeyID {
			if !sameRefereeMembers(&theirs, &ag) {
				return bad("relied_on %s is an agreement that states another referee than the holder's", id)
			}
		}
		if side == other {
			counterpartLog = b.LogID
		}
		sides[id] = side
		carried[b.Digest] = b
	}
	// A record the report lists as not counted is not one the copy relies on,
	// whether or not its rows are listed.
	for _, n := range r.NotCounted {
		if _, ok := x.Book.ReliedOn[n.RecordID]; ok {
			return bad("relied_on %s is in not_counted", n.RecordID)
		}
	}
	// The agreement the copy is read against is a record its relied on ones
	// may cite.
	linked := maps.Clone(carried)
	linked[first.Digest] = first
	unchecked, err := verifyReliedLinks(linked, sideOf, ag.Role, first.Digest)
	if err != nil {
		return bad("%v", err)
	}
	// Rows under an unknown rows_state are checked as listed ones are.
	rowsCarried := r.RowsState == RowsListed || unknownState && len(r.Rows) > 0
	if rowsCarried {
		if err := verifyUncheckedLegs(x.Book.ReliedOn, carried, r.Rows, sideOf, termNames); err != nil {
			return bad("%v", err)
		}
	}
	var full *FullCopy
	if x.Book.Records != nil {
		f, err := verifyFullCopy(x, r, first, ag)
		if err != nil {
			return ReportRead{}, nil, err
		}
		full = &f
		// verifyFullCopy read every record of both books from seq 1.
		unchecked = nil
	}
	read.AgreementUnchecked = unchecked
	if !rowsCarried {
		return read, full, u.verdict(nil)
	}
	named := map[string]bool{}
	for _, row := range r.Rows {
		for _, src := range row.ReliedOn {
			side, ok := sides[src.Record]
			if !ok {
				return bad("row %q relies on %s, which relied_on does not carry", row.ID, src.Record)
			}
			if side != src.Side {
				return bad("row %q names %s as the %s's, and it is signed by the %s", row.ID, src.Record, src.Side, side)
			}
			named[src.Record] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(sides)) {
		if !named[id] {
			return bad("relied_on carries %s, on which no row relies", id)
		}
	}
	return read, full, u.verdict(nil)
}

// SellerMatches says whether a seller an intent names is the counterparty an
// agreement citing it names: the same key or, with no layer, both null.
func SellerMatches(s Seller, counterpartyKey Null[string]) bool {
	if s.Key.IsNull() != counterpartyKey.IsNull() {
		return false
	}
	return counterpartyKey.IsNull() || *s.Key.V == *counterpartyKey.V
}

var nonceHex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// verifyOpening is the checks of a keep copy's opening member: the copy is
// a keep copy; the agreement cites the intent by its digest; an intent that
// names a seller is a buyer's, as the agreement then is, and names the one
// the agreement binds (SellerMatches); an intent that holds opened_with is of
// the agreement's own side; and each opening carried hashes to its
// commitment: the seller's exactly the ones the intent commits to, and of
// opened_with any of them.
func verifyOpening(op ReportOpening, audience, dealID string, ag AgreeBody) error {
	if audience != dealprofile.AudienceKeep {
		return fmt.Errorf("the opening is carried on a keep copy only, not a %s copy", audience)
	}
	if err := Check(op.Intent); err != nil {
		return fmt.Errorf("the opening's intent: %w", err)
	}
	rec, err := Decode(op.Intent)
	if err != nil {
		return fmt.Errorf("the opening's intent: %w", err)
	}
	body, ok := rec.Body.(*IntentBody)
	if !ok || body.Seller == nil && body.OpenedWith == nil {
		return fmt.Errorf("the opening's intent names no seller and holds no opened_with")
	}
	if body.Seller != nil && ag.Role != RoleBuyer {
		return fmt.Errorf("the opening is the buyer's: this agreement is the seller's")
	}
	if body.OpenedWith != nil && body.PartyRole != ag.Role {
		return fmt.Errorf("the opening's intent is not of the agreement's side")
	}
	digest, err := Digest(op.Intent)
	if err != nil {
		return err
	}
	if ag.Intent == nil || ag.Intent.Digest != digest {
		return fmt.Errorf("the opening's intent %s is not the intent the agreement cites", digest)
	}
	if rec.Block.DealID != "" && rec.Block.DealID != dealID {
		return fmt.Errorf("the intent the agreement cites is another deal's")
	}
	if body.Seller != nil && !SellerMatches(*body.Seller, ag.CounterpartyKey) {
		return fmt.Errorf("the opening's intent names a seller by another key than the agreement's counterparty")
	}
	if err := openSeller(body.Seller, op.Seller); err != nil {
		return err
	}
	return openOpenedWith(body.OpenedWith, op.OpenedWith)
}

// openText checks that o opens commitment.
func openText(what string, o Opened, commitment string) error {
	if !nonceHex.MatchString(o.Nonce) {
		return fmt.Errorf("the %s opening's nonce is not 64 lowercase hex", what)
	}
	got, err := dealprofile.CommitText(o.Nonce, o.Text)
	if err != nil {
		return err
	}
	if got != commitment {
		return fmt.Errorf("the %s opening does not open the intent's %s commitment", what, what)
	}
	return nil
}

// openSeller checks the openings of an intent's seller: none when it names
// none, else the name and, exactly when it commits to one, the domain.
func openSeller(sealed *Seller, texts OpeningTexts) error {
	if sealed == nil {
		if texts != (OpeningTexts{}) {
			return fmt.Errorf("a seller opening is carried, and the intent names no seller")
		}
		return nil
	}
	if err := openText("name", texts.Name, sealed.NameCommitment); err != nil {
		return err
	}
	switch c, d := sealed.DomainCommitment, texts.Domain; {
	case c == "" && d != nil:
		return fmt.Errorf("a domain opening is carried, and the intent commits to no domain")
	case c != "" && d == nil:
		return fmt.Errorf("the intent commits to a domain and its opening is not carried")
	case d != nil:
		return openText("domain", *d, c)
	}
	return nil
}

// openOpenedWith checks each opening of an intent's opened_with that is
// carried. A value's text is never empty: one nobody gave is "not known"; and
// refundable's is yes, no or "not known".
func openOpenedWith(sealed *openedwith.With, texts *openedwith.Texts[Opened]) error {
	if texts == nil {
		return nil
	}
	if sealed == nil {
		return fmt.Errorf("an opened_with opening is carried, and the intent holds no opened_with")
	}
	for _, v := range []struct {
		what       string
		opened     *Opened
		commitment string
	}{
		{"deal_type", texts.DealType, sealed.DealType.Commitment},
		{"channel", texts.Channel, sealed.Channel.Commitment},
		{"rail", texts.Rail, sealed.Rail.Commitment},
		{"refundable", texts.Refundable, sealed.Refundable.Commitment},
	} {
		if v.opened == nil {
			continue
		}
		if err := openText(v.what, *v.opened, v.commitment); err != nil {
			return err
		}
		t := v.opened.Text
		if t == "" {
			return fmt.Errorf("the %s opening is empty: a value nobody gave is %q", v.what, openedwith.NotKnown)
		}
		if v.what == "refundable" && t != openedwith.RefundableYes && t != openedwith.RefundableNo && t != openedwith.NotKnown {
			return fmt.Errorf("the refundable opening is not yes, no or not known")
		}
	}
	return nil
}

// verifyUncheckedLegs is the checks of the relied-on refunds and remedy
// payments, which the payment check read none of (actionstate#3473): a refund
// reverses a payment leg the copy carries, of its signer's own book and under
// the refund's own terms leg, and a remedy names a row of the report. A row
// that a refund states or whose first remedy it is, and every row for a named
// record of the terms, relied on it before this rule, with or without the leg
// it reverses, and is not held to it.
func verifyUncheckedLegs(pairs map[string]json.RawMessage, carried map[string]BookRead, rows []ReportRow,
	sideOf map[string]string, named map[string]Named) error {
	byID := map[string]BookRead{}
	for _, leg := range carried {
		byID[leg.RecordID] = leg
	}
	for _, row := range rows {
		for _, src := range row.ReliedOn {
			leg, ok := byID[src.Record]
			if !ok {
				continue
			}
			body, ok := bodyOf[SettleBody](leg.Record.Body)
			if !ok || body == nil {
				continue
			}
			// Relied on before this rule, and read as it was then.
			if isNamedRecord(leg, carried, rows, sideOf, named) || slices.ContainsFunc(body.Statements, func(s StatementItem) bool { return s.Row == row.ID }) {
				continue
			}
			if body.RemedyFor != nil && !slices.ContainsFunc(rows, func(r ReportRow) bool { return r.ID == body.RemedyFor.Row }) {
				return fmt.Errorf("relied_on %s is a remedy for %q, which is no row of the report", leg.RecordID, body.RemedyFor.Row)
			}
			if body.Reverses == nil || isFirstRemedyOf(leg, carried, sideOf, row) {
				continue
			}
			bad := fmt.Errorf("the refund %s reverses %s, which this copy does not carry as a payment leg of the same side", leg.RecordID, body.Reverses.Digest)
			target, ok := carried[body.Reverses.Digest]
			if !ok || target.KeyID != leg.KeyID || target.LogID != leg.LogID {
				return bad
			}
			paid, ok := bodyOf[SettleBody](target.Record.Body)
			if !ok || paid == nil || paid.Reverses != nil || paid.RemedyFor != nil {
				return bad
			}
			if ref := termsRefOf(pairs[leg.RecordID]); ref == "" || ref != termsRefOf(pairs[target.RecordID]) {
				return bad
			}
		}
	}
	return nil
}

// isNamedRecord says leg is a named record of the terms (§4.4), which every
// row lists: the first carried record of the named side's book with the
// name's mark. A copy that carries no offer (named nil) names none, so any
// mark is read as a name there.
func isNamedRecord(leg BookRead, carried map[string]BookRead, rows []ReportRow, sideOf map[string]string, named map[string]Named) bool {
	for _, row := range rows {
		if !slices.ContainsFunc(row.ReliedOn, func(s ReportSource) bool { return s.Record == leg.RecordID }) {
			return false
		}
	}
	return slices.ContainsFunc(leg.Record.Block.Marks, func(mark string) bool {
		if n, ok := named[mark]; named != nil && (!ok || n.Side != sideOf[leg.KeyID]) {
			return false
		}
		for _, other := range carried {
			if other.KeyID == leg.KeyID && other.LogID == leg.LogID && other.Seq < leg.Seq && slices.Contains(other.Record.Block.Marks, mark) {
				return false
			}
		}
		return true
	})
}

// isFirstRemedyOf says leg is row's first remedy, which the row lists: of
// the owing side, and no carried record of its book before it is a remedy for
// the row.
func isFirstRemedyOf(leg BookRead, carried map[string]BookRead, sideOf map[string]string, row ReportRow) bool {
	if sideOf[leg.KeyID] != row.OwedBy || firstRemedy(1, func(int) Record { return leg.Record }, row.ID) != 0 {
		return false
	}
	for _, other := range carried {
		if other.KeyID == leg.KeyID && other.LogID == leg.LogID && other.Seq < leg.Seq &&
			firstRemedy(1, func(int) Record { return other.Record }, row.ID) == 0 {
			return false
		}
	}
	return true
}

// termsRefOf is the terms leg a book pair's settlement member answers, ""
// when it carries none.
func termsRefOf(pair json.RawMessage) string {
	var p struct {
		Record map[string]json.RawMessage `json:"record"`
	}
	var member settlementWire
	if json.Unmarshal(pair, &p) != nil || exactObject(p.Record[SettlementMember], reflect.TypeOf(member), true, "the settlement member") != nil ||
		json.Unmarshal(p.Record[SettlementMember], &member) != nil {
		return ""
	}
	return member.TermsRef
}
