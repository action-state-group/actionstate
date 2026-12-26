package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func init() { requireNotedRequest = false }

// `deal agree` seals nothing the person was not asked about (actionstate#3499):
// an offer above the most a buyer will pay or below the least a seller will
// take, their own or a received one, and a deal with no noted request.
func TestAgreeHoldsThePersonsPriceLimit(t *testing.T) {
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	// The buyer offers a lamp at 60.00; the seller takes the offer.
	setup := func(t *testing.T) (seller, buyer v1Side, offer, dealID string) {
		seller, buyer = newV1Side(t), newV1Side(t)
		file := filepath.Join(t.TempDir(), "offer.json")
		sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)
		seller.act(t)
		dealRun(t, "receive", file)
		return seller, buyer, sent["offer"].(string), sent["deal_id"].(string)
	}
	agree := func(t *testing.T, offer string) (args []string, out string) {
		out = filepath.Join(t.TempDir(), "agreement.json")
		return []string{"agree", offer, "--admit", sealAdmit(t, "GO"), "--out", out}, out
	}
	first := func(t *testing.T, dealID, input string) {
		dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--opening", writeJSON(t, v1Opening), "--input", writeJSON(t, input))
	}
	note := func(t *testing.T, dealID, input string) map[string]any {
		return dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, input))
	}
	confirm := func(t *testing.T, dealID string, asked map[string]any) {
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
	}

	t.Run("a received offer below the seller's lowest price, and nothing noted", func(t *testing.T) {
		_, _, offer, dealID := setup(t)
		args, _ := agree(t, offer)
		assert.Contains(t, v1Err(t, args...), "what the person asked for is not noted on this deal")
		first(t, dealID, `{"verbatim":"sell it, at least 70","party_role":"seller","min_total_minor":7000}`)
		assert.Contains(t, v1Err(t, args...), "the offer is $60.00, below the lowest price you will take, $70.00")
		asked := note(t, dealID, `{"verbatim":"60 is fine","min_total_minor":6000}`)
		assert.Contains(t, v1Err(t, args...), "below the lowest price", "proposed, not confirmed")
		confirm(t, dealID, asked)
		dealRun(t, args...)
	})

	t.Run("the buyer's own offer above their limit, no limit said by the seller", func(t *testing.T) {
		_, buyer, offer, dealID := setup(t)
		first(t, dealID, `{"verbatim":"sell it, any price","party_role":"seller"}`)
		args, agreement := agree(t, offer)
		dealRun(t, args...)

		buyer.act(t)
		dealRun(t, "receive", agreement)
		args, _ = agree(t, offer)
		assert.Contains(t, v1Err(t, args...), "the person said there is no limit", "nothing noted")
		first(t, dealID, `{"verbatim":"a lamp, at most 50","party_role":"buyer","max_total_minor":5000}`)
		assert.Contains(t, v1Err(t, args...), "the offer is $60.00, over the most you will pay, $50.00")
		confirm(t, dealID, note(t, dealID, `{"verbatim":"up to 60","max_total_minor":6000}`))
		dealRun(t, args...)
		// Written again as it was, whatever the notes say now.
		note(t, dealID, `{"verbatim":"at most 10","max_total_minor":1000}`)
		dealRun(t, args...)
	})
}
