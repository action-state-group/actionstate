// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/stretchr/testify/require"
)

// TestPinnedV1SettleAccountRefMain pins the two account-in-payment_ref refusal
// texts in deal_v1_settle.go updated on main by PR #4276 (commit a84289854)
// after deal/go/v0.51.0:
//
//  1. settle_sent_account_in_inherited_check_ref_refused (payer_flows):
//     `--sent` omits `--payment-ref` and inherits the deal's bank account from
//     the pay check's `payment_ref`.
//  2. payee_rerun_account_refused_by_write_push (payee_flows):
//     a payee rerun whose previously sealed pair carries the deal's
//     later-recorded bank account is refused before writing `--out`.
//
// Controlled by PINNED_GROUP4_MAIN_OUT so regenerating v0.51.0 fixtures via
// PINNED_GROUP4_OUT never overwrites it (see testdata/pinned/group4/README.md).
type pg4AccountRefMainFixture struct {
	Target     string              `json:"target"`
	PayerFlows []pg4SettleFlowCase `json:"payer_flows"`
	PayeeFlows []pg4SettleFlowCase `json:"payee_flows"`
}

func TestPinnedV1SettleAccountRefMain(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedV1SettleAccountRefMain"))

	runSettleDirect := func(p *pg4Party, in settleIn, visitedFlags map[string]string) (stdout, stderr string, err error) {
		cmd := dealSettleCommand()
		t.Setenv("CAPSULECTL_JSON", "1")
		var outBuf, errBuf bytes.Buffer
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)
		cmd.SetContext(ctx)
		for k, v := range visitedFlags {
			require.NoError(t, cmd.Flags().Set(k, v))
		}
		err = p.session.settle(ctx, cmd, in)
		return outBuf.String(), errBuf.String(), err
	}

	fix := pg4AccountRefMainFixture{
		Target: "deal/go/internal/deal/deal_v1_settle.go (main-pinned account-ref refusals: PR #4276)",
	}

	const acctRef = "BANK29NWBK6016"
	openingRaw := []byte(`{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example","payee":"Kettle Shop"},"recourse":{"rail":"card","refundable":true}}`)

	// 1. Payer flow: check records acctRef as PaymentRef; --sent omits --payment-ref
	//    and RefFor refuses the inherited account number before storing anything.
	{
		hRef := pg4SetupV1Deal(t, "payer-ref-account-gate", 4500, "USD", true, false, false, nil, nil)
		_, oRefErr := hRef.buyer.session.openV1(ctx, hRef.dealID,
			[]byte(`{"verbatim":"buy lamp","party_role":"buyer","max_total_minor":9000,"asked":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"bank_account":"`+acctRef+`"}}}`),
			openingRaw,
		)
		require.NoError(t, oRefErr)
		chkAcct, _ := pg4AddBuyerCheck(t, hRef, "pay", 4500, "USD", acctRef, false, "")
		evsBeforeRef := len(pg4AllV1Events(t, hRef.buyer.session, hRef.dealID))
		_, _, refAccErr := runSettleDirect(hRef.buyer, settleIn{
			dealID: hRef.dealID,
			check:  chkAcct,
			sent:   true,
			ref:    paymentRefFlags{Type: "acp.order_id"},
		}, map[string]string{"deal": hRef.dealID, "check": chkAcct, "sent": "true", "payment-ref-type": "acp.order_id"})
		require.Error(t, refAccErr)
		require.Contains(t, refAccErr.Error(), "payment_ref is an account number")
		require.Equal(t, evsBeforeRef, len(pg4AllV1Events(t, hRef.buyer.session, hRef.dealID)), "RefFor account refusal must store nothing")
		k, txt, safe := pg4ErrInfo(refAccErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_account_in_inherited_check_ref_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// 2. Payee flow: rerun where previously sealed pair contains the deal's
	//    later-recorded bank account (visited flags omit payment-ref) -> refused
	//    and writes no file.
	{
		h := pg4SetupV1Deal(t, "payee-writepush-account-gate", 4500, "USD", true, false, false, nil, nil)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		firstOut := filepath.Join(h.seller.dir, "payee-iban-first.json")
		_, _, fErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "acp.order_id", Value: acctRef},
			out:           firstOut,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": firstOut})
		require.NoError(t, fErr)

		// Record acctRef as the deal's bank account AFTER sealing the leg.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, oErr := h.seller.session.openV1(ctx, h.dealID,
			[]byte(`{"verbatim":"sell lamp","party_role":"seller","asked":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"bank_account":"`+acctRef+`"}}}`),
			[]byte(`{"type":"purchase","who":{"name":"Example Buyer","domain":"buyer.example"},"recourse":{"rail":"card","refundable":true}}`),
		)
		require.NoError(t, oErr)

		// Rerun without acctRef in visited flags -> refused and writes no file.
		secondOut := filepath.Join(h.seller.dir, "payee-iban-rerun.json")
		_, _, wpAccErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "acp.order_id", Value: acctRef},
			out:           secondOut,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": secondOut})
		require.Error(t, wpAccErr)
		require.Contains(t, wpAccErr.Error(), "not an account number")
		_, stErr := os.Stat(secondOut)
		require.True(t, os.IsNotExist(stErr), "writePush account refusal must write no file")
		k, txt, safe := pg4ErrInfo(wpAccErr)
		fix.PayeeFlows = append(fix.PayeeFlows, pg4SettleFlowCase{
			Name:      "payee_rerun_account_refused_by_write_push",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	pg4CompareMain(t, "v1_settle_account_ref_main.json", pg4Marshal(t, fix))
}
