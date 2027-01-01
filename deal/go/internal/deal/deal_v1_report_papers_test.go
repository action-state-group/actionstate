// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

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
	require.Len(t, papersOf(t, dealID, "allowed"), 1)
	assert.Contains(t, papersOf(t, dealID, "allowed")[0], "No record says it was given.")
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
	assert.NotContains(t, kinds["disclosure"][0], "No yes of yours")
	require.Len(t, kinds["allowed"], 1, "what was allowed stands beside what was given")
	assert.Contains(t, kinds["allowed"][0], "you allowed your agent to give the seller: ")
	assert.NotContains(t, kinds["allowed"][0], "No record says it was given.")
	require.Len(t, kinds["card"], 1)
	assert.Contains(t, kinds["card"][0], "a History card was made to show Kettle Works. Whether it was shown isn't on record here.")
	require.Len(t, kinds["outside"], 1)
	for _, value := range []string{papersIBAN, "Made Up", shopBuyerEmail} {
		assert.NotContains(t, said, value)
	}

	// The holder's own page says three of them, what was given first, and how many more there are.
	raw := mustRead(t, page)
	var notes []string
	require.NoError(t, json.Unmarshal(pageBootstrapField(t, raw, "approvalNotes"), &notes))
	assert.Contains(t, notes, kinds["disclosure"][0])
	assert.Contains(t, kinds["email"][0], "could not be confirmed")
	assert.Contains(t, notes, kinds["email"][0], "a line that warns is never left out for one that doesn't")
	assert.Contains(t, notes, kinds["card"][0])
	assert.Contains(t, notes, fmt.Sprintf("%d more lines are in your agent's report on this deal.", len(all)-pagePapers))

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
		for _, text := range everyText(t, mustRead(t, c.file), 3) {
			for _, word := range []string{"papers", "gave", "hold the lamp", "Held for you", "no cracks", "Kettle Works"} {
				assert.NotContains(t, text, word, "%v", c.args)
			}
		}
	}

	// `deal disclosures` lists the card, with the digest of its file.
	listed := dealRun(t, "disclosures", "--deal", dealID)
	assert.Contains(t, listedRecords(t, listed), shareKindCard)

	// A filed paper is one row that says what came of it, in words: no digest
	// and no member's name.
	dir := t.TempDir()
	invoice, scan := filepath.Join(dir, "invoice.txt"), filepath.Join(dir, "scan.pdf")
	require.NoError(t, os.WriteFile(invoice, []byte("Total due: $999.00\n"), 0o600))
	require.NoError(t, os.WriteFile(scan, []byte("%PDF-1.7 x"), 0o600))
	for _, file := range []string{invoice, scan} {
		dealRun(t, "check", "--paper", file, "--about-to", "pay", "--deal", dealID)
	}
	again := dealRun(t, "report", "--deal", dealID)
	var filed []string
	for _, p := range again["papers"].([]any) {
		m := p.(map[string]any)
		if say := m["say"].(string); m["kind"] == "paper" {
			filed = append(filed, say)
		} else if m["kind"] == "evidence" {
			assert.Contains(t, say, "the shade has no cracks")
		}
	}
	require.Len(t, filed, 2, "%v", filed)
	assert.Contains(t, filed[0], "a paper filed as from the seller is kept with this deal (invoice.txt): it states $999.00 where you agreed ")
	assert.Contains(t, filed[1], "(scan.pdf): not compared: this tool can't read a PDF, so nothing written in it was checked.")
	for _, say := range filed {
		assert.NotContains(t, say, "sha256")
		assert.NotContains(t, say, "arrived_not_read")
	}

	// A copy for the shop, the bank or an auditor carries neither a filed
	// paper's name nor what came of it.
	for _, audience := range []string{"counterparty", "audit"} {
		file := filepath.Join(dir, audience+".json")
		got := dealRun(t, "report", "--deal", dealID, "--share", audience, "--out", file, "--to", "a reader")
		assert.NotContains(t, got, "papers", audience)
		for _, text := range everyText(t, mustRead(t, file), 3) {
			for _, word := range []string{"invoice.txt", "scan.pdf", "where you agreed", "can't read a PDF", "is kept with this deal", "999.00"} {
				assert.NotContains(t, text, word, audience)
			}
		}
	}
}

func listedRecords(t *testing.T, out map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	return string(raw)
}

