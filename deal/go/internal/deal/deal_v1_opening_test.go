// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// namedStarted is a started x-deal-v1 deal whose buyer (the offerer) named
// the seller in its opening before agreeing, so its agreement cites the
// intent that holds the commitments (evidencebook#1031), with a statement
// the next tick covers, so a report can be made.
func namedStarted(t *testing.T) *handshakeV1 {
	t.Helper()
	h := newHandshakeV1With(t, oneForum)
	h.buyer.act(t)
	require.Equal(t, "kept, and counted", dealRun(t, "receive", h.sellerAgree)["record"])
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, v1Opening))
	h.buyerAgr = filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", h.buyerAgr)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	return h
}

// openingOf is the book.opening of a written bundle, nil when it has none.
func openingOf(t *testing.T, file string) map[string]any {
	t.Helper()
	exts := v1BundleOf(t, file)["extensions"].(map[string]any)
	book := exts["x-deal-v1"].(map[string]any)["book"].(map[string]any)
	op, _ := book["opening"].(map[string]any)
	return op
}

// The holder's stand-alone keep copy carries the buyer's opening intent and
// the openings of the seller's name and domain, and the bundle still verifies
// (evidencebook#1174; Steven's u561 item 3, ops u565). The page embeds that bundle, which the receipt
// module reads.
func TestAV1KeepCopyCarriesTheOpening(t *testing.T) {
	h := namedStarted(t)
	file := filepath.Join(t.TempDir(), "keep.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	op := openingOf(t, file)
	require.NotNil(t, op, "the keep copy carries book.opening")
	seller := op["seller"].(map[string]any)
	assert.Equal(t, "Kettle Shop", seller["name"].(map[string]any)["text"])
	assert.Equal(t, "kettle.example", seller["domain"].(map[string]any)["text"])
	intent := op["intent"].(map[string]any)
	assert.Equal(t, "intent", intent["x-deal-v1"].(map[string]any)["record_type"])
	res, err := verifyBundleOutput(t, file)
	require.NoError(t, err, "%v", res)

	page := filepath.Join(t.TempDir(), "keep.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", page)
	html, err := os.ReadFile(page)
	require.NoError(t, err)
	// The page carries the bundle, whose book.opening the receipt module
	// reads and checks itself: there is no second hand-off.
	assert.True(t, strings.Contains(string(html), `"opening":{`), "the page's bundle carries the opening")
	assert.True(t, strings.Contains(string(html), `"text":"Kettle Shop"`), "with the name's text")
	assert.False(t, strings.Contains(string(html), "sellerOpening"), "and no separate option")
}

// No other copy carries the opening: a copy for the counterparty, for an
// audit and for an adjudicator holds neither the intent (the buyer's own
// limits, u499) nor the seller's name openings, and a deal whose agreement
// cites no named seller carries none on its keep copy.
func TestAV1NoOtherCopyCarriesTheOpening(t *testing.T) {
	h := namedStarted(t)
	for _, share := range []struct{ audience, to string }{
		{dealprofile.AudienceCounterparty, "Kettle Shop"},
		{dealprofile.AudienceAudit, "Outside Auditor"},
		{dealprofile.AudienceAdjudicator, "Lamp Court"},
	} {
		file := filepath.Join(t.TempDir(), share.audience+".json")
		dealRun(t, "report", "--deal", h.dealID, "--share", share.audience, "--to", share.to, "--bundle", file)
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"opening"`, share.audience)
		assert.NotContains(t, string(raw), "max_total_minor", "%s: the buyer's own limit", share.audience)
		assert.NotContains(t, strings.ToLower(string(raw)), "kettle shop", "%s: the seller's name", share.audience)
		assert.Nil(t, openingOf(t, file), share.audience)
	}

	// A keep copy of a deal whose buyer named no seller carries no member (a
	// seller's own copy never does: v1Opening returns nothing for a seller's
	// agreement).
	for name, d := range map[string]*handshakeV1{"a buyer that named no seller": agreedBoth(t, oneForum)} {
		d.buyer.act(t)
		file := filepath.Join(t.TempDir(), "keep.json")
		dealRun(t, "statement", "--deal", d.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
		clockAt(t, cli.Clock().Add(72*time.Hour))
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		dealRun(t, "report", "--deal", d.dealID, "--bundle", file)
		assert.Nil(t, openingOf(t, file), name)
	}
}

// The opening is the one the agreement cites, matched by digest, not the
// latest intent: a later intent step (which names no seller) leaves the keep
// copy's opening as it was, and the bundle still verifies.
func TestAV1OpeningIsTheCitedIntentsNotTheLatest(t *testing.T) {
	h := namedStarted(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 40 dollars","max_total_minor":4000}`))
	file := filepath.Join(t.TempDir(), "keep.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	op := openingOf(t, file)
	require.NotNil(t, op)
	assert.Equal(t, "Kettle Shop", op["seller"].(map[string]any)["name"].(map[string]any)["text"])
	body := op["intent"].(map[string]any)["body"].(map[string]any)
	assert.Equal(t, "5000", fmt.Sprint(body["max_total_minor"]), "the cited intent's own limit, not the later one's")
	res, err := verifyBundleOutput(t, file)
	require.NoError(t, err, "%v", res)
}
