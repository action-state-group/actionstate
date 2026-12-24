// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// copyPage runs `deal report` with --copy and returns its output.
func copyPage(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return invoke(t, "", append([]string{"--profile", "deal", "deal", "report"}, args...)...)
}

// copyNote is the one note the page carries about the copy it shows.
func copyNote(t *testing.T, page []byte) string {
	t.Helper()
	var notes []string
	require.NoError(t, json.Unmarshal(pageBootstrapField(t, page, "approval_notes"), &notes))
	require.Len(t, notes, 1)
	return notes[0]
}

// readersCopy writes the buyer's copy of its report for audience.
func readersCopy(t *testing.T, h *handshakeV1, audience string) string {
	t.Helper()
	h.buyer.act(t)
	path := filepath.Join(t.TempDir(), audience+".json")
	dealRun(t, "report", "--deal", h.dealID, "--share", audience, "--to", "the reader", "--bundle", path)
	return path
}

func copyDeal(t *testing.T) *handshakeV1 {
	t.Helper()
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	return h
}

// A reader who is no party, with no deal of their own, gets the receipt page of
// a copy made for them, and nothing of the party's own choices on it
// (evidencebook#2208).
func TestAReaderGetsTheReceiptPageOfACopyMadeForThem(t *testing.T) {
	h := copyDeal(t)
	for _, audience := range []string{"counterparty", "audit"} {
		path := readersCopy(t, h, audience)
		newV1Side(t) // the reader: a store with no deal
		page := filepath.Join(t.TempDir(), audience+".html")
		out, err := copyPage(t, "--copy", path, "--html", page)
		require.NoError(t, err, out)
		var res map[string]any
		require.NoError(t, json.Unmarshal([]byte(out), &res), out)
		assert.Equal(t, h.dealID, res["deal_id"])
		assert.Equal(t, audience, res["audience"])
		raw := mustRead(t, page)
		assert.Contains(t, string(raw), "capsuleviewer.receipt.deal/v1")
		report := pageVerifyReport(t, raw)
		assert.Equal(t, "VALID", report["verdict"])
		assert.Equal(t, "pass", v1EntryOf(t, report)["status"])
		assert.Equal(t, map[string]string{
			"counterparty": "This is the buyer's copy, made for the seller.",
			"audit":        "This is the buyer's copy, made for an outside reader.",
		}[audience], copyNote(t, raw))
		for _, private := range []string{`"you_chose"`, `"you_said_no"`, `"held_orders"`, `"countersigned_copy"`} {
			assert.NotContains(t, string(pageBootstrapData(t, raw)), private)
		}
		_, err = copyPage(t, "--copy", path, "--html", page)
		assert.ErrorContains(t, err, "exists")
	}
}

// The help names the file --copy reads, not a whole command.
func TestTheCopyFlagNamesItsFile(t *testing.T) {
	assert.Contains(t, dealReportCommand().Flags().FlagUsages(), "--copy BUNDLE")
}

