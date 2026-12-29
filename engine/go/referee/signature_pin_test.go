// SPDX-License-Identifier: Apache-2.0

package referee

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/envelope"
	"github.com/action-state-group/agent-action-capsule/go/verify"
)

func testCOSEEnvelope(pub, payload, sig []byte) string {
	return testCOSEEnvelopeWithAlg(0x27, pub, payload, sig)
}

func testCOSEEnvelopeWithAlg(algByte byte, pub, payload, sig []byte) string {
	var prot bytes.Buffer
	prot.Write([]byte{0xa3, 0x01, algByte, 0x03, 0x78, byte(len(envelope.ContentType))})
	prot.WriteString(envelope.ContentType)
	prot.Write([]byte{0x04, 0x58, byte(len(pub))})
	prot.Write(pub)
	protBytes := prot.Bytes()

	var cose bytes.Buffer
	cose.Write([]byte{0xd2, 0x84, 0x58, byte(len(protBytes))})
	cose.Write(protBytes)
	cose.WriteByte(0xa0)
	cose.Write([]byte{0x58, byte(len(payload))})
	cose.Write(payload)
	cose.Write([]byte{0x58, byte(len(sig))})
	cose.Write(sig)
	return hex.EncodeToString(cose.Bytes())
}

func testSignEd25519COSE(priv ed25519.PrivateKey, payload []byte) string {
	return testSignEd25519COSEWithAlg(0x27, priv, payload)
}

func testSignEd25519COSEWithAlg(algByte byte, priv ed25519.PrivateKey, payload []byte) string {
	pub := priv.Public().(ed25519.PublicKey)
	var prot bytes.Buffer
	prot.Write([]byte{0xa3, 0x01, algByte, 0x03, 0x78, byte(len(envelope.ContentType))})
	prot.WriteString(envelope.ContentType)
	prot.Write([]byte{0x04, 0x58, 0x20})
	prot.Write(pub)
	protBytes := prot.Bytes()

	var sigStruct bytes.Buffer
	sigStruct.Write([]byte{0x84, 0x6a})
	sigStruct.WriteString("Signature1")
	sigStruct.Write([]byte{0x58, byte(len(protBytes))})
	sigStruct.Write(protBytes)
	sigStruct.WriteByte(0x40)
	sigStruct.Write([]byte{0x58, byte(len(payload))})
	sigStruct.Write(payload)
	sig := ed25519.Sign(priv, sigStruct.Bytes())
	return testCOSEEnvelopeWithAlg(algByte, pub, payload, sig)
}

func testHalfBody(actionDigest, operator string) map[string]any {
	return map[string]any{
		"action_id":   "buy/signature-pin",
		"action_type": "fyi",
		"assurance": map[string]any{
			"attestation_mode": "self_attested",
			"effect_mode":      "none",
			"ledger_mode":      "standalone",
		},
		"canonicalization_id": "jcs",
		"developer":           "test",
		"format_version":      "4",
		"model_attestation": map[string]any{
			"compute_attestation": map[string]any{
				"action_digest": actionDigest,
			},
		},
		"operator":     operator,
		"spec_version": "draft-mih-scitt-agent-action-capsule-05",
		"timestamp":    "2026-11-22T04:57:22.346877Z",
	}
}

func testResultBody(buyerCID, sellerCID, resultDigest string) map[string]any {
	return map[string]any{
		"action_id":   "referee/signature-pin",
		"action_type": "fyi",
		"assurance": map[string]any{
			"attestation_mode": "self_attested",
			"effect_mode":      "none",
			"ledger_mode":      "standalone",
		},
		"canonicalization_id": "jcs",
		"developer":           "test",
		"format_version":      "4",
		"model_attestation": map[string]any{
			"compute_attestation": map[string]any{
				ResultBlock: map[string]any{
					"schema":        ResultSchema,
					"buyer_half":    buyerCID,
					"seller_half":   sellerCID,
					"result_digest": resultDigest,
				},
			},
		},
		"operator": "referee",
		"references": []any{
			map[string]any{"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": buyerCID},
			map[string]any{"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": sellerCID},
		},
		"spec_version": "draft-mih-scitt-agent-action-capsule-05",
		"timestamp":    "2026-11-22T04:57:22.346877Z",
	}
}

