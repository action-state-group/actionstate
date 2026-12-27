package deal

import (
	"encoding/base64"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A typed tracking number leaves for an adjudicator only after the person says
// yes, and never in an audit copy; the other side, which was sent the record, is not asked.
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
	// No yes of the seller writes an audit copy that holds a number, here a
	// return's; the signed report alone holds none.
	for _, extra := range [][]string{nil, {"--include-tracking-numbers"}} {
		out := filepath.Join(dir, "refused.json")
		args := append([]string{"report", "--deal", h.dealID, "--share", "audit", "--to", "Reader", "--bundle", out}, extra...)
		assert.Contains(t, v1Err(t, args...), trackingNotAudited)
		assert.NoFileExists(t, out)
	}
	dealRun(t, "report", "--deal", h.dealID, "--share", "audit", "--to", "Reader", "--out", filepath.Join(dir, "report.json"))
	for _, share := range []string{"adjudicator"} {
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

// A delivery's number leaves for an auditor only in the buyer's own copy,
// with the buyer's yes; a page is never drawn from such a copy.
// The seller's yes does not write it. The buyer's audit copy holds only the
// buyer's records, so none of the seller's number.
func TestAnAuditCopyNeverCarriesADeliveryNumber(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	dir := t.TempDir()
	h.seller.act(t)
	sent := filepath.Join(dir, "sent.json")
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, v1SellerCommit))
	dealRun(t, "perform", "--deal", h.dealID, "--check", check["check_id"].(string), "--act", "deliver", "--observed", "carrier_scan",
		"--carrier", "Post", "--tracking", "R123", "--confirm", "--out", sent)
	checkpointDeals(t)
	audit := func(out string, extra ...string) []string {
		return append([]string{"report", "--deal", h.dealID, "--share", "audit", "--to", "Reader", "--bundle", out}, extra...)
	}
	refused := filepath.Join(dir, "seller.json")
	assert.Contains(t, v1Err(t, audit(refused, "--include-tracking-numbers")...), trackingNotAudited)
	assert.NoFileExists(t, refused)

	h.buyer.act(t)
	dealRun(t, "receive", sent)
	checkpointDeals(t)
	// The buyer's audit copy never carries the seller's record.
	dealRun(t, audit(filepath.Join(dir, "buyer.json"))...)
}

// Either side's audit copy that holds a number is refused, and no page is
// drawn from one.
func TestTheAuditGate(t *testing.T) {
	data := []byte(`{"body":{"act":"deliver","tracking":"R1"},"x-deal-v1":{"record_type":"perform"}}`)
	gate := func(data []byte, yes bool) error {
		c := &cobra.Command{}
		c.Flags().Bool(includeTrackingFlag, yes, "")
		return v1GateAuditTracking(c, data)
	}
	assert.EqualError(t, gate(data, false), trackingNotAudited)
	assert.EqualError(t, gate(data, true), trackingNotAudited+trackingFlagNotAudited)
	assert.NoError(t, gate([]byte(`{}`), true))
	// Whose record it is does not matter: the buyer's own return is refused
	// with the flag too.
	own := []byte(`{"body":{"act":"return_unused","tracking":"R2"},"x-deal-v1":{"record_type":"perform"}}`)
	assert.EqualError(t, gate(own, true), trackingNotAudited+trackingFlagNotAudited)

	assert.ErrorContains(t, v1GatePage(dealprofile.AudienceAudit, data), trackingNotPaged)
	assert.NoError(t, v1GatePage(dealprofile.AudienceAdjudicator, data))
	assert.NoError(t, v1GatePage(dealprofile.AudienceAudit, []byte(`{}`)))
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
