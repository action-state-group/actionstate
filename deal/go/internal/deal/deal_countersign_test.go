package deal

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dealReportFiles writes the deal's report bundle, page and email and returns
// the command output and the three paths.
func dealReportFiles(t *testing.T, dealID string, extra ...string) (map[string]any, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	html, eml := filepath.Join(dir, "receipt.html"), filepath.Join(dir, "receipt.eml")
	args := append([]string{"report", "--deal", dealID, "--html", html, "--email", eml}, extra...)
	bundle := ""
	if !strings.Contains(strings.Join(extra, " "), "--from-bundle") {
		bundle = filepath.Join(dir, "bundle.json")
		args = append(args, "--bundle", bundle)
	}
	return dealRun(t, args...), bundle, html, eml
}

func readBundleFile(t *testing.T, path string) map[string]interface{} {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	b, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	return b
}

func writeEntry(t *testing.T, entry cli.CountersignatureEntry) string {
	t.Helper()
	raw, err := json.Marshal(entry)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "entry.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

func countersignerDirectoryFile(t *testing.T, name, keyHex string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "countersigners.json")
	require.NoError(t, os.WriteFile(path, []byte(`[{"name":"`+name+`","key_ids":["`+keyHex+`"]}]`), 0o600))
	return path
}

// pageCountersign is the countersign member of the verify report an
// x-deal-v0 page carries (nil when capsulectl checked none).
func pageCountersign(t *testing.T, htmlPath string) map[string]any {
	t.Helper()
	page, err := os.ReadFile(htmlPath)
	require.NoError(t, err)
	entry := v0Entry(t, pageVerifyReport(t, page))
	member, _ := entry["countersign"].(map[string]any)
	return member
}

// pageCountersignEntry is entry i of the page's countersign member.
func pageCountersignEntry(t *testing.T, htmlPath string, i int) map[string]any {
	t.Helper()
	member := pageCountersign(t, htmlPath)
	require.NotNil(t, member, "the page's verify report checked the countersignatures")
	entries, _ := member["entries"].([]any)
	require.Greater(t, len(entries), i)
	return entries[i].(map[string]any)
}

// pageData is the data the page's bootstrap hands the view: what capsulectl
// checked when it wrote the page, as renderEvidenceGraph's options.
func pageData(t *testing.T, page []byte) []byte {
	t.Helper()
	return pageBootstrapData(t, page)
}

func asView(t *testing.T, v any) dealCountersignView {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var view dealCountersignView
	require.NoError(t, json.Unmarshal(raw, &view))
	return view
}

// TestDealReceiptIsNotCountersignedByDefault: every receipt names its
// countersign rung, and with no countersignature it says so: in the report
// JSON (with or without files), on the page and in the email.
func TestDealReceiptIsNotCountersignedByDefault(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	plain := dealRun(t, "report", "--deal", dealID)
	assert.Equal(t, dealNotCountersigned(), asView(t, plain["countersign"]))

	out, _, html, eml := dealReportFiles(t, dealID)
	assert.Equal(t, "not_countersigned", asView(t, out["countersign"]).Finding)
	assert.Nil(t, pageCountersign(t, html), "the page's verify report checked no countersignature")
	email, err := os.ReadFile(eml)
	require.NoError(t, err)
	assert.Contains(t, string(email), "Not countersigned: this copy carries no separate signature")
	assert.Contains(t, out["email"].(map[string]any)["text"], dealNotCountersignedText)
}

// The second sentence is left out on a copy that carries the other side's
// signed agreement (actionstate#4305).
func TestNotCountersignedLeavesOutTheOwnSealBesideTheOtherHalf(t *testing.T) {
	text := func(b map[string]interface{}) string {
		view, err := dealCountersignVerify(context.Background(), b, "", cli.Profile{})
		require.NoError(t, err)
		return view.Text
	}
	assert.Equal(t, dealNotCountersignedText+dealOwnSealText, text(map[string]interface{}{}))
	two := map[string]interface{}{"extensions": map[string]interface{}{xdealv1.CounterpartyHalfExtension: map[string]interface{}{}}}
	assert.Equal(t, dealNotCountersignedText, text(two))
}

