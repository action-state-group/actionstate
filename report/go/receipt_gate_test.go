// SPDX-License-Identifier: Apache-2.0

package report

import (
	"crypto"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	"github.com/action-state-group/actionstate/report/viewer/go/receipt"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/envelope"
	aacverify "github.com/action-state-group/agent-action-capsule/go/verify"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/fxamacker/cbor/v2"
)

// testdata/viewer-receipts holds two receipts from capsule-viewer's
// tests/testdata/receipt (README there): a Mesh node's payer copy, which is a
// producer selection (strict verify: INCOMPLETE, interval coverage withheld as
// selection_not_checkable), and a seller's keep copy (VALID).
const (
	meshPayer  = "testdata/viewer-receipts/mesh-payer.bundle.json"
	sellerKeep = "testdata/viewer-receipts/seller-keep.bundle.json"
)

// mutated is the fixture with change applied to its decoded JSON.
func mutated(t *testing.T, path string, change func(map[string]interface{})) map[string]interface{} {
	t.Helper()
	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(mustRead(t, path), &raw))
	change(raw)
	b, err := json.Marshal(raw)
	require.NoError(t, err)
	value, err := cli.DecodeBundleJSON(b)
	require.NoError(t, err)
	return value
}

func decoded(t *testing.T, path string) map[string]interface{} {
	return mutated(t, path, func(map[string]interface{}) {})
}

// A carried receipt is held to the verdict of the page that opens it: a
// producer selection passes on its other checks, as the page runtime and the
// receipt modules read it (capsule-viewer#386). The core page gate alone
// refuses it.
func TestAProducerSelectedReceiptPassesThePagesVerdict(t *testing.T) {
	payer := decoded(t, meshPayer)
	assert.ErrorContains(t, cli.PageGate(payer), "INCOMPLETE")
	assert.NoError(t, receiptPageGate(payer))
	assert.NoError(t, receiptPageGate(decoded(t, sellerKeep)))
}

// The exemption is the producer selection's coverage alone: a receipt with
// anything else unmet stays refused, with the page gate's reason. A record
// that is unsigned, or whose signature cannot be checked, is refused too
// (TestAReceiptWithARecordNotSignedByItsProducerIsRefused).
func TestAReceiptWithAnythingElseUnmetIsStillRefused(t *testing.T) {
	cases := map[string]func(map[string]interface{}){
		// Not a producer selection: its coverage is withheld for another reason.
		"not a selection": func(b map[string]interface{}) {
			b["completeness"].(map[string]interface{})["selection"] = "complete"
		},
		// A record's signature no longer verifies.
		"signature": func(b map[string]interface{}) {
			r := b["records"].([]interface{})[0].(map[string]interface{})
			sig := r["signature"].(string)
			r["signature"] = strings.Repeat("A", len(sig))
		},
		// A record changed after it was sealed.
		"tampered record": func(b map[string]interface{}) {
			b["records"].([]interface{})[0].(map[string]interface{})["timestamp"] = "2001-01-01T00:00:00Z"
		},
		// A record's membership proof is gone.
		"membership": func(b map[string]interface{}) {
			b["completeness_certificate"].(map[string]interface{})["memberships"] = []interface{}{}
		},
		// The checkpoint's signature no longer verifies.
		"checkpoint": func(b map[string]interface{}) {
			cp := b["checkpoint"].(map[string]interface{})
			cp["root"] = strings.Repeat("0", len(cp["root"].(string)))
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, receiptPageGate(mutated(t, meshPayer, change)))
		})
	}
}

// mldsaSign replaces record's producer signature with an ML-DSA-65 Producer
// Envelope over its capsule_id, and returns the key that verifies it.
func mldsaSign(t *testing.T, record map[string]interface{}) cosekey.Key {
	t.Helper()
	private, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), make([]byte, mldsa.PrivateKeySize))
	require.NoError(t, err)
	key := cosekey.Key{Kty: cosekey.KtyAKP, Alg: envelope.COSEAlgorithmMLDSA65, Pub: private.PublicKey().Bytes()}
	payload, err := hex.DecodeString(record["capsule_id"].(string))
	require.NoError(t, err)
	mode, err := cbor.CanonicalEncOptions().EncMode()
	require.NoError(t, err)
	kid := cosekey.Thumbprint(key, crypto.SHA256)
	protected, err := mode.Marshal(map[int64]interface{}{1: key.Alg, 3: envelope.ContentType, 4: kid})
	require.NoError(t, err)
	toBeSigned, err := mode.Marshal([]interface{}{"Signature1", protected, []byte{}, payload})
	require.NoError(t, err)
	signature, err := private.SignDeterministic(toBeSigned, nil)
	require.NoError(t, err)
	data, err := mode.Marshal(cbor.Tag{Number: 18, Content: []interface{}{protected, map[int64]interface{}{}, payload, signature}})
	require.NoError(t, err)
	record["signature"], record["key_id"] = hex.EncodeToString(data), hex.EncodeToString(kid)
	return key
}

