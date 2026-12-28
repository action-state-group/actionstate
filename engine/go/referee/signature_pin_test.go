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
// SHA-384 capsule_id whose signature covers only its SHA-256 is refused on
// agent-action-capsule v0.31.0 in both BindOpenings and VerifyResult.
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

	assertMalformedCapsuleID := func(t *testing.T, body map[string]any) {
		t.Helper()
		res := verify.Verify(body, nil, nil)
		if res.OK {
			t.Fatalf("verify.Verify OK = true (findings=%+v), want false", res.Findings)
		}
		var saw bool
		for _, f := range res.Findings {
			if f.Code == "capsule_id_malformed" && f.Severity == "error" && f.Detail == "capsule_id MUST be 64 lowercase hex (§5.1)" {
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

			assertMalformedCapsuleID(t, body)
			if verdict, findings := envelope.VerifyRecordSignature(body); verdict != envelope.Authored {
				t.Fatalf("VerifyRecordSignature = (%q, %q), want %q", verdict, findings, envelope.Authored)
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

			assertMalformedCapsuleID(t, body)
			if verdict, findings := envelope.VerifyRecordSignature(body); verdict != envelope.Authored {
				t.Fatalf("VerifyRecordSignature = (%q, %q), want %q", verdict, findings, envelope.Authored)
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
func TestReanchorReferenceAcceptedWithInfoFinding(t *testing.T) {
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
	if !res.OK {
		t.Fatalf("verify.Verify OK = false (%+v), want true", res.Findings)
	}
	const wantDetail = "references[0].type is not agent-action-capsule, the one artifact type this verifier accepts; Unresolved (cause: context), informational, not rejected (§5.5.5)"
	var saw bool
	for _, f := range res.Findings {
		if f.Code == "reference_type_unresolved" && f.Severity == "info" && f.Detail == wantDetail {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("expected info finding reference_type_unresolved, got %+v", res.Findings)
	}

	if err := BindOpenings(
		Party{Half: buyerBytes, Action: "buy", Terms: termsBytes},
		Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
	); err != nil {
		t.Fatalf("BindOpenings = %v, want nil", err)
	}
}

// TestResultDigestUnsafeIntegerText pins that ResultDigest with an unsafe
// integer returns its present error text (empty Path) on main (db56e652b) and
// on agent-action-capsule v0.31.0.
func TestResultDigestUnsafeIntegerText(t *testing.T) {
	_, err := ResultDigest([]byte(`{"n":9007199254740992}`))
	if err == nil {
		t.Fatal("ResultDigest accepted unsafe integer, want error")
	}
	var unsafeErr *canonical.UnsafeIntError
	if !errors.As(err, &unsafeErr) {
		t.Fatalf("expected *canonical.UnsafeIntError, got %T (%v)", err, err)
	}
	const wantErr = "unsafe integer at : outside ±9007199254740991 (§5.1)"
	if unsafeErr.Path != "" || err.Error() != wantErr {
		t.Fatalf("ResultDigest err = %q (Path=%q), want %q (Path=%q)", err.Error(), unsafeErr.Path, wantErr, "")
	}
}

// TestNumericDecisionIDAccepted pins that a number as decision_id is accepted
// by BindOpenings and VerifyResult on main (db56e652b) and on
// agent-action-capsule v0.31.0. This test holds today's answer and does not
// state that the answer is correct.
func TestNumericDecisionIDAccepted(t *testing.T) {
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
	buyerBody["decision_id"] = json.Number("42")
	buyerBody, buyerBytes, buyerCID := sealSHA256Capsule(t, buyerBody, buyerPriv)
	_, sellerBytes, sellerCID := sealSHA256Capsule(t, testHalfBody(ad, "seller"), sellerPriv)

	if res := verify.Verify(buyerBody, nil, nil); !res.OK {
		t.Fatalf("verify.Verify(buyer) OK = false (%+v), want true", res.Findings)
	}
	if err := BindOpenings(
		Party{Half: buyerBytes, Action: "buy", Terms: termsBytes},
		Party{Half: sellerBytes, Action: "buy", Terms: termsBytes},
	); err != nil {
		t.Fatalf("BindOpenings = %v, want nil", err)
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
	resBody["decision_id"] = json.Number("42")
	resBody, resBytes, _ := sealSHA256Capsule(t, resBody, refPriv)

	if res := verify.Verify(resBody, nil, nil); !res.OK {
		t.Fatalf("verify.Verify(result) OK = false (%+v), want true", res.Findings)
	}
	if err := VerifyResult(resBytes, resDocBytes, Inputs{
		BuyerHalf: buyerBytes, SellerHalf: sellerBytes,
		BuyerTerms: refTermsBytes, SellerTerms: refTermsBytes,
	}); err != nil {
		t.Fatalf("VerifyResult = %v, want nil", err)
	}
}
