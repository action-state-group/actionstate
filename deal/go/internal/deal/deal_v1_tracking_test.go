package deal

import (
	"encoding/base64"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A typed tracking number leaves for an adjudicator or an auditor only after
// the person says yes; the other side, which was sent the record, is not asked.
func TestACopyAsksBeforeItCarriesATrackingNumber(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	dir := t.TempDir()
	// The receipt states no row, so only its encoded payload carries it in the
	// seller's shared copies. The seller's receipt states it; the buyer holds that record, so the
	// buyer's copies carry it. A number JSON escapes is found as well.
	h.seller.act(t)
	receipt := filepath.Join(dir, "receipt.json")
	dealRun(t, "perform", "--deal", h.dealID, "--act", "return_received_unused", "--observed", "carrier_scan",
		"--carrier", "Post", "--tracking", `R"1\2`, "--confirm", "--out", receipt)
	checkpointDeals(t)
	h.buyer.act(t)
	dealRun(t, "receive", receipt)
	checkpointDeals(t)

	request := adjudicatorRequest(t, h.dealID)
	answer := filepath.Join(dir, "answer.json")
	respond := []string{"respond", "--request", request, "--requester", adj.party.signer, "--output", answer}
	assert.Contains(t, v1Err(t, respond...), trackingNotShared)
	assert.NoFileExists(t, answer)
	assert.Empty(t, journalAnswers(t), "nothing says it was answered")

	// The seller's own copies carry their own record.
	h.seller.act(t)
	for _, share := range []string{"adjudicator", "audit"} {
		out := filepath.Join(dir, share+".json")
		args := []string{"report", "--deal", h.dealID, "--share", share, "--to", "Reader", "--bundle", out}
		assert.Contains(t, v1Err(t, args...), trackingNotShared, share)
		assert.NoFileExists(t, out)
		made := dealRun(t, append(args, "--include-tracking-numbers")...)
		assert.FileExists(t, out)
		assert.True(t, trackingRecorded(t, h.dealID, made["share"].(map[string]any)["disclosure_record"].(string)), "the record says the person was asked: %s", share)
	}
	other := dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Buyer", "--bundle", filepath.Join(dir, "other.json"))
	assert.False(t, trackingRecorded(t, h.dealID, other["share"].(map[string]any)["disclosure_record"].(string)), "the other side is not asked")
	h.buyer.act(t)
	dealRun(t, append(respond, "--include-tracking-numbers")...)
	assert.FileExists(t, answer)
	// Read from the store: `deal disclosures` refuses after a respond.
	records := dealDisclosureRecords(t, h.dealID)
	last := records[len(records)-1]
	assert.Equal(t, "full_bundle", last["kind"])
	assert.Equal(t, true, last["tracking_numbers_included"])
}

func TestOnlyARecordsOwnTrackingNumberCounts(t *testing.T) {
	record := []byte(`{"body":{"act":"return_unused","tracking":"R1"},"x-deal-v1":{"record_type":"perform"}}`)
	assert.True(t, holdsTracking(map[string]any{"payloads": []any{base64.RawURLEncoding.EncodeToString(record)}}))
	// An offer's own term of that name is no number, however it is nested.
	assert.False(t, holdsTracking(map[string]any{"owed": map[string]any{"body": map[string]any{"act": "ship", "tracking": "required"}}}))
	assert.False(t, holdsTracking(map[string]any{"owed": map[string]any{"tracking": "required"}}))
}

// trackingRecorded is whether the disclosure record says the copy carries
// tracking numbers.
func trackingRecorded(t *testing.T, dealID, digest string) bool {
	t.Helper()
	list := dealRun(t, "disclosures", "--deal", dealID, "--record", digest)["disclosures"].([]any)
	yes, _ := list[0].(map[string]any)["record"].(map[string]any)["tracking_numbers_included"].(bool)
	return yes
}

// A copy that holds no number says nothing of one, even with the yes given.
func TestACopyWithoutATrackingNumberRecordsNone(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	checkpointDeals(t)
	h.seller.act(t)
	made := dealRun(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "Reader",
		"--bundle", filepath.Join(t.TempDir(), "copy.json"), "--include-tracking-numbers")
	require.NotEmpty(t, made["share"])
	records := dealDisclosureRecords(t, h.dealID)
	assert.NotContains(t, records[len(records)-1], "tracking_numbers_included")
}