// everyText is each key and string of a JSON file, and of the JSON its strings
// hold in base64.
func everyText(t *testing.T, raw []byte, depth int) (texts []string) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			return texts
		}
		s, ok := tok.(string)
		if !ok {
			continue
		}
		texts = append(texts, s)
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawURLEncoding} {
			if inner, err := enc.DecodeString(s); err == nil && depth > 0 && bytes.HasPrefix(inner, []byte("{")) {
				texts = append(texts, everyText(t, inner, depth-1)...)
			}
		}
	}
}

// A signature says which domain's key it holds under, and names the address's
// own where that is another.
func TestReportSaysWhoseKeyAnEmailHoldsUnder(t *testing.T) {
	w := cli.BuiltinWording()
	say := func(from, signer, source string) string {
		e := &merchantEmail{KeySource: source, DKIM: merchantEmailVerdict{FromDomain: from}}
		if signer != "" {
			e.DKIM.Signatures = []dealSignature{{Domain: signer, Result: "pass"}}
		}
		return emailPaper(w, cli.V{"at": "now"}, e, func(s string) string { return s })
	}
	assert.Contains(t, say("kettle.example", "mail.kettle.example", ""), "under the key mail.kettle.example publishes.")
	assert.Contains(t, say("kettle.example", "sender.example", ""), "under the key sender.example publishes; the address is at kettle.example.")
	assert.Contains(t, say("kettle.example", "kettle.example", "supplied"), "a key your agent gave for kettle.example; the key was not looked up.")
	assert.Contains(t, say("kettle.example", "sender.example", "supplied"), "not looked up, and the address is at kettle.example.")
	assert.Contains(t, say("kettle.example", "", ""), "Who sent it could not be confirmed.")
}

// The page shows the lines that matter most, in the report's order, and says
// how many it leaves out; with three or fewer it leaves out none.
func TestThePageShowsThreeOfTheLines(t *testing.T) {
	var papers []v1Paper
	for _, kind := range []string{"offer", "message", "disclosure", "email", "message", "email", "shop_answers", "outside"} {
		papers = append(papers, v1Paper{Kind: kind, Say: fmt.Sprintf("%s %d", kind, len(papers))})
	}
	w := cli.BuiltinWording()
	assert.Equal(t, []string{"disclosure 2", "email 3", "email 5", "5 more lines are in your agent's report on this deal."}, paperLines(w, papers))
	papers[0].warns, papers[3].warns = true, true
	assert.Equal(t, []string{"offer 0", "disclosure 2", "email 3", "5 more lines are in your agent's report on this deal."}, paperLines(w, papers), "a line that warns before any other")
	papers[0].warns, papers[3].warns = false, false
	assert.Equal(t, []string{"message 4", "shop_answers 6", "outside 7"}, paperLines(w, []v1Paper{papers[4], papers[6], papers[7]}))
	assert.Equal(t, []string{"offer 0", "message 1", "message 4", "1 more line is in your agent's report on this deal."}, paperLines(w, []v1Paper{papers[0], papers[1], papers[4], papers[7]}))
	assert.Empty(t, paperLines(w, nil))
}