// Build carries a producer selection only when every record's producer
// signature verifies: one with no signature, or with one whose key is not
// available, is refused with no page, naming the record (evidencebook#1543).
func TestAReceiptWithARecordNotSignedByItsProducerIsRefused(t *testing.T) {
	module, err := receipt.Module(receipt.Unilateral)
	require.NoError(t, err)
	var keys []cosekey.Key
	cases := map[string]struct {
		change func(map[string]interface{})
		grade  string
		// record is the index of the record changed: not the first where the
		// refusal must name it, so every record is shown to be read.
		record int
		// refusal is what Build's error says; "" admits the receipt.
		refusal func(id string) string
	}{
		"signed": {change: func(map[string]interface{}) {}, grade: envelope.Authored},
		"unsigned": {
			change: func(r map[string]interface{}) { delete(r, "signature"); delete(r, "key_id") },
			grade:  envelope.Unclaimed,
			record: 1,
			refusal: func(id string) string {
				return `receipts: the receipt bundle of the deal named by claims[0] is not carried: record ` + id + ` is not signed by its producer`
			},
		},
		"no key for the signature": {
			change: func(r map[string]interface{}) { keys = []cosekey.Key{mldsaSign(t, r)} },
			grade:  envelope.Unchecked,
			record: 2,
			refusal: func(id string) string {
				return `receipts: the receipt bundle of the deal named by claims[0] is not carried: record ` + id + ` has a signature that cannot be checked here, because the key it names is not available`
			},
		},
		"invalid signature": {
			change: func(r map[string]interface{}) { r["signature"] = strings.Repeat("A", len(r["signature"].(string))) },
			grade:  envelope.Invalid,
			refusal: func(string) string {
				return `receipts: the receipt bundle of the deal named by claims[0] does not pass the page gate`
			},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var id string
			value := mutated(t, meshPayer, func(b map[string]interface{}) {
				record := b["records"].([]interface{})[c.record].(map[string]interface{})
				id = record["capsule_id"].(string)
				c.change(record)
			})
			strict := aacbundle.VerifyStrict(value, aacbundle.StrictOptions{})
			require.Equal(t, c.grade, strict.Records[c.record].Signature)
			if c.grade == envelope.Unchecked {
				// The signature itself is good: only its key is missing.
				with := aacbundle.VerifyStrict(value, aacbundle.StrictOptions{Options: aacbundle.Options{CandidateKeys: keys}})
				require.Equal(t, envelope.Authored, with.Records[c.record].Signature)
			}
			text, err := json.Marshal(value)
			require.NoError(t, err)
			view := settlementView(t, Receipt{Exchange: exchange(t), Bundle: string(text)})
			view.Receipts.Modules = []emitter.Module{module}

			page, err := Build(mustRead(t, settlementBundle), view)
			if c.refusal != nil {
				require.ErrorIs(t, err, ErrRefused)
				if c.grade == envelope.Invalid {
					// The page gate's refusal goes on to give its own reason.
					assert.ErrorContains(t, err, c.refusal(id))
				} else {
					assert.EqualError(t, err, c.refusal(id))
				}
				assert.Nil(t, page)
				return
			}
			require.NoError(t, err)
			assert.Empty(t, page.IgnoredReceipts)
			receipts, ok := optionsOf(t, string(page.HTML))["receipts"].(map[string]any)
			require.True(t, ok, "the page carries the receipts setting")
			assert.Equal(t, string(text), receipts["d1"])
		})
	}
}

