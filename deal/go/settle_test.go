// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syntheticPayment is a made-up Lightning payment: a preimage drawn from a
// label and the payment hash it opens. Nothing real, and no preimage is
// written in a file of this repository.
func syntheticPayment(label string) (preimage, hash string) {
	seed := sha256.Sum256([]byte("eb-1347 synthetic preimage " + label))
	h := sha256.Sum256(seed[:])
	return hex.EncodeToString(seed[:]), hex.EncodeToString(h[:])
}

func lnPayeeIn(hash string, proof *PaymentProof) SettleIn {
	return SettleIn{Status: LegSettled, Received: 5900, ReceiveFee: 100, Proof: proof,
		PaymentRef: json.RawMessage(`{"type":"ln.payment_hash","value":"` + hash + `"}`)}
}

// proofOf is a proof whose step seals an evidence record about the deal's
// intent (the caller's part of the record, as capsulectl-deal builds it).
func proofOf(preimage, intent string) *PaymentProof {
	return &PaymentProof{Preimage: preimage, Step: func(StepFacts) (StepParts, error) {
		ref := xdealv1.RefTo(intent)
		return StepParts{Local: json.RawMessage(`{"kind":"evidence"}`), Record: &JournalRecord{RecordType: xdealv1.TypeEvidence,
			Block: map[string]any{"refs": []any{map[string]any{"rel": "about", "type": ref.Type, "digest_alg": ref.DigestAlg, "digest": ref.Digest}}},
			Body: map[string]any{"source": "lightning_wallet", "verified": true, "preimage": preimage,
				"received_to": map[string]any{"fp_alg": dealprofile.FPAlg, "payee": strings.Repeat("5", 64)}}}}, nil
	}}
}

// preimagesIn counts the journal's evidence records carrying preimage.
func preimagesIn(t *testing.T, s *side, dealID, preimage string) int {
	t.Helper()
	journal, err := s.store.DealJournal(t.Context(), dealID)
	require.NoError(t, err)
	n := 0
	for _, r := range journal {
		if e, ok := r.Body.(*dealprofile.EvidenceBody); ok && e.Preimage == preimage {
			n++
		}
	}
	return n
}

func sellerWithIntent(t *testing.T) (*side, string, string) {
	t.Helper()
	_, seller, dealID := agreedFull(t)
	steps, err := seller.store.SealJournal(t.Context(), dealID, JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("intent"), "allowed": []any{"commit"}}}}, nil
	}})
	require.NoError(t, err)
	seller.tick()
	return seller, dealID, steps[0].Digest
}

func TestSettleSealsTheProofInTheJournalOnly(t *testing.T) {
	ctx := t.Context()
	seller, dealID, intent := sellerWithIntent(t)
	preimage, hash := syntheticPayment("sale")

	acted, err := seller.store.Settle(ctx, dealID, lnPayeeIn(hash, proofOf(preimage, intent)))
	require.NoError(t, err)
	assert.False(t, acted.Again)
	assert.Equal(t, 1, preimagesIn(t, seller, dealID, preimage), "the proof is in the holder's journal")

	// The leg, the pair that travels and the leg's own Capsule never carry it.
	assert.NotContains(t, string(acted.Pair), preimage)
	rec, err := json.Marshal(acted.Record)
	require.NoError(t, err)
	assert.NotContains(t, string(rec), preimage)
	d, err := seller.store.Deal(ctx, dealID)
	require.NoError(t, err)
	member, err := seller.store.SettlementAt(ctx, d, int(acted.Seq))
	require.NoError(t, err)
	assert.NotContains(t, string(member), preimage)

	// The same call seals nothing new, the leg or the proof.
	again, err := seller.store.Settle(ctx, dealID, lnPayeeIn(hash, proofOf(preimage, intent)))
	require.NoError(t, err)
	assert.True(t, again.Again)
	assert.Equal(t, 1, preimagesIn(t, seller, dealID, preimage))
}

