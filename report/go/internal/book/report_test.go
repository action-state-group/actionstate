package book

import (
	"bytes"
	"compress/flate"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sealedResultFixture = "testdata/result/result-root-bundle.sealed.json"

func TestIIFEIsPinned(t *testing.T) {
	sum := sha256.Sum256(pageruntime.IIFE)
	assert.Equal(t, pageruntime.SHA256, hex.EncodeToString(sum[:]), "capsule-viewer/go pageruntime's runtime and its pin disagree")
	text := string(pageruntime.IIFE)
	assert.True(t, strings.HasPrefix(text, "\"use strict\";"), "the runtime runs in strict mode, as aac and capsule-viewer build and test it")
	assert.Contains(t, text, "globalThis.renderEvidenceGraph", "the IIFE exports the entry point the shell calls")
	assert.False(t, remoteLoad.MatchString(text), "the runtime loads nothing from the network")
}

// book report build reads its bundle, and book report check the page that
// embeds one, and book bundle-diff its two bundles, with cli.ReadBundleInput,
// the MaxBundleInput bound; they are the plugin's only callers, so every
// other plugin input keeps MaxInput.
func TestReportBuildReadsABundle(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	fset := token.NewFileSet()
	calls := map[string]int{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, 0)
		require.NoError(t, err)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ReadBundleInput" {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "cli" {
						calls[fn.Name.Name]++
					}
				}
				return true
			})
		}
	}
	// report check reads the page it checks, which embeds a bundle.
	// bundle-diff reads the higher and the lower bundle.
	// report coverage reads the bundle it checks (a case set's bundle is far
	// over MaxInput, evidencebook#1224).
	// --receipts is a list of whole receipt bundles, so a settlement's
	// receipts may together pass MaxInput though each is a bundle (#764).
	// serve's pageCases and report fetch read a sealed page, which embeds
	// a case set's bundle (#2125).
	assert.Equal(t, map[string]int{"reportCommands": 1, "reportCheckCommand": 1, "bundleDiffCommand": 2, "readReceipts": 1, "reportCoverageCommand": 1, "pageCases": 1, "reportFetchCommand": 1}, calls)
}

func runReportBuild(t *testing.T, bundlePath string, extra ...string) (reportBuildResult, string, error) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "report.html")
	args := append([]string{"report", "build", "--bundle", bundlePath, "--out", out}, extra...)
	stdout, err := invoke(t, "", args...)
	var result reportBuildResult
	if err == nil {
		require.NoError(t, json.Unmarshal([]byte(stdout), &result))
	} else if strings.HasPrefix(strings.TrimSpace(stdout), "{") {
		// A refused page still reports the result, with page "not written".
		require.NoError(t, json.Unmarshal([]byte(stdout), &result))
	}
	return result, out, err
}

// bookFormBundle is a book-form Result-root bundle as `disclose` writes it.
// Every record carries the producer envelope its book stored when it sealed
// it (signature and key_id), so `verify --bundle` calls it VALID as written:
// nothing is re-signed after the fact.
func bookFormBundle(t *testing.T) (path string, root string) {
	t.Helper()
	b := newResultBook(t)
	built, _, err := runResultBuild(t, b.profile, resultDoc(testClaim("claim-1", "met", b.capsules[0]), testClaim("claim-2", "not_evaluable", b.capsules[1])))
	require.NoError(t, err)
	path = filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", b.profile.Name, "--root", built.RecordID, "--payloads", "selected", "--out", path)
	require.NoError(t, err)
	result, err := verifyBundleOutput(t, path)
	require.NoError(t, err)
	require.Equal(t, "VALID", result["verdict"])
	value := readBundle(t, path)
	public := hex.EncodeToString(b.key.Public().(ed25519.PublicKey))
	for _, r := range value["records"].([]interface{}) {
		record := r.(map[string]interface{})
		assert.Equal(t, public, record["key_id"], "record %v is signed by the book's producer key", record["capsule_id"])
	}
	return path, built.RecordID
}

// rewriteBundle writes a copy of a bundle file with edit applied.
func rewriteBundle(t *testing.T, path string, edit func(map[string]interface{})) string {
	t.Helper()
	value := readBundle(t, path)
	edit(value)
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	out := filepath.Join(t.TempDir(), "edited-bundle.json")
	require.NoError(t, os.WriteFile(out, encoded, 0o600))
	return out
}

