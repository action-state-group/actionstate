package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The sealed report's journey is facts only: no word from a wording pack,
// so the same bundle words alike under any pack.
func TestTheSealedJourneyHoldsNoWords(t *testing.T) {
	dealFixture(t)
	id, _, _ := fawnDeal(t)
	path := filepath.Join(t.TempDir(), "b.json")
	dealRun(t, "report", "--deal", id, "--bundle", path)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var b map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &b))
	report, _, _ := DealSealedReport(b)
	journey := report["journey"].([]interface{})
	require.Len(t, journey, 13)
	for _, m := range journey {
		assert.NotContains(t, m, "label")
	}
	couldnt := journey[4].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"who": "AliExpress", "reason": "sign_in_required"}, couldnt["facts"])
	assert.Equal(t, "journey.agent.couldnt.who", couldnt["key"])
	told := journey[9].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"who": "eBay", "classes": []interface{}{"name", "address"}}, told["facts"])
	// The user's OK to share is sealed by its classes, and the chosen item
	// as itself (capsule-cli#410).
	okShare := journey[8].(map[string]interface{})
	assert.Equal(t, "journey.user.approved.share_contact", okShare["key"])
	assert.Equal(t, map[string]interface{}{"classes": []interface{}{"name", "address"}}, okShare["facts"])
	chose := journey[6].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"item": "Fawn Sticker"}, chose["facts"])
}

// pinJourneyPack pins a copy of the built-in pack, edited, as the deal
// profile's wording.
func pinJourneyPack(t *testing.T, edit func(entries map[string]any)) {
	t.Helper()
	doc := fullPackDoc(t)
	edit(doc["entries"].(map[string]any))
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "pack.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	sum := sha256.Sum256(raw)
	p.Wording = cli.ProfileWording{Path: path, SHA256: hex.EncodeToString(sum[:])}
	require.NoError(t, cli.SaveProfile(p, true))
}

// A pinned pack words the report's journey; one without the journey keys is
// not used, and it falls back to the built-in words, as every other line
// does. The page's words are capsule-viewer's own pack whatever the profile
// pins (Sherlock2 dropped the deal view's profile words, line 10,
// capsule-viewer#383 comment 7176241436), so the page is not compared here.
func TestTheReportWordsTheJourneyFromThePinnedPack(t *testing.T) {
	dealFixture(t)
	id, _, _ := fawnDeal(t)
	labels := func() []any {
		var out []any
		for _, s := range dealRun(t, "report", "--deal", id)["journey"].([]any) {
			out = append(out, s.(map[string]any)["label"])
		}
		return out
	}
	pinJourneyPack(t, func(e map[string]any) {
		// A class or reason line that says nothing falls back as the
		// report's does: the class's own word, an empty reason.
		e["class.name"] = "{nothing}"
		e["journey.reason.sign_in_required"] = "{nothing}"
	})
	want := labels()
	assert.Contains(t, want, "Told eBay your name and address")
	assert.Contains(t, want, "Couldn't (AliExpress )")

	pinJourneyPack(t, func(e map[string]any) {
		e["journey.user.switched"] = "You moved the errand to {who}"
		e["journey.reason.sign_in_required"] = "needed a sign-in"
		e["class.address"] = "street address"
	})
	want = labels()
	assert.Contains(t, want, "You moved the errand to eBay")
	assert.Contains(t, want, "Couldn't (AliExpress needed a sign-in)")
	assert.Contains(t, want, "Told eBay your name and street address")

	pinJourneyPack(t, func(e map[string]any) {
		for k := range e {
			if strings.HasPrefix(k, "journey.") {
				delete(e, k)
			}
		}
	})
	want = labels()
	assert.Contains(t, want, "Switched to eBay", "the built-in words")
}

// An "other" reason is worded by its own detail, on the page as in the
// report (a pinned pack words only the report).
func TestTheJourneyWordsAnOtherReasonByItsDetail(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, fawnErrand))["deal_id"].(string)
	note(t, id, "couldnt", `{"reason":"other","detail":"the checkout page kept reloading"}`)
	var labels []any
	for _, s := range dealRun(t, "report", "--deal", id)["journey"].([]any) {
		labels = append(labels, s.(map[string]any)["label"])
	}
	assert.Contains(t, labels, "Couldn't (the checkout page kept reloading)")
	assertPageJourneyIsTheReports(t, id)

	// A detail is a reason's value, not a placeholder of its own.
	pinJourneyPack(t, func(e map[string]any) { e["journey.agent.couldnt"] = "Couldn't ({detail})" })
	labels = nil
	for _, s := range dealRun(t, "report", "--deal", id)["journey"].([]any) {
		labels = append(labels, s.(map[string]any)["label"])
	}
	assert.Contains(t, labels, "")
}
