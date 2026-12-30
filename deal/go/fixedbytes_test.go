// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The files of testdata/fixedbytes pin the bytes this package writes from
// fixed inputs (actionstate#3962). Its README says which release each came
// from. A difference here is a change to signed or digested bytes.

func fixedInput(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "fixedbytes", name))
	require.NoError(t, err)
	return raw
}

// fixed compares got with the checked-in file, byte for byte.
// FIXEDBYTES_OUT=<dir> also writes what was got there, to make the files from
// the released code; the comparison runs either way.
func fixed(t *testing.T, name string, got []byte) {
	t.Helper()
	// Read before writing, so that FIXEDBYTES_OUT naming the fixture folder
	// cannot make the comparison pass; a missing file is written, then fails.
	want, err := os.ReadFile(filepath.Join("testdata", "fixedbytes", name))
	if out := os.Getenv("FIXEDBYTES_OUT"); out != "" {
		to, err := os.Stat(out)
		require.NoError(t, err)
		fixtures, err := os.Stat(filepath.Join("testdata", "fixedbytes"))
		require.NoError(t, err)
		require.False(t, os.SameFile(to, fixtures), "FIXEDBYTES_OUT must not be the fixture folder")
		require.NoError(t, os.WriteFile(filepath.Join(out, name), got, 0o644))
	}
	assert.NoError(t, err)
	assert.Equal(t, string(want), string(got), name)
}

// journalPayload is the bytes the journal holds under digest.
func (p *side) journalPayload(digest string) []byte {
	p.t.Helper()
	j, records, err := p.store.journalRecords(p.t.Context())
	require.NoError(p.t, err)
	for _, r := range records {
		for _, c := range r.Header.PayloadCommitments {
			if c == digest {
				payload, err := j.ResolvePayload(p.t.Context(), r.RecordID, c)
				require.NoError(p.t, err)
				return payload
			}
		}
	}
	p.t.Fatalf("the journal holds no %s", digest)
	return nil
}

func fixedOffer(t *testing.T, sellerKey string) xdealv1.ProposeBody {
	t.Helper()
	var body xdealv1.ProposeBody
	require.NoError(t, json.Unmarshal(bytes.Replace(fixedInput(t, "offer.input.json"), []byte("SELLER_KEY"), []byte(sellerKey), 1), &body))
	return body
}

// digests is the named digests and ids of one run, as one file.
func digests(t *testing.T, name string, m map[string]string) {
	t.Helper()
	raw, err := json.MarshalIndent(m, "", "  ")
	require.NoError(t, err)
	fixed(t, name, raw)
}

