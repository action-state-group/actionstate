// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func deliveryRow(owed string) []xdealv1.Row {
	return []xdealv1.Row{{ID: "delivered", Kind: xdealv1.RowKindDelivery, Owed: json.RawMessage(owed)}}
}

func TestCheckDeliveryRows(t *testing.T) {
	for _, owed := range []string{
		`{}`,
		`{"terms_pack_id":"retail"}`,
		`{"line":"laptops","quantity":30,"unit":"each","destination_class":"receiving_desk","destination_ref":"desk_a"}`,
		`{"quantity":9007199254740991,"unit":"g"}`,
		`{"destination_class":"locker_bank","destination_ref":"l1"}`,
	} {
		assert.NoError(t, checkDeliveryRows(deliveryRow(owed)), owed)
	}
	for owed, want := range map[string]string{
		`{"line":"Laptops"}`:                                         "owed.line",
		`{"line":5}`:                                                 "owed.line",
		`{"line":null}`:                                              "owed.line",
		`{"quantity":0,"unit":"each"}`:                               "owed.quantity is",
		`{"quantity":-1,"unit":"each"}`:                              "owed.quantity is",
		`{"quantity":1.5,"unit":"kg"}`:                               "owed.quantity is",
		`{"quantity":"30","unit":"each"}`:                            "owed.quantity is",
		`{"quantity":9007199254740992,"unit":"g"}`:                   "owed.quantity is",
		`{"quantity":30}`:                                            "come together",
		`{"unit":"each"}`:                                            "come together",
		`{"destination_class":"home"}`:                               "come together",
		`{"destination_ref":"desk_a"}`:                               "come together",
		`{"destination_class":"home","destination_ref":"12 Elm St"}`: "owed.destination_ref",
	} {
		assert.ErrorContains(t, checkDeliveryRows(deliveryRow(owed)), want, owed)
	}
	// On a row of another kind, or of none, quantity is free and the other
	// names are refused with the fix.
	for _, kind := range []string{"", xdealv1.RowKindCondition} {
		rows := deliveryRow(`{"item":"lamp","quantity":"many"}`)
		rows[0].Kind = kind
		assert.NoError(t, checkDeliveryRows(rows))
		for _, name := range []string{"line", "unit", "destination_class", "destination_ref"} {
			rows = deliveryRow(`{"` + name + `":"a"}`)
			rows[0].Kind = kind
			assert.ErrorContains(t, checkDeliveryRows(rows), `owed.`+name+` belongs to a delivery row: state "kind": "delivery"`)
		}
	}
}

// An offer with a delivery row of a wrong shape seals nothing; an order in
// two parts is offered, and both agreements sign its rows.
func TestOfferDeliveryRows(t *testing.T) {
	ctx := t.Context()
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	key := seller.keyID()
	withParts := func(second string) xdealv1.ProposeBody {
		body := offerTo(t, &key)
		base := body.TermsRows.Rows[len(body.TermsRows.Rows)-1]
		first, other := base, base
		first.ID, first.Kind = "delivered", xdealv1.RowKindDelivery
		first.Owed = json.RawMessage(`{"line":"laptops","quantity":30,"unit":"each"}`)
		other.ID, other.Kind, other.Recomputed = "delivered_2", xdealv1.RowKindDelivery, false
		other.Owed = json.RawMessage(second)
		first.Recomputed = false
		body.TermsRows.Rows = append(body.TermsRows.Rows[:len(body.TermsRows.Rows)-1], first, other)
		return body
	}
	_, err := buyer.store.Offer(ctx, withParts(`{"line":"laptops","quantity":20}`), "parts")
	assert.Contains(t, inputReason(t, err), "row delivered_2: owed.quantity and owed.unit come together")
	var sent int
	require.NoError(t, buyer.store.cfg.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_sent`).Scan(&sent))
	assert.Zero(t, sent)

	offer, err := buyer.store.Offer(ctx, withParts(`{"line":"laptops","quantity":20,"unit":"each"}`), "parts")
	require.NoError(t, err)
	assert.Contains(t, string(offer.Payload), `"quantity":20`)

	require.NoError(t, buyer.store.MarkWritten(ctx, offer))
	seller.receiveSent(offer.Pair, nil)
	seller.admit(offer.DealID)
	sa, err := seller.store.Agree(ctx, seller.cadence, offer.Digest, AgreeOptions{})
	require.NoError(t, err)
	buyer.receiveAgreement(sa)
	buyer.admit(offer.DealID)
	ba, err := buyer.store.Agree(ctx, buyer.cadence, offer.Digest, AgreeOptions{})
	require.NoError(t, err)

	want, err := xdealv1.RowsDigest(withParts(`{"line":"laptops","quantity":20,"unit":"each"}`).TermsRows)
	require.NoError(t, err)
	for _, pair := range [][]byte{sa.Pair, ba.Pair} {
		read, err := xdealv1.VerifyBook(pair)
		require.NoError(t, err)
		agreement, ok := agreeOf(read.Record)
		require.True(t, ok)
		assert.Equal(t, want, agreement.RowsDigest)
	}
}
