// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const agreedPlace = "Larkspur Road"

func offerWithPlace(place string) func(string) string {
	return func(key string) string {
		return strings.Replace(offerTo(key), `"terms": {`, `"terms": {"place": "`+place+`",`, 1)
	}
}

// placeDeal is an agreed deal whose offer names a place, each side with its
// opening, so each holds the place as a value of its own.
func placeDeal(t *testing.T) *handshakeV1 {
	t.Helper()
	return placeDealOffering(t, offerWithPlace(agreedPlace))
}

func placeDealOffering(t *testing.T, offer func(key string) string) *handshakeV1 {
	t.Helper()
	usePluginVerify(t)
	h := agreedBoth(t, offer)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	return h
}

func shareArgs(dealID, audience, path string) []string {
	return []string{"--profile", "deal", "deal", "report", "--deal", dealID, "--share", audience, "--to", "the reader", "--bundle", path}
}

// The other side signed the agreed offer, so its place does not refuse the
// copy made for them, and the file written still holds the offer whole. Every
// other copy is refused as before (actionstate#3418).
func TestTheAgreedOffersPlaceDoesNotRefuseTheCounterpartyCopy(t *testing.T) {
	h := placeDeal(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "copy.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the reader", "--bundle", path)
	assert.Contains(t, string(mustRead(t, path)), agreedPlace)

	withheld := filepath.Join(dir, "withheld.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", withheld, "--withheld")

	out, err := invoke(t, "", shareArgs(h.dealID, "audit", filepath.Join(dir, "audit.json"))...)
	require.ErrorContains(t, err, "refusing to write the audit copy", out)
	assert.ErrorContains(t, err, ": the delivery place in the agreed offer. The copy for the other side can still be written.")
	assert.NotContains(t, err.Error(), agreedPlace)
}

// A deal whose bank account can no longer be looked for in a copy gets none for
// either reader, so the refusal does not name the place alone (actionstate#4369).
func TestTheAuditRefusalLeavesThePlaceOutBesideALostAccountKey(t *testing.T) {
	h := placeDeal(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp","asked":{"conditions":{"bank_account":"482913"}}}`))
	refusal := func() string {
		_, err := invoke(t, "", shareArgs(h.dealID, "audit", filepath.Join(t.TempDir(), "audit.json"))...)
		require.ErrorContains(t, err, "refusing to write the audit copy")
		return err.Error()
	}
	assert.Contains(t, refusal(), "the delivery place in the agreed offer. The copy for the other side can still be written.")
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the reader", "--bundle", filepath.Join(t.TempDir(), "copy.json"))
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `DELETE FROM deal_account_keys WHERE deal_id=?`, h.dealID)
		require.NoError(t, err)
	})
	assert.NotContains(t, refusal(), "delivery place")
	_, err := invoke(t, "", shareArgs(h.dealID, "counterparty", filepath.Join(t.TempDir(), "copy.json"))...)
	require.ErrorContains(t, err, "no longer holds the deal's account key")
}

// The seller holds the same signed offer, so their copy for the buyer is
// written too.
func TestTheSellersCopyForTheBuyerReadsPastTheAgreedPlace(t *testing.T) {
	h := placeDeal(t)
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, `{"type":"purchase","who":{"name":"Sam"},"recourse":{"rail":"card","refundable":true}}`))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the reader", "--bundle", filepath.Join(t.TempDir(), "copy.json"))
}