// remoteLoad is a way a page or script loads from the network. The vendored
// runtime may name a URL in a comment or as a namespace string; that loads
// nothing.
var remoteLoad = regexp.MustCompile(`(?i)\b(src|href|action)\s*=\s*["']?(https?:)?//|url\(\s*["']?(https?:)?//|@import\s+(url\(|["'])|\b(fetch|import)\s*\(\s*["'` + "`" + `]?(https?:)?//|new\s+(WebSocket|EventSource)\s*\(\s*["'` + "`" + `]wss?:|\bXMLHttpRequest\b[^;]{0,80}\bopen\s*\(\s*["'][A-Z]+["']\s*,\s*["'` + "`" + `]https?:`)

// embeddedBundle reads the bundle a report page embeds, plain or packed, as
// the shell does.
func reportEmbeddedBundle(t *testing.T, html string) map[string]interface{} {
	t.Helper()
	raw, err := emitter.ExtractBundle([]byte(html))
	require.NoError(t, err)
	value, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	return value
}

// dataElement is a page's bundle element, plain or packed: its content is
// group 2.
var dataElement = regexp.MustCompile(`(?s)(<script type="(application/json|application/x-aac-bundle-deflate)">)(.*?)</script>`)

// editBundle returns page with the first old in the bundle it embeds replaced
// by replacement, the element written back in the form the page had it.
func editBundle(t *testing.T, page []byte, old, replacement string) []byte {
	t.Helper()
	m := dataElement.FindSubmatchIndex(page)
	require.NotNil(t, m, "the page carries its bundle in a data element")
	content, packed := page[m[6]:m[7]], string(page[m[4]:m[5]]) == "application/x-aac-bundle-deflate"
	if packed {
		raw, err := base64.StdEncoding.DecodeString(string(content))
		require.NoError(t, err)
		content, err = io.ReadAll(flate.NewReader(bytes.NewReader(raw)))
		require.NoError(t, err)
	}
	require.Contains(t, string(content), old)
	content = []byte(strings.Replace(string(content), old, replacement, 1))
	if packed {
		var out bytes.Buffer
		w, err := flate.NewWriter(&out, flate.BestCompression)
		require.NoError(t, err)
		_, err = w.Write(content)
		require.NoError(t, err)
		require.NoError(t, w.Close())
		content = []byte(base64.StdEncoding.EncodeToString(out.Bytes()))
	}
	return slices.Concat(page[:m[6]], content, page[m[7]:])
}

func jcs(t *testing.T, value interface{}) string {
	t.Helper()
	encoded, err := canonical.JCS(value)
	require.NoError(t, err)
	return string(encoded)
}

// The payload-form fixture carries no checkpoint signature and no producer
// signatures: `verify --bundle` calls it INCOMPLETE, so no page is written
// (the viewer's banner would say it passed). The result is still reported,
// with the verdict, and nothing is on disk.
func TestReportBuildWritesNoPageForAnIncompleteBundle(t *testing.T) {
	result, out, err := runReportBuild(t, sealedResultFixture, "--card", "outcome", "--permalink")
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.Equal(t, 3, cli.ExitCode(err))
	assert.Contains(t, cli.SafeError(err), "no page written")
	assert.NoFileExists(t, out)
	assert.Equal(t, "not written", result.Page)
	assert.Equal(t, "INCOMPLETE", result.Verdict)
	// The core (agent-action-capsule go/v0.29.0) names interval coverage and per-record
	// membership beside the checkpoint, since it cannot verify them over an unsigned one.
	assert.Equal(t, []string{"checkpoint withheld", "interval_coverage withheld", "per_record_membership withheld", "producer_signatures withheld"}, result.UnmetClaims)
	assert.Equal(t, "payload", result.Form)
	assert.Equal(t, "agent_input", result.Member)
	assert.Equal(t, 3, result.Claims)
	assert.Equal(t, []string{"ec:airline-week:2026-09-14@1"}, result.ContractRefs)
	assert.Empty(t, result.Report)
	assert.Empty(t, result.Permalink, "no page, no permalink")
}

