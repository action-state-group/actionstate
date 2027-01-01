// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/approval-notice: the records that are and are not an
// approval notice, and how a notice is matched to the buyer's payments.
const approvalNoticeVectors = "../../../../testdata/deal-v1/approval-notice/"

func readNoticeVectors(t *testing.T, name string, into any) {
	t.Helper()
	raw, err := os.ReadFile(approvalNoticeVectors + name)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, into))
}

func TestApprovalNoticeRecords(t *testing.T) {
	var cases []struct {
		Name   string          `json:"name"`
		Valid  bool            `json:"valid"`
		Record json.RawMessage `json:"record"`
	}
	readNoticeVectors(t, "records.json", &cases)
	require.NotEmpty(t, cases)
	for _, c := range cases {
		err := Check([]byte(c.Record))
		if !c.Valid {
			assert.Error(t, err, c.Name)
			continue
		}
		require.NoError(t, err, c.Name)
		r, err := Decode(c.Record)
		require.NoError(t, err, c.Name)
		assert.Equal(t, PlacementJournal, PlacementOf(r), c.Name)
	}
}

func TestApprovalNoticeMatch(t *testing.T) {
	var v struct {
		Notice ApprovalNoticeBody `json:"notice"`
		Cases  []struct {
			Name     string          `json:"name"`
			Payments []NoticePayment `json:"payments"`
			Want     string          `json:"want"`
		} `json:"cases"`
	}
	readNoticeVectors(t, "match.json", &v)
	require.NotEmpty(t, v.Cases)
	for _, c := range v.Cases {
		assert.Equal(t, c.Want, MatchNotice(v.Notice, c.Payments), c.Name)
	}
}

func (d *paymentDeal) notice(t *testing.T, check byte, says string) Record {
	t.Helper()
	r := Record{Block: journalBlock(TypeApprovalNotice, "2026-11-01T10:10:00Z", true), Body: &ApprovalNoticeBody{
		Agreement: RefTo(mustDigest(t, d.buyerAg)), Check: *ref(check), Approval: *ref('d'), AmountMinor: 6000, Currency: fxCurrency, Says: says}}
	require.NoError(t, Check(r))
	return r
}

// withSignatures is the sent pair with a person_signatures member.
func withSignatures(t *testing.T, pair []byte, value string) []byte {
	t.Helper()
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(pair, &m))
	m["person_signatures"] = json.RawMessage(value)
	out, err := json.Marshal(m)
	require.NoError(t, err)
	return out
}

func TestSentApprovalNotice(t *testing.T) {
	d := newPaymentDeal(t, nil, true)
	pair := d.buyer.sendOfferWith(d.notice(t, 'c', SaysApprovedWithinLimit), nil)
	got, err := VerifySent(pair, nil)
	require.NoError(t, err)
	assert.Equal(t, d.buyer.key(), got.KeyID)
	_, err = VerifySent(withSignatures(t, pair, `[{"record_digest":"`+got.Digest+`"}]`), nil)
	require.NoError(t, err)
	_, err = VerifySent(withSignatures(t, d.offerPair, `[]`), nil)
	assert.Error(t, err, "only a notice's pair carries person signatures")
}

// The seller keeps a notice signed by the key its agreement names, about the
// buyer's agreement it holds, and reads it against the buyer's payments.
func TestApprovalNoticeReceived(t *testing.T) {
	d := newPaymentDeal(t, nil, true)
	d.seller.receive(d.offerPair, nil)
	notice := d.buyer.sendOfferWith(d.notice(t, '1', SaysApprovedWithinLimit), nil)

	_, err := d.seller.receiveRaw(notice, nil)
	require.ErrorIs(t, err, evidencebook.ErrRefused, "before the buyer's agreement is held")
	d.seller.receive(d.buyerAgPair, nil)
	stranger := newParty(t, "adjudicator").sendOfferWith(d.notice(t, '1', SaysApprovedWithinLimit), nil)
	_, err = d.seller.receiveRaw(stranger, nil)
	require.ErrorIs(t, err, evidencebook.ErrRefused, "another key")
	assert.True(t, d.seller.receive(notice, nil).Record.Stored)

	var legs [][]byte
	leg := func(body *SettleBody, member map[string]any) []byte {
		pair := d.leg(t, true, body, member)
		legs = append(legs, pair)
		return pair
	}
	read := func() []NoticeRead {
		var counted [][]byte
		prefix, err := d.seller.shelf.CountedPrefix(t.Context(), d.buyer.key(), d.buyerLog)
		require.NoError(t, err)
		for _, l := range legs {
			if b, err := VerifyBook(l); assert.NoError(t, err) && b.Seq <= prefix.Size {
				counted = append(counted, l)
			}
		}
		checks := map[string]PaymentResult{"paid_as_agreed": d.check(t, counted...)}
		got, ok, err := ReadApprovalNotices(t.Context(), d.seller.shelf, fxDealID, d.buyer.key(), nil, checks)
		require.NoError(t, err)
		require.True(t, ok)
		return got
	}
	got := read()
	require.Len(t, got, 1)
	assert.Equal(t, NoticeNoPayment, got[0].Payment)
	assert.Equal(t, SignatureNone, got[0].Signature)
	assert.False(t, got[0].Differs)

	// A payment ahead of the record before it is not counted yet.
	paid := leg(payerBody(), d.payerMember("failed", "6000"))
	paidDigest := RefTo(mustDigest(t, d.buyerLast))
	refund := payerBody()
	refund.Supersedes, refund.Reverses = &paidDigest, &paidDigest
	refunded := leg(refund, d.payerMember("settled", "6000"))
	d.seller.receive(refunded, nil)
	assert.Equal(t, NoticeNoPayment, read()[0].Payment)
	// A refund that says it supersedes the payment replaces nothing.
	d.seller.receive(paid, nil)
	assert.Equal(t, NoticePaymentFailed, read()[0].Payment)
	// Nor does a leg the payment check does not read; one that reads it does.
	again := payerBody()
	again.Supersedes = &paidDigest
	d.seller.receive(leg(again, d.payerMember("done", "6000")), nil)
	assert.Equal(t, NoticePaymentFailed, read()[0].Payment)
	fixed := payerBody()
	fixed.Supersedes = &paidDigest
	d.seller.receive(leg(fixed, d.payerMember("settled", "6000")), nil)
	assert.Equal(t, NoticePaymentRecorded, read()[0].Payment)
	// With no payment check run, nothing is said of a payment.
	none, ok, err := ReadApprovalNotices(t.Context(), d.seller.shelf, fxDealID, d.buyer.key(), nil, nil)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, NoticeNotRead, none[0].Payment)

	// A second, different statement about the same check is kept beside it.
	second := d.buyer.sendOfferWith(d.notice(t, '1', SaysApprovedOrAllowed), nil)
	sent, err := VerifySent(second, nil)
	require.NoError(t, err)
	d.seller.receive(withSignatures(t, second, `[{"record_digest":"`+sent.Digest+`"}]`), nil)
	// A member that is no list of signatures names no signature of this one.
	d.seller.receive(d.buyer.sendOfferWith(d.notice(t, '2', SaysApprovedOrAllowed), nil), nil)
	garbled := withSignatures(t, d.buyer.sendOfferWith(d.notice(t, '3', SaysApprovedOrAllowed), nil), `"garbage"`)
	d.seller.receive(garbled, nil)
	got = read()
	require.Len(t, got, 4)
	for _, n := range got {
		first := n.Notice.Check == *ref('1')
		assert.Equal(t, first, n.Differs)
		want := SignatureNone
		if first && n.Notice.Says == SaysApprovedOrAllowed {
			want = SignatureNotChecked
		}
		assert.Equal(t, want, n.Signature)
	}
}