func testKey(seed byte) (ed25519.PrivateKey, ed25519.PublicKey) {
	var s [ed25519.SeedSize]byte
	s[0] = seed
	priv := ed25519.NewKeyFromSeed(s[:])
	return priv, priv.Public().(ed25519.PublicKey)
}

func sealSHA256Capsule(t *testing.T, body map[string]any, priv ed25519.PrivateKey) (map[string]any, []byte, string) {
	t.Helper()
	pub := priv.Public().(ed25519.PublicKey)
	cid, err := canonical.ComputeCapsuleID(body)
	if err != nil {
		t.Fatal(err)
	}
	cidBytes, err := hex.DecodeString(cid)
	if err != nil {
		t.Fatal(err)
	}
	body["capsule_id"] = cid
	body["key_id"] = hex.EncodeToString(pub)
	body["signature"] = testSignEd25519COSE(priv, cidBytes)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return body, raw, cid
}

// TestSmallOrderKeyRefused pins the agent-action-capsule v0.31.0 behavior for
// a producer signature made with a small-order Ed25519 public key: both
// BindOpenings and VerifyResult refuse it instead of accepting it.
func TestSmallOrderKeyRefused(t *testing.T) {
	buyerPriv, _ := testKey(1)
	sellerPriv, _ := testKey(2)
	refPriv, refPub := testKey(3)

	termsBytes := []byte(`{"item":"beans"}`)
	var termsVal any
	if err := json.Unmarshal(termsBytes, &termsVal); err != nil {
		t.Fatal(err)
	}
	ad, err := ActionDigest("buy", termsVal)
	if err != nil {
		t.Fatal(err)
	}

	_, goodBuyerBytes, buyerCID := sealSHA256Capsule(t, testHalfBody(ad, "buyer"), buyerPriv)
	_, sellerBytes, sellerCID := sealSHA256Capsule(t, testHalfBody(ad, "seller"), sellerPriv)

	// Control: normal Ed25519 signatures pass both BindOpenings and VerifyResult.
	if err := BindOpenings(
		Party{Half: goodBuyerBytes, Action: "buy", Terms: termsBytes},
		Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
	); err != nil {
		t.Fatalf("control BindOpenings: %v", err)
	}

	resDocBytes, err := json.Marshal(resultOf(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	resDigest, err := ResultDigest(resDocBytes)
	if err != nil {
		t.Fatal(err)
	}
	refTermsBytes, err := json.Marshal(map[string]any{
		"item":    "beans",
		"referee": map[string]any{"key_id": hex.EncodeToString(refPub)},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, goodResultBytes, _ := sealSHA256Capsule(t, testResultBody(buyerCID, sellerCID, resDigest), refPriv)
	if err := VerifyResult(goodResultBytes, resDocBytes, Inputs{
		BuyerHalf: goodBuyerBytes, SellerHalf: sellerBytes,
		BuyerTerms: refTermsBytes, SellerTerms: refTermsBytes,
	}); err != nil {
		t.Fatalf("control VerifyResult: %v", err)
	}

	// Small-order Ed25519 public key (identity point) with a signature that
	// satisfies the non-strict verification equation.
	smallPub := make([]byte, ed25519.PublicKeySize)
	smallPub[0] = 0x01
	smallSig := make([]byte, ed25519.SignatureSize)
	smallSig[0] = 0x01

	t.Run("BindOpenings", func(t *testing.T) {
		body := testHalfBody(ad, "buyer-small-order")
		cid, err := canonical.ComputeCapsuleID(body)
		if err != nil {
			t.Fatal(err)
		}
		cidBytes, err := hex.DecodeString(cid)
		if err != nil {
			t.Fatal(err)
		}
		body["capsule_id"] = cid
		body["key_id"] = hex.EncodeToString(smallPub)
		body["signature"] = testCOSEEnvelope(smallPub, cidBytes, smallSig)

		if res := verify.Verify(body, nil, nil); !res.OK {
			t.Fatalf("verify.Verify(body) OK = false (%+v), want true", res.Findings)
		}
		verdict, findings := envelope.VerifyRecordSignature(body)
		wantMsg := "capsule_id=" + cid + ": self-attested Ed25519 signature does not verify against key_id -- content, signature, or key_id was tampered or forged"
		if verdict != envelope.Invalid || len(findings) != 1 || findings[0] != wantMsg {
			t.Fatalf("VerifyRecordSignature = (%q, %q), want (%q, [%q])", verdict, findings, envelope.Invalid, wantMsg)
		}

		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		err = BindOpenings(
			Party{Half: raw, Action: "buy", Terms: termsBytes},
			Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
		)
		var re *Error
		if !errors.As(err, &re) || re.Code != CodeHalfUnverified || re.Detail != "the buyer's half does not verify under the key it carries" {
			t.Fatalf("BindOpenings = %v, want %s (%q)", err, CodeHalfUnverified, "the buyer's half does not verify under the key it carries")
		}
	})

	t.Run("VerifyResult", func(t *testing.T) {
		body := testResultBody(buyerCID, sellerCID, resDigest)
		cid, err := canonical.ComputeCapsuleID(body)
		if err != nil {
			t.Fatal(err)
		}
		cidBytes, err := hex.DecodeString(cid)
		if err != nil {
			t.Fatal(err)
		}
		body["capsule_id"] = cid
		body["key_id"] = hex.EncodeToString(smallPub)
		body["signature"] = testCOSEEnvelope(smallPub, cidBytes, smallSig)

		if res := verify.Verify(body, nil, nil); !res.OK {
			t.Fatalf("verify.Verify(result) OK = false (%+v), want true", res.Findings)
		}
		verdict, findings := envelope.VerifyRecordSignature(body)
		wantMsg := "capsule_id=" + cid + ": self-attested Ed25519 signature does not verify against key_id -- content, signature, or key_id was tampered or forged"
		if verdict != envelope.Invalid || len(findings) != 1 || findings[0] != wantMsg {
			t.Fatalf("VerifyRecordSignature = (%q, %q), want (%q, [%q])", verdict, findings, envelope.Invalid, wantMsg)
		}

		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		soTerms, err := json.Marshal(map[string]any{
			"item":    "beans",
			"referee": map[string]any{"key_id": hex.EncodeToString(smallPub)},
		})
		if err != nil {
			t.Fatal(err)
		}
		err = VerifyResult(raw, resDocBytes, Inputs{
			BuyerHalf: goodBuyerBytes, SellerHalf: sellerBytes,
			BuyerTerms: soTerms, SellerTerms: soTerms,
		})
		var re *Error
		if !errors.As(err, &re) || re.Code != CodeResultUnverified || re.Detail != "the Result capsule does not verify under the key it carries" {
			t.Fatalf("VerifyResult = %v, want %s (%q)", err, CodeResultUnverified, "the Result capsule does not verify under the key it carries")
		}
	})
}

// TestSHA384CapsuleIDWithSHA256SignatureRefused pins that a capsule with a
// SHA-384 capsule_id whose signature covers only its SHA-256 is refused by both
// BindOpenings and VerifyResult. verify.Verify, which checks no signature, passes
// the one that declares digest_alg SHA-384.
func TestSHA384CapsuleIDWithSHA256SignatureRefused(t *testing.T) {
	buyerPriv, buyerPub := testKey(11)
	sellerPriv, _ := testKey(12)
	refPriv, refPub := testKey(13)

	termsBytes := []byte(`{"item":"beans"}`)
	var termsVal any
	if err := json.Unmarshal(termsBytes, &termsVal); err != nil {
		t.Fatal(err)
	}
	ad, err := ActionDigest("buy", termsVal)
	if err != nil {
		t.Fatal(err)
	}

	_, goodBuyerBytes, buyerCID := sealSHA256Capsule(t, testHalfBody(ad, "buyer"), buyerPriv)
	_, sellerBytes, sellerCID := sealSHA256Capsule(t, testHalfBody(ad, "seller"), sellerPriv)

	resDocBytes, err := json.Marshal(resultOf(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	resDigest, err := ResultDigest(resDocBytes)
	if err != nil {
		t.Fatal(err)
	}
	refTermsBytes, err := json.Marshal(map[string]any{
		"item":    "beans",
		"referee": map[string]any{"key_id": hex.EncodeToString(refPub)},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Control: normal SHA-256 Result capsule is accepted.
	_, goodResultBytes, _ := sealSHA256Capsule(t, testResultBody(buyerCID, sellerCID, resDigest), refPriv)
	if err := VerifyResult(goodResultBytes, resDocBytes, Inputs{
		BuyerHalf: goodBuyerBytes, SellerHalf: sellerBytes,
		BuyerTerms: refTermsBytes, SellerTerms: refTermsBytes,
	}); err != nil {
		t.Fatalf("control VerifyResult: %v", err)
	}

	assertCapsuleID := func(t *testing.T, body map[string]any, declared bool) {
		t.Helper()
		res := verify.Verify(body, nil, nil)
		if declared {
			if !res.OK {
				t.Fatalf("verify.Verify OK = false (%+v), want true", res.Findings)
			}
			return
		}
		if res.OK {
			t.Fatalf("verify.Verify OK = true (findings=%+v), want false", res.Findings)
		}
		var saw bool
		for _, f := range res.Findings {
			if f.Code == "capsule_id_malformed" && f.Severity == "error" && f.Detail == "capsule_id MUST be 64 lowercase hex for digest_alg SHA-256 (§5.1)" {
				saw = true
			}
		}
		if !saw {
			t.Fatalf("expected error finding capsule_id_malformed (64 lowercase hex), got %+v", res.Findings)
		}
	}

	for _, tc := range []struct {
		name         string
		setDigestAlg bool
	}{
		{"with digest_alg SHA-384", true},
		{"without digest_alg", false},
	} {
		t.Run("BindOpenings/"+tc.name, func(t *testing.T) {
			body := testHalfBody(ad, "buyer-sha384")
			if tc.setDigestAlg {
				body["digest_alg"] = "SHA-384"
			}
			jcs, err := canonical.JCS(body)
			if err != nil {
				t.Fatal(err)
			}
			sum256 := sha256.Sum256([]byte(jcs))
			sum384 := sha512.Sum384([]byte(jcs))
			body["capsule_id"] = hex.EncodeToString(sum384[:])
			body["key_id"] = hex.EncodeToString(buyerPub)
			body["signature"] = testSignEd25519COSE(buyerPriv, sum256[:])

			assertCapsuleID(t, body, tc.setDigestAlg)
			// The signature check reads the declaration: a SHA-384 record with an
			// Ed25519 signature is invalid, one that declares nothing is SHA-256.
			want := envelope.Authored
			if tc.setDigestAlg {
				want = envelope.Invalid
			}
			if verdict, findings := envelope.VerifyRecordSignature(body); verdict != want {
				t.Fatalf("VerifyRecordSignature = (%q, %q), want %q", verdict, findings, want)
			}

			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			err = BindOpenings(
				Party{Half: raw, Action: "buy", Terms: termsBytes},
				Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
			)
			var re *Error
			if !errors.As(err, &re) || re.Code != CodeHalfUnverified || re.Detail != "the buyer's half does not verify under the key it carries" {
				t.Fatalf("BindOpenings = %v, want %s (%q)", err, CodeHalfUnverified, "the buyer's half does not verify under the key it carries")
			}
		})

		t.Run("VerifyResult/"+tc.name, func(t *testing.T) {
			body := testResultBody(buyerCID, sellerCID, resDigest)
			if tc.setDigestAlg {
				body["digest_alg"] = "SHA-384"
			}
			jcs, err := canonical.JCS(body)
			if err != nil {
				t.Fatal(err)
			}
			sum256 := sha256.Sum256([]byte(jcs))
			sum384 := sha512.Sum384([]byte(jcs))
			body["capsule_id"] = hex.EncodeToString(sum384[:])
			body["key_id"] = hex.EncodeToString(refPub)
			body["signature"] = testSignEd25519COSE(refPriv, sum256[:])

			assertCapsuleID(t, body, tc.setDigestAlg)
			// The signature check reads the declaration: a SHA-384 record with an
			// Ed25519 signature is invalid, one that declares nothing is SHA-256.
			want := envelope.Authored
			if tc.setDigestAlg {
				want = envelope.Invalid
			}
			if verdict, findings := envelope.VerifyRecordSignature(body); verdict != want {
				t.Fatalf("VerifyRecordSignature = (%q, %q), want %q", verdict, findings, want)
			}

			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			err = VerifyResult(raw, resDocBytes, Inputs{
				BuyerHalf: goodBuyerBytes, SellerHalf: sellerBytes,
				BuyerTerms: refTermsBytes, SellerTerms: refTermsBytes,
			})
			var re *Error
			if !errors.As(err, &re) || re.Code != CodeResultUnverified || re.Detail != "the Result capsule does not verify under the key it carries" {
				t.Fatalf("VerifyResult = %v, want %s (%q)", err, CodeResultUnverified, "the Result capsule does not verify under the key it carries")
			}
		})
	}
}

// TestProducerEnvelopeAlgEd25519Refused pins that a Producer Envelope carrying
// COSE alg -19 (Ed25519) instead of -8 (EdDSA) is refused on main (db56e652b)
// and on agent-action-capsule v0.31.0.
func TestProducerEnvelopeAlgEd25519Refused(t *testing.T) {
	buyerPriv, buyerPub := testKey(21)
	sellerPriv, _ := testKey(22)
	refPriv, refPub := testKey(23)

	termsBytes := []byte(`{"item":"beans"}`)
	var termsVal any
	if err := json.Unmarshal(termsBytes, &termsVal); err != nil {
		t.Fatal(err)
	}
	ad, err := ActionDigest("buy", termsVal)
	if err != nil {
		t.Fatal(err)
	}

	_, goodBuyerBytes, buyerCID := sealSHA256Capsule(t, testHalfBody(ad, "buyer"), buyerPriv)
	_, sellerBytes, sellerCID := sealSHA256Capsule(t, testHalfBody(ad, "seller"), sellerPriv)

	body := testHalfBody(ad, "buyer-alg19")
	cid, err := canonical.ComputeCapsuleID(body)
	if err != nil {
		t.Fatal(err)
	}
	cidBytes, err := hex.DecodeString(cid)
	if err != nil {
		t.Fatal(err)
	}
	body["capsule_id"] = cid
	body["key_id"] = hex.EncodeToString(buyerPub)
	body["signature"] = testSignEd25519COSEWithAlg(0x32, buyerPriv, cidBytes) // CBOR negative int -19

	verdict, findings := envelope.VerifyRecordSignature(body)
	wantMsg := "capsule_id=" + cid + ": self-attested Ed25519 signature does not verify against key_id -- content, signature, or key_id was tampered or forged"
	if verdict != envelope.Invalid || len(findings) != 1 || findings[0] != wantMsg {
		t.Fatalf("VerifyRecordSignature = (%q, %q), want (%q, [%q])", verdict, findings, envelope.Invalid, wantMsg)
	}

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	err = BindOpenings(
		Party{Half: raw, Action: "buy", Terms: termsBytes},
		Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
	)
	var re *Error
	if !errors.As(err, &re) || re.Code != CodeHalfUnverified || re.Detail != "the buyer's half does not verify under the key it carries" {
		t.Fatalf("BindOpenings = %v, want %s", err, CodeHalfUnverified)
	}

	resDocBytes, err := json.Marshal(resultOf(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	resDigest, err := ResultDigest(resDocBytes)
	if err != nil {
		t.Fatal(err)
	}
	refTermsBytes, err := json.Marshal(map[string]any{
		"item":    "beans",
		"referee": map[string]any{"key_id": hex.EncodeToString(refPub)},
	})
	if err != nil {
		t.Fatal(err)
	}
	resBody := testResultBody(buyerCID, sellerCID, resDigest)
	rcid, err := canonical.ComputeCapsuleID(resBody)
	if err != nil {
		t.Fatal(err)
	}
	rcidBytes, err := hex.DecodeString(rcid)
	if err != nil {
		t.Fatal(err)
	}
	resBody["capsule_id"] = rcid
	resBody["key_id"] = hex.EncodeToString(refPub)
	resBody["signature"] = testSignEd25519COSEWithAlg(0x32, refPriv, rcidBytes)
	resRaw, err := json.Marshal(resBody)
	if err != nil {
		t.Fatal(err)
	}
	err = VerifyResult(resRaw, resDocBytes, Inputs{
		BuyerHalf: goodBuyerBytes, SellerHalf: sellerBytes,
		BuyerTerms: refTermsBytes, SellerTerms: refTermsBytes,
	})
	if !errors.As(err, &re) || re.Code != CodeResultUnverified || re.Detail != "the Result capsule does not verify under the key it carries" {
		t.Fatalf("VerifyResult = %v, want %s", err, CodeResultUnverified)
	}
}

// TestReanchorReferenceAcceptedWithInfoFinding pins that a reference of type
// agent-action-capsule-reanchor with digest "abc" is accepted with its
// reference_type_unresolved info finding on main (db56e652b) and on
// agent-action-capsule v0.31.0.
func TestReanchorReferenceShortDigestRefused(t *testing.T) {
	buyerPriv, _ := testKey(31)
	sellerPriv, _ := testKey(32)

	termsBytes := []byte(`{"item":"beans"}`)
	var termsVal any
	if err := json.Unmarshal(termsBytes, &termsVal); err != nil {
		t.Fatal(err)
	}
	ad, err := ActionDigest("buy", termsVal)
	if err != nil {
		t.Fatal(err)
	}

	buyerBody := testHalfBody(ad, "buyer-reanchor")
	buyerBody["references"] = []any{
		map[string]any{
			"type":       "agent-action-capsule-reanchor",
			"digest_alg": "SHA-256",
			"digest":     "abc",
		},
	}
	buyerBody, buyerBytes, _ := sealSHA256Capsule(t, buyerBody, buyerPriv)
	_, sellerBytes, _ := sealSHA256Capsule(t, testHalfBody(ad, "seller"), sellerPriv)

	res := verify.Verify(buyerBody, nil, nil)
	if res.OK || len(res.Findings) == 0 || res.Findings[0].Code != "reference_malformed" {
		t.Fatalf("verify.Verify = %v (%+v), want reference_malformed", res.OK, res.Findings)
	}
	err = BindOpenings(
		Party{Half: buyerBytes, Action: "buy", Terms: termsBytes},
		Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
	)
	var refErr *Error
	if !errors.As(err, &refErr) || refErr.Code != CodeHalfUnverified {
		t.Fatalf("BindOpenings = %v, want %s", err, CodeHalfUnverified)
	}
}

// TestResultDigestUnsafeIntegerText pins that ResultDigest with an unsafe
// integer names the member in its error.
func TestResultDigestUnsafeIntegerText(t *testing.T) {
	_, err := ResultDigest([]byte(`{"n":9007199254740992}`))
	if err == nil {
		t.Fatal("ResultDigest accepted unsafe integer, want error")
	}
	var unsafeErr *canonical.UnsafeIntError
	if !errors.As(err, &unsafeErr) {
		t.Fatalf("expected *canonical.UnsafeIntError, got %T (%v)", err, err)
	}
	const wantErr = "unsafe integer at $.n: outside ±9007199254740991 (§5.1)"
	if unsafeErr.Path != "$.n" || err.Error() != wantErr {
		t.Fatalf("ResultDigest err = %q (Path=%q), want %q (Path=%q)", err.Error(), unsafeErr.Path, wantErr, "$.n")
	}
}

// A decision_id that is not a string is refused, in a half and in a Result
// capsule (actionstate#3892).
func TestNonStringDecisionIDRefused(t *testing.T) {
	for name, id := range map[string]any{"number": json.Number("123"), "null": nil} {
		t.Run(name, func(t *testing.T) { testNonStringDecisionID(t, id) })
	}
}

func testNonStringDecisionID(t *testing.T, id any) {
	t.Helper()
	buyerPriv, _ := testKey(41)
	sellerPriv, _ := testKey(42)
	refPriv, refPub := testKey(43)

	termsBytes := []byte(`{"item":"beans"}`)
	var termsVal any
	if err := json.Unmarshal(termsBytes, &termsVal); err != nil {
		t.Fatal(err)
	}
	ad, err := ActionDigest("buy", termsVal)
	if err != nil {
		t.Fatal(err)
	}

	buyerBody := testHalfBody(ad, "buyer-num-decid")
	buyerBody["decision_id"] = id
	buyerBody, buyerBytes, _ := sealSHA256Capsule(t, buyerBody, buyerPriv)
	_, sellerBytes, sellerCID := sealSHA256Capsule(t, testHalfBody(ad, "seller"), sellerPriv)

	refused := func(what string, err error, code string) {
		t.Helper()
		var refErr *Error
		if !errors.As(err, &refErr) || string(refErr.Code) != code {
			t.Fatalf("%s = %v, want %s", what, err, code)
		}
	}
	if res := verify.Verify(buyerBody, nil, nil); res.OK || len(res.Findings) == 0 || res.Findings[0].Code != "field_not_string" {
		t.Fatalf("verify.Verify(buyer) = %v (%+v), want field_not_string", res.OK, res.Findings)
	}
	refused("BindOpenings", BindOpenings(
		Party{Half: buyerBytes, Action: "buy", Terms: termsBytes},
		Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
	), CodeHalfUnverified)
	_, goodBytes, goodCID := sealSHA256Capsule(t, testHalfBody(ad, "buyer"), buyerPriv)

	resDocBytes, err := json.Marshal(resultOf(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	resDigest, err := ResultDigest(resDocBytes)
	if err != nil {
		t.Fatal(err)
	}
	refTermsBytes, err := json.Marshal(map[string]any{
		"item":    "beans",
		"referee": map[string]any{"key_id": hex.EncodeToString(refPub)},
	})
	if err != nil {
		t.Fatal(err)
	}
	resBody := testResultBody(goodCID, sellerCID, resDigest)
	resBody["decision_id"] = id
	resBody, resBytes, _ := sealSHA256Capsule(t, resBody, refPriv)

	refused("VerifyResult", VerifyResult(resBytes, resDocBytes, Inputs{
		BuyerHalf: goodBytes, SellerHalf: sellerBytes,
		BuyerTerms: refTermsBytes, SellerTerms: refTermsBytes,
	}), CodeResultUnverified)
}

// A digest_alg other than "SHA-384" or absence is refused. The input is a half
// sealed by the earlier library, which accepted it.
func TestUnsupportedDigestAlgRefused(t *testing.T) {
	const half = `{"action_id":"buy/signature-pin","action_type":"fyi","assurance":{"attestation_mode":"self_attested","effect_mode":"none","ledger_mode":"standalone"},"canonicalization_id":"jcs","capsule_id":"828024f755909841525799361ed1d91fb6140a702b45c0af4065c7d0fdb3d0c3","developer":"test","digest_alg":"x","format_version":"4","key_id":"cecc1507dc1ddd7295951c290888f095adb9044d1b73d696e6df065d683bd4fc","model_attestation":{"compute_attestation":{"action_digest":"758161e34ab20102ae0de1611fb8196e22ad173b3ae94aaf8c113749a1693fd8"}},"operator":"buyer","signature":"d284584ca301270378236170706c69636174696f6e2f6167656e742d616374696f6e2d63617073756c652d6964045820cecc1507dc1ddd7295951c290888f095adb9044d1b73d696e6df065d683bd4fca05820828024f755909841525799361ed1d91fb6140a702b45c0af4065c7d0fdb3d0c3584066c06b7c88156468761a3c6c876a9727fe3be246fe554170886669148dbc0bc214f4efb38c0c5bde6cc58e098d5ad65ada2b0fa06b3d42f468ed95549778d208","spec_version":"draft-mih-scitt-agent-action-capsule-05","timestamp":"2026-11-22T04:57:22.346877Z"}`
	seller, _ := testKey(2)
	terms := []byte(`{"item":"beans"}`)
	var termsVal any
	if err := json.Unmarshal(terms, &termsVal); err != nil {
		t.Fatal(err)
	}
	ad, err := ActionDigest("buy", termsVal)
	if err != nil {
		t.Fatal(err)
	}
	_, sellerBytes, _ := sealSHA256Capsule(t, testHalfBody(ad, "seller"), seller)
	err = BindOpenings(
		Party{Half: []byte(half), Action: "buy", Terms: terms},
		Party{Half: sellerBytes, Action: "buy", Terms: terms},
	)
	var refErr *Error
	if !errors.As(err, &refErr) || refErr.Code != CodeHalfUnverified {
		t.Fatalf("BindOpenings = %v, want %s", err, CodeHalfUnverified)
	}
}
