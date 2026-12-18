package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The x-deal-v1 counterparty copy already keeps item, amount and order
// number (evidencebook#677, with no contract change):
// the signed offer gives the item and price, and the signed settle record
// travels whole, its payment_ref the checkout's order number and origin as
// the holder recorded it, or "" when the checkout left none. Nothing else is
// added: no opening, which names the other side.

// v1CounterpartyCopy settles a card checkout with status and ref, writes the
// counterparty's copy and returns it, after checking it verifies.
func v1CounterpartyCopy(t *testing.T, status, ref string) map[string]any {
	t.Helper()
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example")
	args := []string{"settle", "--deal", dealID, "--check", check, "--status", status, "--out", filepath.Join(t.TempDir(), "leg.json")}
	if ref != "" {
		args = append(args, "--payment-ref", ref)
	}
	dealRun(t, args...)
	tickCovering(t)
	bundle := filepath.Join(t.TempDir(), "shared.json")
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", bundle)
	res, err := verifyBundleOutput(t, bundle)
	require.NoError(t, err)
	assert.Equal(t, "pass", v1Entry(t, res)["status"], "%v", res)
	raw, err := os.ReadFile(bundle)
	require.NoError(t, err)
	var b map[string]any
	require.NoError(t, json.Unmarshal(raw, &b))
	return b
}

// payerLegRef is the payment_ref of the copy's payer leg.
func payerLegRef(t *testing.T, b map[string]any) map[string]any {
	t.Helper()
	for _, r := range b["records"].([]any) {
		s, _ := r.(map[string]any)["settlement"].(map[string]any)
		if s["leg"] == "payer_observed" {
			ref, _ := s["payment_ref"].(map[string]any)
			return ref
		}
	}
	t.Fatal("no payer leg in the copy")
	return nil
}

func TestAV1CounterpartyCopyKeepsItemAmountAndOrderNumber(t *testing.T) {
	b := v1CounterpartyCopy(t, "settled", "K-12")
	ext := b["extensions"].(map[string]any)[xdealv1.Profile].(map[string]any)
	book := ext["book"].(map[string]any)
	assert.NotContains(t, book, "opening", "the counterparty's copy names no seller opening")

	// The item and price, from the signed offer.
	body := book["offer"].(map[string]any)["agent_input"].(map[string]any)["body"].(map[string]any)
	assert.Equal(t, "lamp", body["terms"].(map[string]any)["item"])
	rows := body["terms_rows"].(map[string]any)["rows"].([]any)
	require.Len(t, rows, 1)
	assert.Equal(t, map[string]any{"amount_minor": float64(6000), "currency": "USD"}, rows[0].(map[string]any)["owed"])

	// The order number and its origin, in the signed leg, as recorded.
	assert.Equal(t, map[string]any{"type": merchantOrderType, "value": "K-12", "origin": "https://kettle.example"}, payerLegRef(t, b))
}

func TestAV1CounterpartyCopyOfAFailedCheckoutNamesNoOrderNumber(t *testing.T) {
	b := v1CounterpartyCopy(t, "failed", "")
	ref := payerLegRef(t, b)
	assert.Equal(t, "", ref["value"], "a checkout that failed left no order number")
}
