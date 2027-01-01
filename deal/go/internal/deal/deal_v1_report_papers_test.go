// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

const papersIBAN = "GB29NWBK60161331926819"

func message(t *testing.T, dealID, from, text string) {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"from": from, "text": text, "channel": "email"})
	require.NoError(t, err)
	dealRun(t, "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, string(raw)))
}

func sharedCard(t *testing.T, more ...string) map[string]any {
	t.Helper()
	return dealRun(t, append([]string{"standard-history", "card", "--shared", "--out", filepath.Join(t.TempDir(), "card.json")}, more...)...)
}

// The holder's report shows what was written, kept and given out around the
// deal, each as its own record; nothing for anyone else carries a word of it.
func TestReportShowsThePapers(t *testing.T) {
	dealID := noLayerAgreed(t)
	message(t, dealID, "agent", "Could you hold the lamp until Friday? <b>thanks</b>")
	message(t, dealID, "counterparty", "Held for you. Our account is "+papersIBAN+", ref 4471.")
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"the shade has no cracks","source":"seller's photo","detail":"seen at noon"}`))
	approveCheck(t, dealID, dealCheckOf(t, dealID, shopDetails))
	assert.Len(t, papersOf(t, dealID, "allowed"), 1, "allowed, and no record that it was given")
	dealRun(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t, detailsNoted))
	now := clockAt(t, cli.Clock())
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(7 * 60 * 1e9)
	dealRun(t, "tick")
	card := sharedCard(t, "--deal", dealID, "--to", "Kettle Works")
	assert.Len(t, card["disclosure_record"], 64)

	page := filepath.Join(t.TempDir(), "page.html")
	out := dealRun(t, "report", "--deal", dealID, "--html", page)
	kinds := map[string][]string{}
	var all []string
	for _, p := range out["papers"].([]any) {
		m := p.(map[string]any)
		kinds[m["kind"].(string)] = append(kinds[m["kind"].(string)], m["say"].(string))
		all = append(all, m["say"].(string))
	}
	said := strings.Join(all, "\n")
	require.Len(t, kinds["offer"], 1)
	assert.Contains(t, kinds["offer"][0], "This tool did not send it.")
	require.Len(t, kinds["message"], 2)
	assert.Contains(t, kinds["message"][0], "your agent noted what it wrote, email: “Could you hold the lamp")
	assert.Contains(t, kinds["message"][1], "your agent noted what the seller wrote, email: “Held for you. Our account is ending 6819, ref 4471.”")
	require.Len(t, kinds["email"], 1)
	assert.Contains(t, kinds["email"][0], "an email was kept with this deal, from ")
	require.Len(t, kinds["evidence"], 1)
	assert.Contains(t, kinds["evidence"][0], "from seller s photo: the shade has no cracks. seen at noon")
	require.Len(t, kinds["disclosure"], 1)
	assert.Contains(t, kinds["disclosure"][0], "your agent noted that it gave the seller, web: ")
	assert.NotContains(t, kinds["disclosure"][0], "You had not approved it")
	assert.Empty(t, kinds["allowed"], "said with what was given")
	require.Len(t, kinds["card"], 1)
	assert.Contains(t, kinds["card"][0], "a History card was made for Kettle Works.")
	require.Len(t, kinds["outside"], 1)
	for _, value := range []string{papersIBAN, "Made Up", shopBuyerEmail} {
		assert.NotContains(t, said, value)
	}

	// The holder's own page says the same lines, their markup as text.
	raw := mustRead(t, page)
	var notes []string
	require.NoError(t, json.Unmarshal(pageBootstrapField(t, raw, "approvalNotes"), &notes))
	assert.Subset(t, notes, all)
	assert.NotContains(t, string(raw), "<b>thanks</b>")

	// No other copy has any of it.
	bundle, withheld, shared := filepath.Join(t.TempDir(), "b.json"), filepath.Join(t.TempDir(), "w.json"), filepath.Join(t.TempDir(), "s.json")
	for _, c := range []struct {
		file string
		args []string
	}{
		{bundle, []string{"--bundle", bundle}},
		{withheld, []string{"--bundle", withheld, "--withheld"}},
		{shared, []string{"--share", "audit", "--out", shared, "--to", "a reader"}},
	} {
		got := dealRun(t, append([]string{"report", "--deal", dealID}, c.args...)...)
		if c.file != bundle {
			assert.NotContains(t, got, "papers", "%v", c.args)
		}
		for _, line := range all {
			assert.NotContains(t, string(mustRead(t, c.file)), line, "%v", c.args)
		}
		assert.NotContains(t, string(mustRead(t, c.file)), "hold the lamp", "%v", c.args)
	}

	// `deal disclosures` lists the card, with the digest of its file.
	listed := dealRun(t, "disclosures", "--deal", dealID)
	assert.Contains(t, listedRecords(t, listed), shareKindCard)
}

func listedRecords(t *testing.T, out map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	return string(raw)
}

func TestReportWithNothingNoted(t *testing.T) {
	out := dealRun(t, "report", "--deal", noLayerAgreed(t))
	papers := out["papers"].([]any)
	require.Len(t, papers, 2, "%v", papers)
	assert.Equal(t, "offer", papers[0].(map[string]any)["kind"])
	assert.Equal(t, "Messages and details that went to the seller outside this tool are here only where your agent noted them.", papers[1].(map[string]any)["say"])
}

// Each side's report names its own offers alone, and the other side by its role.
func TestReportPapersOfACounteredDeal(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	first := filepath.Join(t.TempDir(), "first.json")
	offered := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", first)
	seller.act(t)
	dealRun(t, "receive", first)
	second := filepath.Join(t.TempDir(), "second.json")
	countered := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(offerTo(buyer.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)), "--counter-to", offered["offer"].(string), "--out", second)
	buyer.act(t)
	dealRun(t, "receive", second)
	agreement := filepath.Join(t.TempDir(), "a.json")
	agreed := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", agreement)
	mine := papersOf(t, agreed["deal_id"].(string), "offer")
	require.Len(t, mine, 1, "the counter is the seller's")
	assert.Contains(t, mine[0], "your agent wrote an offer for the seller: ")
	assert.NotContains(t, mine[0], "did not send")

	seller.act(t)
	dealRun(t, "receive", agreement)
	sold := dealRun(t, "agree", countered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "s.json"))
	theirs := papersOf(t, sold["deal_id"].(string), "offer")
	require.Len(t, theirs, 1, "the first offer is the buyer's")
	assert.Contains(t, theirs[0], "your agent wrote an offer for the buyer: ")
	assert.Contains(t, papersOf(t, sold["deal_id"].(string), "outside")[0], "went to the buyer")
}

// A card goes on a deal's record only with both, for a deal held here, and
// never with an account number for a name.
func TestStandardHistoryCardForADeal(t *testing.T) {
	dealID := noLayerAgreed(t)
	now := clockAt(t, cli.Clock())
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(7 * 60 * 1e9)
	dealRun(t, "tick")
	out := filepath.Join(t.TempDir(), "card.json")
	base := []string{"standard-history", "card", "--out", out}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"no recipient": {[]string{"--shared", "--deal", dealID}, "--deal and --to go together"},
		"no deal":      {[]string{"--shared", "--to", "Kettle Works"}, "--deal and --to go together"},
		"not shared":   {[]string{"--deal", dealID, "--to", "Kettle Works"}, "--deal and --to go together"},
		"other deal":   {[]string{"--shared", "--deal", "deal-none", "--to", "Kettle Works"}, "deal-none"},
	} {
		assert.Contains(t, v1Err(t, append(append([]string{}, base...), c.args...)...), c.want, name)
		assert.NoFileExists(t, out, name)
	}
	assert.Empty(t, papersOf(t, dealID, "card"))

	got := sharedCard(t)
	assert.Contains(t, got["record"], "on no deal's record")
	assert.Empty(t, papersOf(t, dealID, "card"))

	// The record comes before the file: its failure leaves no file.
	v1SyncDirFails(t)
	err := v1Err(t, append(base, "--shared", "--deal", dealID, "--to", "Kettle Works")...)
	assert.Contains(t, err, "on record and written to")
	assert.FileExists(t, out)
	assert.Len(t, papersOf(t, dealID, "card"), 1)
}

func v1SyncDirFails(t *testing.T) {
	t.Helper()
	v1SyncDir = func(string) error { return errors.New("sync failed") } //nolint:antislop // the seam of the file's last step, as TestV1Report's own tests set it
	t.Cleanup(func() { v1SyncDir = syncDir })                           //nolint:antislop // as above
}

func TestShortenAccounts(t *testing.T) {
	short := func(s string) string { return shortenAccounts(s, wholeIBAN) }
	for in, want := range map[string]string{
		"":                                  "",
		"pay " + papersIBAN:                 "pay ending 6819",
		"(GB29 NWBK 6016 1331 9268 19), ok": "(ending 6819), ok",
		papersIBAN + " or " + papersIBAN:    "ending 6819 or ending 6819",
		"call  +1 555 010 7788\nby noon":    "call  +1 555 010 7788\nby noon",
		"order 4471":                        "order 4471",
	} {
		assert.Equal(t, want, short(in), in)
	}
}

// A note a library caller sealed has no local form: it is named, not read.
func TestReportNamesANoteItCannotRead(t *testing.T) {
	dealID := noLayerAgreed(t)
	withSession(t, func(s *dealSession) {
		st, err := s.v1Store(t.Context())
		require.NoError(t, err)
		_, err = st.SealJournal(t.Context(), dealID, dealapi.JournalStep{Kind: "evidence", Build: func(dealapi.StepFacts) (dealapi.StepParts, error) {
			return dealapi.StepParts{Record: &dealapi.JournalRecord{RecordType: xdealv1.TypeEvidence,
				Block: map[string]any{"producer": currentProducer(), "commit_alg": dealprofile.CommitAlg},
				Body:  map[string]any{"source": "elsewhere", "detail_commitment": strings.Repeat("a", 64), "verified": false}}}, nil
		}})
		require.NoError(t, err)
	})
	lines := papersOf(t, dealID, "unread")
	require.Len(t, lines, 1)
	assert.Regexp(t, `^\d{4}-\d\d-\d\d \d\d:\d\d UTC: a note of this deal that can't be read here \(evidence\)\.$`, lines[0])
}

// The seller's own report names the other side the buyer.
func TestSellersReportShowsItsOwnNotes(t *testing.T) {
	h := bothAgreed(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"sell the lamp"}`), "--opening", writeJSON(t, v1Opening))
	message(t, h.dealID, "counterparty", "Can it come on Monday?")
	message(t, h.dealID, "user", "Tell them yes.")
	lines := papersOf(t, h.dealID, "message")
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], "your agent noted what the buyer wrote")
	assert.Contains(t, lines[1], "your agent noted what you wrote")
	assert.Empty(t, papersOf(t, h.dealID, "offer"), "the offer is the buyer's")
}
