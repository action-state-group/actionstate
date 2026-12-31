// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// The seller's record that a return arrived, in the buyer's own copy
// (actionstate#4017). No row relies on it, so relied_on does not carry it;
// the buyer already holds it as the seller sent it, and no other copy gets
// it from here.

// StageReturnReceipts is the carried receipts read on their own
// (VerifyReturnReceipts).
const StageReturnReceipts = "return_receipts"

// ReturnReceiptsExtension is the bundle extension that carries them, on a
// buyer's keep copy only. It is a private x- kind (AAC REGISTRY §14): a
// reader that does not know it leaves it uninterpreted.
const ReturnReceiptsExtension = "x-deal-v1-return-receipts"

// ReturnReceipts is the extension: the seller's book pairs by record id.
type ReturnReceipts struct {
	Records map[string]json.RawMessage `json:"records"`
}

// returnReceipts is what a copy may carry receipts against, read from its
// sealed report and book.
type returnReceipts struct {
	r   Report
	key string
}

// receiptsOf reads the copy; ok is false for any copy that carries none: not
// a buyer's keep copy, or one that counts nothing of the seller's book.
func receiptsOf(r Report, agreement []byte) (returnReceipts, bool, error) {
	first, err := VerifyBook(agreement)
	if err != nil {
		return returnReceipts{}, false, err
	}
	ag, ok := asAgree(first.Record.Body)
	if !ok || ag.Role != RoleBuyer || ag.CounterpartyKey.V == nil || r.Audience != dealprofile.AudienceKeep || r.RestsOn.Counterparty == nil {
		return returnReceipts{}, false, nil
	}
	return returnReceipts{r: r, key: *ag.CounterpartyKey.V}, true, nil
}

// check is why pair, under id, is not a receipt this copy may carry.
func (c returnReceipts) check(id string, pair []byte, relied map[string]json.RawMessage) error {
	b, err := VerifyBook(pair)
	if err != nil {
		return err
	}
	theirs := c.r.RestsOn.Counterparty
	body, isPerform := bodyOf[PerformBody](b.Record.Body)
	act := ""
	if isPerform {
		act = body.Act
	}
	ok, buyers, _ := ReturnAct(act)
	switch {
	case b.RecordID != id:
		return fmt.Errorf("%s holds the record %s", id, b.RecordID)
	case b.Record.Block.DealID != c.r.DealID:
		return fmt.Errorf("%s is of deal %q, not the report's", id, b.Record.Block.DealID)
	case b.KeyID != c.key:
		return fmt.Errorf("%s is not signed by the agreement's counterparty_key", id)
	// A book forked at its first record is counted on the branch the holder's
	// agreement names (ForkAt 1 with records counted); at the last counted
	// position only Last is in the prefix.
	case b.LogID != theirs.LogID || b.Seq > theirs.Counted || theirs.ForkAt > 1 && b.Seq >= theirs.ForkAt || b.Seq == theirs.Counted && id != theirs.Last:
		return fmt.Errorf("%s is not in the counterparty's prefix the report rests on", id)
	case !ok || buyers:
		return fmt.Errorf("%s is not a seller's receipt of a return", id)
	case slices.ContainsFunc(c.r.NotCounted, func(n ReportNotCounted) bool { return n.RecordID == id }):
		return fmt.Errorf("%s is in not_counted", id)
	}
	if _, carried := relied[id]; carried {
		return fmt.Errorf("%s is already in relied_on", id)
	}
	return nil
}

// HeldReturnReceipts is the extension for the copy whose sealed report is r
// and whose book is book: every receipt of a return in the seller's counted
// prefix that relied_on does not already carry, as the shelf holds it. It is
// nil when there is none, or the copy is not a buyer's own.
func HeldReturnReceipts(ctx context.Context, shelf *evidencebook.Shelf, r Report, book ReportBook) ([]byte, error) {
	c, ok, err := receiptsOf(r, book.Agreement)
	if err != nil || !ok {
		return nil, err
	}
	held, err := shelf.HeldByDeal(ctx, r.DealID)
	if err != nil {
		return nil, err
	}
	// The prefix the sealed report rests on is the chain that ends at Last,
	// whichever branch of a forked book that is.
	byDigest := map[string]evidencebook.HeldRecord{}
	for _, h := range held {
		if h.SenderKey == c.key && h.LogID == r.RestsOn.Counterparty.LogID {
			byDigest[h.Digest] = h
		}
	}
	out := ReturnReceipts{Records: map[string]json.RawMessage{}}
	for id := r.RestsOn.Counterparty.Last; id != ""; {
		h, ok := byDigest[id]
		if !ok {
			break
		}
		if c.check(id, h.Record, book.ReliedOn) == nil {
			out.Records[id] = h.Record
		}
		delete(byDigest, id) // ends a chain that returns on itself
		id = h.Prev
	}
	if len(out.Records) == 0 {
		return nil, nil
	}
	return json.Marshal(out)
}