// A copy that is changed, is a party's own, or is not a report copy is refused
// and nothing is written.
func TestACopyThatDoesNotVerifyIsRefused(t *testing.T) {
	h := copyDeal(t)
	shared := readersCopy(t, h, "counterparty")
	own := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)

	raw := mustRead(t, shared)
	changed := filepath.Join(t.TempDir(), "changed.json")
	require.NoError(t, os.WriteFile(changed, bytes.Replace(raw, []byte("counterparty"), []byte("adjudicator"), 1), 0o600))
	edited := filepath.Join(t.TempDir(), "edited.json")
	at := strings.Index(string(raw), h.dealID)
	require.Positive(t, at)
	broken := append([]byte{}, raw...)
	broken[at+len(h.dealID)-1] ^= 1
	require.NoError(t, os.WriteFile(edited, broken, 0o600))
	private := filepath.Join(t.TempDir(), "private.json")
	require.NoError(t, os.WriteFile(private, bytes.Replace(raw, []byte(`"extensions":{`), []byte(`"extensions":{"`+v1HeldOrdersExtension+`":{"held_orders":[]},`), 1), 0o600))
	answers := filepath.Join(t.TempDir(), "answers.json")
	require.NoError(t, os.WriteFile(answers, bytes.Replace(raw, []byte(`"extensions":{`), []byte(`"extensions":{"`+v1CodeChecksExtension+`":{"rules":[]},`), 1), 0o600))
	other := filepath.Join(t.TempDir(), "other.json")
	require.NoError(t, os.WriteFile(other, []byte(`{"bundle":{}}`), 0o600))

	for name, c := range map[string]struct{ path, want string }{
		"audience changed": {changed, "nothing is written"},
		"one byte changed": {edited, "nothing is written"},
		"own copy":         {own, "party's own copy"},
		"private member":   {private, "private held orders"},
		"private answers":  {answers, "private rule answers"},
		"not a report":     {other, "not a copy of a deal report"},
		"no such file":     {filepath.Join(t.TempDir(), "none.json"), "cannot read"},
	} {
		page := filepath.Join(t.TempDir(), "page.html")
		out, err := copyPage(t, "--copy", c.path, "--html", page)
		assert.ErrorContains(t, err, c.want, "%s: %s", name, out)
		_, statErr := os.Stat(page)
		assert.ErrorIs(t, statErr, os.ErrNotExist, name)
	}
}

func TestCopyTakesOnlyThePageItWrites(t *testing.T) {
	page := filepath.Join(t.TempDir(), "page.html")
	for _, extra := range [][]string{{"--deal", "deal-0000000000000000"}, {"--share", "audit"}, {"--to", "x"}, {"--bundle", "b.json"}, {"--out", "o.json"}, {"--withheld"}} {
		_, err := copyPage(t, append([]string{"--copy", "c.json", "--html", page}, extra...)...)
		assert.ErrorContains(t, err, "not "+extra[0], "%v", extra)
	}
	_, err := copyPage(t, "--copy", "c.json")
	assert.ErrorContains(t, err, "both are needed")
}

// The adjudicator's own reading of a ruled case: a party's adjudicator copy,
// made after the ruling reached it, draws as a page with the ruling and the
// parties' records on it. That copy lists no rows, by design.
func TestAnAdjudicatorCopyOfARuledDealDrawsTheRuling(t *testing.T) {
	usePluginVerify(t)
	public, wkey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	adj := newAdjudicatorSide(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, cli.SaveProfile(p, true))
	h := agreedBoth(t, func(k string) string {
		o := strings.Replace(disputeOffer(k, "auto:twin"), `"key_id": "adjudicator-key"`, `"key_id": "`+adj.party.signer+`"`, 1)
		return strings.Replace(o, `"witnesses": []`, `"witnesses": [{"key_id": "`+hex.EncodeToString(public)+`"}]`, 1)
	})
	h.buyer.act(t)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)

	adj.act(t)
	ruling := filepath.Join(t.TempDir(), "ruling.json")
	args := []string{"ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--out", ruling}
	dealRun(t, args...)
	witnessLastStamp(t, endpoint, wkey, cli.Clock().Add(time.Minute).UTC().Truncate(time.Second))
	dealRun(t, args...)
	h.buyer.act(t)
	dealRun(t, "receive", ruling)
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	path := readersCopy(t, h, "adjudicator")

	adj.act(t)
	page := filepath.Join(t.TempDir(), "case.html")
	out, err := copyPage(t, "--copy", path, "--html", page)
	require.NoError(t, err, out)
	raw := mustRead(t, page)
	assert.Equal(t, "VALID", pageVerifyReport(t, raw)["verdict"])
	assert.Equal(t, "This is the buyer's copy, made for an adjudicator.", copyNote(t, raw))
	drawn, ok := pageBundleText(string(raw))
	require.True(t, ok, "the page carries its bundle")
	assert.Contains(t, drawn, `"record_type":"ruling"`, "the page holds the ruling it draws")
	if keep := os.Getenv("CAPSULECTL_KEEP_CASE_PAGE"); keep != "" {
		require.NoError(t, os.WriteFile(keep, raw, 0o600))
	}
}
