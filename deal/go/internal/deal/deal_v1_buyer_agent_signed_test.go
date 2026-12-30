// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The words, pinned once: a change of text changes the constants and these.
const (
	agentSignedNote   = "The buyer's agent signed this agreement. Nothing here shows that a person approved it."
	notFromBuyerNote  = "The seller says both sides signed. This copy does not carry the buyer's signature on the agreement. Nothing here shows that a person approved it."
	notFromSellerNote = "The buyer says both sides signed. This copy does not carry the seller's signature on the agreement. The buyer's agent signed this agreement. Nothing here shows that a person approved it."
)

// Every command answer that tells the seller about the signatures says the
// buyer's agent signed and that nothing shows a person approved it
// (actionstate#4284); no answer to the buyer does, and none before the
// seller holds the buyer's signature.
func TestAV1SellerIsToldTheBuyersAgentSigned(t *testing.T) {
	h := newHandshakeV1(t)
	// The seller holds no signature of the buyer's yet.
	assert.NotContains(t, dealRun(t, "report", "--deal", h.dealID), "signature_note")

	h.buyer.act(t)
	assert.NotContains(t, dealRun(t, "receive", h.sellerAgree), "signature_note")
	buyerAgreement := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgreement)
	assert.NotContains(t, dealRun(t, "report", "--deal", h.dealID), "signature_note")

	h.seller.act(t)
	assert.Equal(t, agentSignedNote, dealRun(t, "receive", buyerAgreement)["signature_note"])
	assert.Equal(t, agentSignedNote, dealRun(t, "report", "--deal", h.dealID)["signature_note"])
}

// A buyer's agreement whose signature does not verify is refused, and the
// seller is told nothing about it, then or later.
func TestAV1NoNoteForAnAgreementWhoseSignatureFails(t *testing.T) {
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	buyerAgreement := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgreement)

	raw, err := os.ReadFile(buyerAgreement)
	require.NoError(t, err)
	var file any
	require.NoError(t, json.Unmarshal(raw, &file))
	require.True(t, forgeSignature(file), "the file holds a signature: %s", raw)
	forged, err := json.Marshal(file)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(buyerAgreement, forged, 0o600))

	h.seller.act(t)
	v1Err(t, "receive", buyerAgreement)
	assert.NotContains(t, dealRun(t, "report", "--deal", h.dealID), "signature_note")
}

// forgeSignature changes one character of the first "signature" string it
// finds in v.
func forgeSignature(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		if s, ok := x["signature"].(string); ok && len(s) > 8 {
			c := "0"
			if s[len(s)-8] == '0' {
				c = "1"
			}
			x["signature"] = s[:len(s)-8] + c + s[len(s)-7:]
			return true
		}
		for _, m := range x {
			if forgeSignature(m) {
				return true
			}
		}
	case []any:
		for _, m := range x {
			if forgeSignature(m) {
				return true
			}
		}
	}
	return false
}

// What `deal report` and `deal verify` say of a copy is decided by what it
// carries: the seller's copy without the buyer's signature says what the seller
// says, the buyer's copy without the seller's mirrors it, a copy carrying the
// signature says whose it is, and the buyer's own says nothing.
func TestAV1TheNoteSaysWhatTheCopyCarries(t *testing.T) {
	h := agreedBoth(t, offerTo)
	dir := t.TempDir()
	note := func(file string) any {
		res, err := verifyBundleOutput(t, file)
		require.NoError(t, err)
		return v1Entry(t, res)["signature_note"]
	}

	own := filepath.Join(dir, "seller.json")
	assert.Equal(t, agentSignedNote, dealRun(t, "report", "--deal", h.dealID, "--bundle", own)["signature_note"])
	assert.Equal(t, agentSignedNote, note(own))
	stripped := rewriteBundle(t, own, func(exts map[string]interface{}) { delete(exts, xdealv1.CounterpartyHalfExtension) })
	assert.Equal(t, notFromBuyerNote, note(stripped))
	failed := rewriteBundle(t, own, func(exts map[string]interface{}) {
		proof := exts[xdealv1.CounterpartyHalfExtension].(map[string]interface{})["stamp_proof"].(map[string]interface{})
		proof["book_checkpoint"] = proof["shelf_checkpoint"]
	})
	res, err := verifyBundleOutput(t, failed)
	assert.Error(t, err)
	assert.NotContains(t, v1Entry(t, res), "signature_note")

	forThem := filepath.Join(dir, "for-the-buyer.json")
	out := dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Ada", "--bundle", forThem)
	assert.Equal(t, notFromBuyerNote, out["signature_note"])
	assert.Equal(t, notFromBuyerNote, note(forThem))

	h.buyer.act(t)
	buyers := filepath.Join(dir, "buyer.json")
	assert.NotContains(t, dealRun(t, "report", "--deal", h.dealID, "--bundle", buyers), "signature_note")
	assert.Nil(t, note(buyers))
	forSeller := filepath.Join(dir, "for-the-seller.json")
	out = dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Lamp Shop", "--bundle", forSeller)
	assert.NotContains(t, out, "signature_note")
	assert.Equal(t, notFromSellerNote, note(forSeller))
}

// A full referee copy holds the other side's records, their agreement among
// them: it says whose signature that is, and never that the copy does not carry it.
func TestAV1AFullCopyCarriesTheOtherSidesSignature(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", filepath.Join(t.TempDir(), "dispute.json"))
	adjudicatorCopy(t, h.buyer, h.dealID)

	request := adjudicatorRequest(t, h.dealID)
	answer := filepath.Join(t.TempDir(), "answer.json")
	h.buyer.act(t)
	dealRun(t, "respond", "--request", request, "--requester", adj.party.signer, "--output", answer)
	raw, err := os.ReadFile(answer)
	require.NoError(t, err)
	var a v1Answer
	require.NoError(t, json.Unmarshal(raw, &a))
	full := filepath.Join(t.TempDir(), "full.json")
	require.NoError(t, os.WriteFile(full, a.Bundle, 0o600))

	res, err := verifyBundleOutput(t, full)
	require.NoError(t, err)
	assert.Equal(t, agentSignedNote, v1Entry(t, res)["signature_note"])
}
