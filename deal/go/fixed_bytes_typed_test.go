// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The producer a caller of Check names goes in both sealed records
// (actionstate#4053). The expected values were written by
// actionstate/v0.51.0: set PIN_PRINT=1 to print what this code writes.
func pinTyped(t *testing.T, name, got string) {
	t.Helper()
	if os.Getenv("PIN_PRINT") != "" {
		fmt.Printf("PIN\t%q: %q,\n", name, got)
	}
	assert.Equal(t, fixedTyped[name], got, name)
}

func TestFixedBytesOfACheckWithAProducer(t *testing.T) {
	ctx := t.Context()
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	offer, err := buyer.store.Offer(ctx, fixedOffer(t, seller.keyID()), "offer-1")
	require.NoError(t, err)
	require.NoError(t, buyer.store.MarkWritten(ctx, offer))
	seller.receiveSent(offer.Pair, nil)
	seller.tick()
	amount := int64(9007199254740891)
	checked, err := seller.store.Check(ctx, offer.DealID, CheckIn{
		Check:    xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit", AmountMinor: &amount, Currency: "USD"}, PaymentRef: "réf-台-ü✓ <&>"},
		Verdict:  passVerdict(nonceOf("fixed card")),
		Producer: &dealprofile.Producer{Name: "Zürich <&>", Version: "1.0", Commit: strings.Repeat("9", 40)},
	})
	require.NoError(t, err)
	pinTyped(t, "check", string(seller.journalPayload(checked.Check)))
	pinTyped(t, "verdict", string(seller.journalPayload(checked.Verdict)))
}

var fixedTyped = map[string]string{
	"check":   "{\"body\":{\"action\":\"commit\",\"amount_minor\":9007199254740891,\"currency\":\"USD\",\"nonce\":\"b37d8bc2602895a44b1897e2ca95113dd7b5f649dbe0555280523d876d061dd4\",\"payment_ref\":\"réf-台-ü✓ <&>\"},\"x-deal-v1\":{\"at\":\"2026-11-01T09:02:00Z\",\"canonicalization\":\"jcs\",\"deal_id\":\"deal-cc5c1b1adc4b8da4\",\"producer\":{\"commit\":\"9999999999999999999999999999999999999999\",\"name\":\"Zürich <&>\",\"version\":\"1.0\"},\"profile\":\"x-deal-v1\",\"record_type\":\"check\"}}",
	"verdict": "{\"body\":{\"card_commitment\":\"b11bcd9bba6d99b8121b7c81277adda97556590d9572d634bb01f26ead0625e0\",\"differences\":[],\"nonce\":\"53ce6050b67ea03dee283199a6520c663251b9620eccddee345e423c02c71d9b\",\"options\":[],\"result\":\"pass\",\"rules\":{\"status\":\"not_configured\"}},\"x-deal-v1\":{\"at\":\"2026-11-01T09:02:00Z\",\"canonicalization\":\"jcs\",\"deal_id\":\"deal-cc5c1b1adc4b8da4\",\"producer\":{\"commit\":\"9999999999999999999999999999999999999999\",\"name\":\"Zürich <&>\",\"version\":\"1.0\"},\"profile\":\"x-deal-v1\",\"record_type\":\"verdict\",\"refs\":[{\"digest\":\"4dd6fdbeb6551c4d166474b028f21f1daf5945b3fab65e3dfe05d8125505dc73\",\"digest_alg\":\"SHA-256\",\"rel\":\"checks\",\"type\":\"deal-record\"}]}}",
}
