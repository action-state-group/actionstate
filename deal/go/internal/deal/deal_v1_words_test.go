// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wordsIntent is a limit the offer's $60 is within: `deal agree` refuses above
// the noted limit (actionstate#3499).
const wordsIntent = `{"verbatim":"buy the lamp, at most 60 dollars","max_total_minor":6000}`

// wordsOf is the book.words of a written bundle, nil when it has none.
func wordsOf(t *testing.T, file string) map[string]any {
	t.Helper()
	exts := v1BundleOf(t, file)["extensions"].(map[string]any)
	book := exts["x-deal-v1"].(map[string]any)["book"].(map[string]any)
	words, _ := book["words"].(map[string]any)
	return words
}

// The holder's keep copy carries the holder's own words (actionstate#3405),
// and nothing of the other deals in the same journal: no id and no words of
// one opened between this deal's records.
func TestAV1KeepCopyCarriesTheWords(t *testing.T) {
	h := newHandshakeV1With(t, oneForum)
	h.buyer.act(t)
	require.Equal(t, "kept, and counted", dealRun(t, "receive", h.sellerAgree)["record"])
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, wordsIntent), "--opening", writeJSON(t, v1Opening))
	other := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(v1OfferInput, `"role": "buyer",`, `"role": "buyer",`, 1)), "--out", filepath.Join(t.TempDir(), "other.json"))
	// Another deal's words sit in the same journal, between this deal's records.
	dealRun(t, "note", "--deal", other["deal_id"].(string), "--kind", "intent", "--input",
		writeJSON(t, `{"verbatim":"the other deal's own words","max_total_minor":100}`), "--opening", writeJSON(t, v1Opening))
	h.buyerAgr = filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", h.buyerAgr)
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", filepath.Join(t.TempDir(), "s.json"))
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	// A yes to raising the limits, on a later intent, and a no to a check.
	raised := note(t, h.dealID, "intent", `{"verbatim":"up to 70 dollars is fine","max_total_minor":7000}`)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", raised["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes, up to 70")
	held := heldOf(t, h.dealID, dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":9000,"currency":"USD"}}`)))
	held.answer(t, "hold", "no, not at that price")

	file := filepath.Join(t.TempDir(), "keep.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	words := wordsOf(t, file)
	require.NotNil(t, words)
	raw, err := json.Marshal(words)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "verbatim_commitment")
	assert.Contains(t, string(raw), "no, not at that price", "a refusal is carried")
	// The later intent is not the one the agreement cites, so neither it nor
	// the yes to its limits is carried.
	assert.NotContains(t, string(raw), "yes, up to 70")
	assert.NotContains(t, string(raw), "up to 70 dollars is fine")
	writeWordsVector(t, file)
	otherID, _ := other["deal_id"].(string)
	require.NotEmpty(t, otherID)
	assert.NotContains(t, string(raw), otherID)
	assert.NotContains(t, string(raw), "the other deal's own words")
	res, err := verifyBundleOutput(t, file)
	require.NoError(t, err, "%v", res)

	for _, share := range []struct{ audience, to string }{
		{dealprofile.AudienceCounterparty, "Kettle Shop"},
		{dealprofile.AudienceAudit, "Outside Auditor"},
		{dealprofile.AudienceAdjudicator, "Lamp Court"},
	} {
		file := filepath.Join(t.TempDir(), share.audience+".json")
		dealRun(t, "report", "--deal", h.dealID, "--share", share.audience, "--to", share.to, "--bundle", file)
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.NotContains(t, string(data), `"words"`, share.audience)
	}
}

