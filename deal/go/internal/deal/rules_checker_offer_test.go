// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// offerMember is the input's offer, decoded and re-hashed the way a checker
// recomputes it: the digest it states, the digest of the record it carries,
// and that record's terms.
func offerMember(t *testing.T, input map[string]any) (stated, recomputed string, terms map[string]any) {
	t.Helper()
	offer, ok := input["offer"].(map[string]any)
	require.True(t, ok, "the input has an offer: %v", input)
	raw, err := json.Marshal(offer["record"])
	require.NoError(t, err)
	rec, err := xdealv1.Decode(raw)
	require.NoError(t, err, "the carried record is a sealed x-deal-v1 record")
	recomputed, err = xdealv1.Digest(rec)
	require.NoError(t, err)
	terms = offer["record"].(map[string]any)["body"].(map[string]any)["terms"].(map[string]any)
	return offer["digest"].(string), recomputed, terms
}

func pinCapture(t *testing.T) string {
	t.Helper()
	checker := stubChecker(t, "rules-offer", checkerPrints("allow", passFinding))
	pinChecker(t, map[string]any{"command": []string{checker}})
	return checker
}

// validateOfferInput checks stdin against this repository's own
// external-check-input/v0 schema: the module the tests build against is the
// pinned release, which does not yet declare offer.
func validateOfferInput(t *testing.T, raw []byte) {
	t.Helper()
	schema, err := os.ReadFile(filepath.Join("..", "..", "..", "dealprofile", "x-deal-v0", "external-check-input-v0.schema.json"))
	require.NoError(t, err)
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(string(schema)))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource("input.json", doc))
	compiled, err := c.Compile("input.json")
	require.NoError(t, err)
	given, err := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
	require.NoError(t, err)
	assert.NoError(t, compiled.Validate(given), "what the checker is given fits external-check-input/v0")
}

// A v1 seller's commit check hands the checker the offer the deal was opened
// on, whole, so it recomputes the offer's digest and reads its terms; the
// input fits the published schema.
func TestAV1SellerCommitCheckCarriesTheDealsOffer(t *testing.T) {
	h := openedV1(t)
	checker := pinCapture(t)
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	require.NotEmpty(t, out["verdict"], "%v", out)
	assert.Equal(t, "evaluated", out["rules"].(map[string]any)["status"], "the rules ran on it: %v", out)

	input := checkerInput(t, checker)
	stated, recomputed, terms := offerMember(t, input)
	assert.Equal(t, h.offer, stated, "bound to the deal's offer")
	assert.Equal(t, h.offer, recomputed, "the carried record hashes to it")
	assert.Equal(t, "lamp", terms["item"], "the offer's terms are readable from stdin alone")
	assert.Equal(t, "USD", terms["currency"])
	validateOfferInput(t, mustRead(t, checker+".input"))
}

// Only the seller's commit check carries it: a buyer's pay check, and a
// check on an x-deal-v0 deal, are sent what they were sent before.
func TestTheOfferIsOnlyOnAV1SellersCommitCheck(t *testing.T) {
	t.Run("a v1 buyer's pay check", func(t *testing.T) {
		h := buyerOpenedV1(t)
		checker := pinCapture(t)
		in := fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)
		dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, in))
		assert.NotContains(t, checkerInput(t, checker), "offer")
	})
	t.Run("an x-deal-v0 deal", func(t *testing.T) {
		id := stickerDeal(t, "card", false)
		checker := pinCapture(t)
		dealRun(t, "check", "--deal", id, "--input", writeJSON(t, payCheck("card", 454, 480)))
		assert.NotContains(t, checkerInput(t, checker), "offer")
	})
}

// Several offers are held: the one the holder's agreement cites is the one
// sent, even when the deal's own row names another (a deal id can hold two
// received offers, and the agreement may cite the later).
func TestTheOfferSentIsTheOneTheAgreementCites(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	checker := pinCapture(t)

	// A second offer under the same deal id, at another price, and the
	// deal's row pointed at it.
	var other string
	withSession(t, func(s *dealSession) {
		held, err := s.offerByDigest(t.Context(), h.offer)
		require.NoError(t, err)
		prop, ok := proposeOf(held.Record)
		require.True(t, ok)
		second := *prop
		price := int64(9999)
		second.Terms.PriceMinor = &price
		rec := held.Record
		rec.Body = second
		payload, digest, err := xdealv1.Encode(rec)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `INSERT INTO deal_v1_offers (offer_digest, deal_id, signer_key, payload, pair) VALUES (?, ?, ?, ?, NULL)`, digest, h.dealID, held.Signer, payload)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET offer_digest=? WHERE deal_id=?`, digest, h.dealID)
		require.NoError(t, err)
		other = digest
	})
	require.NotEqual(t, h.offer, other)

	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	stated, recomputed, terms := offerMember(t, checkerInput(t, checker))
	assert.Equal(t, h.offer, stated, "the agreed offer, not the row's")
	assert.Equal(t, h.offer, recomputed)
	assert.NotContains(t, terms, "price_minor", "the agreed offer names no price; the row's offer names 9999")
}

// An offer that is not held leaves the member out and the check still runs:
// the rule reads not_evaluable, the check is not refused.
func TestAMissingOfferLeavesTheMemberOut(t *testing.T) {
	h := openedV1(t)
	checker := pinCapture(t)
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `DELETE FROM deal_v1_offers WHERE offer_digest=?`, h.offer)
		require.NoError(t, err)
	})
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	require.NotEmpty(t, out["verdict"], "%v", out)
	assert.Equal(t, "evaluated", out["rules"].(map[string]any)["status"], "the check still ran its rules: %v", out)
	assert.NotContains(t, checkerInput(t, checker), "offer")
}

// The deal's row pointing at a valid offer of another deal leaves the member
// out: the held record must be this deal's own.
func TestAnOfferOfAnotherDealIsNotSent(t *testing.T) {
	h := openedV1(t)
	checker := pinCapture(t)
	withSession(t, func(s *dealSession) {
		held, err := s.offerByDigest(t.Context(), h.offer)
		require.NoError(t, err)
		rec := held.Record
		rec.Block.DealID = "deal-" + strings.Repeat("e", 32)
		payload, digest, err := xdealv1.Encode(rec)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `INSERT INTO deal_v1_offers (offer_digest, deal_id, signer_key, payload, pair) VALUES (?, ?, ?, ?, NULL)`, digest, rec.Block.DealID, held.Signer, payload)
		require.NoError(t, err)
		_, err = s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET offer_digest=? WHERE deal_id=?`, digest, h.dealID)
		require.NoError(t, err)
	})
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	assert.Equal(t, "evaluated", out["rules"].(map[string]any)["status"], "%v", out)
	assert.NotContains(t, checkerInput(t, checker), "offer")
}

// A deal whose row reads seller while the holder's agreement is as buyer (a
// deal id holding two received offers can end up so) sends no offer: that
// agreement is not to the sale the commit check is about.
func TestABuyersAgreementSendsNoOffer(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET role=? WHERE deal_id=?`, xdealv1.RoleSeller, h.dealID)
		require.NoError(t, err)
	})
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	checker := pinCapture(t)
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	assert.Equal(t, "evaluated", out["rules"].(map[string]any)["status"], "%v", out)
	assert.NotContains(t, checkerInput(t, checker), "offer")
}
