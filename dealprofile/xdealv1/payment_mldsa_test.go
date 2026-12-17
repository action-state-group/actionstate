// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"crypto/mldsa"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An ML-DSA party's legs pass the payment check: the key policy names each
// ML-DSA key by its COSE Key Thumbprint and its public key is the verifier's
// candidate (evidencebook#1552). Without them AAC's verifier refuses the
// offer's terms leg.
func TestPaymentCheckMLDSAKeys(t *testing.T) {
	buyer := mldsaIdentity(t, mldsa.MLDSA65(), 0x11)
	seller := mldsaIdentity(t, mldsa.MLDSA65(), 0x22)
	other := mldsaIdentity(t, mldsa.MLDSA65(), 0x33)

	type signer interface{ PublicKey() []byte }
	run := func(t *testing.T, payeeSigner, acceptor signer) (PaymentResult, error) {
		d := newPaymentDeal(t, func(o *ProposeBody) { o.To = Some(hex.EncodeToString(acceptor.PublicKey())) }, true)
		offer := resignPair(t, d.offerPair, buyer, buyer.PublicKey())
		sent, err := VerifySent(offer, nil)
		require.NoError(t, err)
		payer := resignPair(t, d.leg(t, true, payerBody(), d.payerMember("settled", "6000")), buyer, buyer.PublicKey())
		payee := d.leg(t, false, payeeBody(), d.payeeMember("settled", "6000"))
		payee = resignPair(t, payee, seller, payeeSigner.PublicKey())
		return PaymentCheck(PaymentInput{Offer: offer, OfferDigest: sent.Digest, AcceptorKey: hex.EncodeToString(acceptor.PublicKey()),
			Row: "paid_as_agreed", Legs: [][]byte{payer, payee}})
	}

	res, err := run(t, seller, seller)
	require.NoError(t, err)
	assert.Equal(t, PaymentPass, res.Check, res.Reason)
	assert.Empty(t, res.Excluded)
	assert.Len(t, res.CheckedOver, 3, "the offer and both legs are read")

	// A leg signed by a key that is neither party's takes no part.
	_, err = run(t, other, seller)
	assert.Error(t, err, "a leg signed by a third key is refused")
}