// One deal from offer to settlement: every record payload and pair below is
// a function of the fixed inputs, keys, clock and random streams.
func TestFixedBytesOfADeal(t *testing.T) {
	ctx := t.Context()
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	ids := map[string]string{}

	offer, err := buyer.store.Offer(ctx, fixedOffer(t, seller.keyID()), "offer-1")
	require.NoError(t, err)
	ids["deal_id"], ids["offer"] = offer.DealID, offer.Digest
	fixed(t, "offer.payload.json", offer.Payload)
	fixed(t, "offer.pair.json", offer.Pair)
	leg, err := offerTermsLeg(offer.Payload)
	require.NoError(t, err)
	fixed(t, "offer.terms-leg.json", leg)
	require.NoError(t, buyer.store.MarkWritten(ctx, offer))
	seller.receiveSent(offer.Pair, nil)
	held, err := seller.store.HeldOffer(ctx, offer.Digest)
	require.NoError(t, err)
	assert.Equal(t, string(offer.Payload), mustPayload(t, held.Record), "the reader keeps the open owed members it does not know")

	for _, p := range []*side{seller, buyer} {
		a, err := ParseAdmission(fixedInput(t, "engine-output.input.json"), p.now)
		require.NoError(t, err)
		admit, err := p.store.Admit(ctx, offer.DealID, a)
		require.NoError(t, err)
		ids[p.name+"_admit"] = admit
		fixed(t, p.name+".admit.payload.json", p.journalPayload(admit))
		ag, err := p.store.Agree(ctx, p.cadence, offer.Digest, AgreeOptions{})
		require.NoError(t, err)
		ids[p.name+"_agreement"] = ag.Digest
		fixed(t, p.name+".agreement.pair.json", ag.Pair)
		if p == seller {
			buyer.receiveAgreement(ag)
		} else {
			seller.receiveAgreement(ag)
		}
	}

	// The journal: a check and its verdict (nonces from Config.Random), a
	// local-only step kept unread, and the person's approval.
	seller.tick()
	card := nonceOf("fixed card")
	checked, err := seller.store.Check(ctx, offer.DealID, CheckIn{
		Check:   xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit"}, PaymentRef: "réf-台-ü✓"},
		Verdict: passVerdict(card)})
	require.NoError(t, err)
	ids["check"], ids["verdict"] = checked.Check, checked.Verdict
	fixed(t, "check.payload.json", seller.journalPayload(checked.Check))
	fixed(t, "verdict.payload.json", seller.journalPayload(checked.Verdict))
	seller.tick()
	approved, err := seller.store.SealJournal(ctx, offer.DealID, approvalStep(checked.Verdict, card, nonceOf("fixed said")))
	require.NoError(t, err)
	ids["approval"] = approved[0].Digest
	fixed(t, "approval.payload.json", seller.journalPayload(approved[0].Digest))

	local := bytes.TrimSpace(fixedInput(t, "local-step.input.json"))
	kept, err := seller.store.SealJournal(ctx, offer.DealID, JournalStep{Kind: "card", Build: func(StepFacts) (StepParts, error) {
		return StepParts{Local: local}, nil
	}})
	require.NoError(t, err)
	ids["local_step"] = kept[0].Digest
	steps, err := seller.store.Steps(ctx, offer.DealID)
	require.NoError(t, err)
	fixed(t, "local-step.stored.json", steps[len(steps)-1].Local)

	// The deal book: an act, a statement and what the seller received.
	seller.tick()
	act, err := seller.store.Perform(ctx, offer.DealID, PerformIn{Check: checked.Check, Act: "deliver", Observed: "carrier_scan"})
	require.NoError(t, err)
	ids["perform"] = act.Digest
	fixed(t, "perform.pair.json", act.Pair)
	seller.tick()
	said, err := seller.store.Statement(ctx, offer.DealID, StatementIn{Statements: []xdealv1.StatementItem{{Row: "delivered", Value: "met"}}})
	require.NoError(t, err)
	ids["statement"] = said.Digest
	fixed(t, "statement.pair.json", said.Pair)
	seller.tick()
	got, err := seller.store.Settle(ctx, offer.DealID, SettleIn{Status: LegSettled, Received: 9007199254740891, ReceiveFee: 100,
		PaymentRef: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"zahlung-ü-台-🪔","origin":"https://shop.example"}`)})
	require.NoError(t, err)
	ids["settle"] = got.Digest
	fixed(t, "settle.pair.json", got.Pair)
	d, err := seller.store.Deal(ctx, offer.DealID)
	require.NoError(t, err)
	member, err := seller.store.SettlementAt(ctx, d, int(got.Seq))
	require.NoError(t, err)
	fixed(t, "settle.leg.json", member)

	digests(t, "deal.digests.json", ids)
}

func mustPayload(t *testing.T, r xdealv1.Record) string {
	t.Helper()
	payload, _, err := xdealv1.Encode(r)
	require.NoError(t, err)
	return string(payload)
}

func TestFixedBytesOfACancellationAndADecline(t *testing.T) {
	ctx := t.Context()
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	offer, err := buyer.store.Offer(ctx, fixedOffer(t, seller.keyID()), "offer-1")
	require.NoError(t, err)
	require.NoError(t, buyer.store.MarkWritten(ctx, offer))
	seller.receiveSent(offer.Pair, nil)

	seller.tick()
	declined, err := seller.store.DeclineOffer(ctx, offer.Digest, xdealv1.ReasonNotSel, "decline-1")
	require.NoError(t, err)
	fixed(t, "decline.payload.json", declined.Payload)
	fixed(t, "decline.pair.json", declined.Pair)

	buyer.tick()
	cancelled, err := buyer.store.CancelOffer(ctx, offer.Digest, "cancel-1")
	require.NoError(t, err)
	fixed(t, "cancellation.payload.json", cancelled.Payload)
	fixed(t, "cancellation.pair.json", cancelled.Pair)
	digests(t, "cancel-decline.digests.json", map[string]string{"decline": declined.Digest, "cancellation": cancelled.Digest})
}

func TestFixedOrderCommitment(t *testing.T) {
	got, err := OrderCommitment(strings.Repeat("1f", 32), strings.Repeat("e0", 32))
	require.NoError(t, err)
	fixed(t, "order-commitment.txt", []byte(got))

	_, err = OrderCommitment(strings.Repeat("1F", 32), strings.Repeat("e0", 32))
	assert.EqualError(t, err, "an order commitment's nonce is 64 lower-case hex characters")
}

// Numbers are integers within ±(2^53-1), in open members too: a float or a
// larger integer is refused, not rounded. The unsafe integer's path is left
// out of the match: v0.47.0 does not name it.
func TestFixedBytesRefuseNumbers(t *testing.T) {
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	for owed, want := range map[string]string{
		`{"x":0.1}`:              "a float at $.body.terms_rows.rows[1].owed.x; numbers are integers",
		`{"x":9007199254740992}`: "not JCS-serializable: unsafe integer at ",
	} {
		body := fixedOffer(t, seller.keyID())
		body.TermsRows.Rows[1].Owed = json.RawMessage(owed)
		_, err := buyer.store.Offer(t.Context(), body, owed)
		assert.ErrorContains(t, err, "the offer does not pass the x-deal-v1 checks: [canonicalization] "+want)
	}
}

// What the readers refuse: a member a record's type does not name is not
// kept, it stops the read. ParseAdmission reads the engine's object
// leniently (the unknown members of engine-output.input.json are dropped
// from the pinned admit) and the admit body inside it strictly.
func TestFixedBytesRefuseUnknownMembers(t *testing.T) {
	pair := fixedInput(t, "offer.pair.json")
	_, err := xdealv1.VerifySent(pair, nil)
	require.NoError(t, err)
	_, err = xdealv1.VerifySent(bytes.Replace(pair, []byte(`{`), []byte(`{"x_unknown":1,`), 1), nil)
	assert.ErrorContains(t, err, `unknown field "x_unknown"`)

	payload := fixedInput(t, "offer.payload.json")
	_, err = xdealv1.Decode(payload)
	require.NoError(t, err)
	_, err = xdealv1.Decode(bytes.Replace(payload, []byte(`"role":`), []byte(`"x_unknown":1,"role":`), 1))
	assert.ErrorContains(t, err, `unknown field "x_unknown"`)

	engine := bytes.Replace(fixedInput(t, "engine-output.input.json"), []byte(`"outcome":`), []byte(`"x_unknown":1,"outcome":`), 1)
	_, err = ParseAdmission(engine, newSide(t, "buyer").now)
	assert.EqualError(t, err, `input's admit is not an x-deal-v1 admit body: xdealv1: a admit body: json: unknown field "x_unknown"`)
}

// Further flows of testdata/fixedbytes (actionstate#3962). Every input and
// random stream is fixed; no Lightning preimage is used or written.

// fixedAdmit seals the admission of the fixed engine output.
func (p *side) fixedAdmit(dealID string) {
	p.t.Helper()
	a, err := ParseAdmission(fixedInput(p.t, "engine-output.input.json"), p.now)
	require.NoError(p.t, err)
	_, err = p.store.Admit(p.t.Context(), dealID, a)
	require.NoError(p.t, err)
}

// fixedDeal is an agreed deal on flows-offer.input.json, each side holding
// the other's agreement and stamp proof, so either side's first act passes
// the gate.
type fixedDeal struct {
	buyer, seller, adjudicator *side
	id, offer                  string
	// buyerAgreement is the buyer's, the one a ruling is read against.
	buyerAgreement Agreement
}

func newFixedDeal(t *testing.T) fixedDeal {
	t.Helper()
	ctx := t.Context()
	f := fixedDeal{buyer: newSide(t, "buyer"), seller: newSide(t, "seller"), adjudicator: newSide(t, "adjudicator")}
	raw := bytes.Replace(fixedInput(t, "flows-offer.input.json"), []byte("SELLER_KEY"), []byte(f.seller.keyID()), 1)
	raw = bytes.Replace(raw, []byte("ADJUDICATOR_KEY"), []byte(f.adjudicator.keyID()), 1)
	var body xdealv1.ProposeBody
	require.NoError(t, json.Unmarshal(raw, &body))
	offer, err := f.buyer.store.Offer(ctx, body, "offer-1")
	require.NoError(t, err)
	require.NoError(t, f.buyer.store.MarkWritten(ctx, offer))
	f.id, f.offer = offer.DealID, offer.Digest
	f.seller.receiveSent(offer.Pair, nil)
	f.seller.fixedAdmit(f.id)
	sa, err := f.seller.store.Agree(ctx, f.seller.cadence, offer.Digest, AgreeOptions{})
	require.NoError(t, err)
	f.buyer.receiveAgreement(sa)
	f.buyer.fixedAdmit(f.id)
	f.buyerAgreement, err = f.buyer.store.Agree(ctx, f.buyer.cadence, offer.Digest, AgreeOptions{})
	require.NoError(t, err)
	f.seller.receiveAgreement(f.buyerAgreement)
	f.seller.tick()
	again, err := f.seller.store.Agree(ctx, f.seller.cadence, offer.Digest, AgreeOptions{})
	require.NoError(t, err)
	proof := again.StampProof
	_, err = f.buyer.shelf.Receive(ctx, again.Pair, &proof)
	require.NoError(t, err)
	return f
}

// pinLeg pins a leg's pair and the settlement member its Capsule carries.
func (p *side) pinLeg(dealID, name string, leg Acted) {
	p.t.Helper()
	fixed(p.t, name+".pair.json", leg.Pair)
	d, err := p.store.Deal(p.t.Context(), dealID)
	require.NoError(p.t, err)
	member, err := p.store.SettlementAt(p.t.Context(), d, int(leg.Seq))
	require.NoError(p.t, err)
	fixed(p.t, name+".member.json", member)
}

func (p *side) lastStepLocal(dealID string, n int64) []byte {
	p.t.Helper()
	steps, err := p.store.Steps(p.t.Context(), dealID)
	require.NoError(p.t, err)
	for _, s := range steps {
		if s.N == n {
			return s.Local
		}
	}
	p.t.Fatalf("no step %d", n)
	return nil
}

func TestFixedBytesOfADisputeAndAChallenge(t *testing.T) {
	ctx := t.Context()
	f := newFixedDeal(t)
	buyer, seller := f.buyer, f.seller
	ids := map[string]string{}

	buyer.tick()
	claim, err := buyer.store.Statement(ctx, f.id, StatementIn{Statements: []xdealv1.StatementItem{{Row: "delivered", Value: "not_met"}}})
	require.NoError(t, err)
	fixed(t, "dispute.claim.pair.json", claim.Pair)
	buyer.tick()
	opened, err := buyer.store.Dispute(ctx, f.id, DisputeIn{Row: "delivered", Forum: "auto:ref"})
	require.NoError(t, err)
	ids["dispute"] = opened.Digest
	fixed(t, "dispute.pair.json", opened.Pair)

	// The seller holds the dispute, with the buyer's stamp proof, and answers.
	buyer.tick()
	_, err = buyer.cadence.Stamp(ctx, buyer.now)
	require.NoError(t, err)
	read, err := xdealv1.VerifyBook(f.buyerAgreement.Pair)
	require.NoError(t, err)
	proof, err := buyer.cadence.StampProof(ctx, read.RecordID, 0, evidencebook.AudienceCounterparty)
	require.NoError(t, err)
	_, err = seller.shelf.Receive(ctx, opened.Pair, &proof)
	require.NoError(t, err)
	seller.tick()
	answer, err := seller.store.Statement(ctx, f.id, StatementIn{Dispute: opened.Digest,
		Statements: []xdealv1.StatementItem{{Row: "delivered", Value: "met"}}})
	require.NoError(t, err)
	ids["answer"] = answer.Digest
	fixed(t, "dispute.answer.pair.json", answer.Pair)

	buyer.tick()
	withdrawn, err := buyer.store.WithdrawDispute(ctx, f.id, WithdrawIn{Row: "delivered"})
	require.NoError(t, err)
	ids["withdrawal"] = withdrawn.Digest
	fixed(t, "dispute.withdrawal.pair.json", withdrawn.Pair)

	// The adjudicator's ruling is this package's input, not one of its
	// writes: it is sealed here on a case made from the deal's own records.
	aread, err := xdealv1.VerifyBook(f.buyerAgreement.Pair)
	require.NoError(t, err)
	dread, err := xdealv1.VerifyBook(opened.Pair)
	require.NoError(t, err)
	c := xdealv1.Case{DealID: f.id, Row: "delivered", Keys: xdealv1.RulingKeys{Buyer: buyer.keyID(), Seller: seller.keyID()},
		Read:      xdealv1.RulingRead{Buyer: xdealv1.Some(dread.RecordID), Seller: xdealv1.NullOf[string]()},
		Agreement: aread.Record, Forum: "auto:ref", RulesDigest: strings.Repeat("b", 64),
		LogID: xdealv1.CaseLogID(f.offer, f.adjudicator.keyID())}
	f.adjudicator.now = buyer.now.Add(60e9)
	ruling, err := xdealv1.SealRuling(ctx, f.adjudicator.shelf, c, c.RulingOf("not_met", xdealv1.Some(xdealv1.RoleSeller), nil, true, ""), f.adjudicator.now)
	require.NoError(t, err)
	_, err = buyer.shelf.Receive(ctx, ruling.Pair, nil)
	require.NoError(t, err)
	ids["ruling"] = ruling.Digest

	buyer.now = f.adjudicator.now
	buyer.tick()
	challenge, err := buyer.store.Challenge(ctx, f.id, ChallengeIn{Ruling: ruling.Digest, GroundsCommitment: strings.Repeat("8", 64)})
	require.NoError(t, err)
	ids["challenge"] = challenge.Digest
	fixed(t, "dispute.challenge.pair.json", challenge.Pair)
	digests(t, "dispute.digests.json", ids)
}

// pay readies, sends and returns a payment of the buyer: the check, the send
// and the local step the send stored.
func (p *side) pay(dealID, label string) (check string, sent PaymentSent, stepN int64) {
	p.t.Helper()
	check = paidCheck(p.t, p, dealID, label)
	sent, err := p.store.SendPayment(p.t.Context(), dealID, SendIn{Check: check, PaymentRef: lnRef,
		Producer: map[string]any{"name": "fixed bytes", "version": "1", "commit": strings.Repeat("9", 40)},
		Step: func(f StepFacts, _ *xdealv1.ActAuthorization, amount int64, currency string) (json.RawMessage, string, error) {
			stepN = f.N
			local, err := json.Marshal(map[string]any{"kind": "act", "at": f.At, "amount_minor": amount, "currency": currency})
			return local, "", err
		}})
	require.NoError(p.t, err)
	p.tick()
	return check, sent, stepN
}

func closedStep(json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{"kind":"act","amount_minor":null,"x":"Zürich ✓ <&>"}`), nil
}

func TestFixedBytesOfPaymentsAndRefunds(t *testing.T) {
	ctx := t.Context()
	f := newFixedDeal(t)
	buyer, seller := f.buyer, f.seller
	ids := map[string]string{}

	// Settled.
	check, sent, n := buyer.pay(f.id, "settled")
	ids["check"], ids["evidence"] = check, sent.Evidence
	fixed(t, "payment.sent-evidence.payload.json", buyer.journalPayload(sent.Evidence))
	fixed(t, "payment.sent-step.json", buyer.lastStepLocal(f.id, n))
	send, err := buyer.store.SendOf(ctx, f.id, check)
	require.NoError(t, err)
	fixed(t, "payment.send-ref.json", send.RefJSON)
	routing := int64(3)
	paid, err := buyer.store.Settle(ctx, f.id, SettleIn{Check: check, Status: LegSettled, PaymentRef: lnRef, RoutingFee: &routing,
		Rail: xdealv1.RailSimulated, CounterpartyClass: xdealv1.ClassShopPreauth})
	require.NoError(t, err)
	ids["paid"] = paid.Digest
	buyer.pinLeg(f.id, "payment.settled", paid)

	// Failed: the send's step is rewritten.
	buyer.tick()
	check, sent, n = buyer.pay(f.id, "failed")
	ids["failed_evidence"] = sent.Evidence
	failed, err := buyer.store.Settle(ctx, f.id, SettleIn{Check: check, Status: LegFailed, PaymentRef: lnRef, CloseStep: closedStep})
	require.NoError(t, err)
	ids["failed"] = failed.Digest
	buyer.pinLeg(f.id, "payment.failed", failed)
	fixed(t, "payment.failed-step.json", buyer.lastStepLocal(f.id, n))

	// A run that stopped after the leg: CloseSend alone closes the send.
	buyer.tick()
	check, _, n = buyer.pay(f.id, "closed")
	stop := errors.New("the process died")
	afterLegSealedHook = func() error { return stop }
	t.Cleanup(func() { afterLegSealedHook = nil })
	_, err = buyer.store.Settle(ctx, f.id, SettleIn{Check: check, Status: LegFailed, PaymentRef: lnRef})
	require.ErrorIs(t, err, stop)
	afterLegSealedHook = nil
	d, err := buyer.store.Deal(ctx, f.id)
	require.NoError(t, err)
	book, err := buyer.store.OwnBook(ctx, d)
	require.NoError(t, err)
	leg, err := xdealv1.Digest(book[len(book)-1])
	require.NoError(t, err)
	require.NoError(t, buyer.store.CloseSend(ctx, f.id, check, leg, LegFailed, closedStep))
	send, err = buyer.store.SendOf(ctx, f.id, check)
	require.NoError(t, err)
	ids["closed_leg"] = send.Leg
	fixed(t, "payment.closed-step.json", buyer.lastStepLocal(f.id, n))

	// The refund of the settled payment. The seller records what it received,
	// then pays it back on a cancel check.
	seller.now = buyer.now
	seller.tick()
	received, err := seller.store.Settle(ctx, f.id, payeeIn(LegSettled))
	require.NoError(t, err)
	ids["received"] = received.Digest
	seller.pinLeg(f.id, "refund.receipt", received)
	_, err = seller.store.SealJournal(ctx, f.id, JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("seller intent"), "allowed": []any{"cancel"}}}}, nil
	}})
	require.NoError(t, err)
	amount, card := int64(6000), nonceOf("refund card")
	seller.tick()
	checked, err := seller.store.Check(ctx, f.id, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "cancel", AmountMinor: &amount, Currency: "USD"}},
		Verdict: passVerdict(card)})
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, f.id, approvalStep(checked.Verdict, card, nonceOf("refund said")))
	require.NoError(t, err)
	seller.tick()
	back := json.RawMessage(`{"type":"ln.payment_hash","value":"` + strings.Repeat("7", 64) + `"}`)
	refundSent, err := seller.store.SendPayment(ctx, f.id, SendIn{Check: checked.Check, Reverses: received.Digest, PaymentRef: back})
	require.NoError(t, err)
	ids["refund_evidence"] = refundSent.Evidence
	fixed(t, "refund.sent-evidence.payload.json", seller.journalPayload(refundSent.Evidence))
	seller.tick()
	refund, err := seller.store.Settle(ctx, f.id, SettleIn{Check: checked.Check, Reverses: received.Digest, Status: LegSettled, PaymentRef: back})
	require.NoError(t, err)
	ids["refund_paid"] = refund.Digest
	seller.pinLeg(f.id, "refund.paid", refund)

	// And the buyer's receipt of it, which reverses the leg it paid.
	buyer.now = seller.now
	buyer.tick()
	got, err := buyer.store.Settle(ctx, f.id, SettleIn{Reverses: paid.Digest, Status: LegSettled, Received: 6000, PaymentRef: back})
	require.NoError(t, err)
	ids["refund_received"] = got.Digest
	buyer.pinLeg(f.id, "refund.received", got)
	digests(t, "payment.digests.json", ids)
}

func TestFixedBytesOfAPendingReceiptThenSettled(t *testing.T) {
	ctx := t.Context()
	f := newFixedDeal(t)
	f.seller.tick()
	pending, err := f.seller.store.Settle(ctx, f.id, payeeIn(LegPending))
	require.NoError(t, err)
	f.seller.pinLeg(f.id, "receipt.pending", pending)
	f.seller.tick()
	in := payeeIn(LegSettled)
	in.Supersedes = pending.Digest
	settled, err := f.seller.store.Settle(ctx, f.id, in)
	require.NoError(t, err)
	f.seller.pinLeg(f.id, "receipt.superseding", settled)
}

func TestFixedBytesOfASealInBook(t *testing.T) {
	f := newFixedDeal(t)
	f.buyer.tick()
	sealed, err := f.buyer.store.SealInBook(t.Context(), f.id, BookRecord{
		Body:  xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "delivered", Value: "met"}}},
		Marks: []string{},
	})
	require.NoError(t, err)
	fixed(t, "seal-in-book.pair.json", sealed.Pair)
	digests(t, "seal-in-book.digests.json", map[string]string{"record_id": sealed.RecordID, "digest": sealed.Digest})
}

func TestFixedBytesOfACounterOffer(t *testing.T) {
	ctx := t.Context()
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	offer, err := buyer.store.Offer(ctx, fixedOffer(t, seller.keyID()), "offer-1")
	require.NoError(t, err)
	require.NoError(t, buyer.store.MarkWritten(ctx, offer))
	seller.receiveSent(offer.Pair, nil)

	raw := bytes.Replace(fixedInput(t, "counter-offer.input.json"), []byte("BUYER_KEY"), []byte(buyer.keyID()), 1)
	var body xdealv1.ProposeBody
	require.NoError(t, json.Unmarshal(bytes.Replace(raw, []byte("OFFER_DIGEST"), []byte(offer.Digest), 1), &body))
	seller.tick()
	counter, err := seller.store.Offer(ctx, body, "counter-1")
	require.NoError(t, err)
	fixed(t, "counter-offer.payload.json", counter.Payload)
	fixed(t, "counter-offer.pair.json", counter.Pair)
	// Two payment rows: the Capsule carries no terms leg.
	leg, err := offerTermsLeg(counter.Payload)
	require.NoError(t, err)
	assert.Nil(t, leg)
	assert.NotContains(t, string(counter.Pair), `"settlement"`)
}

func TestFixedBytesOfAnOfferWithNoLayerUnderAnIntent(t *testing.T) {
	ctx := t.Context()
	buyer := newSide(t, "buyer")
	offer, err := buyer.store.Offer(ctx, offerTo(t, nil), "offer-1")
	require.NoError(t, err)
	fixed(t, "no-layer.offer.pair.json", offer.Pair)
	steps, err := buyer.store.SealJournal(ctx, offer.DealID, JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("intent"), "allowed": []any{"pay"}}}}, nil
	}})
	require.NoError(t, err)
	fixed(t, "no-layer.intent.payload.json", buyer.journalPayload(steps[0].Digest))
	buyer.fixedAdmit(offer.DealID)
	ag, err := buyer.store.Agree(context.WithoutCancel(ctx), buyer.cadence, offer.Digest, AgreeOptions{Intent: steps[0].Digest})
	require.NoError(t, err)
	assert.True(t, ag.NoLayer)
	fixed(t, "no-layer.agreement.pair.json", ag.Pair)
}

// Local-only steps: no local form, one with a digest the caller supplies,
// and one whose digest is its local form's.
func TestFixedBytesOfLocalOnlySteps(t *testing.T) {
	ctx := t.Context()
	f := newFixedDeal(t)
	local := func(parts StepParts) JournalStep {
		return JournalStep{Kind: "card", Build: func(facts StepFacts) (StepParts, error) { return parts, nil }}
	}
	f.seller.tick()
	steps, err := f.seller.store.SealJournal(ctx, f.id,
		local(StepParts{}),
		local(StepParts{Local: json.RawMessage(`{"z":1, "a":"台 <&>"}`), Digest: strings.Repeat("d", 64)}),
		local(StepParts{Local: json.RawMessage(`[1.50,  null]`)}))
	require.NoError(t, err)
	var out bytes.Buffer
	for _, s := range steps {
		out.WriteString(s.Digest + " " + s.Kind + " " + string(s.Local) + "\n")
	}
	stored, err := f.seller.store.Steps(ctx, f.id)
	require.NoError(t, err)
	for _, s := range stored {
		out.WriteString("stored " + s.Digest + " " + s.Kind + " " + string(s.Local) + "\n")
	}
	fixed(t, "local-only.steps.txt", out.Bytes())
}

// Writes actionstate/v0.47.0 does not have (testdata/fixedbytes/README.md):
// kept apart so that the other fixed-bytes tests build at the tag.

func TestFixedBytesOfACashReceipt(t *testing.T) {
	f := newFixedDeal(t)
	f.seller.tick()
	got, err := f.seller.store.Settle(t.Context(), f.id, SettleIn{Status: LegSettled, Received: 6000,
		PaymentRef: json.RawMessage(`{"type":"` + xdealv1.CashType + `","value":""}`)})
	require.NoError(t, err)
	f.seller.pinLeg(f.id, "receipt.cash", got)
}

func TestFixedBytesOfAnOrderStatement(t *testing.T) {
	f := newFixedDeal(t)
	commitment, err := OrderCommitment(strings.Repeat("1f", 32), strings.Repeat("e0", 32))
	require.NoError(t, err)
	f.buyer.tick()
	got, sealed, err := f.buyer.store.OrderStatement(t.Context(), f.id, "ucp", commitment)
	require.NoError(t, err)
	assert.True(t, sealed)
	fixed(t, "order-statement.pair.json", got.Pair)
}