// A book's bundle whose records carry no producer signatures is
// INCOMPLETE: no page. One whose record signature does not verify is
// INVALID: no page either, and the refusal says so.
func TestReportBuildWritesNoPageUnlessTheBundleIsValid(t *testing.T) {
	disclosed, _ := bookFormBundle(t)
	unsigned := rewriteBundle(t, disclosed, func(value map[string]interface{}) {
		for _, r := range value["records"].([]interface{}) {
			delete(r.(map[string]interface{}), "signature")
			delete(r.(map[string]interface{}), "key_id")
		}
	})
	result, out, err := runReportBuild(t, unsigned, "--card", "obligation")
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.NoFileExists(t, out)
	assert.Equal(t, "INCOMPLETE", result.Verdict)
	assert.Equal(t, []string{"producer_signatures withheld"}, result.UnmetClaims)

	tampered := rewriteBundle(t, disclosed, func(value map[string]interface{}) {
		record := value["records"].([]interface{})[0].(map[string]interface{})
		sig := []byte(record["signature"].(string))
		if sig[len(sig)-1] == '0' {
			sig[len(sig)-1] = '1'
		} else {
			sig[len(sig)-1] = '0'
		}
		record["signature"] = string(sig)
	})
	result, out, err = runReportBuild(t, tampered, "--card", "obligation")
	require.ErrorIs(t, err, cli.ErrBundleInvalid)
	assert.Equal(t, 1, cli.ExitCode(err))
	assert.NoFileExists(t, out)
	assert.Equal(t, "INVALID", result.Verdict)
	assert.Equal(t, []string{"producer_signatures fail"}, result.UnmetClaims)
}

// The book form, end to end: result build -> disclose -> report build ->
// both verifiers over the written bundle.
func TestReportBuildRendersABookFormResultRoot(t *testing.T) {
	bundlePath, rootID := bookFormBundle(t)
	verifyTestBundleFile(t, bundlePath)

	presentationFile := writeTestJSON(t, "presentation.json", map[string]any{"producer_display_name": "Demo Co", "title": "Week 38"})
	result, out, err := runReportBuild(t, bundlePath, "--card", "obligation", "--presentation", presentationFile, "--permalink")
	require.NoError(t, err)
	assert.Equal(t, "written", result.Page)
	assert.Equal(t, "VALID", result.Verdict)
	assert.Equal(t, "book", result.Form)
	assert.Equal(t, "agent_input", result.Member)
	assert.Equal(t, rootID, result.Root)
	assert.Equal(t, 2, result.Claims)
	assert.Equal(t, 0, result.UnsupportedClaims, "a claim citing a published capsule resolves through the disclosed record header's subject")
	assert.Equal(t, []string{testContract}, result.ContractRefs)
	assert.NotEmpty(t, result.Permalink)

	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	html := string(raw)
	assert.Contains(t, html, `"verifierHint":"capsulectl verify --bundle report.html"`, "the page names the command that re-checks it (capsule-viewer#532)")
	assert.Contains(t, html, "globalThis.renderEvidenceGraph", "the runtime is inline")
	assert.False(t, remoteLoad.MatchString(html), "the page loads nothing from the network")
	embedded := reportEmbeddedBundle(t, html)
	digest, err := aacbundle.BundleDigest(embedded)
	require.NoError(t, err)
	assert.Equal(t, digest, result.BundleDigest)
	extensions, _ := embedded["extensions"].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"card": "obligation"}, extensions[presentation.CardExtension])
	assert.Equal(t, map[string]interface{}{"producer_display_name": "Demo Co", "title": "Week 38"}, extensions[presentation.PresentationExtension])
	_, hasPayloads := extensions["evidencebook/payloads"]
	assert.True(t, hasPayloads, "the book's own extensions are kept")
	disclosures, _ := embedded["disclosures"].(map[string]interface{})
	header, _ := disclosures[rootID].(map[string]interface{})["agent_input"].(map[string]interface{})
	statement, _ := header["statement"].(map[string]interface{})
	assert.Equal(t, resultVersion, statement["result_version"], "the page embeds the record header whose statement is the Result")

	// The written bundle on disk is untouched by the report.
	onDisk, err := os.ReadFile(bundlePath)
	require.NoError(t, err)
	value, err := cli.DecodeBundleJSON(onDisk)
	require.NoError(t, err)
	_, decorated := value["extensions"].(map[string]interface{})[presentation.CardExtension]
	assert.False(t, decorated)

	// The permalink carries the same bytes the page embeds.
	decoded, err := aacbundle.DecodeFragment(strings.TrimPrefix(result.Permalink, cli.DefaultBundleURL+"#"))
	require.NoError(t, err)
	assert.Equal(t, jcs(t, embedded), jcs(t, decoded))

	// A second build must state the same card and header, or none.
	_, _, err = runReportBuild(t, bundlePath, "--card", "process")
	require.NoError(t, err, "the file on disk carries no card block")
	withCard := filepath.Join(t.TempDir(), "with-card.json")
	value["extensions"].(map[string]interface{})[presentation.CardExtension] = map[string]interface{}{"card": "outcome"}
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(withCard, encoded, 0o600))
	_, _, err = runReportBuild(t, withCard, "--card", "process")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "already carries a different report-card/v1 block")
	_, _, err = runReportBuild(t, withCard, "--card", "outcome")
	require.NoError(t, err)
}

