// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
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
