package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A check made, and a yes given, before the buyer agreed pay only for the
// offer the deal named then.
func TestACheckPaysOnlyForTheOfferOfItsCard(t *testing.T) {
	for name, agreeOn := range map[string]int{"the offer of the card": 0, "another offer of the same deal": 1} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			buyer := newSide(t, "buyer")
			var sellers [2]*side
			var offers [2]Sent
			for i := range offers {
				sellers[i] = newSide(t, "seller")
				body := fullOffer(t, buyer.keyID())
				body.Role = "seller"
				body.Terms.Item = []string{"lamp", "another lamp"}[i]
				offer, err := sellers[i].store.Offer(ctx, body, "offer")
				require.NoError(t, err)
				require.NoError(t, sellers[i].store.MarkWritten(ctx, offer))
				buyer.receiveSent(offer.Pair, nil)
				offers[i] = offer
			}
			dealID := offers[0].DealID
			require.Equal(t, dealID, offers[1].DealID)
			require.NotEqual(t, offers[0].Digest, offers[1].Digest)

			// A pay check and the person's yes to it, sealed before anything is agreed.
			check := paidCheck(t, buyer, dealID, "pay")

			seller, offer := sellers[agreeOn], offers[agreeOn]
			buyer.admit(dealID)
			ba, err := buyer.store.Agree(ctx, buyer.cadence, offer.Digest, AgreeOptions{})
			require.NoError(t, err)
			seller.receiveAgreement(ba)
			seller.admit(dealID)
			sa, err := seller.store.Agree(ctx, seller.cadence, offer.Digest, AgreeOptions{})
			require.NoError(t, err)
			buyer.receiveAgreement(sa)
			seller.tick()
			again, err := seller.store.Agree(ctx, seller.cadence, offer.Digest, AgreeOptions{})
			require.NoError(t, err)
			proof := again.StampProof
			_, err = buyer.shelf.Receive(ctx, again.Pair, &proof)
			require.NoError(t, err)

			buyer.tick()
			_, err = buyer.store.SendPayment(ctx, dealID, SendIn{Check: check, PaymentRef: lnRef})
			if agreeOn == 0 {
				require.NoError(t, err)
				return
			}
			assert.Contains(t, inputReason(t, err), OtherOfferCheckSentence)
			// Asked again, the person's yes to the new check pays.
			_, err = buyer.store.SendPayment(ctx, dealID, SendIn{Check: paidCheck(t, buyer, dealID, "again"), PaymentRef: lnRef})
			require.NoError(t, err)
		})
	}
}

// A check whose offer was not kept (one made before the upgrade), or cannot be
// read, pays nothing; asked again, the new check pays.
func TestACheckNotTiedToAnOfferPaysNothing(t *testing.T) {
	for name, lose := range map[string]string{
		"no offer kept for the check": `DELETE FROM deal_v1_check_offers`,
		"the table cannot be read":    `ALTER TABLE deal_v1_check_offers RENAME COLUMN offer_digest TO gone`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			buyer, _, dealID := agreedBuyerFirst(t)
			check := paidCheck(t, buyer, dealID, "pay")
			_, err := buyer.store.cfg.DB.ExecContext(ctx, lose)
			require.NoError(t, err)
			_, err = buyer.store.SendPayment(ctx, dealID, SendIn{Check: check, PaymentRef: lnRef})
			assert.Contains(t, inputReason(t, err), CheckUntiedSentence)
		})
	}
	ctx := t.Context()
	buyer, _, dealID := agreedBuyerFirst(t)
	paidCheck(t, buyer, dealID, "pay")
	_, err := buyer.store.cfg.DB.ExecContext(ctx, `DELETE FROM deal_v1_check_offers`)
	require.NoError(t, err)
	_, err = buyer.store.SendPayment(ctx, dealID, SendIn{Check: paidCheck(t, buyer, dealID, "again"), PaymentRef: lnRef})
	require.NoError(t, err)
}
