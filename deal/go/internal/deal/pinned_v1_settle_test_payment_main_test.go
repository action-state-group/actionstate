// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"testing"
	"testing/cryptotest"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/require"
)

// TestPinnedV1SettleTestPaymentMain pins the extra `next` sentence emitted by
// `dealSession.settleSent` (deal_v1_settle.go:607-609) when the offer's
// conditions mark the payment as a test (`test_payment: "yes"`).
//
// Expected bytes come from main (PR #4207 / #4161, commit de9791298), which
// intentionally added this behavior after deal/go/v0.51.0 (see
// testdata/pinned/group4/README.md). Controlled by PINNED_GROUP4_MAIN_OUT so
// regenerating v0.51.0 fixtures via PINNED_GROUP4_OUT never overwrites it.
type pg4TestPaymentFixture struct {
	Target string              `json:"target"`
	Cases  []pg4SettleFlowCase `json:"cases"`
}

func TestPinnedV1SettleTestPaymentMain(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedV1SettleTestPaymentMain"))

	fix := pg4TestPaymentFixture{
		Target: "deal/go/internal/deal/deal_v1_settle.go (main-pinned test_payment next: PR #4207)",
	}

	buyer := newPG4Party(t, "pg4-tp-buyer", "test-pay", true)
	seller := newPG4Party(t, "pg4-tp-seller", "test-pay", true)

	body := pg4PaymentOfferInput(pg4PubHex(seller.ownKey), 4500, "USD", true, nil, nil)
	body.Terms.Conditions = map[string]string{"test_payment": "yes"}

	offered, err := buyer.session.store.Offer(ctx, body, "offer:test-payment")
	require.NoError(t, err)
	require.NoError(t, buyer.session.store.MarkWritten(ctx, offered))
	dealID := offered.DealID
	buyer.session.dkey = dealprofile.DealKey(buyer.session.secret, dealID)
	seller.session.dkey = dealprofile.DealKey(seller.session.secret, dealID)

	// Seller receives offer and agrees.
	sInfo, err := seller.session.readReceived(ctx, offered.Pair)
	require.NoError(t, err)
	_, err = seller.session.shelf.Receive(ctx, offered.Pair, nil)
	require.NoError(t, err)
	require.NoError(t, seller.session.noteReceived(ctx, sInfo))
	seller.now = seller.now.Add(1 * time.Minute)
	sAdmit := pg4Admit(t, seller, dealID, pg4PackDigest, "tp:seller", []string{"paid_as_agreed"})
	sellerAgreed, err := seller.session.store.Agree(ctx, seller.session.cadence, offered.Digest, dealapi.AgreeOptions{Admit: sAdmit})
	require.NoError(t, err)

	// Buyer receives seller's agreement and agrees.
	buyer.now = buyer.now.Add(2 * time.Minute)
	bInfo, err := buyer.session.readReceived(ctx, sellerAgreed.Pair)
	require.NoError(t, err)
	_, err = buyer.session.shelf.Receive(ctx, sellerAgreed.Pair, &sellerAgreed.StampProof)
	require.NoError(t, err)
	require.NoError(t, buyer.session.noteReceived(ctx, bInfo))
	bAdmit := pg4Admit(t, buyer, dealID, pg4PackDigest, "tp:buyer", []string{"paid_as_agreed"})
	_, err = buyer.session.store.Agree(ctx, buyer.session.cadence, offered.Digest, dealapi.AgreeOptions{Admit: bAdmit})
	require.NoError(t, err)

	h := &pg4V1Handshake{buyer: buyer, seller: seller, dealID: dealID}
	// Open buyer intent with matching test_payment condition so check passes.
	buyer.now = buyer.now.Add(1 * time.Minute)
	openingRaw := []byte(`{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example","payee":"Kettle Shop"},"recourse":{"rail":"simulated","refundable":true}}`)
	intentRaw, err := json.Marshal(dealIntent{
		Verbatim:      "run one synthetic test payment",
		PartyRole:     dealRoleBuyer,
		MaxTotalMinor: pg4Int64Ptr(9000),
		Asked: dealTerms{
			Item:       "lamp",
			PriceMinor: pg4Int64Ptr(4500),
			Currency:   "USD",
			Conditions: map[string]string{"test_payment": "yes"},
		},
	})
	require.NoError(t, err)
	_, err = buyer.session.openV1(ctx, dealID, intentRaw, openingRaw)
	require.NoError(t, err)

	chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "TEST-ORD-1", false, xdealv1.RailSimulated)
	buyer.now = buyer.now.Add(1 * time.Minute)

	cmd := dealSettleCommand()
	t.Setenv("CAPSULECTL_JSON", "1")
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetContext(ctx)
	require.NoError(t, buyer.session.settle(ctx, cmd, settleIn{
		dealID: dealID,
		check:  chkDigest,
		sent:   true,
		ref:    paymentRefFlags{Type: "acp.order_id", Value: "TEST-ORD-1"},
	}))
	jcs, sum := pg4RawJCS(t, outBuf.Bytes())
	send, err := buyer.session.store.SendOf(ctx, dealID, chkDigest)
	require.NoError(t, err)
	require.NotNil(t, send)
	fix.Cases = append(fix.Cases, pg4SettleFlowCase{
		Name:         "test_payment_sent_next_text",
		StdoutJCS:    jcs,
		StdoutSHA256: sum,
		Stderr:       errBuf.String(),
		SendRef:      send.Ref,
	})

	pg4CompareMain(t, "v1_settle_test_payment_main.json", pg4Marshal(t, fix))
}
