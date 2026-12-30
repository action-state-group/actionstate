// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"strings"
	"testing"
	"time"
)

type pg4SettlementLightningFixture struct {
	Target   string                   `json:"target"`
	Decode   []pg4LightningDecodeCase `json:"decode_object"`
	Payee    []pg4LightningPayeeCase  `json:"payee_observed_lightning"`
	MustTime []pg4MustTimeCase        `json:"must_time"`
}

type pg4LightningDecodeCase struct {
	Name  string `json:"name"`
	JCS   string `json:"jcs,omitempty"`
	Error string `json:"error,omitempty"`
}

type pg4LightningPayeeCase struct {
	Name         string   `json:"name"`
	MemberJCS    string   `json:"member_jcs,omitempty"`
	MemberSHA256 string   `json:"member_sha256,omitempty"`
	AccountIDs   []string `json:"account_ids,omitempty"`
	Preimage     string   `json:"preimage,omitempty"`
	Error        string   `json:"error,omitempty"`
}

type pg4MustTimeCase struct {
	Name    string `json:"name"`
	RFC3339 string `json:"rfc3339"`
	IsZero  bool   `json:"is_zero"`
}

func TestPinnedSettlementLightning(t *testing.T) {
	fix := pg4SettlementLightningFixture{
		Target: "deal/go/internal/deal/deal_settlement_lightning.go",
	}

	// 1. decodeObject.
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"valid_invoice", `{"payment_hash":"` + pg4SynthPayHash + `","payee":"` + pg4SynthNodeID + `","amount_msat":500000}`},
		{"invalid_json", `{not-json`},
		{"trailing_data", `{"payment_hash":"` + pg4SynthPayHash + `"}{"extra":1}`},
	} {
		var dst lightningInvoice
		err := decodeObject("the invoice", []byte(tc.raw), &dst)
		row := pg4LightningDecodeCase{Name: tc.name}
		if err != nil {
			row.Error = err.Error()
		} else {
			row.JCS, _ = pg4JCS(t, dst)
		}
		fix.Decode = append(fix.Decode, row)
	}

	// 2. payeeObservedLightning.
	termsRef := pg4Hex32("ln-terms-ref")
	obsAt := "2026-02-10T12:00:00Z"
	// 2026-02-10T11:59:59Z in ms = 1770724799000; 12:00:00.999Z = 1770724800999; 12:00:01Z = 1770724801000.
	baseInv := `{"bolt11":"lnbc5u1synthetic","payment_hash":"` + pg4SynthPayHash + `","payee":"` + pg4SynthNodeID + `","amount_msat":500000}`
	baseTx := `{"id":"tx-1","payment_hash":"` + pg4SynthPayHash + `","inbound":true,"amount_msat":495000,"fee_msat":5000,"status":"succeeded","settled_at_ms":1770724799000,"preimage":"` + pg4SynthPreimage + `"}`

	for _, tc := range []struct {
		name       string
		inv, tx    string
		terms, obs string
	}{
		{"settled_with_preimage", baseInv, baseTx, termsRef, obsAt},
		{"settled_same_second_999ms_allowed", baseInv, strings.Replace(baseTx, `"settled_at_ms":1770724799000`, `"settled_at_ms":1770724800999`, 1), termsRef, obsAt},
		{"settled_without_preimage_zero_fee", baseInv, `{"payment_hash":"` + pg4SynthPayHash + `","inbound":true,"amount_msat":500000,"fee_msat":0,"status":"succeeded","settled_at_ms":1770724799000}`, termsRef, obsAt},
		{"failed_without_preimage", baseInv, `{"payment_hash":"` + pg4SynthPayHash + `","inbound":true,"amount_msat":0,"fee_msat":0,"status":"failed","settled_at_ms":null}`, termsRef, obsAt},
		{"refuse_bad_invoice_json", `{bad`, baseTx, termsRef, obsAt},
		{"refuse_invoice_trailing_data", baseInv + `{}`, baseTx, termsRef, obsAt},
		{"refuse_bad_tx_json", baseInv, `{bad`, termsRef, obsAt},
		{"refuse_tx_trailing_data", baseInv, baseTx + `{}`, termsRef, obsAt},
		{"refuse_bad_payment_hash_short", strings.Replace(baseInv, pg4SynthPayHash, "abcd", 1), baseTx, termsRef, obsAt},
		{"refuse_bad_payment_hash_upper", strings.Replace(baseInv, pg4SynthPayHash, strings.ToUpper(pg4SynthPayHash), 1), baseTx, termsRef, obsAt},
		{"refuse_bad_payee_prefix", strings.Replace(baseInv, pg4SynthNodeID, "04"+pg4SynthNodeID[2:], 1), baseTx, termsRef, obsAt},
		{"refuse_bad_payee_short", strings.Replace(baseInv, pg4SynthNodeID, "02abcd", 1), baseTx, termsRef, obsAt},
		{"refuse_null_amount_msat", strings.Replace(baseInv, `"amount_msat":500000`, `"amount_msat":null`, 1), baseTx, termsRef, obsAt},
		{"refuse_zero_amount_msat", strings.Replace(baseInv, `"amount_msat":500000`, `"amount_msat":0`, 1), baseTx, termsRef, obsAt},
		{"refuse_tx_missing_hash", baseInv, strings.Replace(baseTx, `"payment_hash":"`+pg4SynthPayHash+`",`, "", 1), termsRef, obsAt},
		{"refuse_tx_hash_differs", baseInv, strings.Replace(baseTx, pg4SynthPayHash, pg4Hex32("other-ln-hash"), 1), termsRef, obsAt},
		{"refuse_tx_missing_inbound", baseInv, strings.Replace(baseTx, `"inbound":true,`, "", 1), termsRef, obsAt},
		{"refuse_tx_outbound", baseInv, strings.Replace(baseTx, `"inbound":true`, `"inbound":false`, 1), termsRef, obsAt},
		{"refuse_tx_missing_amount", baseInv, strings.Replace(baseTx, `"amount_msat":495000,`, "", 1), termsRef, obsAt},
		{"refuse_tx_missing_fee", baseInv, strings.Replace(baseTx, `"fee_msat":5000,`, "", 1), termsRef, obsAt},
		{"refuse_tx_pending", baseInv, strings.Replace(baseTx, `"status":"succeeded"`, `"status":"pending"`, 1), termsRef, obsAt},
		{"refuse_tx_unknown_status", baseInv, strings.Replace(baseTx, `"status":"succeeded"`, `"status":"cancelled"`, 1), termsRef, obsAt},
		{"refuse_preimage_on_failed", baseInv, strings.Replace(baseTx, `"status":"succeeded"`, `"status":"failed"`, 1), termsRef, obsAt},
		{"refuse_wrong_preimage", baseInv, strings.Replace(baseTx, pg4SynthPreimage, pg4Hex32("wrong-preimage"), 1), termsRef, obsAt},
		{"refuse_sum_mismatch", baseInv, strings.Replace(baseTx, `"fee_msat":5000`, `"fee_msat":4000`, 1), termsRef, obsAt},
		// uint64(MaxUint64) + 500001 wraps to 500000 == *inv.AmountMsat, so ONLY the overflow check refuses this.
		{"refuse_sum_overflow_wraps_to_invoice", baseInv, `{"payment_hash":"` + pg4SynthPayHash + `","inbound":true,"amount_msat":18446744073709551615,"fee_msat":500001,"status":"succeeded"}`, termsRef, obsAt},
		{"refuse_observed_before_settled", baseInv, strings.Replace(baseTx, `"settled_at_ms":1770724799000`, `"settled_at_ms":1770724801000`, 1), termsRef, obsAt},
		{"refuse_structure_bad_terms_ref", baseInv, baseTx, "not-a-hex-digest", obsAt},
	} {
		built, pre, err := payeeObservedLightning([]byte(tc.inv), []byte(tc.tx), tc.terms, tc.obs)
		row := pg4LightningPayeeCase{Name: tc.name}
		if err != nil {
			row.Error = err.Error()
		} else {
			memberRaw, mErr := built.JSON()
			if mErr != nil {
				t.Fatalf("%s: built.JSON: %v", tc.name, mErr)
			}
			row.MemberJCS, row.MemberSHA256 = pg4RawJCS(t, memberRaw)
			row.AccountIDs = built.AccountIDs
			row.Preimage = pre
		}
		fix.Payee = append(fix.Payee, row)
	}

	// 3. mustTime.
	for _, tc := range []struct {
		name, raw string
	}{
		{"valid_utc", "2026-02-10T12:00:00Z"},
		{"invalid_empty", ""},
		{"invalid_text", "not-a-time"},
	} {
		ts := mustTime(tc.raw)
		fix.MustTime = append(fix.MustTime, pg4MustTimeCase{
			Name:    tc.name,
			RFC3339: ts.UTC().Format(time.RFC3339),
			IsZero:  ts.IsZero(),
		})
	}

	pg4Compare(t, "settlement_lightning.json", pg4Marshal(t, fix))
}
