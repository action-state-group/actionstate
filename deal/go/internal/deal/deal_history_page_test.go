package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// historyPageFacts is what the opened page shows, read from the drawn page.
type historyPageFacts struct {
	Drawn    bool     `json:"drawn"`
	Rows     int      `json:"rows"`
	Refused  bool     `json:"refused"`
	Checkers string   `json:"checkers"`
	Hint     []string `json:"hint"`
	Embedded any      `json:"embedded"`
	Words    string   `json:"words"`
}

const historyPageFactsJS = `(() => {
  const text = (e) => (e ? e.textContent : "");
  const hint = document.querySelector("[data-verifier-hint]");
  const section = hint ? (hint.closest("details,section") || hint.parentElement) : null;
  return {
    drawn: document.querySelector('[data-hs="page"]') !== null,
    rows: document.querySelectorAll('[data-hs="row"]').length,
    refused: document.querySelector('[data-hs="refused"]') !== null,
    checkers: text(section),
    hint: [...document.querySelectorAll("[data-verifier-hint]")].map((e) => e.textContent),
    embedded: window.__BUNDLE__,
    words: document.body.textContent,
  };
})()`

// A page drawn by `deal history --html` (evidencebook#1143, one-viewer row
// 9b) draws the sent History with capsule-viewer's History module and names,
// in the core's "Checked by" block (the "For checkers" heading is gone,
// capsule-viewer#1151), the command that re-checks the file: for a History
// that checks out, and for one whose copy was changed after the pick was
// sealed, which the page cannot confirm and so draws without a row (Sherlock2's
// condition on capsule-viewer#569). CAPSULECTL_CHROME.
func TestDealHistoryHtmlHasForCheckers(t *testing.T) {
	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	usePluginVerify(t)
	d, h := historyStoreWithFiles(t)
	chrome := startHeadlessChrome(t, binary)
	dir := t.TempDir()
	const wantCommand = "capsulectl deal verify --bundle history.html"

	t.Run("a History that checks out", func(t *testing.T) {
		file := filepath.Join(dir, "good", "history.json")
		page := filepath.Join(dir, "good", "history.html")
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		out, err := invoke(t, "", "--profile", "deal", "deal", "history", "--out", file, "--html", page,
			"--to", "buyer B", "--deal", d.closed, "--deal", d.private, "--deal", d.floor)
		require.NoError(t, err, out)
		assert.Contains(t, out, "history.html")

		var got historyPageFacts
		chrome.open(t, "file://"+page, presentationViews[1]).eval(t, historyPageFactsJS, &got)
		assert.True(t, got.Drawn, "the History module drew the page")
		assert.Equal(t, 3, got.Rows, "one row per picked deal")
		assert.False(t, got.Refused)
		assert.Contains(t, got.Checkers, "Checked by:")
		require.Equal(t, []string{wantCommand}, got.Hint, "the core draws the host's command once")
		assert.Contains(t, got.Checkers, wantCommand)
		// The module's own sentence still points to a "For checkers" section
		// the core no longer draws (capsule-viewer#1321); it is not asserted.

		// The page file is the file the command names: it verifies, and the
		// bundle it carries is the History file, as JCS reads both.
		embedded, ok := got.Embedded.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, JCSDigest(readHistory(t, file)), JCSDigest(embedded))
		verdict, findings, err := runPrintedCommand(t, got.Hint[0], page)
		require.NoError(t, err)
		assert.Equal(t, "VALID", verdict, "the command the page prints, run on the saved page")
		assert.Empty(t, findings)
	})

	t.Run("a copy changed after sealing", func(t *testing.T) {
		b := readHistory(t, h.picked)
		deals := historyExt(b)["deals"].(map[string]any)
		member := deals[d.closed].(map[string]any)
		// The sealed selection keeps the digest of the copy as picked; the
		// copy now differs, so the pick no longer matches what the file carries.
		member["edited_after_sealing"] = true
		page, err := historyPageHTML(t.Context(), b, wantCommand)
		require.NoError(t, err)
		file := filepath.Join(dir, "bad", "history.html")
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte(page), 0o600))

		var got historyPageFacts
		chrome.open(t, "file://"+file, presentationViews[1]).eval(t, historyPageFactsJS, &got)
		assert.Zero(t, got.Rows, "a file the page cannot confirm draws no receipt row")
		assert.True(t, got.Refused, "the page says it could not confirm the file")
		assert.Contains(t, got.Checkers, "Checked by:")
		require.Equal(t, []string{wantCommand}, got.Hint)
		assert.Contains(t, got.Checkers, wantCommand)
		verdict, _, err := runPrintedCommand(t, got.Hint[0], file)
		require.ErrorIs(t, err, cli.ErrBundleInvalid, "the command the page prints does not pass the changed file")
		assert.Equal(t, "INVALID", verdict)
	})

	// x-deal-v1 deals (docs/design/2568-v1-history.md section 7): the page
	// draws a v1 member as it draws a v0 one (no disclosure, Capsule times),
	// alone and beside a v0 deal, and the command it prints passes the page.
	// These run last: their deals are on profiles of their own.
	v1 := auditDeal(t)
	legacyV0(t)
	v0 := retailDeal(t)
	for name, picks := range map[string][]string{"an x-deal-v1 History": {v1.dealID}, "a mixed x-deal-v0 and x-deal-v1 History": {v1.dealID, v0}} {
		t.Run(name, func(t *testing.T) {
			sub := filepath.Join(dir, strings.ReplaceAll(name, " ", "-"))
			require.NoError(t, os.MkdirAll(sub, 0o700))
			file, page := filepath.Join(sub, "history.json"), filepath.Join(sub, "history.html")
			args := []string{"--profile", "deal", "deal", "history", "--out", file, "--html", page, "--to", "buyer B"}
			for _, id := range picks {
				args = append(args, "--deal", id)
			}
			out, err := invoke(t, "", args...)
			require.NoError(t, err, out)

			var got historyPageFacts
			chrome.open(t, "file://"+page, presentationViews[1]).eval(t, historyPageFactsJS, &got)
			assert.True(t, got.Drawn, "the History module drew the page")
			assert.Equal(t, len(picks), got.Rows, "one row per picked deal")
			assert.False(t, got.Refused)
			require.Equal(t, []string{wantCommand}, got.Hint)
			verdict, findings, err := runPrintedCommand(t, got.Hint[0], page)
			require.NoError(t, err)
			assert.Equal(t, "VALID", verdict, "the command the page prints, run on the saved page")
			assert.Empty(t, findings)
		})
	}
}