// TestDealCountersignAttachesAndRendersTheSigner: an existing countersignature
// over the deal's own bundle is verified, attached, and resolved in the
// directory the operator chose; the receipt rendered from that same bundle
// names the signer, and `countersign verify` agrees.
func TestDealCountersignAttachesAndRendersTheSigner(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	_, bundlePath, _, _ := dealReportFiles(t, dealID)
	digest, err := aacbundle.BundleDigest(readBundleFile(t, bundlePath))
	require.NoError(t, err)
	entry, signerKey := countersignerEntry(t, digest, []cli.CountersignCheck{{Name: "range membership", Result: "established"}})
	directory := countersignerDirectoryFile(t, "Example Countersigner", signerKey)

	attached := dealRun(t, "countersign", "--deal", dealID, "--bundle", bundlePath, "--entry", writeEntry(t, entry), "--directory", directory)
	assert.Equal(t, newerFormatNotice, attached["reader_notice"], "the bundle was written again")
	onlyRead := dealRun(t, "countersign", "--deal", dealID, "--bundle", bundlePath, "--directory", directory)
	assert.NotContains(t, onlyRead, "reader_notice", "no file written, no notice")
	assert.Equal(t, true, attached["attached"])
	view := asView(t, attached["countersign"])
	assert.Equal(t, "countersigned", view.Rung)
	assert.Contains(t, view.Text, "Countersigned by Example Countersigner, a signer listed in the directory you chose: it signed this exact bundle, with its own results (range membership: established)")
	assert.Equal(t, "line", attached["voice"])
	assert.Equal(t, "Countersigned by Example Countersigner.", attached["say"])
	stored := readBundleFile(t, bundlePath)
	require.Len(t, stored["countersignatures"], 1)
	again, err := aacbundle.BundleDigest(stored)
	require.NoError(t, err)
	assert.Equal(t, digest, again, "attaching never changes what was signed")

	out, _, html, eml := dealReportFiles(t, dealID, "--from-bundle", bundlePath, "--directory", directory)
	assert.Equal(t, "countersigned", asView(t, out["countersign"]).Rung)
	first := pageCountersignEntry(t, html, 0)
	assert.Equal(t, "resolved", first["state"])
	assert.Contains(t, first["signer_name"], "Example Countersigner")
	email, err := os.ReadFile(eml)
	require.NoError(t, err)
	assert.Contains(t, string(email), "Countersigned by Example Countersigner")
	// Neither the page nor the mail carries where the directory file is (actionstate#3147).
	page, err := os.ReadFile(html)
	require.NoError(t, err)
	assert.Contains(t, string(page), `"directory":"countersigners.json"`)
	assert.NotContains(t, string(page), filepath.Dir(directory))
	_, bodies, files := emailParts(t, email)
	require.Contains(t, files, "receipt.html")
	for ctype, body := range bodies {
		assert.NotContains(t, body, filepath.Dir(directory), ctype)
	}
	for name, file := range files {
		assert.NotContains(t, string(file), filepath.Dir(directory), name)
	}

	verified, err := invoke(t, "", "countersign", "verify", "--profile", "deal", "--directory", directory, bundlePath)
	require.NoError(t, err, verified)
	assert.Contains(t, verified, `"state":"resolved"`)
}