// oneChain is why the carried records cannot all be of one chain: two at one
// position, neighbours where the later does not follow the earlier, or two
// that name different agreements. No chain is carried, so nothing else is
// compared between records further apart.
func oneChain(records map[string]json.RawMessage) error {
	at := map[uint64]BookRead{}
	agreement := ""
	for _, id := range slices.Sorted(maps.Keys(records)) {
		b, err := VerifyBook(records[id])
		if err != nil {
			return err
		}
		if other, ok := at[uint64(b.Seq)]; ok {
			return fmt.Errorf("%s and %s are both at position %d", other.RecordID, id, b.Seq)
		}
		at[uint64(b.Seq)] = b
		if ref := b.Record.Block.AgreementRef; ref != nil {
			if agreement != "" && agreement != ref.Digest {
				return fmt.Errorf("%s names another agreement than the other records", id)
			}
			agreement = ref.Digest
		}
	}
	// The relations a record states itself: the record before it (at position 2,
	// the agreement), which must sit one place earlier where it is carried.
	// prev names a record digest, the header the record id before it.
	byDigest, byID := map[string]uint64{}, map[string]uint64{}
	for seq, b := range at {
		byDigest[b.Digest], byID[b.RecordID] = seq, seq
	}
	for seq, b := range at {
		if prev := b.Record.Block.Prev; prev != nil {
			ref := b.Record.Block.AgreementRef
			// Position 2 follows the agreement, and no later position does.
			if seq > 1 && ref != nil && (seq == 2) != (prev.Digest == ref.Digest) {
				return fmt.Errorf("%s does not follow its agreement", b.RecordID)
			}
			if where, ok := byDigest[prev.Digest]; ok && where != seq-1 {
				return fmt.Errorf("%s does not follow the record at position %d", b.RecordID, where)
			}
		}
		if where, ok := byID[b.Prev]; ok && where != seq-1 {
			return fmt.Errorf("%s does not follow the record at position %d", b.RecordID, where)
		}
		if last, ok := at[seq-1]; ok && !follows(last, b) {
			return fmt.Errorf("%s does not follow %s", b.RecordID, last.RecordID)
		}
	}
	return nil
}

// VerifyReturnReceipts checks the carried receipts ext against the copy they
// are in: report and section as VerifyReportBundle reads them. It returns the
// record ids, in order. A copy whose extension fails is invalid.
func VerifyReturnReceipts(report, section, ext []byte) ([]string, error) {
	read, err := VerifyReportBundle(report, section)
	if err != nil {
		return nil, err
	}
	bad := func(format string, args ...any) ([]string, error) {
		return nil, stageErr(StageReturnReceipts, "the return receipts: "+format, args...)
	}
	var x ReportBundle
	if err := strictUnmarshal(section, &x); err != nil {
		return bad("%v", err)
	}
	c, ok, err := receiptsOf(read.Report, x.Book.Agreement)
	if err != nil {
		return bad("%v", err)
	}
	if !ok {
		return bad("only a buyer's own copy that counts the seller's book carries them")
	}
	if err := checkText(ext); err != nil {
		return nil, err
	}
	var carried ReturnReceipts
	if err := strictUnmarshal(ext, &carried); err != nil {
		return bad("%v", err)
	}
	if err := exactAs(ext, ReturnReceipts{}, false, "the extension"); err != nil {
		return bad("%v", err)
	}
	if len(carried.Records) == 0 {
		return bad("the extension carries no record")
	}
	ids := slices.Sorted(maps.Keys(carried.Records))
	for _, id := range ids {
		if err := c.check(id, carried.Records[id], x.Book.ReliedOn); err != nil {
			return bad("%v", err)
		}
	}
	// Against relied_on too: what the copy already establishes of the
	// seller's book counts.
	all := maps.Clone(carried.Records)
	for id, pair := range x.Book.ReliedOn {
		if b, err := VerifyBook(pair); err == nil && b.LogID == c.r.RestsOn.Counterparty.LogID {
			all[id] = pair
		}
	}
	if err := oneChain(all); err != nil {
		return bad("%v", err)
	}
	return ids, nil
}
