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
	assert.Equal(t, buyerAgentSignedNote, dealRun(t, "receive", buyerAgreement)["signature_note"])
	assert.Equal(t, buyerAgentSignedNote, dealRun(t, "report", "--deal", h.dealID)["signature_note"])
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

// `deal verify` says it on a seller's copy whose half verified, and on no
// copy whose half is absent or fails, nor on the buyer's.
func TestAV1VerifyTellsTheSellerOnlyOfAVerifiedHalf(t *testing.T) {
	h := agreedBoth(t, offerTo)
	file := filepath.Join(t.TempDir(), "seller.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	res, err := verifyBundleOutput(t, file)
	require.NoError(t, err)
	assert.Equal(t, buyerAgentSignedNote, v1Entry(t, res)["signature_note"])

	stripped := rewriteBundle(t, file, func(exts map[string]interface{}) { delete(exts, xdealv1.CounterpartyHalfExtension) })
	res, err = verifyBundleOutput(t, stripped)
	require.NoError(t, err)
	assert.NotContains(t, v1Entry(t, res), "signature_note")

	failed := rewriteBundle(t, file, func(exts map[string]interface{}) {
		proof := exts[xdealv1.CounterpartyHalfExtension].(map[string]interface{})["stamp_proof"].(map[string]interface{})
		proof["book_checkpoint"] = proof["shelf_checkpoint"]
	})
	res, err = verifyBundleOutput(t, failed)
	assert.Error(t, err)
	assert.NotContains(t, v1Entry(t, res), "signature_note")

	h.buyer.act(t)
	own := filepath.Join(t.TempDir(), "buyer.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	res, err = verifyBundleOutput(t, own)
	require.NoError(t, err)
	assert.NotContains(t, v1Entry(t, res), "signature_note")
}