func TestReportBuildDryRunWritesADraftAndNoPermalink(t *testing.T) {
	bundle, _ := bookFormBundle(t)
	result, out, err := runReportBuild(t, bundle, "--card", "human_role", "--permalink", "--dry-run")
	require.NoError(t, err)
	assert.True(t, result.Draft)
	assert.Equal(t, "VALID", result.Verdict)
	assert.Empty(t, result.UnmetClaims, "a VALID bundle names no unmet claim")
	assert.Empty(t, result.Permalink)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	extensions, _ := reportEmbeddedBundle(t, string(raw))["extensions"].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"card": "human_role", "draft": true}, extensions[presentation.CardExtension])
	stamped, _, err := runReportBuild(t, bundle, "--card", "human_role")
	require.NoError(t, err)
	assert.NotEqual(t, stamped.BundleDigest, result.BundleDigest, "a draft page never has a stamped page's digest")
}

func TestReportBuildRefusesATamperedBundle(t *testing.T) {
	b := newResultBook(t)
	built, _, err := runResultBuild(t, b.profile, resultDoc(testClaim("claim-1", "met", b.capsules[0])))
	require.NoError(t, err)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", b.profile.Name, "--root", built.RecordID, "--out", bundlePath)
	require.NoError(t, err)
	raw, err := os.ReadFile(bundlePath)
	require.NoError(t, err)

	tampered := func(t *testing.T, name string, mutate func(map[string]interface{})) string {
		t.Helper()
		value, err := cli.DecodeBundleJSON(raw)
		require.NoError(t, err)
		mutate(value)
		encoded, err := json.Marshal(value)
		require.NoError(t, err)
		path := filepath.Join(t.TempDir(), name+".json")
		require.NoError(t, os.WriteFile(path, encoded, 0o600))
		return path
	}
	cases := map[string]func(map[string]interface{}){
		"a verdict edited inside the disclosed Result": func(v map[string]interface{}) {
			header := v["disclosures"].(map[string]interface{})[built.RecordID].(map[string]interface{})["agent_input"].(map[string]interface{})
			header["statement"].(map[string]interface{})["claims"].([]interface{})[0].(map[string]interface{})["verdict"] = "not_met"
		},
		"the checkpoint size edited": func(v map[string]interface{}) {
			v["checkpoint"].(map[string]interface{})["mmr_size"] = json.Number("99")
		},
		"a record dropped": func(v map[string]interface{}) {
			records := v["records"].([]interface{})
			v["records"] = records[1:]
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			_, out, err := runReportBuild(t, tampered(t, "tampered", mutate), "--card", "outcome")
			require.ErrorIs(t, err, cli.ErrInput)
			assert.Equal(t, 2, cli.ExitCode(err))
			assert.Contains(t, cli.SafeError(err), "does not verify")
			assert.Contains(t, cli.SafeError(err), "nothing was rendered")
			assert.NoFileExists(t, out)
		})
	}
}

func TestReportBuildRefusesANonResultRoot(t *testing.T) {
	b := newResultBook(t)
	p := b.profile
	disclosed := filepath.Join(t.TempDir(), "published.json")
	_, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", b.capsules[0], "--out", disclosed)
	require.NoError(t, err)
	_, out, err := runReportBuild(t, disclosed, "--card", "outcome")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), `is not a sealed Evidence Result v0: it is a book record of record_type "own_capsule", not "evidence_result"`)
	assert.NoFileExists(t, out)

	undisclosed := filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "bundle", "--profile", p.Name, "--root", b.capsules[0], "--out", undisclosed)
	require.NoError(t, err)
	_, _, err = runReportBuild(t, undisclosed, "--card", "outcome")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), `it is a book record of record_type "own_capsule"`, "a plain bundle still carries the own capsule's header, which names what it is")

	closeID := closeFixture(t, b)
	closeBundle := filepath.Join(t.TempDir(), "close-bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", p.Name, "--root", closeID, "--payloads", "selected", "--out", closeBundle)
	require.NoError(t, err)
	_, _, err = runReportBuild(t, closeBundle, "--card", "outcome")
	assert.Contains(t, cli.SafeError(err), `record header of record_type "close"`)
}