// A run that stopped after the leg was sealed finishes the proof when it is
// made again.
func TestSettleFinishesAProofAStoppedRunLeft(t *testing.T) {
	ctx := t.Context()
	seller, dealID, intent := sellerWithIntent(t)
	preimage, hash := syntheticPayment("stopped")
	_, err := seller.store.Settle(ctx, dealID, lnPayeeIn(hash, nil))
	require.NoError(t, err)
	require.Zero(t, preimagesIn(t, seller, dealID, preimage))
	seller.tick()
	again, err := seller.store.Settle(ctx, dealID, lnPayeeIn(hash, proofOf(preimage, intent)))
	require.NoError(t, err)
	assert.True(t, again.Again, "the leg is the one already sealed")
	assert.Equal(t, 1, preimagesIn(t, seller, dealID, preimage))
}

func TestSettleSealsNothingForAProofItRefuses(t *testing.T) {
	ctx := t.Context()
	seller, dealID, intent := sellerWithIntent(t)
	preimage, hash := syntheticPayment("refused")
	other, _ := syntheticPayment("another payment")
	before, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)

	cases := map[string]struct {
		in     SettleIn
		reason string
	}{
		"a preimage that is not the payment's": {lnPayeeIn(hash, proofOf(other, intent)), "preimage is not this payment's: its SHA-256 is not the payment_ref value"},
		"a malformed preimage":                 {lnPayeeIn(hash, proofOf(strings.ToUpper(preimage), intent)), "preimage is not this payment's: its SHA-256 is not the payment_ref value"},
		"a leg that is not settled": {func() SettleIn {
			in := lnPayeeIn(hash, proofOf(preimage, intent))
			in.Status = LegPending
			return in
		}(), "preimage goes with a settled payment: the preimage whose SHA-256 is the payment hash is the proof of payment, which the payer also holds once it has paid"},
		"a payment_ref that is not ln.payment_hash": {func() SettleIn {
			in := lnPayeeIn(hash, proofOf(preimage, intent))
			in.PaymentRef = json.RawMessage(`{"type":"x402.transaction","value":"` + hash + `","network":"base"}`)
			return in
		}(), "preimage goes with a payment_ref of type ln.payment_hash"},
		"a step that is not the evidence of the preimage": {lnPayeeIn(hash, &PaymentProof{Preimage: preimage, Step: func(StepFacts) (StepParts, error) {
			return StepParts{Local: json.RawMessage(`null`), Record: &JournalRecord{RecordType: xdealv1.TypeEvidence, Body: map[string]any{"source": "lightning_wallet", "verified": true}}}, nil
		}}), "the proof's step is not an evidence record carrying the preimage"},
	}
	for name, c := range cases {
		_, err := seller.store.Settle(ctx, dealID, c.in)
		require.Error(t, err, name)
		assert.Contains(t, inputReason(t, err), c.reason, name)
		assert.Zero(t, preimagesIn(t, seller, dealID, preimage), name)
	}
	// Only the last case got as far as the leg; the others sealed nothing at all.
	after, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, after, len(before), "no journal step was added")

	// A payer cannot take a proof, nor can a refund.
	buyer, _, buyerDeal := agreedFull(t)
	_, err = buyer.store.Settle(ctx, buyerDeal, SettleIn{Check: strings.Repeat("1", 64), Status: LegSettled, Proof: proofOf(preimage, intent)})
	require.Error(t, err)
	assert.Contains(t, inputReason(t, err), "preimage goes with what you received for a payment")
}

// A run that stopped after storing the proof's step and before appending it
// leaves one proof, not two, when the call is made again.
func TestSettleDoesNotSealASecondProofAfterAStoppedRun(t *testing.T) {
	ctx := t.Context()
	seller, dealID, intent := sellerWithIntent(t)
	preimage, hash := syntheticPayment("crash")

	func() {
		defer func() { require.Equal(t, "stopped", recover()) }()
		appendJournalHook = func() error { panic("stopped") }
		defer func() { appendJournalHook = nil }()
		_, _ = seller.store.Settle(ctx, dealID, lnPayeeIn(hash, proofOf(preimage, intent)))
	}()
	seller.tick()
	again, err := seller.store.Settle(ctx, dealID, lnPayeeIn(hash, proofOf(preimage, intent)))
	require.NoError(t, err)
	assert.True(t, again.Again, "the leg is the one the stopped run sealed")
	assert.Equal(t, 1, preimagesIn(t, seller, dealID, preimage))
	steps, err := seller.store.Steps(ctx, dealID)
	require.NoError(t, err)
	assert.Len(t, steps, 2, "the intent and one proof")
}
