// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/fxamacker/cbor/v2"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

type pg4SettlementFixture struct {
	Target              string                   `json:"target"`
	RefuseInput         []pg4ErrCase             `json:"refuse_settlement_input"`
	TermsLegID          []pg4StringCase          `json:"terms_leg_id"`
	SettlementNoteEvent []pg4SettlementNoteCase  `json:"settlement_note_event"`
	CheckSettlementNote []pg4ErrCase             `json:"check_settlement_note"`
	V0LegsAndCommand    []pg4V0SettlementCmdCase `json:"v0_legs_and_command"`
}

type pg4SettlementNoteCase struct {
	Name          string   `json:"name"`
	EventJCS      string   `json:"event_jcs,omitempty"`
	EventSHA256   string   `json:"event_sha256,omitempty"`
	ObjectDigests []string `json:"object_digests,omitempty"`
	ErrorKind     string   `json:"error_kind,omitempty"`
	Error         string   `json:"error,omitempty"`
	SafeError     string   `json:"safe_error,omitempty"`
}

type pg4PinnedSettlementLeg struct {
	Label          string `json:"label"`
	CapsuleJCS     string `json:"capsule_jcs"`
	CapsuleSHA256  string `json:"capsule_sha256"`
	EnvelopeSHA256 string `json:"envelope_sha256"`
}

type pg4V0SettlementCmdCase struct {
	Name         string                   `json:"name"`
	LegCount     int                      `json:"leg_count,omitempty"`
	ObjectCount  int                      `json:"object_count,omitempty"`
	Legs         []pg4PinnedSettlementLeg `json:"legs,omitempty"`
	Objects      map[string]string        `json:"objects,omitempty"`
	StdoutJCS    string                   `json:"stdout_jcs,omitempty"`
	StdoutSHA256 string                   `json:"stdout_sha256,omitempty"`
	ErrorKind    string                   `json:"error_kind,omitempty"`
	Error        string                   `json:"error,omitempty"`
	SafeError    string                   `json:"safe_error,omitempty"`
}