// Only the offer's own member is read past: the same words anywhere else in
// the copy, or inside a longer address, still refuse it, and a place that is
// not the agreed offer's is not read past at all.
func TestOnlyTheAgreedOffersOwnPlaceIsReadPast(t *testing.T) {
	h := placeDeal(t)
	path := filepath.Join(t.TempDir(), "copy.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the reader", "--bundle", path)
	file := mustRead(t, path)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(file, &doc))
	var held struct {
		Book xdealv1.ReportBook `json:"book"`
	}
	raw, err := json.Marshal(doc["extensions"].(map[string]any)["x-deal-v1"])
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &held))

	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), h.dealID)
		require.NoError(t, err)
		gate := func(data []byte) error {
			return v1GateScrubbed(v1WithoutAgreedPlace(data, held.Book), events, dealprofile.AudienceCounterparty, v1OwnIDs(h.dealID, held.Book)...)
		}
		require.NoError(t, gate(file))
		assert.Error(t, v1GateScrubbed(file, events, dealprofile.AudienceCounterparty, v1OwnIDs(h.dealID, held.Book)...), "without the exemption it is refused")
		for _, leak := range []string{agreedPlace, agreedPlace + " 12, back door", "meet at larkspur"} {
			doc["note"] = leak
			more, err := json.Marshal(doc)
			require.NoError(t, err)
			assert.ErrorContains(t, gate(more), "private value", leak)
			assert.Empty(t, s.auditPlaceCause(t.Context(), more, more, h.dealID, held.Book, events), "the place is not the only cause: "+leak)
		}
		delete(doc, "note")
		doc["sent"] = map[string]any{xdealv1.Profile: map[string]any{"record_type": xdealv1.TypePerform}, "body": map[string]any{"tracking": "ABC"}}
		tracked, err := json.Marshal(doc)
		require.NoError(t, err)
		assert.Empty(t, s.auditPlaceCause(t.Context(), tracked, tracked, h.dealID, held.Book, events), "a tracking number refuses the copy too")
		delete(doc, "sent")

		terms := doc["extensions"].(map[string]any)["x-deal-v1"].(map[string]any)["book"].(map[string]any)["offer"].(map[string]any)["agent_input"].(map[string]any)["body"].(map[string]any)["terms"].(map[string]any)
		terms["place"] = agreedPlace + " 12"
		other, err := json.Marshal(doc)
		require.NoError(t, err)
		assert.Equal(t, string(other), string(v1WithoutAgreedPlace(other, held.Book)), "another place is left to the gate")

		assert.Equal(t, string(file), string(v1WithoutAgreedPlace(file, xdealv1.ReportBook{})), "no agreement, nothing read past")
	})
}

// The exemption is the counterparty's alone. The adjudicator's copy carries no
// offer, and is written as before.
func TestTheAdjudicatorsCopyCarriesNoOfferPlace(t *testing.T) {
	h := placeDealOffering(t, func(key string) string {
		return strings.Replace(disputeOffer(key, "auto:twin"), `"terms": {`, `"terms": {"place": "`+agreedPlace+`",`, 1)
	})
	path := filepath.Join(t.TempDir(), "copy.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "adjudicator", "--to", "the reader", "--bundle", path)
	assert.NotContains(t, string(mustRead(t, path)), agreedPlace)
}

// A second place the holder keeps in their own journal still refuses a copy
// that would carry it, though the agreed offer's place no longer does.
func TestAnotherPlaceOfTheHoldersStillRefusesTheCounterpartyCopy(t *testing.T) {
	h := placeDealOffering(t, func(key string) string {
		return strings.Replace(offerTo(key), `"terms": {`, `"terms": {"place": "`+agreedPlace+`", "conditions": {"pickup_note": "or Juniper Court"},`, 1)
	})
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","description":"tell the shop where","disclosing":["pickup_location"]}`))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "ok", "--shown-card", shownCard(t, check["card"].(string)))
	dealRun(t, "note", "--deal", h.dealID, "--kind", "disclosure", "--input", writeJSON(t, `{"fields":[{"class":"pickup_location","value":"Juniper Court"}]}`))
	out, err := invoke(t, "", shareArgs(h.dealID, "counterparty", filepath.Join(t.TempDir(), "copy.json"))...)
	assert.True(t, err != nil && isPrivateValueRefusal(err), "%v %v", err, out)
}
