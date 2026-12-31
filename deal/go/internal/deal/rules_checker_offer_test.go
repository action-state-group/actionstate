// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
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
	schema, err := os.ReadFile(filepath.Join("..", "..", "dealprofile", "x-deal-v0", "external-check-input-v0.schema.json"))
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

// Of the other checks, a buyer's payment the offer lists once, and a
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

// A buyer's pay check carries the agreed offer when that offer lists the
// payment twice, and only then (actionstate#3898).
func TestTheOfferIsOnTheCheckOfAPaymentListedTwice(t *testing.T) {
	b := listedDeal(t, 4000, 4000, 2000)
	checker := pinCapture(t)
	b.check(4000)
	stated, recomputed, _ := offerMember(t, checkerInput(t, checker))
	assert.Equal(t, stated, recomputed)
	withSession(t, func(s *dealSession) {
		ag, _, _, _ := s.offerAgreedTo(t.Context(), b.dealID)
		assert.Equal(t, ag.Offer.Digest, stated, "the offer the buyer agreed to")
	})
	validateOfferInput(t, mustRead(t, checker+".input"))
	b.check(2000)
	assert.NotContains(t, checkerInput(t, checker), "offer")
}

// An accepted counter-offer decides, not the offer the buyer opened with.
func TestTheListedPaymentsAreTheAcceptedCountersOnes(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	first := filepath.Join(t.TempDir(), "first.json")
	offered := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", first)
	seller.act(t)
	dealRun(t, "receive", first)
	row := func(id string) string {
		return `{"id": "` + id + `", "owed_by": "buyer", "owed": {"amount_minor": 3000, "currency": "USD"}, "due": {"at": "2026-11-01T23:59:59Z"}, "window_end": {"at": "2026-11-04T23:59:59Z"}}`
	}
	terms := strings.Replace(offerTo(buyer.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)
	i, j := strings.Index(terms, `"rows": [`)+len(`"rows": [`), strings.Index(terms, `],`)
	second := filepath.Join(t.TempDir(), "counter.json")
	counter := dealRun(t, "offer", "--input", writeJSON(t, terms[:i]+row("deposit")+","+row("balance")+terms[j:]), "--counter-to", offered["offer"].(string), "--out", second)
	buyer.act(t)
	got := dealRun(t, "receive", second)
	b := &listedBuy{t: t, dealID: got["deal_id"].(string)}
	dealRun(t, "note", "--deal", b.dealID, "--kind", "intent", "--input", writeJSON(t, v1CoveringIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", counter["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
	checker := pinCapture(t)
	b.says(b.check(3000), "Payment 1 of 2, $30. $30 is left after this.")
	assert.Contains(t, checkerInput(t, checker), "offer")
}

// The Everyday Rules 0.4.1 ask for each payment the offer lists twice; 0.4.0,
// which knows no such payment, asks about the second as a repeat, and the card
// still says which payment it is.
func TestTheEverydayRulesOnAPaymentListedTwice(t *testing.T) {
	t.Run("0.4.1 asks for both", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv("CAPSULECTL_PLUGIN_ROOTS", root)
		// This repository's engine: the pinned release does not hold 0.4.1 yet.
		engine := everydayEngine(t) // the released engine/go the module pins
		b := listedDeal(t, 4000, 4000)
		pinChecker(t, map[string]any{"command": []string{engine, "guard", "check", "--pack", "asg/everyday/0.4.1"}})
		const listed = "the offer lists this amount more than once"
		first := b.pay(4000, "settled")
		assert.Equal(t, "pause", first["verdict"])
		assert.Contains(t, differenceTexts(first), listed)
		second := b.pay(4000, "settled")
		assert.Equal(t, "pause", second["verdict"])
		assert.Contains(t, differenceTexts(second), listed)
		b.says(second, "Balance, $40. This is the last payment.")
	})
	t.Run("0.4.0 asks about a repeat", func(t *testing.T) {
		b := listedDeal(t, 4000, 4000)
		pinChecker(t, map[string]any{"command": []string{everydayEngine(t), "guard", "check", "--pack", "asg/everyday/0.4.0", "--limits", writeJSON(t, everydayLimits(7000, 10000))}})
		b.pay(4000, "settled")
		second := b.check(4000)
		assert.Equal(t, "pause", second["verdict"])
		assert.Contains(t, differenceTexts(second), "a payment of the same amount to the same payee was recorded")
		assert.Contains(t, second["card"], "Balance, $40. This is the last payment.")
		assert.NotContains(t, second["card"], "I can't tell if this is the same thing again")
	})
}

// Several offers are held: the one the holder's agreement cites is the one
// sent. Sealing the agreement makes the deal's own row name it, so a row that
// then names another was rewritten, and stops (actionstate#4319).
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
		other = digest
	})
	require.NotEqual(t, h.offer, other)

	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	stated, recomputed, terms := offerMember(t, checkerInput(t, checker))
	assert.Equal(t, h.offer, stated, "the agreed offer, not the row's")
	assert.Equal(t, h.offer, recomputed)
	assert.NotContains(t, terms, "price_minor", "the agreed offer names no price; the other names 9999")

	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET offer_digest=? WHERE deal_id=?`, other, h.dealID)
		require.NoError(t, err)
	})
	assert.Contains(t, v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit)), "(offer) in deal "+h.dealID+" no longer match what was sealed.")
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
