// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mldsaPaymentVectors is a deal whose parties sign with ML-DSA-65: the offer
// and one leg each, and a leg of a third key. The signatures differ on every
// signing, so the file is committed: EB_WRITE_MLDSA_VECTORS=1 rewrites it.
// Go, Rust and Python run the payment check over it (evidencebook#1552).
const mldsaPaymentVectors = "../../../../testdata/x-deal-v1-mldsa/payment.json"

type mldsaPayment struct {
	Description string            `json:"description"`
	Offer       json.RawMessage   `json:"offer"`
	OfferDigest string            `json:"offer_digest"`
	AcceptorKey string            `json:"acceptor_key"`
	Row         string            `json:"row"`
	Legs        []json.RawMessage `json:"legs"`
	// Stranger is the payee's leg signed by a key that is neither party's.
	Stranger json.RawMessage `json:"stranger"`
	// Legs are the payer's pending leg, its settled leg that supersedes it
	// and the payee's settled leg. The replacement counts only when AAC's
	// verifier reads it beside the offer, which needs the candidate keys too.
	// Pending is the pending leg's record digest, which the check does not read.
	Pending string `json:"pending"`
}

func buildMLDSAPayment(t *testing.T) mldsaPayment {
	t.Helper()
	buyer := mldsaIdentity(t, mldsa.MLDSA65(), 0x11)
	seller := mldsaIdentity(t, mldsa.MLDSA65(), 0x22)
	other := mldsaIdentity(t, mldsa.MLDSA65(), 0x33)
	acceptor := hex.EncodeToString(seller.PublicKey())
	d := newPaymentDeal(t, func(o *ProposeBody) { o.To = Some(acceptor) }, true)
	offer := resignPair(t, d.offerPair, buyer, buyer.PublicKey())
	sent, err := VerifySent(offer, nil)
	require.NoError(t, err)
	pending := d.leg(t, true, payerBody(), d.payerMember("pending", "6000"))
	pendingRead, err := VerifyBook(pending)
	require.NoError(t, err)
	settledBody := payerBody()
	settledBody.Supersedes = ptr(RefTo(pendingRead.Digest))
	settled := d.leg(t, true, settledBody, d.payerMember("settled", "6000"))
	payeeLeg := d.leg(t, false, payeeBody(), d.payeeMember("settled", "6000"))
	return mldsaPayment{
		Description: "x-deal-v1 payment check over ML-DSA-65 parties (evidencebook#1552). Written by TestMLDSAPaymentVectors.",
		Offer:       offer, OfferDigest: sent.Digest, AcceptorKey: acceptor, Row: "paid_as_agreed",
		Legs: []json.RawMessage{resignPair(t, pending, buyer, buyer.PublicKey()), resignPair(t, settled, buyer, buyer.PublicKey()),
			resignPair(t, payeeLeg, seller, seller.PublicKey())},
		Stranger: resignPair(t, payeeLeg, other, other.PublicKey()),
		Pending:  pendingRead.Digest,
	}
}

// An ML-DSA party's legs pass the payment check: the key policy names each
// ML-DSA key by its COSE Key Thumbprint and its public key is the verifier's
// candidate. Without them AAC's verifier refuses the offer's terms leg
// (envelope_key_unresolved).
func TestMLDSAPaymentVectors(t *testing.T) {
	if os.Getenv("EB_WRITE_MLDSA_VECTORS") == "1" {
		out, err := json.MarshalIndent(buildMLDSAPayment(t), "", " ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(mldsaPaymentVectors, append(out, '\n'), 0o644))
	}
	raw, err := os.ReadFile(mldsaPaymentVectors)
	require.NoError(t, err)
	var v mldsaPayment
	require.NoError(t, json.Unmarshal(raw, &v))
	in := PaymentInput{Offer: v.Offer, OfferDigest: v.OfferDigest, AcceptorKey: v.AcceptorKey, Row: v.Row}
	for _, l := range v.Legs {
		in.Legs = append(in.Legs, l)
	}
	res, err := PaymentCheck(in)
	require.NoError(t, err)
	assert.Equal(t, PaymentPass, res.Check, res.Reason)
	assert.Empty(t, res.Excluded)
	assert.Len(t, res.CheckedOver, 3, "the offer, the superseding leg and the payee's leg are read")
	assert.NotContains(t, res.CheckedOver, v.Pending, "the superseded leg is not read")

	in.Legs = [][]byte{v.Legs[1], v.Stranger}
	_, err = PaymentCheck(in)
	assert.ErrorContains(t, err, "neither party's key", "a leg of a third key is refused")
}
