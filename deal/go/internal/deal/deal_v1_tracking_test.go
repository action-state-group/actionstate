package deal

import (
	"encoding/base64"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/spf13/cobra"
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
func TestAnAuditCopyOfADeliveryNumberNeedsTheBuyersYes(t *testing.T) {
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

// A delivery's number in the buyer's own book leaves with the buyer's yes, a
// return's with nobody's, and no page is drawn from an audit copy that holds
// either; an unknown side is refused as the seller is.
func TestTheAuditGateBySideAndAct(t *testing.T) {
	record := func(act string) []byte {
		return []byte(`{"body":{"act":"` + act + `","tracking":"R1"},"x-deal-v1":{"record_type":"perform"}}`)
	}
	gate := func(data []byte, role string, yes bool) error {
		c := &cobra.Command{}
		c.Flags().Bool(includeTrackingFlag, yes, "")
		return v1GateAuditTracking(c, data, role)
	}
	delivery, returned := record("deliver"), record("return_unused")
	assert.NoError(t, gate(delivery, xdealv1.RoleBuyer, true))
	assert.ErrorContains(t, gate(delivery, xdealv1.RoleBuyer, false), trackingNotShared)
	assert.ErrorContains(t, gate(delivery, xdealv1.RoleSeller, true), trackingNotAudited)
	assert.ErrorContains(t, gate(delivery, "", true), trackingNotAudited)
	assert.ErrorContains(t, gate(returned, xdealv1.RoleBuyer, true), trackingNotAudited)
	assert.ErrorContains(t, gate(record("install"), xdealv1.RoleBuyer, true), trackingNotAudited, "an act that does not say delivery")
	assert.NoError(t, gate([]byte(`{}`), xdealv1.RoleSeller, false))

	assert.ErrorContains(t, v1GatePage(dealprofile.AudienceAudit, delivery), trackingNotPaged)
	assert.NoError(t, v1GatePage(dealprofile.AudienceAdjudicator, delivery))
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
