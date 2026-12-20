// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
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
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	journal, err := st.DealJournal(ctx, dealID)
	if err != nil {
		return nil, libErr(err)
	}
	for _, rec := range journal {
		digest, err := xdealv1.Digest(rec)
		if err != nil || digest != ag.Intent.Digest {
			continue
		}
		raw, err := json.Marshal(rec)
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
	return nil, nil
}