// writeWordsVector rewrites the base of testdata/deal-v1/own-words, which the
// three readers' checks are tried on, when EB_WRITE_WORDS_VECTORS is 1. Beside
// the words the copy carries are the same journal checkpointed by the holder's
// record key and by an unrelated key, which every reader refuses.
func writeWordsVector(t *testing.T, file string) {
	t.Helper()
	if os.Getenv("EB_WRITE_WORDS_VECTORS") != "1" {
		return
	}
	exts := v1BundleOf(t, file)["extensions"].(map[string]any)
	book := exts["x-deal-v1"].(map[string]any)["book"].(map[string]any)
	signed := func(key ed25519.PrivateKey) evidencebook.Checkpoint {
		var cp evidencebook.Checkpoint
		withSession(t, func(s *dealSession) {
			if key == nil {
				key = s.key
			}
			j, err := s.shelf.Journal(t.Context())
			require.NoError(t, err)
			records, err := j.Query(t.Context(), evidencebook.Filter{})
			require.NoError(t, err)
			log, err := evidencebook.OpenCLLSQLite(filepath.Join(t.TempDir(), "log.db"), evidencebook.JournalLogID, key)
			require.NoError(t, err)
			defer func() { require.NoError(t, log.Release()) }()
			for _, r := range records {
				_, err := log.Append(t.Context(), r.RecordID, time.Unix(0, 0).UTC())
				require.NoError(t, err)
			}
			cp, err = log.Checkpoint(t.Context(), time.Unix(0, 0).UTC())
			require.NoError(t, err)
		})
		return cp
	}
	other := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, ed25519.SeedSize))
	raw, err := json.MarshalIndent(map[string]any{"agreement": book["agreement"], "words": book["words"],
		"record_key_checkpoint": signed(nil), "other_key_checkpoint": signed(other)}, "", " ")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll("../../../../testdata/deal-v1/own-words", 0o755))
	require.NoError(t, os.WriteFile("../../../../testdata/deal-v1/own-words/base.json", append(raw, '\n'), 0o644))
}

// On a windowed store the journal is one book a window: the words of every
// window are carried, each under its own window's checkpoint.
func TestAV1KeepCopyCarriesTheWordsOfEveryWindow(t *testing.T) {
	setWindowClock(t, time.Date(2026, 9, 14, 15, 0, 0, 0, time.UTC))
	seller, _ := newWindowedV1Side(t)
	buyer, _ := newWindowedV1Side(t)
	offerFile := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", offerFile)
	dealID, offer := res["deal_id"].(string), res["offer"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, wordsIntent), "--opening", writeJSON(t, v1Opening))
	seller.act(t)
	require.Equal(t, "kept, and counted", dealRun(t, "receive", offerFile)["record"])
	sellerAgree := filepath.Join(t.TempDir(), "agreement.json")
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", sellerAgree)
	buyer.act(t)
	require.Equal(t, "kept, and counted", dealRun(t, "receive", sellerAgree)["record"])
	dealRun(t, "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "buyer-agreement.json"))

	setWindowClock(t, time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC))
	held := heldOf(t, dealID, dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":9000,"currency":"USD"}}`)))
	held.answer(t, "hold", "no, not at that price")

	file := filepath.Join(t.TempDir(), "keep.json")
	dealRun(t, "report", "--deal", dealID, "--bundle", file)
	words := wordsOf(t, file)
	require.NotNil(t, words)
	raw, err := json.Marshal(words)
	require.NoError(t, err)
	assert.Len(t, words["checkpoints"], 2)
	assert.Contains(t, string(raw), "buy the lamp, at most 60 dollars")
	assert.Contains(t, string(raw), "no, not at that price")
	out, err := verifyBundleOutput(t, file)
	require.NoError(t, err, "%v", out)
}

// Words that hold the mark of one of the page writer's slots do not stop the
// page: that line is left off the page and stays in the --bundle file. Other
// text that only looks like a mark stays on the page.
func TestAV1PageIsWrittenWhateverTheWordsSay(t *testing.T) {
	usePluginVerify(t)
	pay := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"` + strings.Repeat("ab", 32) + `"}`
	for _, c := range []struct {
		said   string
		onPage bool
	}{
		{"yes __TITLE_SLOT__", false},
		{"yes, use __DELIVERY_SLOT__", true},
	} {
		dealID := noLayerAgreed(t)
		check, card := pausedV1Check(t, dealID, pay)
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check, "--choice", "proceed", "--said", c.said, "--shown-card", card)
		require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])

		page := filepath.Join(t.TempDir(), "own.html")
		dealRun(t, "report", "--deal", dealID, "--html", page)
		drawn, ok := pageBundleText(string(mustRead(t, page)))
		require.True(t, ok)
		assert.Equal(t, c.onPage, strings.Contains(drawn, c.said), c.said)
		file := filepath.Join(t.TempDir(), "keep.json")
		dealRun(t, "report", "--deal", dealID, "--bundle", file)
		raw, err := json.Marshal(wordsOf(t, file))
		require.NoError(t, err)
		assert.Contains(t, string(raw), c.said)
	}
}
