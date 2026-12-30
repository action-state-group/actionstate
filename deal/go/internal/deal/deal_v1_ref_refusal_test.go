// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// An evidence note that repeats the order number refuses the counterparty's
// copy, and the refusal names that step and never the number
// (actionstate#4255).
func TestARepeatedOrderNumbersRefusalNamesTheStep(t *testing.T) {
	const order = "7f3a9c2e-1b4d-4e8a-9abc-deadbeefcafe"
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", order, "--out", filepath.Join(t.TempDir(), "paid.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"merchant order","source":"ucp_order","detail":"UCP order `+order+`"}`))
	tickCovering(t)
	got := v1Err(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", filepath.Join(t.TempDir(), "shared.json"))
	assert.Contains(t, got, "private value")
	assert.Regexp(t, `held in step \d+ \(evidence\)\. A sealed step cannot be changed`, got)
	assert.NotContains(t, got, "7f3a9c2e")
}