// The admission of a notice, as a holder transcript (TestHolderTranscripts),
// so Rust and Python run the same receives.
func testApprovalNoticeAdmitted(t *testing.T) {
	d := newPaymentDeal(t, nil, true)
	d.seller.receive(d.offerPair, nil)
	notice := d.buyer.sendOfferWith(d.notice(t, '1', SaysApprovedWithinLimit), nil)
	_, err := d.seller.receiveRaw(notice, nil)
	require.ErrorIs(t, err, evidencebook.ErrRefused, "before the buyer's agreement is held")
	d.seller.receive(d.buyerAgPair, nil)
	stranger := newParty(t, "adjudicator").sendOfferWith(d.notice(t, '1', SaysApprovedWithinLimit), nil)
	_, err = d.seller.receiveRaw(stranger, nil)
	require.ErrorIs(t, err, evidencebook.ErrRefused, "another key")
	assert.True(t, d.seller.receive(notice, nil).Record.Stored)
	assert.True(t, d.seller.receive(notice, nil).Record.Duplicate)
	second := d.buyer.sendOfferWith(d.notice(t, '2', SaysApprovedOrAllowed), nil)
	sent, err := VerifySent(second, nil)
	require.NoError(t, err)
	assert.True(t, d.seller.receive(withSignatures(t, second, `[{"record_digest":"`+sent.Digest+`"}]`), nil).Record.Stored)
	_, err = d.seller.receiveRaw(withSignatures(t, d.offerPair, `[]`), nil)
	require.Error(t, err, "only a notice's pair carries person signatures")
}

// A party's agreement held because we ruled on the deal as its adjudicator was
// not paired with ours: a notice about one that states another backup is
// refused (actionstate#668).
func testApprovalNoticeOfAnotherReferee(t *testing.T) {
	d := newPaymentDeal(t, nil, true)
	d.seller.receive(d.offerPair, nil)
	rb := journalBlock(TypeRuling, "2026-11-13T10:00:00Z", true)
	rb.Seq = 1
	ruling := Record{Block: rb, Body: &RulingBody{Row: "as_described", Keys: RulingKeys{Buyer: d.buyer.key(), Seller: d.seller.key()},
		Against: Some(RoleSeller), Value: ValueNotMet, Read: RulingRead{Buyer: NullOf[string](), Seller: Some(d.sellerAgID)},
		Forum: fxForum, RulesDigest: fxAdjudicator.RulesDigest, Final: false}}
	d.seller.seal(CaseLogID(d.offerDigest, d.seller.key()), ruling)

	body := *d.buyerAg.Body.(*AgreeBody)
	adjudicator, backup := fxAdjudicator, fxAdjudicator
	adjudicator.KeyID, backup.KeyID = d.seller.key(), newParty(t, "backup").key()
	body.Adjudicator, body.BackupAdjudicator = Some(adjudicator), Some(backup)
	body.AdjudicatorStatement, body.BackupAdjudicatorStatement = stated(), stated()
	body.OwnTies = &OwnTies{Adjudicator: "none", BackupAdjudicator: Some("none")}
	other := Record{Block: d.buyerAg.Block, Body: &body}
	_, otherPair := d.buyer.seal("deal/"+hex.EncodeToString(seed("another referee")[:16]), other)
	assert.True(t, d.seller.receive(otherPair, nil).Record.Stored)

	notice := d.notice(t, '1', SaysApprovedWithinLimit)
	notice.Body.(*ApprovalNoticeBody).Agreement = RefTo(mustDigest(t, other))
	_, err := d.seller.receiveRaw(d.buyer.sendOfferWith(notice, nil), nil)
	require.ErrorIs(t, err, evidencebook.ErrRefused)
}