func TestPinnedSettlement(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedSettlement"))

	fix := pg4SettlementFixture{
		Target: "deal/go/internal/deal/deal_settlement.go",
	}

	// 1. refuseSettlementInput.
	for _, tc := range []struct {
		name string
		ev   *dealEvidence
	}{
		{"nil_evidence", nil},
		{"clean_evidence", &dealEvidence{About: "order", Source: "agent"}},
		{"has_settlement", &dealEvidence{About: "order", Settlement: json.RawMessage(`{"version":"0"}`)}},
		{"has_settlement_objects", &dealEvidence{About: "order", SettlementObjects: map[string][]byte{"aa": []byte("x")}}},
		{"has_settlement_accounts", &dealEvidence{About: "order", SettlementAccounts: []string{"acct"}}},
		{"has_settlement_nonces", &dealEvidence{About: "order", SettlementNonces: map[string]string{"tracking": "00"}}},
		{"has_received_to", &dealEvidence{About: "order", ReceivedTo: "payee-1"}},
		{"has_preimage", &dealEvidence{About: "order", Preimage: pg4SynthPreimage}},
	} {
		k, txt, safe := pg4ErrInfo(refuseSettlementInput(tc.ev))
		fix.RefuseInput = append(fix.RefuseInput, pg4ErrCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
	}

	// Synthetic buyer legs for termsLegID / settlementNoteEvent / v0 deal settlement.
	legDir := t.TempDir()
	buyerKey := pg4Ed25519Key("settlement-buyer")
	deliveredBytes := []byte("the example data set, exactly as handed over\n")
	deliveredDigest := pg4SHA256Hex(deliveredBytes)

	x402Req := []byte(`{"scheme":"exact","network":"` + pg4X402Network + `","amount":"1500000","asset":"` + pg4X402Asset + `","payTo":"` + pg4X402PayTo + `","maxTimeoutSeconds":60,"extra":{"name":"USD Coin","version":"2"}}`)
	x402UnknownAsset := "0x0000000000000000000000000000000000001234"
	x402ReqUnknown := []byte(`{"scheme":"exact","network":"` + pg4X402Network + `","amount":"1500000","asset":"` + x402UnknownAsset + `","payTo":"` + pg4X402PayTo + `","maxTimeoutSeconds":60}`)
	x402SettleOK := []byte(`{"success":true,"transaction":"` + pg4X402Tx + `","network":"` + pg4X402Network + `","payer":"` + pg4X402Payer + `"}`)
	x402SettleFail := []byte(`{"success":false,"transaction":"` + pg4X402Tx + `","network":"` + pg4X402Network + `","payer":"` + pg4X402Payer + `"}`)
	x402ReceiptBytes := []byte(`{"receipt_id":"rcpt-001","status":"issued"}`)
	x402PayloadBytes := []byte(`{"x402Version":2,"accepted":{"scheme":"exact","network":"` + pg4X402Network + `","amount":"1500000","asset":"` + pg4X402Asset + `","payTo":"` + pg4X402PayTo + `"},"payload":{"authorization":{"from":"` + pg4X402Payer + `","to":"` + pg4X402PayTo + `"}}}`)

	usdcAmt := func(v string) map[string]any {
		return map[string]any{"value": v, "assetCode": pg4X402USDC, "assetScale": 6}
	}
	msatAmt := func(v string) map[string]any {
		return map[string]any{"value": v, "assetCode": lightningBTC, "assetScale": lightningBTCScale}
	}

	x402TermsPath, x402TermsID := pg4SealBuyerLeg(t, buyerKey, legDir, "x402-terms", map[string]any{
		"version":     "0",
		"leg":         "terms",
		"sealer_role": "payer",
		"amount":      usdcAmt("1500000"),
		"deliverable": map[string]any{"content_digest": deliveredDigest},
	})
	x402PayerPath, _ := pg4SealBuyerLeg(t, buyerKey, legDir, "x402-payer", map[string]any{
		"version":     "0",
		"leg":         "payer_observed",
		"sealer_role": "payer",
		"terms_ref":   x402TermsID,
		"amount":      usdcAmt("1500000"),
		"routing_fee": usdcAmt("0"),
		"status":      "settled",
		"observed_at": "2026-02-10T12:00:00Z",
		"payment_ref": map[string]any{"type": "x402.transaction", "value": strings.ToLower(pg4X402Tx), "network": pg4X402Network},
		"wrapped":     []any{map[string]any{"type": "x402.payment-payload", "digest_alg": "SHA-256", "digest": pg4SHA256Hex(x402PayloadBytes)}},
	})
	x402ReceivedPath, _ := pg4SealBuyerLeg(t, buyerKey, legDir, "x402-received", map[string]any{
		"version":     "0",
		"leg":         "delivered",
		"sealer_role": "payer",
		"terms_ref":   x402TermsID,
		"observed_at": "2026-02-10T12:15:00Z",
		"delivery":    map[string]any{"direction": "received", "content_digest": deliveredDigest},
	})

	lnTermsPath, lnTermsID := pg4SealBuyerLeg(t, buyerKey, legDir, "ln-terms", map[string]any{
		"version":     "0",
		"leg":         "terms",
		"sealer_role": "payer",
		"amount":      msatAmt("500000"),
		"deliverable": map[string]any{"content_digest": deliveredDigest},
	})
	lnPayerPath, _ := pg4SealBuyerLeg(t, buyerKey, legDir, "ln-payer", map[string]any{
		"version":     "0",
		"leg":         "payer_observed",
		"sealer_role": "payer",
		"terms_ref":   lnTermsID,
		"amount":      msatAmt("500000"),
		"routing_fee": msatAmt("1000"),
		"status":      "settled",
		"observed_at": "2026-02-10T12:00:00Z",
		"payment_ref": map[string]any{"type": "ln.payment_hash", "value": pg4SynthPayHash},
	})

	// Tampered signature terms leg.
	rawValidTerms, err := os.ReadFile(x402TermsPath)
	require.NoError(t, err)
	tamperedTermsPath := pg4WriteTempFile(t, legDir, "tampered-terms.json",
		bytes.Replace(rawValidTerms, []byte(`"1500000"`), []byte(`"1500001"`), 1))

	// Deterministic ML-DSA-65 terms leg + candidate COSE_Key CBOR files.
	sealMLDSALeg := func(name string, seedByte byte) (legPath, keyPath string) {
		priv, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), bytes.Repeat([]byte{seedByte}, 32))
		require.NoError(t, err)
		ident, err := emit.NewMLDSA65SigningIdentity(priv)
		require.NoError(t, err)
		member, err := json.Marshal(map[string]any{
			"version":     "0",
			"leg":         "terms",
			"sealer_role": "payer",
			"amount":      usdcAmt("1500000"),
			"deliverable": map[string]any{"content_digest": deliveredDigest},
		})
		require.NoError(t, err)
		built, err := emit.Build(emit.Input{
			ActionID:   "buyer/" + name,
			ActionType: emit.ActionTypeFYI,
			Operator:   "buyer",
			Developer:  "buyer-agent",
			Timestamp:  pg4BaseTime,
			Extensions: []emit.Extension{{Name: "settlement", Value: member}},
		})
		require.NoError(t, err)
		env, err := emit.Sign(built, ident)
		require.NoError(t, err)
		ck := cosekey.Key{Kty: cosekey.KtyAKP, Alg: cosekey.AlgMLDSA65, Pub: ident.PublicKey()}
		capMap := map[string]any{}
		for k, v := range built.Value {
			capMap[k] = v
		}
		capMap["signature"] = hex.EncodeToString(env)
		capMap["key_id"] = hex.EncodeToString(cosekey.Thumbprint(ck, crypto.SHA256))
		data, err := json.Marshal(capMap)
		require.NoError(t, err)
		legPath = pg4WriteTempFile(t, legDir, name+".json", data)
		mode, err := cbor.CoreDetEncOptions().EncMode()
		require.NoError(t, err)
		coseBytes, err := mode.Marshal(map[int]any{1: cosekey.KtyAKP, 3: cosekey.AlgMLDSA65, -1: ck.Pub})
		require.NoError(t, err)
		keyPath = pg4WriteTempFile(t, legDir, name+".key.cbor", coseBytes)
		return legPath, keyPath
	}
	mldsaLegPath, mldsaKeyPath := sealMLDSALeg("mldsa-terms", 7)
	_, mldsaOtherKeyPath := sealMLDSALeg("mldsa-other", 8)

	// 2. termsLegID & termsLegIDWithKeys.
	newNoteCmd := func(flags map[string]string, candidateKeys ...string) *cobra.Command {
		cmd := &cobra.Command{Use: "note"}
		cmd.Flags().String("input", "", "")
		cmd.Flags().String("observed-at", "", "")
		addSettlementNoteFlags(cmd)
		for k, v := range flags {
			require.NoError(t, cmd.Flags().Set(k, v))
		}
		for _, ck := range candidateKeys {
			require.NoError(t, cmd.Flags().Set("candidate-key-file", ck))
		}
		return cmd
	}
	{
		recordTerms := func(name, path string, cmd *cobra.Command) {
			var id string
			var tErr error
			if cmd == nil {
				id, tErr = termsLegID(path)
			} else {
				id, tErr = termsLegIDWithKeys(cmd, path)
			}
			row := pg4StringCase{Name: name}
			if tErr != nil {
				k, txt, safe := pg4ErrInfo(tErr)
				row.ErrorKind = k
				row.Error = pg4NormPath(txt, legDir)
				row.SafeError = pg4NormPath(safe, legDir)
			} else {
				row.Value = id
			}
			fix.TermsLegID = append(fix.TermsLegID, row)
		}
		recordTerms("ed25519_valid", x402TermsPath, nil)
		recordTerms("mldsa_without_candidate_key_refused", mldsaLegPath, newNoteCmd(nil))
		recordTerms("mldsa_with_wrong_candidate_key_refused", mldsaLegPath, newNoteCmd(nil, mldsaOtherKeyPath))
		recordTerms("mldsa_with_matching_candidate_key_valid", mldsaLegPath, newNoteCmd(nil, mldsaKeyPath))
		recordTerms("non_terms_leg_refused", x402PayerPath, nil)
		recordTerms("tampered_signature_refused", tamperedTermsPath, nil)
		recordTerms("missing_file_refused", filepath.Join(legDir, "missing.json"), nil)
	}

	// 3. settlementNoteEvent (both payment_received and delivered, x402 and Lightning, plus omitted --observed-at).
	reqFile := pg4WriteTempFile(t, legDir, "x402-req.json", x402Req)
	reqUnknownFile := pg4WriteTempFile(t, legDir, "x402-req-unknown.json", x402ReqUnknown)
	settleOKFile := pg4WriteTempFile(t, legDir, "x402-settle-ok.json", x402SettleOK)
	settleFailFile := pg4WriteTempFile(t, legDir, "x402-settle-fail.json", x402SettleFail)
	receiptFile := pg4WriteTempFile(t, legDir, "x402-receipt.json", x402ReceiptBytes)
	payloadFile := pg4WriteTempFile(t, legDir, "x402-payload.json", x402PayloadBytes)
	lnInvFile := pg4WriteTempFile(t, legDir, "ln-inv.json", []byte(`{"bolt11":"lnbc5u1synthetic","payment_hash":"`+pg4SynthPayHash+`","payee":"`+pg4SynthNodeID+`","amount_msat":500000}`))
	lnInvBadFile := pg4WriteTempFile(t, legDir, "ln-inv-bad.json", []byte(`{bad-json`))
	lnTxOKFile := pg4WriteTempFile(t, legDir, "ln-tx-ok.json", []byte(`{"id":"tx-1","payment_hash":"`+pg4SynthPayHash+`","inbound":true,"amount_msat":495000,"fee_msat":5000,"status":"succeeded","settled_at_ms":1770724799000,"preimage":"`+pg4SynthPreimage+`"}`))
	lnTxFailFile := pg4WriteTempFile(t, legDir, "ln-tx-fail.json", []byte(`{"id":"tx-2","payment_hash":"`+pg4SynthPayHash+`","inbound":true,"amount_msat":0,"fee_msat":0,"status":"failed","settled_at_ms":null}`))
	lnTxPendingFile := pg4WriteTempFile(t, legDir, "ln-tx-pending.json", []byte(`{"id":"tx-3","payment_hash":"`+pg4SynthPayHash+`","inbound":true,"amount_msat":500000,"fee_msat":0,"status":"pending","settled_at_ms":null}`))
	contentFile := pg4WriteTempFile(t, legDir, "delivered.txt", deliveredBytes)
	proofFile := pg4WriteTempFile(t, legDir, "pod.txt", []byte("signed carrier proof of delivery"))

	obsAt := "2026-02-10T12:00:00Z"
	recordNote := func(name, kind string, flags map[string]string, maskObservedAt bool, candidateKeys ...string) {
		cmd := newNoteCmd(flags, candidateKeys...)
		before := time.Now().UTC().Truncate(time.Second)
		ev, nErr := settlementNoteEvent(cmd, kind)
		after := time.Now().UTC().Truncate(time.Second)
		row := pg4SettlementNoteCase{Name: name}
		if nErr != nil {
			k, txt, safe := pg4ErrInfo(nErr)
			row.ErrorKind = k
			row.Error = pg4NormPath(txt, legDir)
			row.SafeError = pg4NormPath(safe, legDir)
		} else {
			if maskObservedAt && ev.Evidence != nil && len(ev.Evidence.Settlement) > 0 {
				var sm map[string]any
				require.NoError(t, json.Unmarshal(ev.Evidence.Settlement, &sm))
				obsStr, ok := sm["observed_at"].(string)
				require.True(t, ok)
				_, sm["observed_at"] = pg4CheckRFC3339InWindow(t, obsStr, before, after)
				masked, mErr := json.Marshal(sm)
				require.NoError(t, mErr)
				ev.Evidence.Settlement = masked
			}
			if ev.Evidence != nil && len(ev.Evidence.SettlementObjects) > 0 {
				for d := range ev.Evidence.SettlementObjects {
					row.ObjectDigests = append(row.ObjectDigests, d)
				}
				slices.Sort(row.ObjectDigests)
			}
			row.EventJCS, row.EventSHA256 = pg4JCS(t, ev)
		}
		fix.SettlementNoteEvent = append(fix.SettlementNoteEvent, row)
	}

	recordNote("refuse_input_flag", noteKindPaymentReceived, map[string]string{"input": "a.json", "terms": x402TermsPath}, false)
	recordNote("refuse_missing_terms", noteKindPaymentReceived, map[string]string{"observed-at": obsAt}, false)
	recordNote("refuse_bad_observed_at_format", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": "not-a-time"}, false)
	recordNote("refuse_non_utc_observed_at", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": "2026-02-10T14:00:00+02:00"}, false)
	recordNote("refuse_future_observed_at", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": "2099-01-01T00:00:00Z"}, false)
	recordNote("x402_missing_settle_response", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "requirements": reqFile}, false)
	recordNote("x402_missing_requirements", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile}, false)
	recordNote("x402_unreadable_settle_response", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": filepath.Join(legDir, "missing.json"), "requirements": reqFile}, false)
	recordNote("x402_unreadable_requirements", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": filepath.Join(legDir, "missing.json")}, false)
	recordNote("x402_unreadable_receipt", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": reqFile, "receipt": filepath.Join(legDir, "missing.json")}, false)
	recordNote("x402_valid_settled", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": reqFile}, false)
	recordNote("x402_valid_with_receipt_and_scale", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": reqFile, "receipt": receiptFile, "asset-scale": "6"}, false)
	recordNote("x402_unknown_asset_without_scale_refused", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": reqUnknownFile}, false)
	recordNote("x402_unknown_asset_with_scale_8_valid", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": reqUnknownFile, "asset-scale": "8"}, false)
	recordNote("x402_known_usdc_conflicting_scale_refused", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": reqFile, "asset-scale": "8"}, false)
	recordNote("x402_valid_failed", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleFailFile, "requirements": reqFile}, false)
	recordNote("x402_exact_scheme_receive_fee_refused", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "settle-response": settleOKFile, "requirements": reqFile, "receive-fee": "10"}, false)
	recordNote("x402_omitted_observed_at_wall_clock", noteKindPaymentReceived, map[string]string{"terms": x402TermsPath, "settle-response": settleOKFile, "requirements": reqFile}, true)
	recordNote("mix_ln_and_settle_response_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile, "ln-transaction": lnTxOKFile, "settle-response": settleOKFile}, false)
	recordNote("mix_ln_and_receive_fee_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile, "ln-transaction": lnTxOKFile, "receive-fee": "0"}, false)
	recordNote("mix_ln_and_asset_scale_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile, "ln-transaction": lnTxOKFile, "asset-scale": "11"}, false)
	recordNote("ln_missing_transaction_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile}, false)
	recordNote("ln_missing_invoice_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-transaction": lnTxOKFile}, false)
	recordNote("ln_unreadable_invoice_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": filepath.Join(legDir, "missing.json"), "ln-transaction": lnTxOKFile}, false)
	recordNote("ln_unreadable_transaction_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile, "ln-transaction": filepath.Join(legDir, "missing.json")}, false)
	recordNote("ln_valid_settled", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile, "ln-transaction": lnTxOKFile}, false)
	recordNote("ln_valid_failed", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile, "ln-transaction": lnTxFailFile}, false)
	recordNote("ln_bad_tx_pending_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvFile, "ln-transaction": lnTxPendingFile}, false)
	recordNote("ln_bad_invoice_json_refused", noteKindPaymentReceived, map[string]string{"terms": lnTermsPath, "observed-at": obsAt, "ln-invoice": lnInvBadFile, "ln-transaction": lnTxOKFile}, false)
	recordNote("delivered_both_content_and_digest_refused", noteKindDelivered, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "content": contentFile, "content-digest": deliveredDigest}, false)
	recordNote("delivered_missing_handoff_refused", noteKindDelivered, map[string]string{"terms": x402TermsPath, "observed-at": obsAt}, false)
	recordNote("delivered_unreadable_content_refused", noteKindDelivered, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "content": filepath.Join(legDir, "missing.txt")}, false)
	recordNote("delivered_unreadable_proof_refused", noteKindDelivered, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "content-digest": deliveredDigest, "proof": filepath.Join(legDir, "missing.txt")}, false)
	recordNote("delivered_valid_content_file", noteKindDelivered, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "content": contentFile}, false)
	recordNote("delivered_valid_content_digest_and_resolves", noteKindDelivered, map[string]string{"terms": x402TermsPath, "observed-at": obsAt, "content-digest": deliveredDigest, "resolves": "2"}, false)
	recordNote("delivered_valid_carrier_tracking_proof", noteKindDelivered, map[string]string{
		"terms":           x402TermsPath,
		"observed-at":     obsAt,
		"carrier":         "Example Post",
		"delivery-status": "delivered",
		"shipped-at":      "2026-02-09T10:00:00Z",
		"delivered-at":    "2026-02-10T11:30:00Z",
		"tracking-number": "EX-99887766",
		"proof":           proofFile,
	}, false)
	recordNote("delivered_bad_status_refused", noteKindDelivered, map[string]string{
		"terms":           x402TermsPath,
		"observed-at":     obsAt,
		"carrier":         "Example Post",
		"delivery-status": "teleported",
	}, false)
	recordNote("mldsa_terms_with_candidate_key_valid", noteKindPaymentReceived, map[string]string{
		"terms":           mldsaLegPath,
		"observed-at":     obsAt,
		"settle-response": settleOKFile,
		"requirements":    reqFile,
	}, false, mldsaKeyPath)

	// 4. checkSettlementNote (dealRole reads events[0].Event.Open.Intent.PartyRole).
	sellerTypedOpen := sealedEvent{
		CapsuleID: "step-1",
		Event: dealEvent{
			N:    1,
			Kind: "open",
			Open: &dealOpen{
				Type:    "purchase",
				Records: recordsTyped,
				Intent:  dealIntent{PartyRole: dealRoleSeller},
			},
		},
	}
	buyerTypedOpen := sealedEvent{
		CapsuleID: "step-1",
		Event: dealEvent{
			N:    1,
			Kind: "open",
			Open: &dealOpen{
				Type:    "purchase",
				Records: recordsTyped,
				Intent:  dealIntent{PartyRole: dealRoleBuyer},
			},
		},
	}
	sellerLegacyOpen := sealedEvent{
		CapsuleID: "step-1",
		Event: dealEvent{
			N:    1,
			Kind: "open",
			Open: &dealOpen{
				Type:   "purchase",
				Intent: dealIntent{PartyRole: dealRoleSeller},
			},
		},
	}
	firstPayment := sealedEvent{
		CapsuleID: "step-2",
		Event: dealEvent{
			N:        2,
			Kind:     "evidence",
			Evidence: &dealEvidence{ReceivedTo: pg4X402PayTo},
		},
	}
	deliverByObl := sealedEvent{
		CapsuleID: "step-3",
		Event: dealEvent{
			N:        3,
			Kind:     "evidence",
			Evidence: &dealEvidence{Obligation: &dealObligation{Kind: "deliver_by", DueBy: "2026-02-12"}},
		},
	}
	performByObl := sealedEvent{
		CapsuleID: "step-4",
		Event: dealEvent{
			N:        4,
			Kind:     "evidence",
			Evidence: &dealEvidence{Obligation: &dealObligation{Kind: "perform_by", DueBy: "2026-02-12"}},
		},
	}
	renewalObl := sealedEvent{
		CapsuleID: "step-5",
		Event: dealEvent{
			N:        5,
			Kind:     "evidence",
			Evidence: &dealEvidence{Obligation: &dealObligation{Kind: "renewal", CancelBy: "2026-02-12"}},
		},
	}
	sellerEvents := []sealedEvent{sellerTypedOpen, firstPayment, deliverByObl, performByObl, renewalObl}

	for _, tc := range []struct {
		name    string
		events  []sealedEvent
		ev      dealEvent
		kind    string
		wantErr bool
	}{
		{"buyer_role_refused", []sealedEvent{buyerTypedOpen}, dealEvent{Evidence: &dealEvidence{ReceivedTo: pg4X402PayTo}}, noteKindPaymentReceived, true},
		{"legacy_records_refused", []sealedEvent{sellerLegacyOpen}, dealEvent{Evidence: &dealEvidence{ReceivedTo: pg4X402PayTo}}, noteKindPaymentReceived, true},
		{"payment_same_payee_ok", sellerEvents, dealEvent{Evidence: &dealEvidence{ReceivedTo: pg4X402PayTo}}, noteKindPaymentReceived, false},
		{"payment_other_payee_refused", sellerEvents, dealEvent{Evidence: &dealEvidence{ReceivedTo: "0x3333333333333333333333333333333333333ccc"}}, noteKindPaymentReceived, true},
		{"delivered_no_resolves_ok", sellerEvents, dealEvent{Evidence: &dealEvidence{}}, noteKindDelivered, false},
		{"delivered_resolves_deliver_by_ok", sellerEvents, dealEvent{Evidence: &dealEvidence{Resolves: "step-3"}}, noteKindDelivered, false},
		{"delivered_resolves_perform_by_ok", sellerEvents, dealEvent{Evidence: &dealEvidence{Resolves: "step-4"}}, noteKindDelivered, false},
		{"delivered_resolves_renewal_refused", sellerEvents, dealEvent{Evidence: &dealEvidence{Resolves: "step-5"}}, noteKindDelivered, true},
	} {
		evCopy := tc.ev
		cErr := checkSettlementNote(tc.events, &evCopy, tc.kind)
		if tc.wantErr {
			require.Error(t, cErr, tc.name)
		} else {
			require.NoError(t, cErr, tc.name)
		}
		k, txt, safe := pg4ErrInfo(cErr)
		fix.CheckSettlementNote = append(fix.CheckSettlementNote, pg4ErrCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
	}

	// 5. dealSettlementLegs & dealSettlementCommand (v0 typed seller deal, deterministic at pg4BaseTime without wall clock).
	sealV0StepAt := func(p *pg4Party, dealID string, events []sealedEvent, ev dealEvent, at time.Time) sealedEvent {
		s := p.session
		fixed, fErr := s.fixStep(dealID, events, ev)
		require.NoError(t, fErr)
		fixed.At = at.UTC().Format("2006-01-02T15:04:05Z")
		req, _, rErr := s.stepRequest(events, fixed, dealCapsuleCurrent)
		require.NoError(t, rErr)
		ts, entry, bErr := s.bookStepEntry(events, fixed, req.Payload)
		require.NoError(t, bErr)
		// Force deterministic single-field ordering when appending to book.
		entry.Fields = map[string]string{dealprofile.LocalField: entry.Fields[dealprofile.LocalField]}
		rec, aErr := s.appendBook(ctx, ts, req, entry)
		require.NoError(t, aErr)
		return sealedEvent{
			CapsuleID: rec.RecordID,
			Digest:    rec.Header.PayloadCommitments[0],
			Sequence:  rec.Seq,
			Event:     fixed,
		}
	}

	buildV0SellerDeal := func(label, dealID string, extraEvs ...dealEvent) (*pg4Party, []sealedEvent) {
		p := newPG4Party(t, "pg4-v0-seller", label, true)
		s := p.session
		s.v1 = false
		s.dkey = dealprofile.DealKey(s.secret, dealID)
		_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO deal_keys (deal_id, deal_key) VALUES (?, ?)`, dealID, s.dkey)
		require.NoError(t, err)
		s.dp = s.p
		s.dp.LogID = dealLogID(dealID)
		s.onBook = true
		book, err := s.shelf.Open(ctx, s.dp.LogID)
		require.NoError(t, err)
		s.book = book
		target, err := openOwnedTarget(ctx, s.dp, cli.UseRead, s)
		require.NoError(t, err)
		s.t = target

		var evs []sealedEvent
		openEv := dealEvent{
			Kind: "open",
			Open: &dealOpen{
				Type:    "purchase",
				Records: recordsTyped,
				Who:     dealWho{Name: "Example Buyer", Domain: "buyer.example"},
				Terms:   dealTerms{Item: "example dataset", PriceMinor: pg4Int64Ptr(150), Currency: "USD"},
			},
			Intent: &dealIntent{Verbatim: "sell example dataset", PartyRole: dealRoleSeller},
		}
		evs = append(evs, sealV0StepAt(p, dealID, evs, openEv, p.now))
		for _, extra := range extraEvs {
			p.now = p.now.Add(1 * time.Minute)
			evs = append(evs, sealV0StepAt(p, dealID, evs, extra, p.now))
		}
		return p, evs
	}

	// a) x402 payment_received (with receipt object) + delivered on v0 deal -> dealSettlementLegs + CLI `deal settlement` agreed verdict.
	{
		payEv, err := settlementNoteEvent(newNoteCmd(map[string]string{
			"terms":           x402TermsPath,
			"observed-at":     obsAt,
			"settle-response": settleOKFile,
			"requirements":    reqFile,
			"receipt":         receiptFile,
		}), noteKindPaymentReceived)
		require.NoError(t, err)
		delEv, err := settlementNoteEvent(newNoteCmd(map[string]string{
			"terms":       x402TermsPath,
			"observed-at": obsAt,
			"content":     contentFile,
		}), noteKindDelivered)
		require.NoError(t, err)

		p, evs := buildV0SellerDeal("v0-x402", pg4DealID, payEv, delEv)
		ownLegs, ownObjs, lErr := p.session.dealSettlementLegs(ctx, evs)
		require.NoError(t, lErr)
		pinnedLegs := make([]pg4PinnedSettlementLeg, 0, len(ownLegs))
		for _, leg := range ownLegs {
			cJCS, cSum := pg4JCS(t, leg.Capsule)
			pinnedLegs = append(pinnedLegs, pg4PinnedSettlementLeg{
				Label:          leg.Label,
				CapsuleJCS:     cJCS,
				CapsuleSHA256:  cSum,
				EnvelopeSHA256: pg4SHA256Hex(leg.Envelope),
			})
		}
		pinnedObjs := make(map[string]string, len(ownObjs))
		for d, oct := range ownObjs {
			gotHash := pg4SHA256Hex(oct)
			require.Equal(t, d, gotHash, "wrapped object digest must match its octets")
			pinnedObjs[d] = gotHash
		}
		fix.V0LegsAndCommand = append(fix.V0LegsAndCommand, pg4V0SettlementCmdCase{
			Name:        "deal_settlement_legs_x402",
			LegCount:    len(ownLegs),
			ObjectCount: len(ownObjs),
			Legs:        pinnedLegs,
			Objects:     pinnedObjs,
		})

		stdout, _, cErr := pg4RunCLI(t, p, "",
			"settlement", "--deal", pg4DealID,
			"--leg", x402TermsPath,
			"--leg", x402PayerPath,
			"--leg", x402ReceivedPath,
			"--object", payloadFile,
		)
		require.NoError(t, cErr)
		jcs, sum := pg4RawJCS(t, []byte(pg4NormPath(stdout, legDir, p.dir)))
		fix.V0LegsAndCommand = append(fix.V0LegsAndCommand, pg4V0SettlementCmdCase{
			Name:         "cmd_v0_x402_agreed_payment_and_delivery",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
		})

		// Same v0 deal with ONLY --leg terms (omitting payer & received legs) -> payee_stated / delivery sent_only.
		stdoutAlone, _, cErr := pg4RunCLIProfile(t, p.session.p, "",
			"settlement", "--deal", pg4DealID,
			"--leg", x402TermsPath,
		)
		require.NoError(t, cErr)
		jcsAlone, sumAlone := pg4RawJCS(t, []byte(pg4NormPath(stdoutAlone, legDir, p.dir)))
		fix.V0LegsAndCommand = append(fix.V0LegsAndCommand, pg4V0SettlementCmdCase{
			Name:         "cmd_v0_x402_terms_only_payee_stated",
			StdoutJCS:    jcsAlone,
			StdoutSHA256: sumAlone,
		})

		// Unknown deal refusal via CLI `deal settlement`.
		_, _, unkErr := pg4RunCLIProfile(t, p.session.p, "", "settlement", "--deal", "deal-0000000000000000")
		require.Error(t, unkErr)
		uk, utxt, usafe := pg4ErrInfo(unkErr)
		fix.V0LegsAndCommand = append(fix.V0LegsAndCommand, pg4V0SettlementCmdCase{
			Name:      "cmd_v0_unknown_deal_refused",
			ErrorKind: uk,
			Error:     utxt,
			SafeError: usafe,
		})
	}

	// b) Failed x402 payee leg vs settled buyer payer leg -> mismatch verdict.
	{
		failEv, err := settlementNoteEvent(newNoteCmd(map[string]string{
			"terms":           x402TermsPath,
			"observed-at":     obsAt,
			"settle-response": settleFailFile,
			"requirements":    reqFile,
		}), noteKindPaymentReceived)
		require.NoError(t, err)
		p, _ := buildV0SellerDeal("v0-x402-fail", "deal-2233445566778899", failEv)
		stdout, _, cErr := pg4RunCLI(t, p, "",
			"settlement", "--deal", "deal-2233445566778899",
			"--leg", x402TermsPath,
			"--leg", x402PayerPath,
			"--object", payloadFile,
		)
		require.NoError(t, cErr)
		jcs, sum := pg4RawJCS(t, []byte(pg4NormPath(stdout, legDir, p.dir)))
		fix.V0LegsAndCommand = append(fix.V0LegsAndCommand, pg4V0SettlementCmdCase{
			Name:         "cmd_v0_x402_failed_vs_settled_mismatch",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
		})
	}

	// b) Lightning payment_received on v0 deal -> CLI `deal settlement` agreed verdict.
	{
		lnEv, err := settlementNoteEvent(newNoteCmd(map[string]string{
			"terms":          lnTermsPath,
			"observed-at":    obsAt,
			"ln-invoice":     lnInvFile,
			"ln-transaction": lnTxOKFile,
		}), noteKindPaymentReceived)
		require.NoError(t, err)

		p, _ := buildV0SellerDeal("v0-ln", pg4OtherDealID, lnEv)
		stdout, _, cErr := pg4RunCLI(t, p, "",
			"settlement", "--deal", pg4OtherDealID,
			"--leg", lnTermsPath,
			"--leg", lnPayerPath,
		)
		require.NoError(t, cErr)
		jcs, sum := pg4RawJCS(t, []byte(pg4NormPath(stdout, legDir, p.dir)))
		fix.V0LegsAndCommand = append(fix.V0LegsAndCommand, pg4V0SettlementCmdCase{
			Name:         "cmd_v0_lightning_agreed",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
		})
	}

	pg4Compare(t, "settlement.json", pg4Marshal(t, fix))
}