// --html is the page of a History sent to someone: never of the user's own
// copy, and the History and its page are two new files: a collision is
// refused before anything is sealed or written, a pre-existing file is kept,
// and a page that cannot be written takes its History back so a retry works.
func TestDealHistoryHtmlRefusals(t *testing.T) {
	d, _ := historyStoreWithFiles(t)
	run := func(file, page string, extra ...string) (string, error) {
		args := append([]string{"--profile", "deal", "deal", "history", "--out", file, "--html", page, "--deal", d.closed}, extra...)
		return invoke(t, "", args...)
	}
	dir := t.TempDir()

	file, page := filepath.Join(dir, "a.json"), filepath.Join(dir, "a.html")
	out, err := run(file, page, "--audience", "keep")
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "--html draws the page of a History sent to someone")
	assert.NoFileExists(t, file)
	assert.NoFileExists(t, page)

	same := filepath.Join(dir, "same.json")
	out, err = run(same, same, "--to", "buyer B")
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "name the same file")
	assert.NoFileExists(t, same)

	existing := filepath.Join(dir, "existing.html")
	require.NoError(t, os.WriteFile(existing, []byte("mine"), 0o600))
	file = filepath.Join(dir, "b.json")
	out, err = run(file, existing, "--to", "buyer B")
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "already exists")
	assert.NoFileExists(t, file, "no History is written when its page's file is taken")
	assert.Equal(t, "mine", string(mustRead(t, existing)), "the file that was there is kept")

	file = filepath.Join(dir, "c.json")
	_, err = run(file, filepath.Join(existing, "c.html"), "--to", "buyer B")
	require.Error(t, err)
	assert.NoFileExists(t, file, "a page that cannot be written takes its History back")
	out, err = run(file, filepath.Join(dir, "c.html"), "--to", "buyer B")
	require.NoError(t, err, out)
	assert.FileExists(t, file)
	assert.FileExists(t, filepath.Join(dir, "c.html"))
}

// runPrintedCommand runs the command a page prints, word for word, in the
// directory of the saved page it names (`capsulectl deal verify --bundle
// history.html`: the plugin's verify verb, as the core's verify reads no deal
// format), and returns the verdict and the History's findings.
func runPrintedCommand(t *testing.T, printed, savedPage string) (string, []string, error) {
	t.Helper()
	words := strings.Fields(printed)
	require.Equal(t, []string{"capsulectl", "deal", "verify", "--bundle"}, words[:4], printed)
	require.Equal(t, filepath.Base(savedPage), words[4], "the command names the saved page")
	t.Chdir(filepath.Dir(savedPage))
	out, err := invoke(t, "", words[2:]...)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	var findings []string
	for _, raw := range result["extensions"].([]any) {
		if e := raw.(map[string]any); e["kind"] == HistorySelectionExtension {
			for _, f := range e["findings"].([]any) {
				findings = append(findings, f.(string))
			}
		}
	}
	return result["verdict"].(string), findings, err
}
