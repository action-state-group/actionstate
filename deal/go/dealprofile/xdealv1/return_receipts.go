// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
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
	case b.LogID != theirs.LogID || b.Seq > theirs.Counted || theirs.ForkAt > 0 && b.Seq >= theirs.ForkAt:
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
	theirs, _, err := countedWith(ctx, shelf, held, c.key, r.RestsOn.Counterparty.LogID)
	if err != nil {
		return nil, err
	}
	out := ReturnReceipts{Records: map[string]json.RawMessage{}}
	for _, t := range theirs {
		if c.check(t.rec.RecordID, t.pair, book.ReliedOn) == nil {
			out.Records[t.rec.RecordID] = t.pair
		}
	}
	if len(out.Records) == 0 {
		return nil, nil
	}
	return json.Marshal(out)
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
	if err := exactObject(ext, reflect.TypeOf(carried), false, "the extension"); err != nil {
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
	return ids, nil
}
