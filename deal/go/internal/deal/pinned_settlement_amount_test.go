// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

type pg4SettlementAmountFixture struct {
	Target string                `json:"target"`
	Scale  []pg4AmountScaleCase  `json:"scale"`
	Name   []pg4AmountStringCase `json:"name"`
	Units  []pg4AmountUnitsCase  `json:"units"`
	Text   []pg4AmountRenderCase `json:"text"`
	Spoken []pg4AmountRenderCase `json:"spoken"`
}

type pg4AmountScaleCase struct {
	Name  string `json:"name"`
	Scale int64  `json:"scale"`
	OK    bool   `json:"ok"`
}

type pg4AmountStringCase struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
	OK    bool   `json:"ok"`
}

type pg4AmountUnitsCase struct {
	Name     string `json:"name"`
	Value    string `json:"value,omitempty"`
	NilValue bool   `json:"nil_value"`
	OK       bool   `json:"ok"`
}

type pg4AmountRenderCase struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
	OK    bool   `json:"ok"`
}

func TestPinnedSettlementAmount(t *testing.T) {
	fix := pg4SettlementAmountFixture{
		Target: "deal/go/internal/deal/deal_settlement_amount.go",
	}

	// 1. scale().
	for _, tc := range []struct {
		name string
		raw  json.Number
	}{
		{"zero", json.Number("0")},
		{"two", json.Number("2")},
		{"six", json.Number("6")},
		{"eleven", json.Number("11")},
		{"thirty_max", json.Number("30")},
		{"negative_refused", json.Number("-1")},
		{"thirty_one_refused", json.Number("31")},
		{"overflow_refused", json.Number("99999999999999999999999")},
		{"decimal_refused", json.Number("1.5")},
		{"non_numeric_refused", json.Number("abc")},
		{"empty_refused", json.Number("")},
	} {
		n, ok := settlementAmount{AssetScale: tc.raw}.scale()
		fix.Scale = append(fix.Scale, pg4AmountScaleCase{Name: tc.name, Scale: n, OK: ok})
	}

	// 2. name().
	for _, tc := range []struct {
		name string
		amt  settlementAmount
	}{
		{"lightning_btc_scale_11", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}},
		{"lightning_btc_wrong_scale_8", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("8")}},
		{"x402_usdc_scale_6", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("6")}},
		{"unknown_asset", settlementAmount{AssetCode: "eip155:1/erc20:0x0000000000000000000000000000000000000000", AssetScale: json.Number("6")}},
		{"invalid_scale", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("99")}},
	} {
		n, ok := tc.amt.name()
		fix.Name = append(fix.Name, pg4AmountStringCase{Name: tc.name, Value: n, OK: ok})
	}

	// 3. units().
	for _, tc := range []struct {
		name string
		val  string
	}{
		{"zero", "0"},
		{"positive_usdc", "1500000"},
		{"negative", "-500"},
		{"huge_int", "123456789012345678901234567890"},
		{"leading_plus", "+100"},
		{"leading_space_invalid", " 100"},
		{"decimal_invalid", "12.34"},
		{"empty_invalid", ""},
	} {
		v, ok := settlementAmount{Value: tc.val}.units()
		row := pg4AmountUnitsCase{Name: tc.name, NilValue: v == nil, OK: ok}
		if v != nil {
			row.Value = v.String()
		}
		fix.Units = append(fix.Units, row)
	}

	// 4. text(v) and 5. spoken(v).
	for _, tc := range []struct {
		name string
		amt  settlementAmount
		v    string
	}{
		{"msat_zero", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}, "0"},
		{"msat_400", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}, "400"},
		{"msat_1000_1sat", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}, "1000"},
		{"msat_1500", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}, "1500"},
		{"msat_2000_2sat", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}, "2000"},
		{"msat_10000000_10000sat", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}, "10000000"},
		{"msat_negative_2000", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}, "-2000"},
		{"usdc_1500000", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("6")}, "1500000"},
		{"usdc_rounding_123456789", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("6")}, "123456789"},
		{"usdc_scale_0", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("0")}, "42"},
		{"usdc_scale_1", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("1")}, "45"},
		{"usdc_scale_2_boundary", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("2")}, "4500"},
		{"usdc_scale_3_capped_to_2", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("3")}, "12345"},
		{"usdc_scale_30_max", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("30")}, "1500000000000000000000000000000"},
		{"lightning_wrong_scale_8", settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("8")}, "100000000"},
		{"unknown_asset_rejected", settlementAmount{AssetCode: "unknown:asset", AssetScale: json.Number("2")}, "100"},
		{"bad_scale_rejected", settlementAmount{AssetCode: pg4X402USDC, AssetScale: json.Number("-1")}, "100"},
	} {
		amt := tc.amt
		amt.Value = tc.v
		v, ok := amt.units()
		require.True(t, ok)
		require.Equal(t, tc.v, v.String())
		txt, tok := amt.text(v)
		fix.Text = append(fix.Text, pg4AmountRenderCase{Name: tc.name, Value: txt, OK: tok})
		spk, sok := amt.spoken(v)
		fix.Spoken = append(fix.Spoken, pg4AmountRenderCase{Name: tc.name, Value: spk, OK: sok})
	}

	pg4Compare(t, "settlement_amount.json", pg4Marshal(t, fix))
}
