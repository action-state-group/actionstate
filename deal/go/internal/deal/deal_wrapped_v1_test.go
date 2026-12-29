// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// v1Held are the bodies of a v1 deal's journal records that hold an object.
func v1Held(t *testing.T, dealID string) (bodies []string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		for _, se := range events {
			if se.Event.Evidence == nil || se.Event.Evidence.Wrapped == nil {
				continue
			}
			rec, held, err := s.journalRecord(t.Context(), se.Digest)
			require.NoError(t, err)
			require.True(t, held)
			body, err := json.Marshal(rec.Body)
			require.NoError(t, err)
			bodies = append(bodies, string(body))
		}
	})
	return bodies
}

// A buyer attaches a received file to an x-deal-v1 deal, before and after the
// agreement (actionstate#4254): its digest is sealed in the journal and its
// bytes are not.
func TestAHeldObjectSealsOnAV1Deal(t *testing.T) {
	page := []byte("<html>30 day refunds, ref-9931-zz</html>")
	digest := cli.BytesDigest(page)
	for name, open := range map[string]func(*testing.T) string{
		"before the agreement": func(t *testing.T) string {
			newV1Side(t)
			offer := filepath.Join(t.TempDir(), "offer.json")
			dealID := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", offer)["deal_id"].(string)
			dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
			return dealID
		},
		"after the agreement":  func(t *testing.T) string { return everydayBuyer(t).dealID },
	} {
		t.Run(name, func(t *testing.T) {
			dealID := open(t)
			dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--object", writeFile(t, "page.html", page), "--object-type", "shop.refund-page")
			dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--object-digest", strings.Repeat("ab", 32), "--object-type", "delivery.proof")
			bodies := v1Held(t, dealID)
			require.Len(t, bodies, 2)
			assert.Contains(t, bodies[0], strings.TrimPrefix(digest, "sha256:"))
			assert.Contains(t, bodies[0], wrappedSource)
			assert.NotContains(t, bodies[0], "ref-9931-zz", "the bytes are not in the record")
		})
	}
}

// A seller's v1 deal still takes no held object.
func TestAHeldObjectIsRefusedWhereTheUserSells(t *testing.T) {
	h := openedV1(t) // the acting side received the offer and sells
	err := dealRunErr(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object-digest", strings.Repeat("ab", 32), "--object-type", "delivery.proof")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "where the user buys")
}