// A bundle with no records, or with a signature that does not verify, keeps
// the page gate's refusal.
func TestAnythingButAMissingOrUncheckedSignatureKeepsThePageGatesRefusal(t *testing.T) {
	gate := errors.New("the page gate's reason")
	assert.Equal(t, gate, producerSigned(map[string]interface{}{}, gate))
	assert.NoError(t, producerSigned(decoded(t, meshPayer), gate))
	forged := mutated(t, meshPayer, func(b map[string]interface{}) {
		r := b["records"].([]interface{})[0].(map[string]interface{})
		r["signature"] = strings.Repeat("A", len(r["signature"].(string)))
	})
	assert.Equal(t, gate, producerSigned(forged, gate))
}

// The real receipt modules take the receipts they are for: a Mesh payer's
// copy is the unilateral module's, a seller's copy the seller module's, and
// a copy neither takes is refused.
func TestTheRealReceiptModulesTakeTheirReceipts(t *testing.T) {
	manifests := map[string]presentation.Manifest{}
	var all []presentation.Manifest
	for _, kind := range []string{receipt.Unilateral, receipt.Seller} {
		module, err := receipt.Module(kind)
		require.NoError(t, err)
		m, err := presentation.ParseManifest(module.Manifest)
		require.NoError(t, err)
		manifests[kind] = m
		all = append(all, m)
	}
	r := func(path string) Receipt { return Receipt{Exchange: "ex", Bundle: string(mustRead(t, path))} }
	assert.NoError(t, checkReceiptBundle("d1", r(meshPayer), []presentation.Manifest{manifests[receipt.Unilateral]}))
	assert.Error(t, checkReceiptBundle("d1", r(meshPayer), []presentation.Manifest{manifests[receipt.Seller]}))
	assert.NoError(t, checkReceiptBundle("d1", r(sellerKeep), []presentation.Manifest{manifests[receipt.Seller]}))
	assert.Error(t, checkReceiptBundle("d1", r(sellerKeep), []presentation.Manifest{manifests[receipt.Unilateral]}))
	assert.NoError(t, checkReceiptBundle("d1", r(meshPayer), all))
	assert.NoError(t, checkReceiptBundle("d1", r(sellerKeep), all))
}

// Only a producer selection is admitted on the page verdict. A bundle the
// page verdict would otherwise tolerate (here, membership failed only by
// records outside any checkpoint) is not admitted unless its coverage reads
// as a selection, and a selection with any other unmet claim is not either.
func TestOnlyAProducerSelectionIsAdmittedOnThePageVerdict(t *testing.T) {
	pass := aacbundle.ClaimResult{Status: "pass", Findings: []string{}}
	selection := aacbundle.ClaimResult{Status: "withheld", Findings: []string{"selection_not_checkable"}}
	verified := aacbundle.VerificationResult{GraphClosure: pass, IntervalCoverage: selection, PerRecordMembership: pass}
	assert.True(t, admittedSelection(verified))

	notSelection := verified
	notSelection.IntervalCoverage = aacbundle.ClaimResult{Status: "withheld", Findings: []string{"range_proof_missing"}}
	assert.False(t, admittedSelection(notSelection))
	complete := verified
	complete.IntervalCoverage = pass
	assert.False(t, admittedSelection(complete), "a complete bundle the page gate refused is not admitted here")

	closure := verified
	closure.GraphClosure = aacbundle.ClaimResult{Status: "fail", Findings: []string{"missing_parent"}}
	assert.False(t, admittedSelection(closure))
	membership := verified
	membership.PerRecordMembership = aacbundle.ClaimResult{Status: "fail", Findings: []string{"membership_proof_invalid"}}
	assert.False(t, admittedSelection(membership))
	capsule := verified
	capsule.CapsuleResults = map[string]aacverify.VerificationResult{"c": {OK: false}}
	assert.False(t, admittedSelection(capsule))
}

// A real bundle the core gate refuses but the page verdict alone would pass
// (a bogus witness on a seller's complete copy) is not a producer selection,
// so it stays refused.
func TestACompleteReceiptTheCoreGateRefusesStaysRefused(t *testing.T) {
	bogus := mutated(t, sellerKeep, func(b map[string]interface{}) {
		b["checkpoint"].(map[string]interface{})["witnesses"] = []interface{}{map[string]interface{}{"key_id": "w", "signature": "AAAA"}}
	})
	require.Error(t, cli.PageGate(bogus))
	assert.Error(t, receiptPageGate(bogus))
}
