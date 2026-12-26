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
	usePluginVerify(t)
	h := agreedBoth(t, offerWithPlace(agreedPlace))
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
	assert.ErrorContains(t, err, "refusing to write the audit copy", out)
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
			return v1GateScrubbed(s.v1WithoutAgreedPlace(t.Context(), data, held.Book), events, dealprofile.AudienceCounterparty, v1OwnIDs(h.dealID, held.Book)...)
		}
		require.NoError(t, gate(file))
		assert.Error(t, v1GateScrubbed(file, events, dealprofile.AudienceCounterparty, v1OwnIDs(h.dealID, held.Book)...), "without the exemption it is refused")
		for _, leak := range []string{agreedPlace, agreedPlace + " 12, back door", "meet at larkspur"} {
			doc["note"] = leak
			more, err := json.Marshal(doc)
			require.NoError(t, err)
			assert.ErrorContains(t, gate(more), "private value", leak)
		}
		delete(doc, "note")

		terms := doc["extensions"].(map[string]any)["x-deal-v1"].(map[string]any)["book"].(map[string]any)["offer"].(map[string]any)["agent_input"].(map[string]any)["body"].(map[string]any)["terms"].(map[string]any)
		terms["place"] = agreedPlace + " 12"
		other, err := json.Marshal(doc)
		require.NoError(t, err)
		assert.Equal(t, string(other), string(s.v1WithoutAgreedPlace(t.Context(), other, held.Book)), "another place is left to the gate")

		assert.Equal(t, string(file), string(s.v1WithoutAgreedPlace(t.Context(), file, xdealv1.ReportBook{})), "no agreement, nothing read past")
	})
}
