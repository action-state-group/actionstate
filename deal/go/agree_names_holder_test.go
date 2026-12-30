package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// The offerer agrees only on an agreement that names its own key.
func TestAgreeNeedsAnAgreementThatNamesTheHolder(t *testing.T) {
	ctx := t.Context()
	buyer, seller, other := newSide(t, "buyer"), newSide(t, "seller"), newSide(t, "other")
	sk := seller.keyID()
	offer, err := buyer.store.Offer(ctx, offerTo(t, &sk), "o")
	require.NoError(t, err)
	seller.receiveSent(offer.Pair, nil)
	seller.admit(offer.DealID)
	sa, err := seller.store.Agree(ctx, seller.cadence, offer.Digest, AgreeOptions{})
	require.NoError(t, err)
	buyer.receiveAgreement(sa)
	buyer.admit(offer.DealID)

	// The same store under another signing key: the agreement names another.
	own := buyer.store.cfg.SigningKey
	buyer.store.cfg.SigningKey = other.store.cfg.SigningKey
	_, err = buyer.store.Agree(ctx, buyer.cadence, offer.Digest, AgreeOptions{})
	assert.Equal(t, xdealv1.RefusedSentence(xdealv1.RoleBuyer, xdealv1.RefusedNamesAnother), inputReason(t, err))

	buyer.store.cfg.SigningKey = own
	_, err = buyer.store.Agree(ctx, buyer.cadence, offer.Digest, AgreeOptions{})
	require.NoError(t, err)
}

func TestOtherSideRefusedSentences(t *testing.T) {
	assert.Equal(t, "The shop's agreement names another buyer, so it doesn't count. Ask the shop for a new offer and start again.",
		xdealv1.RefusedSentence(xdealv1.RoleBuyer, xdealv1.RefusedNamesAnother))
	assert.Equal(t, "The buyer's agreement doesn't name you as the seller, so it doesn't count. Ask the buyer for a new offer and start again.",
		xdealv1.RefusedSentence(xdealv1.RoleSeller, xdealv1.RefusedNamesNoOne))
}
