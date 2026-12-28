package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A full answer's disclosure record holds counts; the list still reads it,
// alone and among the others (actionstate#3764).
func TestDisclosuresAfterAnAdjudicatorAnswer(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	checkpointDeals(t)
	h.buyer.act(t)
	request := adjudicatorRequest(t, h.dealID)
	before := dealRun(t, "disclosures", "--deal", h.dealID)["disclosures"].([]any)
	dealRun(t, "respond", "--request", request, "--requester", adj.party.signer, "--output", filepath.Join(t.TempDir(), "answer.json"))

	after := dealRun(t, "disclosures", "--deal", h.dealID)["disclosures"].([]any)
	require.Len(t, after, len(before)+1)
	answer := after[len(after)-1].(map[string]any)
	record := answer["record"].(map[string]any)
	assert.Equal(t, "full_bundle", record["kind"])
	assert.NotEmpty(t, record["records"])

	one := dealRun(t, "disclosures", "--deal", h.dealID, "--record", answer["disclosure_record"].(string))["disclosures"].([]any)
	assert.Len(t, one, 1)
}
