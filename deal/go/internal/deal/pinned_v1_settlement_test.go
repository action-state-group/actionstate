// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

type pg4V1SettlementFixture struct {
	Target   string                `json:"target"`
	Refusals []pg4ErrCase          `json:"refusals"`
	Cases    []pg4V1SettlementCase `json:"cases"`
}

type pg4V1SettlementCase struct {
	Name         string `json:"name"`
	StdoutJCS    string `json:"stdout_jcs,omitempty"`
	StdoutSHA256 string `json:"stdout_sha256,omitempty"`
	ErrorKind    string `json:"error_kind,omitempty"`
	Error        string `json:"error,omitempty"`
	SafeError    string `json:"safe_error,omitempty"`
}

func TestPinnedV1Settlement(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedV1Settlement"))

	fix := pg4V1SettlementFixture{
		Target: "deal/go/internal/deal/deal_v1_settlement.go",
	}

	// Helper to run `deal settlement --deal <id> [extra...]` via CLI and mask
	// wall-clock `as_of` after validating it lies within [before, after].
	runSettlementCLI := func(p *pg4Party, dealID string, extra ...string) pg4V1SettlementCase {
		args := append([]string{"settlement", "--deal", dealID}, extra...)
		before := time.Now().UTC().Truncate(time.Second)
		out, _, err := pg4RunCLI(t, p, "", args...)
		after := time.Now().UTC().Truncate(time.Second)
		if err != nil {
			k, txt, safe := pg4ErrInfo(err)
			return pg4V1SettlementCase{ErrorKind: k, Error: pg4NormPath(txt, p.dir), SafeError: pg4NormPath(safe, p.dir)}
		}
		jcs, sum, _ := pg4MaskTopWallClockWindow(t, []byte(out), before, after, "as_of")
		return pg4V1SettlementCase{StdoutJCS: jcs, StdoutSHA256: sum}
	}

	// 1. Forbidden v0 flags on a v1 deal (all 4: --leg, --object, --payer-key, --payee-key).
	for _, flag := range []string{"--leg", "--object", "--payer-key", "--payee-key"} {
		h := pg4SetupV1Deal(t, "v1s-flag-"+flag, 6000, "USD", true, false, false, nil, nil)
		argVal := filepath.Join(h.buyer.dir, "dummy")
		c := runSettlementCLI(h.buyer, h.dealID, flag, argVal)
		require.NotEmpty(t, c.Error, "expected refusal for %s", flag)
		fix.Refusals = append(fix.Refusals, pg4ErrCase{
			Name:      "forbid_" + flag[2:],
			ErrorKind: c.ErrorKind,
			Error:     c.Error,
			SafeError: c.SafeError,
		})
	}

	// 2. Offer held without own agreement (`d.OwnAgreementID == ""`) and unknown deal direct refusal.
	{
		h := pg4SetupV1Deal(t, "v1s-no-agreement", 6000, "USD", true, false, true, nil, nil)
		// Buyer proposed the offer, seller agreed, buyer has NOT agreed yet.
		c := runSettlementCLI(h.buyer, h.dealID)
		require.NotEmpty(t, c.Error)
		fix.Refusals = append(fix.Refusals, pg4ErrCase{
			Name:      "no_own_agreement",
			ErrorKind: c.ErrorKind,
			Error:     c.Error,
			SafeError: c.SafeError,
		})

		// Calling runV1Settlement directly on an unknown deal ID exercises `if d == nil`.
		cfgDir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfgDir)
		t.Setenv("CAPSULECTL_JSON", "1")
		require.NoError(t, cli.SaveProfile(h.seller.session.p, false))
		h.seller.close()
		cmd := dealSettlementCommand()
		cmd.Flags().String("profile", h.seller.session.p.Name, "")
		require.NoError(t, cmd.Flags().Set("profile", h.seller.session.p.Name))
		require.NoError(t, cmd.Flags().Set("deal", pg4OtherDealID))
		cmd.SetContext(ctx)
		unkErr := runV1Settlement(cmd)
		require.Error(t, unkErr)
		require.Contains(t, unkErr.Error(), "unknown deal: "+pg4OtherDealID)
		k, txt, safe := pg4ErrInfo(unkErr)
		fix.Refusals = append(fix.Refusals, pg4ErrCase{
			Name:      "unknown_deal_direct",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// 3. Deal not started yet (seller agreed, buyer has not agreed -> rows_state == "not_started", rows_note present).
	{
		h := pg4SetupV1Deal(t, "v1s-not-started", 6000, "USD", true, false, true, nil, nil)
		c := runSettlementCLI(h.seller, h.dealID)
		c.Name = "not_started_rows_note"
		require.Empty(t, c.Error)
		fix.Cases = append(fix.Cases, c)
	}

	// Helper to run both sides' settlement legs on a deal, receive payer leg on
	// seller, tick seller's cadence at fixed time, and run `deal settlement`.
	buildPaidDeal := func(label string, payeeReceived int64) *pg4V1Handshake {
		h := pg4SetupV1Deal(t, label, 6000, "USD", true, false, false, nil, nil)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 6000, "USD", "order-0001", false, "")

		runDirect := func(p *pg4Party, in settleIn) {
			cmd := dealSettleCommand()
			t.Setenv("CAPSULECTL_JSON", "1")
			var outBuf, errBuf bytes.Buffer
			cmd.SetOut(&outBuf)
			cmd.SetErr(&errBuf)
			cmd.SetContext(ctx)
			require.NoError(t, p.session.settle(ctx, cmd, in))
		}

		// Buyer sends & settles payer leg.
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: "acp.order_id", Value: "order-0001"},
		})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		payerFile := filepath.Join(h.buyer.dir, "payer.json")
		runDirect(h.buyer, settleIn{
			dealID:     h.dealID,
			check:      chkDigest,
			status:     legSettled,
			statements: []string{"paid_as_agreed=met"},
			out:        payerFile,
		})

		// Seller receives buyer's payer leg.
		h.seller.now = h.seller.now.Add(2 * time.Minute)
		pg4ReceivePushFile(t, h.seller, payerFile)

		// Seller seals payee leg.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		payeeFile := filepath.Join(h.seller.dir, "payee.json")
		runDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      payeeReceived,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "acp.order_id", Value: "order-0001"},
			statements:    []string{"paid_as_agreed=met"},
			out:           payeeFile,
		})

		// Seller cadence tick at fixed time so status covers the book.
		h.seller.now = h.seller.now.Add(72 * time.Hour)
		_, tErr := h.seller.session.cadence.Tick(ctx, h.seller.now)
		require.NoError(t, tErr)
		return h
	}

	// 4. Agreed legs matching terms amount -> report_check: "passed", payment.check: "pass" (both seller and buyer sides, verifying read-only DB).
	{
		h := buildPaidDeal("v1s-pass", 6000)
		// Buyer also receives seller's payee leg and ticks so both sides can run `deal settlement`.
		payeeFile := filepath.Join(h.seller.dir, "payee.json")
		h.buyer.now = h.buyer.now.Add(2 * time.Minute)
		pg4ReceivePushFile(t, h.buyer, payeeFile)
		h.buyer.now = h.buyer.now.Add(72 * time.Hour)
		_, tErr := h.buyer.session.cadence.Tick(ctx, h.buyer.now)
		require.NoError(t, tErr)

		// Snapshot seller DB size/count before read-only CLI call.
		var sellerRowsBefore int
		require.NoError(t, h.seller.session.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cll_entries`).Scan(&sellerRowsBefore))
		c := runSettlementCLI(h.seller, h.dealID)
		c.Name = "agreed_legs_pass_seller_side"
		require.Empty(t, c.Error)
		fix.Cases = append(fix.Cases, c)

		// Re-open seller DB read-only and verify no entries were written.
		dbCheck, _, dErr := cli.SqliteConnection(h.seller.session.p)
		require.NoError(t, dErr)
		var sellerRowsAfter int
		require.NoError(t, dbCheck.QueryRowContext(ctx, `SELECT COUNT(*) FROM cll_entries`).Scan(&sellerRowsAfter))
		require.NoError(t, dbCheck.Close())
		require.Equal(t, sellerRowsBefore, sellerRowsAfter, "runV1Settlement must write nothing")

		cb := runSettlementCLI(h.buyer, h.dealID)
		cb.Name = "agreed_legs_pass_buyer_side"
		require.Empty(t, cb.Error)
		fix.Cases = append(fix.Cases, cb)
	}

	// 5. Mismatched legs (6000 vs 5000) -> report_check: "failed", payment.check: "fail", reason: "mismatch".
	{
		h := buildPaidDeal("v1s-mismatch", 5000)
		c := runSettlementCLI(h.seller, h.dealID)
		c.Name = "mismatched_legs_fail"
		require.Empty(t, c.Error)
		fix.Cases = append(fix.Cases, c)
	}

	// 6. Mixed offer rows: recomputed payment row + non-recomputed amount row (`not_recomputed`) + non-amount row omitted.
	{
		depOwed, _ := json.Marshal(struct {
			AmountMinor int64  `json:"amount_minor"`
			Currency    string `json:"currency"`
		}{AmountMinor: 1000, Currency: "USD"})
		extra := []xdealv1.Row{
			{
				ID:         "deposit",
				OwedBy:     xdealv1.RoleBuyer,
				Owed:       depOwed,
				Recomputed: false,
				Due:        xdealv1.Date{At: "2026-02-12T23:59:59Z"},
				WindowEnd:  xdealv1.Date{At: "2026-02-15T23:59:59Z"},
			},
			{
				ID:        "delivered",
				OwedBy:    xdealv1.RoleSeller,
				Owed:      json.RawMessage(`{}`),
				Due:       xdealv1.Date{At: "2026-02-12T23:59:59Z"},
				WindowEnd: xdealv1.Date{At: "2026-02-15T23:59:59Z"},
			},
		}
		h := pg4SetupV1Deal(t, "v1s-mixed-rows", 6000, "USD", true, false, false, extra, nil)
		c := runSettlementCLI(h.buyer, h.dealID)
		c.Name = "mixed_amount_and_non_amount_rows"
		require.Empty(t, c.Error)
		fix.Cases = append(fix.Cases, c)
	}

	// 7. Missing offer pair (`UPDATE deal_v1_offers SET pair=NULL`) -> not_run: "no_offer_pair" + not_run_note.
	{
		h := pg4SetupV1Deal(t, "v1s-no-offer-pair", 6000, "USD", true, false, false, nil, nil)
		_, err := h.seller.session.db.ExecContext(ctx, `UPDATE deal_v1_offers SET pair=NULL WHERE deal_id=?`, h.dealID)
		require.NoError(t, err)
		c := runSettlementCLI(h.seller, h.dealID)
		c.Name = "missing_offer_pair_not_run"
		require.Empty(t, c.Error)
		fix.Cases = append(fix.Cases, c)
	}

	// 8. No-layer deal (agreement names no counterparty key):
	//    (a) before first act -> rows_state == "not_started";
	//    (b) after first payer act (merchant order after payment) + cadence tick ->
	//        rows_state == "listed", not_run == "no_acceptor_key", not_run_note, and notes: [noteOneSided, noteRefAfterPayment].
	{
		hBefore := pg4SetupV1Deal(t, "v1s-no-layer-before", 6000, "USD", true, true, false, nil, nil)
		cBefore := runSettlementCLI(hBefore.buyer, hBefore.dealID)
		cBefore.Name = "no_layer_before_first_act_not_started"
		require.Empty(t, cBefore.Error)
		fix.Cases = append(fix.Cases, cBefore)

		h := pg4SetupV1Deal(t, "v1s-no-layer", 6000, "USD", true, true, false, nil, nil)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 6000, "USD", "", true, "")
		runDirect := func(p *pg4Party, in settleIn) {
			cmd := dealSettleCommand()
			t.Setenv("CAPSULECTL_JSON", "1")
			var outBuf, errBuf bytes.Buffer
			cmd.SetOut(&outBuf)
			cmd.SetErr(&errBuf)
			cmd.SetContext(ctx)
			require.NoError(t, p.session.settle(ctx, cmd, in))
		}
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"},
		})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			status: legSettled,
			ref:    paymentRefFlags{Value: "NL-ORD-1"},
			out:    filepath.Join(h.buyer.dir, "nl-payer.json"),
		})
		h.buyer.now = h.buyer.now.Add(72 * time.Hour)
		_, tErr := h.buyer.session.cadence.Tick(ctx, h.buyer.now)
		require.NoError(t, tErr)

		c := runSettlementCLI(h.buyer, h.dealID)
		c.Name = "no_layer_no_acceptor_key"
		require.Empty(t, c.Error)
		require.Contains(t, c.StdoutJCS, xdealv1.NotRunNoAcceptorKey)
		require.Contains(t, c.StdoutJCS, noteOneSided)
		require.Contains(t, c.StdoutJCS, noteRefAfterPayment)
		fix.Cases = append(fix.Cases, c)
	}

	// 9. Merchant-order legs on both sides -> unjoined reason + notePrivateType.
	{
		h := pg4SetupV1Deal(t, "v1s-merchant-unjoined", 6000, "USD", true, false, false, nil, nil)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 6000, "USD", "ORD-77", false, "")

		runDirect := func(p *pg4Party, in settleIn) {
			cmd := dealSettleCommand()
			t.Setenv("CAPSULECTL_JSON", "1")
			var outBuf, errBuf bytes.Buffer
			cmd.SetOut(&outBuf)
			cmd.SetErr(&errBuf)
			cmd.SetContext(ctx)
			require.NoError(t, p.session.settle(ctx, cmd, in))
		}
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"},
		})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		payerFile := filepath.Join(h.buyer.dir, "payer-mo.json")
		runDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			status: legSettled,
			out:    payerFile,
		})
		h.seller.now = h.seller.now.Add(2 * time.Minute)
		pg4ReceivePushFile(t, h.seller, payerFile)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		payeeFile := filepath.Join(h.seller.dir, "payee-mo.json")
		runDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      6000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: merchantOrderType, Value: "ORD-77", Origin: "https://shop.example"},
			out:           payeeFile,
		})
		h.seller.now = h.seller.now.Add(72 * time.Hour)
		_, tErr := h.seller.session.cadence.Tick(ctx, h.seller.now)
		require.NoError(t, tErr)

		c := runSettlementCLI(h.seller, h.dealID)
		c.Name = "merchant_order_unjoined_with_private_note"
		require.Empty(t, c.Error)
		fix.Cases = append(fix.Cases, c)
	}

	pg4Compare(t, "v1_settlement.json", pg4Marshal(t, fix))
}
