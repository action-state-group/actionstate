package book

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/stretchr/testify/require"
)

// presentationDir holds capsulectl's fixtures, among them the two pages `book
// report build` writes, the compliance one with a wording pack. The report
// package keeps its own copies in the earlier form
// (report/go/testdata/presentation), which its tests hold it to.
const presentationDir = "../../../../plugin/go/testdata/presentation"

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
	script := filepath.Join("..", "..", "..", "..", "plugin", "go", "scripts", "presentation-goldens", "month.py")
	run := func(verb string) []byte {
		out, err := exec.Command(python, "-I", script, verb, "outcome").Output()
		require.NoError(t, err, "month.py %s outcome", verb)
		return out
	}
	require.JSONEq(t, `{"contract-report/v1": {}}`, string(run("extension")))
	require.Equal(t, string(mustRead(t, filepath.Join(presentationDir, "4-monthly-outcome", "wording.json"))), string(run("wording")))
}

// monthScript runs month.py with python3 -I (the test skips without python3).
func monthScript(t *testing.T, args ...string) []byte {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	script := filepath.Join("..", "..", "..", "..", "plugin", "go", "scripts", "presentation-goldens", "month.py")
	out, err := exec.Command(python, append([]string{"-I", script}, args...)...).Output()
	require.NoError(t, err, "month.py %v", args)
	return out
}

// monthRun writes a kind's requests and calibration records, gives each key a
// digest of its own (the digest of the key), and returns the Result request.
// The records' files are in dir.
func monthRun(t *testing.T, kind, dir string) (result map[string]any, references []string, ids map[string]string, out []byte) {
	t.Helper()
	monthScript(t, "requests", kind, filepath.Join(dir, "req"))
	type entry struct{ Key, File string }
	readManifest := func(sub string) []entry {
		var m []entry
		require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, sub, "manifest.json")), &m))
		return m
	}
	ids = map[string]string{}
	for _, e := range readManifest("req") {
		sum := sha256.Sum256([]byte(e.Key))
		ids[e.Key] = hex.EncodeToString(sum[:])
	}
	idsFile := filepath.Join(dir, "ids.json")
	write := func() {
		raw, err := json.Marshal(ids)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(idsFile, raw, 0o600))
	}
	write()
	monthScript(t, "calibration", kind, idsFile, filepath.Join(dir, "cal"))
	var calibration []byte
	for _, e := range readManifest("cal") {
		sum := sha256.Sum256([]byte(e.Key))
		ids[e.Key] = hex.EncodeToString(sum[:])
		calibration = append(calibration, mustRead(t, filepath.Join(dir, "cal", e.File))...)
	}
	write()
	out = monthScript(t, "result", kind, idsFile)
	var request struct {
		Capsule struct {
			References []struct{ Digest string } `json:"References"`
		} `json:"capsule"`
		Payload map[string]any `json:"payload"`
	}
	require.NoError(t, json.Unmarshal(out, &request))
	for _, r := range request.Capsule.References {
		references = append(references, r.Digest)
	}
	return request.Payload, references, ids, append(out, calibration...)
}

// What the outcome generator writes for the calibration claims (evidencebook#1621):
// per week the claim cites one summary then that week's ratings, the summary's
// n is the number of ratings and its k the number whose label equals the
// judge's verdict on the rated case, and the weeks, cases and agreements are
// those of the hand-kept fixture 4.
func TestOutcomeGeneratorWritesTheCalibrationClaims(t *testing.T) {
	dir := t.TempDir()
	result, references, ids, _ := monthRun(t, "outcome", dir)

	type rated struct {
		caseN int
		label string
	}
	want := []struct {
		week  string
		rated []rated
		k, n  int
	}{
		{"2026-W36", []rated{{1, "met"}, {2, "met"}}, 2, 2},
		{"2026-W37", []rated{{3, "not_met"}, {4, "met"}}, 1, 2},
		{"2026-W38", []rated{{5, "not_met"}}, 1, 1},
		{"2026-W39", []rated{{7, "met"}}, 1, 1},
	}
	// The digest of each key's record, to find a record by what a claim cites.
	byDigest := map[string]string{}
	for key, digest := range ids {
		byDigest[digest] = key
	}
	recordOf := func(key string) map[string]any {
		for _, sub := range []string{"cal", "req"} {
			raw, err := os.ReadFile(filepath.Join(dir, sub, "manifest.json"))
			require.NoError(t, err)
			var m []struct{ Key, File string }
			require.NoError(t, json.Unmarshal(raw, &m))
			for _, e := range m {
				if e.Key == key {
					var seal struct {
						Payload map[string]any `json:"payload"`
					}
					require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, sub, e.File)), &seal))
					return seal.Payload
				}
			}
		}
		t.Fatalf("no record for key %q", key)
		return nil
	}

	claims, _ := result["claims"].([]any)
	require.Len(t, claims, 36, "32 requirement claims and 4 calibration claims")
	calibration := map[string]map[string]any{}
	for _, c := range claims {
		claim := c.(map[string]any)
		if claim["type"] == "calibration" {
			calibration[claim["id"].(string)] = claim
		}
	}
	require.Len(t, calibration, len(want))

	const clause = "communication.no_invented_terms"
	for _, w := range want {
		claim := calibration["calibration-"+w.week]
		require.NotNil(t, claim, w.week)
		require.Equal(t, "example-support-outcomes/v1-calibration@1", claim["contract_ref"])
		evidence := claim["evidence"].([]any)
		require.Len(t, evidence, 1+len(w.rated), w.week)
		// The Result's capsule cites each of them, so the bundle carries the records.
		for _, e := range evidence {
			require.Contains(t, references, e.(map[string]any)["digest"], w.week)
		}
		cited := func(i int) string { return byDigest[evidence[i].(map[string]any)["digest"].(string)] }

		require.Equal(t, "summary:"+w.week, cited(0), "the summary is cited first")
		summary := recordOf(cited(0))
		agreement := summary["clauses"].([]any)[0].(map[string]any)["agreement"].(map[string]any)
		require.Equal(t, clause, summary["clauses"].([]any)[0].(map[string]any)["clause_ref"])
		require.EqualValues(t, w.k, agreement["k"], w.week)
		require.EqualValues(t, w.n, agreement["n"], w.week)

		agreed := 0
		for i, r := range w.rated {
			key := cited(i + 1)
			require.Contains(t, key, "rating:"+w.week)
			rating := recordOf(key)
			require.Equal(t, r.label, rating["label"])
			// The rating cites the judge's report on the case, for the clause.
			caseKey := byDigest[rating["case"].(map[string]any)["digest"].(string)]
			require.Equal(t, fmt.Sprintf("example:support:case-%d:trial-0::%s", r.caseN, clause), caseKey)
			if recordOf(caseKey)["verdict"] == r.label {
				agreed++
			}
		}
		require.Equal(t, w.k, agreed, "k is the count of ratings that equal the judge's verdict (%s)", w.week)
		require.Equal(t, w.n, len(w.rated))
	}
}