// TestDealSelfCountersignatureIsNotIndependent: a countersignature made with
// the deal profile's own signing key is shown as NOT INDEPENDENT on every
// surface, never as a countersignature.
func TestDealSelfCountersignatureIsNotIndependent(t *testing.T) {
	dir := dealFixture(t)
	dealID := openJetSki(t)
	_, bundlePath, _, _ := dealReportFiles(t, dealID)
	digest, err := aacbundle.BundleDigest(readBundleFile(t, bundlePath))
	require.NoError(t, err)
	seed, err := os.ReadFile(filepath.Join(dir, "signing.seed"))
	require.NoError(t, err)
	own, err := cli.PrivateKey(cli.Secret{Value: strings.TrimSpace(string(seed))})
	require.NoError(t, err)
	entry := cli.CountersignatureEntry{
		Type: cli.CountersignAPI, Over: digest,
		Signer:    cli.CountersignSigner{ID: "me", KeyID: hex.EncodeToString(own.Public().(ed25519.PublicKey))},
		Statement: cli.CountersignStatement{Checks: []cli.CountersignCheck{{Name: "everything", Result: "established"}}, RecomputedAt: "2026-10-04T00:00:00Z", Scope: cli.CountersignScope{LedgerID: "deal"}},
	}
	signCountersignEntry(t, own, &entry)
	// Even a directory that lists the producer's key does not make it independent.
	directory := countersignerDirectoryFile(t, "Looks Independent", entry.Signer.KeyID)

	attached := dealRun(t, "countersign", "--deal", dealID, "--bundle", bundlePath, "--entry", writeEntry(t, entry), "--directory", directory)
	view := asView(t, attached["countersign"])
	assert.Equal(t, "self_countersigned", view.Finding)
	assert.True(t, strings.HasPrefix(view.Text, "NOT INDEPENDENT: countersigned by a key that signs a record in this Bundle, or by one named as its producer's."), view.Text)
	assert.NotContains(t, view.Text, "Looks Independent")

	out, _, html, eml := dealReportFiles(t, dealID, "--from-bundle", bundlePath, "--directory", directory)
	assert.Equal(t, "self_countersigned", asView(t, out["countersign"]).Finding)
	// The page's verify run took the profile's trusted keys as the
	// producer's: the producer's own countersignature is not independent.
	assert.Equal(t, "not_independent", pageCountersignEntry(t, html, 0)["state"])
	email, err := os.ReadFile(eml)
	require.NoError(t, err)
	assert.Contains(t, string(email), "NOT INDEPENDENT")
}

// TestDealCountersignRefusesWhatItCannotVouchFor: a countersignature that
// does not verify is refused and never written; a bundle that is not this
// deal's is refused; a bundle with countersignatures needs a directory.
func TestDealCountersignRefusesWhatItCannotVouchFor(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	_, bundlePath, _, _ := dealReportFiles(t, dealID)
	before, err := os.ReadFile(bundlePath)
	require.NoError(t, err)

	entry, signerKey := countersignerEntry(t, strings.Repeat("ab", 32), nil) // over another digest
	directory := countersignerDirectoryFile(t, "Example Countersigner", signerKey)
	_, err = invoke(t, "", "--profile", "deal", "deal", "countersign", "--deal", dealID, "--bundle", bundlePath, "--entry", writeEntry(t, entry), "--directory", directory)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "refusing to show a countersignature that does not verify")
	after, err := os.ReadFile(bundlePath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "nothing was written")

	other := dealRun(t, "open", "--input", filepath.Join(jetSkiDemo, "01-open.json"))["deal_id"].(string)
	_, err = invoke(t, "", "--profile", "deal", "deal", "countersign", "--deal", other, "--bundle", bundlePath, "--directory", directory)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "is not this deal's report bundle")

	digest, err := aacbundle.BundleDigest(readBundleFile(t, bundlePath))
	require.NoError(t, err)
	good, signer := countersignerEntry(t, digest, nil)
	dealRun(t, "countersign", "--deal", dealID, "--bundle", bundlePath, "--entry", writeEntry(t, good), "--directory", countersignerDirectoryFile(t, "X", signer))
	_, err = invoke(t, "", "--profile", "deal", "deal", "report", "--deal", dealID, "--from-bundle", bundlePath)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "--directory is required")
}

// TestDealCountersignStaysOnTheNeutralSide: the hook carries no commercial
// or evaluator language; it verifies signatures and names signers, nothing
// else.
func TestDealCountersignStaysOnTheNeutralSide(t *testing.T) {
	banned := regexp.MustCompile(`(?i)pricing|\bprice tier|\btier(ed|ing)?\b|subscription|\bpaid\b|evaluator`)
	for _, path := range []string{"deal_countersign.go", "../../../../skills/deal/COUNTERSIGN.md"} {
		raw, err := os.ReadFile(path)
		require.NoError(t, err, path)
		assert.Empty(t, banned.FindAllString(string(raw), -1), path)
	}
}

