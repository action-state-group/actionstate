package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The retail rules are a buyer's: a seller's deal is told so, not asked for
// the most they want to pay, whether or not the rules are approved, and
// nothing is sealed (evidencebook#2780).
func TestARetailAdmissionOfASellersDealSaysTheRulesAreForBuying(t *testing.T) {
	for _, approved := range []bool{true, false} {
		// The seller's side of a buyer's offer.
		h := openedV1(t)
		if approved {
			keys := pinApprover(t)
			out, err := approveRetail(t, keys, "allow")
			require.NoError(t, err, out)
		}
		refusedWhole(t, "These shopping rules are for buying, so they don't decide your sale.", "admit", "--deal", h.dealID, "--pack", retailPackPath(t))
		assert.Empty(t, admissionEvents(t, h.dealID), "approved: %v", approved)
	}
}