// The compliance output (its Result request and its calibration records) moves
// only when the compliance month does on purpose: it last changed when the
// month began to seal its deployer and agent under test (x-deployment,
// evidencebook#1681); before that, its evaluation suite, its judge pin components
// and its rubric (evidencebook#1625). The outcome kind keeps its own output.
func TestComplianceGeneratorOutputIsUnchanged(t *testing.T) {
	_, _, _, out := monthRun(t, "compliance", t.TempDir())
	sum := sha256.Sum256(out)
	require.Equal(t, "381be1ba0579f23ba98291e6761ac82c6554ed0b30621a9fd4cf1fa2baf8e937", hex.EncodeToString(sum[:]))
}

// The compliance Result seals who deployed the agent and which agent was
// evaluated, as one document member (x-deployment, capsule-viewer
// spec/contract-report-module-v1.md; evidencebook#1681), both marked synthetic.
// The outcome Result states neither.
func TestComplianceResultSealsDeploymentMember(t *testing.T) {
	result, _, _, _ := monthRun(t, "compliance", t.TempDir())
	require.Equal(t, map[string]any{
		"deployer":         "Example Deployer (synthetic)",
		"agent_under_test": "example-agent (synthetic)",
	}, result["x-deployment"])
	outcome, _, _, _ := monthRun(t, "outcome", t.TempDir())
	require.NotContains(t, outcome, "x-deployment")
}

// The compliance month states one judge pin the way a report does: every
// judged report carries the same components and the digest recomputed from
// them (capsule-cli judge/judge.go judgePinDigest: SHA-256 of the RFC 8785
// canonical form of the five members, model_version null when unstated), and
// the calibration summaries cite that digest. The page names the judge only
// then (capsule-viewer report-provenance.ts), so a drift here would turn the
// Judge line back to "not stated".
func TestComplianceJudgePinIsOneRecomputableDigest(t *testing.T) {
	dir := t.TempDir()
	monthScript(t, "requests", "compliance", filepath.Join(dir, "req"))
	var manifest []struct{ Key, File string }
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, "req", "manifest.json")), &manifest))
	var digest string
	judged := 0
	for _, e := range manifest {
		var req struct {
			Payload map[string]any `json:"payload"`
		}
		require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, "req", e.File)), &req))
		got, _ := req.Payload["judge_pin_digest"].(string)
		if req.Payload["epistemic_type"] != "semantic_judgment" {
			require.Empty(t, got, "%s: a recomputed report names no judge pin", e.Key)
			continue
		}
		judged++
		require.NotEmpty(t, got, e.Key)
		if digest == "" {
			digest = got
		}
		require.Equal(t, digest, got, "%s: every judged report cites one judge pin", e.Key)
		parts, ok := req.Payload["judge_pin"].(map[string]any)
		require.True(t, ok, "%s: the report states the pin's components", e.Key)
		// The viewer reads model_version into the recompute, so a stated
		// one would change the digest this test recomputes from null.
		require.NotContains(t, parts, "model_version", "%s: the pin states no model version", e.Key)
		want, err := canonical.JSONDigest(map[string]any{
			"model_id": parts["model_id"], "model_version": nil, "sampling_params": parts["sampling_params"],
			"prompt_digest": parts["prompt_digest"], "axes_digest": parts["axes_digest"],
		})
		require.NoError(t, err)
		require.Equal(t, want, got, "%s: the components recompute to the digest", e.Key)
		require.Contains(t, parts["model_id"], "synthetic")
	}
	require.NotZero(t, judged)
	_, _, _, out := monthRun(t, "compliance", t.TempDir())
	require.Contains(t, string(out), `"digest": "`+digest+`"`, "the calibration summaries cite the same pin")
	require.Contains(t, string(out), `"x-evaluation-suite"`)
}
