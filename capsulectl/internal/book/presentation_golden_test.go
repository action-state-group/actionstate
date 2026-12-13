package book

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/report"
	"github.com/stretchr/testify/require"
)

// presentationDir holds capsulectl's fixtures, among them the two pages `book
// report build` writes, the compliance one with a wording pack. The report
// package keeps its own copies in the earlier form
// (report/testdata/presentation), which its tests hold it to.
const presentationDir = "../../testdata/presentation"

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestReportBuildGoldens re-emits each fixture page `book report build`
// wrote and holds the committed page to it byte for byte, so the browser
// checks that read the committed page measure what this plugin writes.
// CAPSULECTL_UPDATE_PRESENTATION_PAGES=1 rewrites the pages.
func TestReportBuildGoldens(t *testing.T) {
	entries, err := os.ReadDir(presentationDir)
	require.NoError(t, err)
	seen := 0
	for _, entry := range entries {
		dir := filepath.Join(presentationDir, entry.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if !entry.IsDir() || err != nil {
			continue
		}
		var meta struct {
			Rerender      string `json:"rerender"`
			Card          string `json:"card"`
			Wording       string `json:"wording"`
			WordingSHA256 string `json:"wording_sha256"`
		}
		require.NoError(t, json.Unmarshal(raw, &meta))
		if meta.Rerender != "report-build" {
			continue
		}
		seen++
		t.Run(entry.Name(), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			bundle := filepath.Join(dir, "bundle.json")
			out := filepath.Join(t.TempDir(), "page.html")
			args := []string{"report", "build", "--bundle", bundle, "--card", meta.Card, "--out", out}
			view := report.View{Card: meta.Card, VerifierHint: "capsulectl verify --bundle page.html"}
			if meta.Wording != "" {
				pack := filepath.Join(dir, meta.Wording)
				args = append(args, "--wording", pack, "--wording-digest", meta.WordingSHA256)
				view.Wording = &report.Wording{Pack: string(mustRead(t, pack)), SHA256: meta.WordingSHA256}
			}
			_, err := invoke(t, "", args...)
			require.NoError(t, err, "the page gate must let this fixture's page through")
			page := mustRead(t, out)
			// `report build` is the SDK's page with the re-check command it
			// passes the viewer (capsule-viewer#532).
			want, err := report.Build(mustRead(t, bundle), view)
			require.NoError(t, err)
			require.Equal(t, string(want.HTML), string(page), "`report build` is not the SDK's page with the re-check command")
			// The committed page is the one the deal package's browser checks
			// open, and nothing else re-emits it (evidencebook#778).
			committed := filepath.Join(dir, "page.html")
			if os.Getenv("CAPSULECTL_UPDATE_PRESENTATION_PAGES") == "1" {
				require.NoError(t, os.WriteFile(committed, page, 0o644))
				return
			}
			require.Equal(t, string(page), string(mustRead(t, committed)), "%s is not what `book report build` writes now; rewrite it with CAPSULECTL_UPDATE_PRESENTATION_PAGES=1", committed)
		})
	}
	require.Equal(t, 2, seen, "the two monthly report fixtures")
}

// The monthly Outcomes fixture selects the contract report with the empty
// contract-report/v1 block and carries no outcome-report/v1 block, in the
// bundle (evidencebook#1619).
func TestOutcomeFixtureCarriesTheContractReportBlockOnly(t *testing.T) {
	var bundle struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(presentationDir, "4-monthly-outcome", "bundle.json")), &bundle))
	require.Contains(t, bundle.Extensions, "contract-report/v1")
	require.JSONEq(t, "{}", string(bundle.Extensions["contract-report/v1"]))
	require.NotContains(t, bundle.Extensions, "outcome-report/v1")
}

// The generator writes what the fixture holds: month.py's extension for the
// outcome kind is the empty contract-report/v1 block, and its wording pack is
// the fixture's wording.json byte for byte, so a regenerate cannot bring the
// older block back or drop the lines layout (evidencebook#1619).
func TestOutcomeGeneratorMatchesTheFixture(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	script := filepath.Join("..", "..", "scripts", "presentation-goldens", "month.py")
	run := func(verb string) []byte {
		out, err := exec.Command(python, "-I", script, verb, "outcome").Output()
		require.NoError(t, err, "month.py %s outcome", verb)
		return out
	}
	require.JSONEq(t, `{"contract-report/v1": {}}`, string(run("extension")))
	require.Equal(t, string(mustRead(t, filepath.Join(presentationDir, "4-monthly-outcome", "wording.json"))), string(run("wording")))
}