// End to end: a Result that cites an earlier Result record pulls it into the
// disclosed closure, and the report refuses to choose between the two.
func TestReportBuildRefusesABundleCarryingTwoResults(t *testing.T) {
	b := newResultBook(t)
	p := b.profile
	prior, _, err := runResultBuild(t, p, resultDoc(testClaim("claim-1", "met", b.capsules[0])))
	require.NoError(t, err)
	latest, _, err := runResultBuild(t, p, resultDoc(testClaim("claim-1", "met", b.capsules[0]), testClaim("claim-2", "met", prior.RecordID)))
	require.NoError(t, err)
	assert.Contains(t, latest.Cites, prior.RecordID)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", p.Name, "--root", latest.RecordID, "--payloads", "selected", "--out", bundlePath)
	require.NoError(t, err)
	verifyTestBundleFile(t, bundlePath)
	_, out, err := runReportBuild(t, bundlePath, "--card", "outcome")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Equal(t, 2, cli.ExitCode(err))
	assert.Contains(t, cli.SafeError(err), "the bundle carries two Result documents: root "+latest.RecordID+" and record "+prior.RecordID+" (its agent_input)")
	assert.Contains(t, cli.SafeError(err), "nothing was rendered")
	assert.NoFileExists(t, out)
}

func TestReportBuildRefusesABadCardOrPresentation(t *testing.T) {
	_, out, err := runReportBuild(t, sealedResultFixture, "--card", "vibes")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), `--card must be one of attribution, human_role, obligation, outcome, process, quality, settlement (the contract's profile set); got "vibes"`)
	assert.NoFileExists(t, out)
	_, _, err = runReportBuild(t, sealedResultFixture)
	assert.Contains(t, cli.SafeError(err), "--card must be one of")

	cases := map[string]struct {
		block any
		want  string
	}{
		"an extra member":   {map[string]any{"title": "x", "badge": "verified"}, "--presentation must be a JSON object with only producer_display_name, logo_data_url and title"},
		"a remote logo":     {map[string]any{"logo_data_url": "https://example.invalid/logo.png"}, "--presentation logo_data_url must be an inline data:image/ URL"},
		"a data: non-image": {map[string]any{"logo_data_url": "data:text/html,hi"}, "--presentation logo_data_url must be an inline data:image/ URL"},
		"nothing named":     {map[string]any{}, "--presentation names none of"},
		"a non-string":      {map[string]any{"title": 7}, "--presentation must be a JSON object with only producer_display_name, logo_data_url and title"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, out, err := runReportBuild(t, sealedResultFixture, "--card", "outcome", "--presentation", writeTestJSON(t, "p.json", tc.block))
			require.ErrorIs(t, err, cli.ErrInput)
			assert.Contains(t, cli.SafeError(err), tc.want)
			assert.NoFileExists(t, out)
		})
	}
	valid, _ := bookFormBundle(t)
	_, _, err = runReportBuild(t, valid, "--card", "outcome", "--presentation", writeTestJSON(t, "p.json", map[string]any{"logo_data_url": "data:image/png;base64,AAAA"}))
	require.NoError(t, err)

	_, err = invoke(t, "", "report", "build", "--card", "outcome")
	require.ErrorIs(t, err, cli.ErrInput)
	_, _, err = runReportBuild(t, filepath.Join(t.TempDir(), "missing.json"), "--card", "outcome")
	assert.Contains(t, cli.SafeError(err), "input file not found")
}

// --out is create-only: an existing file is refused in one sentence and
// left alone, and the digest is computed before anything is written.
func TestReportBuildRefusesAnExistingOut(t *testing.T) {
	out := filepath.Join(t.TempDir(), "report.html")
	require.NoError(t, os.WriteFile(out, []byte("keep"), 0o600))
	valid, _ := bookFormBundle(t)
	_, err := invoke(t, "", "report", "build", "--bundle", valid, "--card", "outcome", "--out", out)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "--out "+out+" already exists")
	kept, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(kept))
}

// `report cards` prints the cards a report may name, from report.Cards, and
// needs no profile (evidencebook#1243).
func TestReportCardsPrintsTheCardNames(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	out, err := invoke(t, "", "book", "report", "cards")
	require.NoError(t, err, out)
	var got struct {
		Cards []string `json:"cards"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &got), out)
	assert.Equal(t, report.Cards(), got.Cards)
	assert.NotEmpty(t, got.Cards)

	_, err = invoke(t, "", "book", "report", "cards", "extra")
	assert.Error(t, err, "it takes no argument")
}
