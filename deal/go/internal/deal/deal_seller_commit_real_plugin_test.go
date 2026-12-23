// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An ordinary sale reaches the seller's Accept button under the real capsulectl-actionstate check,
// not a stub (#2700): the check input of a seller's commit on an x-deal-v1 deal carries the offer,
// and a plugin whose embedded schema lacks it refused every such input, which 2680 turns into a
// commit that can never be accepted. An unreadable rule still refuses (the checker given a limits
// file that is no profile answers nothing).
func TestAnOrdinarySaleReachesAcceptUnderTheRealCheck(t *testing.T) {
	t.Run("an ordinary sale", func(t *testing.T) {
		h := openedV1(t)
		_, launcher := checkerPins(t)
		pinChecker(t, map[string]any{"command": []string{launcher, "guard", "check", "--limits", writeJSON(t, everydayLimits(10000, 100000))}})
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
		rules, _ := out["rules"].(map[string]any)
		require.Equal(t, "evaluated", rules["status"], "the real check read the seller's record: %v", out)
		assert.NotContains(t, out["approval_text"], "couldn't be checked")
		require.NotEqual(t, "deny", out["verdict"], "an ordinary sale is not denied: %v", out)
		if out["verdict"] == "pause" {
			assert.Contains(t, sellerOptionLabels(t, out), "Accept", "the seller can accept")
		}
	})
	t.Run("a rule that cannot be read still refuses", func(t *testing.T) {
		h := openedV1(t)
		_, launcher := checkerPins(t)
		pinChecker(t, map[string]any{"command": []string{launcher, "guard", "check", "--limits", writeJSON(t, `{}`)}})
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
		require.Equal(t, "pause", out["verdict"], "%v", out)
		assert.Equal(t, []string{"Hold"}, sellerOptionLabels(t, out), "no yes can get past it")
		assert.Contains(t, out["approval_text"], "This sale can't be committed yet")
	})
}