// Markup in a note is text on the page.
func TestMarkupInANoteIsTextOnThePage(t *testing.T) {
	dealID := noLayerAgreed(t)
	message(t, dealID, "counterparty", "Held for you. <b>thanks</b>")
	page := filepath.Join(t.TempDir(), "page.html")
	dealRun(t, "report", "--deal", dealID, "--html", page)
	raw := mustRead(t, page)
	assert.Contains(t, string(pageBootstrapField(t, raw, "approvalNotes")), "thanks")
	assert.NotContains(t, string(raw), "<b>thanks</b>")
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

	// The deal's account number for a name.
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp","asked":{"conditions":{"bank_account":"`+papersIBAN+`"}}}`))
	assert.Contains(t, v1Err(t, append(append([]string{}, base...), "--shared", "--deal", dealID, "--to", "Kettle "+papersIBAN)...), "bank account number")
	assert.NoFileExists(t, out)

	// A file already there is never replaced, and nothing goes on record.
	require.NoError(t, os.WriteFile(out, []byte("theirs"), 0o600))
	assert.Contains(t, v1Err(t, append(append([]string{}, base...), "--shared", "--deal", dealID, "--to", "Kettle Works")...), "exists")
	assert.Equal(t, "theirs", string(mustRead(t, out)))
	require.NoError(t, os.Remove(out))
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
	// Whatever the reader of a number leaves out of it may stand between its parts.
	for r := rune(1); r <= unicode.MaxRune; r++ {
		if referenceForm(string(r)) == "" {
			assert.Equal(t, "ending 6819", short(strings.Join([]string{"GB29", "NWBK", "6016", "1331", "9268", "19"}, string(r))), "%U", r)
		}
	}
	for in, want := range map[string]string{
		"":                                  "",
		"pay " + papersIBAN:                 "pay ending 6819",
		"(GB29 NWBK 6016 1331 9268 19), ok": "(ending 6819), ok",
		papersIBAN + " or " + papersIBAN:    "ending 6819 or ending 6819",
		"call  +1 555 010 7788\nby noon":    "call  +1 555 010 7788\nby noon",
		"IBAN:" + papersIBAN + ".":          "IBAN:ending 6819.",
		"to=" + papersIBAN + ",ref=4471":    "to=ending 6819,ref=4471",
		strings.Repeat("7", 200000):         strings.Repeat("7", 200000),
		"GB29\u00a0NWBK\u00a06016\u00a01331\u00a09268\u00a019": "ending 6819",
		"GB29–NWBK–6016–1331–9268–19":                          "ending 6819",
		"order 4471":                                           "order 4471",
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
	assert.Regexp(t, `^\d{4}-\d\d-\d\d \d\d:\d\d UTC: a record kept with this deal, of a kind this report can't show: evidence\.$`, lines[0])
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

// The one row of a paper keeps the record that says most is amiss.
func TestAQuieterLaterRecordDoesNotReplaceTheRow(t *testing.T) {
	record := func(answer string) sealedEvent {
		p := &dealPaper{Digest: "sha256:aa", Answer: answer}
		committed, err := json.Marshal(p)
		require.NoError(t, err)
		of := sha256.Sum256(committed)
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: "paper sha256:aa", Detail: answer + " sha256:" + hex.EncodeToString(of[:]), Paper: p}}}
	}
	for _, c := range []struct {
		answers []string
		amiss   int
	}{
		{[]string{paperDiffers, paperNothing}, 2},
		{[]string{paperNotCompared, paperNothing}, 1},
		{[]string{paperNothing, paperDiffers}, 2},
	} {
		var events []sealedEvent
		for _, a := range c.answers {
			events = append(events, record(a))
		}
		filed, order := filedPapers(events)
		require.Len(t, order, 1)
		assert.Equal(t, c.amiss, paperAmiss(filed[order[0]].record), "%v", c.answers)
	}
}

// The copy for an adjudicator carries nothing of a filed paper either.
func TestAnAdjudicatorsCopyCarriesNoFiledPaper(t *testing.T) {
	dealID := noLayerAgreedWith(t, func(o string) string {
		named := strings.Replace(o, `"adjudicator": null`, `"adjudicator": {"key_id": "adjudicator-key", "rules_digest": "`+strings.Repeat("b", 64)+`", "rules_url": "https://rules.test/r"}`, 1)
		named = strings.Replace(named, `"forums": []`, `"forums": ["auto:twin"]`, 1)
		require.NotEqual(t, o, named)
		return named
	})
	dir := t.TempDir()
	invoice := filepath.Join(dir, "invoice.txt")
	require.NoError(t, os.WriteFile(invoice, []byte("Total due: $999.00\n"), 0o600))
	dealRun(t, "check", "--paper", invoice, "--about-to", "pay", "--deal", dealID)
	file := filepath.Join(dir, "adjudicator.json")
	got := dealRun(t, "report", "--deal", dealID, "--share", "adjudicator", "--out", file, "--to", "a reader")
	assert.NotContains(t, got, "papers")
	for _, text := range everyText(t, mustRead(t, file), 3) {
		for _, word := range []string{"invoice.txt", "where you agreed", "is kept with this deal", "999.00"} {
			assert.NotContains(t, text, word)
		}
	}
}