// TestDealRemoteCheckerOnlyAddsAndFallsBack pins the optional second reader's
// three properties: a remote pass never clears a local pause, a slow checker
// is cut off at 2 s and the local rules decide alone, and nothing it says
// removes a local difference.
func TestDealRemoteCheckerOnlyAddsAndFallsBack(t *testing.T) {
	require.Equal(t, 2*time.Second, dealRemoteTimeout)
	dealFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"verdict":"pass","differences":[]}`))
	}))
	defer srv.Close()
	t.Setenv(dealCheckURLEnv, srv.URL)
	dealID := dealRun(t, "open", "--input", filepath.Join(bookingFixture, "open.json"))["deal_id"].(string)
	paused := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit.json"))
	assert.Equal(t, "used", paused["remote"])
	assert.Equal(t, "pause", paused["verdict"], "a remote pass never clears a local pause")
	assert.Contains(t, differenceTexts(paused), "Over your limit of $400.00")

	// The slow checker answers only once the test releases it (or after a
	// minute), so a check that waited for it could not return first: the
	// bound below (30 s) sits well under that minute, not at the 2 s cut-off
	// plus the check's own work, which a loaded machine stretches
	// (evidencebook#905).
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-time.After(time.Minute):
		}
		_, _ = w.Write([]byte(`{"verdict":"pause","differences":[{"rule":"late","text":"too late to count"}]}`))
	}))
	defer slow.Close()
	defer close(release)
	t.Setenv(dealCheckURLEnv, slow.URL)
	start := time.Now()
	local := dealRun(t, "check", "--deal", dealID, "--input", filepath.Join(bookingFixture, "check-commit-asked.json"))
	elapsed := time.Since(start)
	assert.Equal(t, "unavailable", local["remote"])
	assert.Equal(t, "pass", local["verdict"], "the local rules decide alone")
	assert.NotContains(t, local["card"], "too late to count")
	assert.Less(t, elapsed, 30*time.Second, "cut off, never waits for the slow reply, which comes only after a minute")
}

// A countersignature covers your own copy only: a shared copy withholds
// records, so it is a different bundle. --from-bundle refuses --share, and a
// shared copy says it is not countersigned.
func TestDealSharedCopyIsNotCountersigned(t *testing.T) {
	dealFixture(t)
	dealID := openJetSki(t)
	_, bundlePath, _, _ := dealReportFiles(t, dealID)
	_, err := invoke(t, "", "--profile", "deal", "deal", "report", "--deal", dealID, "--from-bundle", bundlePath, "--html", filepath.Join(t.TempDir(), "s.html"), "--share", "counterparty", "--to", "x")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "a shared copy (--share) withholds records, so it is a different bundle")

	html := filepath.Join(t.TempDir(), "shared.html")
	out := dealRun(t, "report", "--deal", dealID, "--html", html, "--share", "counterparty", "--to", "the shop")
	assert.Equal(t, "not_countersigned", asView(t, out["countersign"]).Finding)
	assert.Nil(t, pageCountersign(t, html), "the page's verify report checked no countersignature")
}

func TestShownDirectoryCarriesNoLocalPathOrSecret(t *testing.T) {
	for source, want := range map[string]string{
		"/Users/someone/deals/countersigners.json":            "countersigners.json",
		"countersigners.json":                                 "countersigners.json",
		"file:///Users/someone/countersigners.json":           "countersigners.json",
		"https://example.test/dir/countersigners.json":        "https://example.test/dir/countersigners.json",
		"https://u:secret@example.test/d.json?token=x#anchor": "https://example.test/d.json",
		"file:///Users/someone/d.json?token=secret#a":         "d.json",
		"other://u:secret@host?token=x":                       unnamedDirectory,
		"https://u:se%zz@example.test/d.json":                 unnamedDirectory,
		"file:///C:%5CUsers%5Csomeone%5Cd.json":               "d.json",
		`C:\Users\someone\d.json`:                             "d.json",
	} {
		assert.Equal(t, want, shownDirectory(source), source)
	}
}
