package deal

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A copy for someone else carries the item name, and the share check does not
// find a personal name in it: the share's confirmation says so in one line,
// for the audiences that get the copy, never on the person's own copy
// (evidencebook#1571).
func TestAShareToSomeoneElseWarnsThatTheItemNameGoesIntoIt(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"Buy a mug, no more than $50 all in","max_total_minor":5000,"allowed":["pay"]},
		"who":{"name":"Shop Example","domain":"shop.example"},
		"terms":{"item":"mug engraved for Sarah Jones","quantity":1,"price_minor":4800,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4800,"authorized_max_minor":4800}`))
	dir := t.TempDir()

	// Every copy that holds the name says so, whichever field carries it.
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		t.Run("a report page for the "+audience, func(t *testing.T) {
			file := filepath.Join(dir, audience+".html")
			out := dealRun(t, "report", "--deal", id, "--share", audience, "--to", "x", "--html", file)
			assert.Contains(t, string(mustRead(t, file)), "mug engraved for Sarah Jones", "the copy names the item the notice is about")
			share := out["share"].(map[string]any)
			assert.Equal(t, dealItemNameWarning+" "+dealItemNameLimit, share["item_name_notice"])
			assert.Contains(t, out["assurance"].(map[string]any)["text"], dealItemNameLimit)
		})
		t.Run("a disclosed bundle for the "+audience, func(t *testing.T) {
			file := filepath.Join(dir, audience+".json")
			raw, err := invoke(t, "", "--profile", "deal", "disclose", "--deal", id, "--share", audience, "--to", "x", "--out", file)
			require.NoError(t, err, raw)
			var out map[string]any
			require.NoError(t, json.Unmarshal([]byte(raw), &out))
			assert.Contains(t, string(mustRead(t, file)), "mug engraved for Sarah Jones")
			assert.Contains(t, out["share"].(map[string]any)["item_name_notice"], "check it names no one")
		})
	}

	t.Run("your own copy says nothing of it", func(t *testing.T) {
		out := dealRun(t, "report", "--deal", id, "--html", filepath.Join(dir, "keep.html"))
		assert.NotContains(t, out, "share")
		assert.NotContains(t, out["assurance"].(map[string]any)["text"], dealItemNameLimit)
		require.NotNil(t, out["assurance"])
	})
}

// A copy that does not hold the name says nothing of it: an item the gate reads
// as a code is kept out of the counterparty's copy.
func TestAShareThatLeavesTheItemNameOutSaysNothingOfIt(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"Buy lot 48213, no more than $50 all in","max_total_minor":5000,"allowed":["pay"]},
		"who":{"name":"Shop Example","domain":"shop.example"},
		"terms":{"item":"Lot 48213","quantity":1,"price_minor":4800,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	file := filepath.Join(t.TempDir(), "cp.html")
	out := dealRun(t, "report", "--deal", id, "--share", dealprofile.AudienceCounterparty, "--to", "x", "--html", file)
	assert.NotContains(t, string(mustRead(t, file)), "Lot 48213")
	assert.NotContains(t, out["share"], "item_name_notice")
}

// A deal that states no item has nothing to warn about.
func TestAShareOfADealWithNoItemNameSaysNothingOfIt(t *testing.T) {
	assert.Nil(t, withItemNameNotice(map[string]any{}, false, dealprofile.AudienceCounterparty)["item_name_notice"])
	assert.Nil(t, withItemNameNotice(nil, true, dealprofile.AudienceCounterparty))
	assert.Nil(t, withItemNameNotice(map[string]any{}, true, dealprofile.AudienceKeep)["item_name_notice"])
	assert.False(t, v1CopyNamesItem([]byte(`{"records":[{"body":{"terms":{"currency":"USD"}}}]}`)))
	assert.True(t, v1CopyNamesItem([]byte(`{"records":[{"body":{"terms":{"item":"lamp"}}}]}`)))
}

// An x-deal-v1 copy for someone else names the item through the offer it
// carries, so its confirmation carries the warning too (audit and counterparty);
// the person's own copy does not.
func TestAV1ShareToSomeoneElseWarnsThatTheItemNameGoesIntoIt(t *testing.T) {
	h := auditDeal(t)
	for audience, to := range map[string]string{dealprofile.AudienceAudit: "Outside Auditor", dealprofile.AudienceCounterparty: "Kettle Shop"} {
		out := dealRun(t, "report", "--deal", h.dealID, "--share", audience, "--to", to, "--bundle", filepath.Join(t.TempDir(), audience+".json"))
		share := out["share"].(map[string]any)
		assert.Equal(t, dealItemNameWarning+" "+dealItemNameLimit, share["item_name_notice"], audience)
	}
	keep := dealRun(t, "report", "--deal", h.dealID, "--bundle", filepath.Join(t.TempDir(), "keep.json"))
	assert.NotContains(t, keep, "share")
}

// A name with a quote in it is written escaped in a disclosed bundle, and the
// notice still finds it.
func TestTheNoticeFindsAnItemNameWrittenEscapedInTheCopy(t *testing.T) {
	copyBytes := []byte(`{"report":{"item":"mug engraved for \"Sarah Jones\""}}`)
	events := itemEvents(t, `mug engraved for "Sarah Jones"`)
	assert.True(t, itemInCopy(copyBytes, events))
	assert.False(t, itemInCopy([]byte(`{"report":{}}`), events))
}

// itemEvents are the events of a deal that states the item.
func itemEvents(t *testing.T, item string) []sealedEvent {
	t.Helper()
	open := &dealOpen{Type: "purchase", Terms: dealTerms{Item: item, Currency: "USD"}, Intent: dealIntent{Verbatim: "Buy a mug"}}
	return []sealedEvent{{Event: dealEvent{Kind: "open", Open: open}}}
}