// Each outcome of a filed paper says only what was compared.
func TestAFiledPapersOutcomeSaysOnlyWhatWasCompared(t *testing.T) {
	w := cli.BuiltinWording()
	for want, p := range map[string]dealPaper{
		"it names another account than the agreed one":                                                               {Answer: paperDiffers, Found: []string{"it names another account than the agreed one"}},
		"the account it names is not the one in your earlier deal with this seller; part of it couldn't be compared": {Answer: paperDiffers, Found: []string{"the account it names is not the one in your earlier deal with this seller"}, Left: true},
		"not compared: this tool can't read a PDF, so nothing written in it was checked":                             {Answer: paperDiffers, Found: []string{"x"}, PDF: "file"},
		"it couldn't be compared with what you agreed":                                                               {Answer: paperNotCompared},
		"its amount is the same as you agreed; nothing else in it was compared":                                      {Answer: paperNothing, Same: []string{"amount"}},
		"its account and amount are the same as you agreed; nothing else in it was compared":                         {Answer: paperNothing, Same: []string{"account", "amount"}},
		"not all of it could be read, so something in it may not have been compared":                                 {Answer: paperNotChecked},
	} {
		assert.Equal(t, want, paperOutcome(w, p))
	}
	assert.Equal(t, "papers.filed", filedKey(dealPaper{}))
	assert.Equal(t, "papers.filed.from", filedKey(dealPaper{Sender: "a@shop.example"}))
}

// A row claims of a difference only what the check that found it compared.
func TestADifferenceIsSaidAsItWasFound(t *testing.T) {
	for want, c := range map[string]struct {
		field, why string
		values     paperField
	}{
		"it states $1,100.00 where you agreed $1,000.00":                              {"amount", "the paper itself states another total", paperField{Mail: "$1100.00", Record: "$1000.00"}},
		"your agent read $880.00 in it where you agreed $800.00":                      {"amount", "what you read differs", paperField{Read: "$880.00", Record: "$800.00"}},
		"what your agent read in it differs from what you agreed on the amount":       {"amount", "what you read differs", paperField{Read: "$6.00"}},
		"your agent read bank account ending 8888 in it where you agreed ending 2222": {"bank_account", "what you read differs", paperField{Read: "ending 8888", Record: "ending 2222"}},
		"your agent read delivery date 2027-01-15 in it where you agreed 2027-01-10":  {"delivery_date", "what you read differs", paperField{Read: "2027-01-15", Record: "2027-01-10"}},
		"your agent read order number 10482 in it where you agreed 10481":             {"order_number", "what you read differs", paperField{Read: "10482", Record: "10481"}},
		"a reply would go to b.example, another domain than the sender's":             {"sender", "a reply would go to b.example, another domain than the sender's", paperField{Mail: "b.example"}},
	} {
		assert.Equal(t, want, foundDifference(c.field, c.why, c.values))
	}
}

// A unit price and a total that both differ are both said, and an account that
// is not the earlier deal's is said with that deal's date, in the person's own
// report only.
func TestAPaperRowSaysEveryDifferenceItFound(t *testing.T) {
	first := noLayerAgreedWith(t, func(o string) string {
		named := strings.Replace(o, `"terms": {`, `"terms": {"conditions": {"bank_account": "11112222"},`, 1)
		require.NotEqual(t, o, named)
		return named
	})
	// A second deal with the same seller, agreed with no account.
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "second.json"))
	second := offered["deal_id"].(string)
	intent := dealRun(t, "note", "--deal", second, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	dealRun(t, "note", "--deal", second, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
	dir := t.TempDir()
	invoice := filepath.Join(dir, "invoice.txt")
	require.NoError(t, os.WriteFile(invoice, []byte("Pay to account 99998888\n"), 0o600))
	dealRun(t, "check", "--paper", invoice, "--about-to", "pay", "--deal", second)
	rows := func(dealID string) (said []string) {
		for _, p := range dealRun(t, "report", "--deal", dealID)["papers"].([]any) {
			if m := p.(map[string]any); m["kind"] == "paper" {
				said = append(said, m["say"].(string))
			}
		}
		return said
	}
	got := rows(second)
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "the account it names is not the one in your earlier deal with this seller (")
	made := 0
	for _, audience := range []string{"counterparty", "audit"} {
		file := filepath.Join(dir, audience+".json")
		out, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", second, "--share", audience, "--out", file, "--to", "a reader")
		if err != nil {
			continue // no copy of this deal can be made for them at all
		}
		made++
		assert.NotContains(t, out, "earlier deal")
		for _, text := range everyText(t, mustRead(t, file), 3) {
			for _, word := range []string{"earlier deal", "invoice.txt", "99998888", "11112222", "ending 8888", "ending 2222"} {
				assert.NotContains(t, text, word, audience)
			}
		}
	}
	require.Positive(t, made, "at least one copy was made and read")

	assert.Empty(t, rows(first), "the earlier deal holds no paper")
}
