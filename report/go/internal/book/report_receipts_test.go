package book

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	stdhtml "html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	viewerreceipt "github.com/action-state-group/actionstate/report/viewer/go/receipt"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// `book report build --receipts` (evidencebook#764): the settlement report
// carries the deals' receipts. The Result is report/go/testdata/settlement-receipts
// (d1:: and, in shared-bundle.json, d2:: claims citing one capsule), the
// receipts are real deal receipts (a deal view fixture) paired to that capsule
// by the caller's file, as a node's settlement-report.sh pairs them.
const (
	settlementDir = "../../testdata/settlement-receipts"
	dealReceipt   = "../../../../plugin/go/testdata/presentation/2-unilateral-receipt/bundle.json"
)

// settlementExchange is the capsule the settlement Result's claims cite.
func settlementExchange(t *testing.T) string {
	t.Helper()
	var root struct {
		Root string `json:"root"`
	}
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(settlementDir, "receipt.json")), &root))
	return root.Root
}

// dealExchangeBundle is a Result whose claim d1:: cites the id dealReceipt is
// rooted at, the exchange that receipt names (and the book's own exchange
// record).
const dealExchangeBundle = "testdata/deal-exchange/bundle.json"

// dealExchange is that id.
func dealExchange(t *testing.T) string {
	t.Helper()
	var root struct {
		Root string `json:"root"`
	}
	require.NoError(t, json.Unmarshal(mustRead(t, dealReceipt), &root))
	return root.Root
}

// receiptsFile writes a --receipts file of entries and returns its path.
func receiptsFile(t *testing.T, entries any) string {
	t.Helper()
	raw, err := json.Marshal(entries)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "receipts.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

// buildSettlement runs `report build` on a settlement bundle (one of
// settlementDir's, or dealExchangeBundle) with args and
// returns the page and the command's output.
func buildSettlement(t *testing.T, bundle string, args ...string) ([]byte, string, error) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// --receipts runs the deal plugin's verify through the capsulectl that
	// launched the book plugin.
	t.Setenv("CAPSULECTL_BIN", filepath.Join(installedCapsulectl(t), "capsulectl"))
	out := filepath.Join(t.TempDir(), "page.html")
	if bundle != dealExchangeBundle {
		bundle = filepath.Join(settlementDir, bundle)
	}
	full := []string{"report", "build", "--bundle", bundle, "--card", "settlement", "--out", out}
	output, err := invoke(t, "", append(full, args...)...)
	if err != nil {
		return nil, output, err
	}
	return mustRead(t, out), output, nil
}

// pageOptions is the render options the page passes to renderEvidenceGraph.
func pageOptions(t *testing.T, page []byte) map[string]any {
	t.Helper()
	m := regexp.MustCompile(`renderEvidenceGraph\(window\.__BUNDLE__, document\.getElementById\("app"\), undefined, (\{.*\})\);`).FindSubmatch(page)
	require.NotNil(t, m, "the page passes render options")
	var options map[string]any
	require.NoError(t, json.Unmarshal(m[1], &options))
	return options
}

func TestACarriedDealReceiptReachesTheSettlementPage(t *testing.T) {
	receipt := mustRead(t, dealReceipt)
	// The bundle is written as an object in the file; the page carries its
	// text as written.
	var object json.RawMessage = receipt
	page, _, err := buildSettlement(t, dealExchangeBundle, "--receipts", receiptsFile(t, []map[string]any{{"exchange_capsule_id": dealExchange(t), "receipt": object}}))
	require.NoError(t, err)
	receipts, ok := pageOptions(t, page)["receipts"].(map[string]any)
	require.True(t, ok)
	require.Len(t, receipts, 1)
	var carried, want map[string]any
	require.NoError(t, json.Unmarshal([]byte(receipts["d1"].(string)), &carried))
	require.NoError(t, json.Unmarshal(receipt, &want))
	assert.Equal(t, want, carried, "d1 carries the receipt bundle")
	// capsule-viewer's receipt modules are in the page, deal-view is not, and
	// each module's stylesheet pin is in the CSP (capsule-viewer#383).
	// (The page runtime still lists the deal view's id among the receipt
	// modules it may open; the deal view's own script is not carried.)
	assert.NotContains(t, string(page), "deal-view.js: the deal page's presentation module")
	for _, kind := range []string{viewerreceipt.Unilateral, viewerreceipt.Seller} {
		module, err := viewerreceipt.Module(kind)
		require.NoError(t, err)
		id, err := viewerreceipt.ID(kind)
		require.NoError(t, err)
		assert.Contains(t, string(page), id)
		for _, pin := range module.StyleSHA256 {
			raw, err := hex.DecodeString(pin)
			require.NoError(t, err)
			assert.Contains(t, string(page), "'sha256-"+base64.StdEncoding.EncodeToString(raw)+"'")
		}
	}

	// The same receipt as a JSON string holding its text is the same page.
	text, err := json.Marshal(string(receipt))
	require.NoError(t, err)
	var asString json.RawMessage = text
	again, _, err := buildSettlement(t, dealExchangeBundle, "--receipts", receiptsFile(t, []map[string]any{{"exchange_capsule_id": dealExchange(t), "receipt": asString}}))
	require.NoError(t, err)
	assert.Equal(t, string(receipts["d1"].(string)), pageOptions(t, again)["receipts"].(map[string]any)["d1"])
}

// A receipt whose deal section does not verify is refused: capsule-cli's
// page gate no longer reads deal sections (rc50, #609), so the deal plugin's
// verify does (evidencebook#735). Here one line of the sealed report is
// edited; the page gate still passes, and deal verify calls it INVALID.
func TestAReceiptWhoseDealSectionFailsIsRefused(t *testing.T) {
	var bundle map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, dealReceipt), &bundle))
	ext, _ := bundle["extensions"].(map[string]any)
	carrier, _ := ext["x-deal-report/v0"].(map[string]any)
	input, _ := carrier["agent_input"].(map[string]any)
	report, _ := input["report"].(map[string]any)
	require.NotNil(t, report, "the fixture carries a sealed standalone report")
	report["did_line"] = "A line nobody sealed."
	_, out, err := buildSettlement(t, dealExchangeBundle, "--receipts", receiptsFile(t, []map[string]any{{"exchange_capsule_id": dealExchange(t), "receipt": bundle}}))
	require.Error(t, err)
	assert.Contains(t, out+err.Error(), "deal verify --bundle calls it INVALID")
	assert.Contains(t, out+err.Error(), "sealed_report_unverified")
}

// A copy that names no exchange is left off the page: the page is written,
// the summary names the deal and says why, and the command exits 11. The
// command the sentence names passes on that same copy, for every kind of
// copy here.
func TestACopyThatNamesNoExchangeExitsCheckedInPart(t *testing.T) {
	const presentation = "../../../../plugin/go/testdata/presentation/"
	for _, copyPath := range []string{
		dealReceipt,
		presentation + "7-receipt-declared-rules/bundle.json",
		presentation + "8-seller-buyer-copy/bundle.json",
		presentation + "9-seller-later-evidence/bundle.json",
		"../../testdata/viewer-receipts/seller-keep.bundle.json",
	} {
		t.Run(filepath.Base(filepath.Dir(copyPath))+"/"+filepath.Base(copyPath), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			capsulectl := filepath.Join(installedCapsulectl(t), "capsulectl")
			t.Setenv("CAPSULECTL_BIN", capsulectl)
			entry := []map[string]any{{"exchange_capsule_id": settlementExchange(t), "receipt": json.RawMessage(mustRead(t, copyPath))}}
			page := filepath.Join(t.TempDir(), "page.html")
			stdout, stderr, err := invokeSplit(t, "report", "build", "--bundle", filepath.Join(settlementDir, "bundle.json"), "--card", "settlement", "--out", page,
				"--receipts", receiptsFile(t, entry), "--require-receipt-state")
			require.Error(t, err)
			assert.Equal(t, 11, cli.ExitCode(err), err.Error())
			const sentence = "this older receipt cannot be carried in a report; saved to a file, it still verifies by itself with `capsulectl deal verify --bundle FILE`"
			assert.Contains(t, stderr, "Receipt not carried for deal d1 (claims[0]), exchange "+settlementExchange(t)+": "+sentence+".")
			var result reportBuildResult
			require.NoError(t, json.Unmarshal([]byte(stdout), &result))
			assert.Equal(t, "written", result.Page)
			require.Len(t, result.ReceiptsNotCarried, 1)
			assert.Equal(t, sentence, result.ReceiptsNotCarried[0].Reason)
			assert.Equal(t, map[string]any{}, pageOptions(t, mustRead(t, page))["receipts"])
			out, err := exec.Command(capsulectl, "deal", "verify", "--bundle", copyPath).CombinedOutput()
			require.NoError(t, err, string(out))
			assert.Contains(t, string(out), `"verdict":"VALID"`)
		})
	}
}

// Without the deal plugin's verify (here a capsulectl that does not exist),
// a carried receipt is refused and the refusal says --receipts needs the
// deal plugin.
func TestAReceiptIsRefusedWhenItsDealVerifyCannotRun(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CAPSULECTL_BIN", filepath.Join(installedCapsulectl(t), "capsulectl"))
	err := dealVerify(mustRead(t, dealReceipt))
	require.NoError(t, err, "the real deal verify, through CAPSULECTL_BIN, calls the receipt VALID")
	t.Setenv("CAPSULECTL_BIN", filepath.Join(t.TempDir(), "no-capsulectl"))
	err = dealVerify(mustRead(t, dealReceipt))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--receipts needs the deal plugin installed")
}

func TestAHeldReceiptAndAnUncitedOneLeaveTheRestAlone(t *testing.T) {
	page, output, err := buildSettlement(t, "bundle.json", "--receipts", receiptsFile(t, []map[string]any{
		{"exchange_capsule_id": settlementExchange(t), "held": true},
		{"exchange_capsule_id": "an-exchange-outside-the-window", "held": true},
	}))
	require.NoError(t, err)
	receipts := pageOptions(t, page)["receipts"].(map[string]any)
	held, present := receipts["d1"]
	assert.True(t, present)
	assert.Nil(t, held, "held by policy is a null entry")
	assert.Len(t, receipts, 1, "the uncited receipt is not on the page")
	assert.NotContains(t, string(page), "an-exchange-outside-the-window")
	assert.Equal(t, []string{"an-exchange-outside-the-window"}, ignoredReceipts(t, output), "the build output names the receipt that reached no deal")
}

func TestANotClosedEntryIsAnEntryAndOnlyOneStateAnEntry(t *testing.T) {
	page, _, err := buildSettlement(t, "bundle.json", "--receipts", receiptsFile(t, []map[string]any{{"exchange_capsule_id": settlementExchange(t), "not_closed": true}}))
	require.NoError(t, err)
	receipts := pageOptions(t, page)["receipts"].(map[string]any)
	_, present := receipts["d1"]
	assert.True(t, present, "a deal not closed is an entry, never a missing one")

	refused := func(entry map[string]any, want string) {
		t.Helper()
		_, _, err := buildSettlement(t, "bundle.json", "--receipts", receiptsFile(t, []map[string]any{entry}))
		require.Error(t, err)
		assert.ErrorContains(t, err, want)
	}
	refused(map[string]any{"exchange_capsule_id": settlementExchange(t), "not_closed": true, "held": true}, "exactly one of them")
	refused(map[string]any{"exchange_capsule_id": settlementExchange(t), "not_closed": true, "receipt": json.RawMessage(mustRead(t, dealReceipt))}, "exactly one of them")
	refused(map[string]any{"exchange_capsule_id": settlementExchange(t), "notclosed": true}, "is not one of")
}

// evidencebook#2440: --require-receipt-state turns a deal with no receipt
// state into a refusal before any page is written, and leaves a complete
// file, a receipt outside the window, and a build without the flag alone.
func TestRequireReceiptStateRefusesADealWithNoStateBeforeAnyPageIsWritten(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CAPSULECTL_BIN", filepath.Join(installedCapsulectl(t), "capsulectl"))
	build := func(entries any, args ...string) (string, error) {
		out := filepath.Join(t.TempDir(), "page.html")
		full := []string{"report", "build", "--bundle", filepath.Join(settlementDir, "bundle.json"), "--card", "settlement", "--out", out}
		if entries != nil {
			full = append(full, "--receipts", receiptsFile(t, entries))
		}
		output, err := invoke(t, "", append(full, args...)...)
		if err != nil {
			_, statErr := os.Stat(out)
			assert.True(t, os.IsNotExist(statErr), "a refused build writes no page")
		}
		return output, err
	}
	// The only receipt is mis-keyed: d1 has no state.
	_, err := build([]map[string]any{{"exchange_capsule_id": "a-node-capsule-no-claim-cites", "held": true}}, "--require-receipt-state")
	require.Error(t, err)
	assert.ErrorContains(t, err, "1 deal(s) on the page have no receipt state")
	assert.ErrorContains(t, err, "deal d1 (claims[0])")
	// An empty list leaves every deal with no state.
	_, err = build([]map[string]any{}, "--require-receipt-state")
	require.Error(t, err)
	assert.ErrorContains(t, err, "deal d1 (claims[0])")
	// The same file without the flag is the page that reads "not carried".
	_, err = build([]map[string]any{{"exchange_capsule_id": "a-node-capsule-no-claim-cites", "held": true}})
	require.NoError(t, err)
	// A complete file, with a receipt outside the window beside it, passes.
	output, err := build([]map[string]any{{"exchange_capsule_id": settlementExchange(t), "not_closed": true}, {"exchange_capsule_id": "outside-the-window", "held": true}}, "--require-receipt-state")
	require.NoError(t, err)
	assert.Equal(t, []string{"outside-the-window"}, ignoredReceipts(t, output))
	// It names no receipts file: nothing to require.
	_, err = build(nil, "--require-receipt-state")
	require.Error(t, err)
	assert.ErrorContains(t, err, "--require-receipt-state needs --receipts")
}

// ignoredReceipts reads the ignored_receipts the build reports.
func ignoredReceipts(t *testing.T, output string) []string {
	t.Helper()
	var result struct {
		Ignored []string `json:"ignored_receipts"`
	}
	require.NoError(t, json.Unmarshal([]byte(output), &result), output)
	return result.Ignored
}

func TestWithoutReceiptsThePageCarriesNone(t *testing.T) {
	page, _, err := buildSettlement(t, "bundle.json")
	require.NoError(t, err)
	assert.NotContains(t, string(page), `"receipts":`, "nothing carried by default")
}

func TestReceiptsFlagRefusals(t *testing.T) {
	good := mustRead(t, dealReceipt)
	entry := map[string]any{"exchange_capsule_id": dealExchange(t), "receipt": json.RawMessage(good)}
	refused := func(bundle, file, want string, extra ...string) {
		t.Helper()
		_, output, err := buildSettlement(t, bundle, append([]string{"--receipts", file}, extra...)...)
		require.Error(t, err)
		assert.Contains(t, output+err.Error(), want)
	}
	text := func(s string) string {
		path := filepath.Join(t.TempDir(), "receipts.json")
		require.NoError(t, os.WriteFile(path, []byte(s), 0o600))
		return path
	}
	refused("bundle.json", text(`not json`), "--receipts must be a JSON list")
	refused("bundle.json", text(`[{"exchange_capsule_id":"x","held":true,"bogus":1}]`), "--receipts must be a JSON list")
	refused("bundle.json", text(`[{"held":true}]`), "has no exchange_capsule_id")
	refused("bundle.json", text(`[] []`), "one JSON list")
	refused("bundle.json", text(`null`), "it is not a list")
	refused("bundle.json", text(`{"exchange_capsule_id":"x","held":true}`), "it is not a list")
	// A field written twice cannot turn a held receipt into a carried one.
	refused("bundle.json", text(`[{"exchange_capsule_id":"`+settlementExchange(t)+`","held":true,"held":false,"receipt":`+string(good)+`}]`), `the key "held" is written twice`)
	refused("bundle.json", text(`[{"exchange_capsule_id":"x","Held":true,"held":false}]`), `the key "Held" is not one of`)
	// Go folds a long s (U+017F) onto s, so these two keys would both fill exchange_capsule_id.
	refused("bundle.json", text(`[{"exchange_capsule_id":"A","exchange_cap\u017fule_id":"B","held":true}]`), "is not one of")
	refused("bundle.json", text(`[{"exchange_capsule_id":"a","exchange_capsule_id":"b","held":true}]`), "is written twice")
	refused("bundle.json", text(`[null]`), "it is not an object")
	refused(dealExchangeBundle, receiptsFile(t, []map[string]any{entry, entry}), "is given more than once")
	refused("bundle.json", receiptsFile(t, []map[string]any{{"exchange_capsule_id": settlementExchange(t)}}), "exactly one of them")
	refused("shared-bundle.json", receiptsFile(t, []map[string]any{{"exchange_capsule_id": settlementExchange(t), "held": true}}), "more than one deal cite")
	// A bundle that is no deal receipt is refused: no receipt module would draw it.
	refused("bundle.json", receiptsFile(t, []map[string]any{{"exchange_capsule_id": settlementExchange(t), "receipt": json.RawMessage(mustRead(t, filepath.Join(settlementDir, "receipt.json")))}}), "is not one the page's receipt modules")
	refused(dealExchangeBundle, receiptsFile(t, []map[string]any{entry}), "--permalink cannot be used with --receipts", "--permalink")
	refused(dealExchangeBundle, receiptsFile(t, []map[string]any{entry}), "--diagnostic cannot be used with --receipts", "--diagnostic")
}

// An x-deal-v1 deal's bundle seals no Result, so `book report build` refuses
// it before verifying anything (evidencebook#767: capsulectl pinned a report
// module older than that refusal).
func TestReportBuildRefusesAnXDealV1Bundle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var bundle map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(settlementDir, "bundle.json")), &bundle))
	extensions, _ := bundle["extensions"].(map[string]any)
	if extensions == nil {
		extensions = map[string]any{}
	}
	extensions["x-deal-v1"] = map[string]any{"sealed_report": "c"}
	bundle["extensions"] = extensions
	raw, err := json.Marshal(bundle)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "bundle.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	out := filepath.Join(t.TempDir(), "page.html")
	output, err := invoke(t, "", "report", "build", "--bundle", path, "--card", "settlement", "--out", out)
	require.Error(t, err)
	assert.Contains(t, output+err.Error(), "x-deal-v1")
	assert.Contains(t, output+err.Error(), "v1 deal report")
	_, statErr := os.Stat(out)
	assert.True(t, os.IsNotExist(statErr), "no page was written")
}

// virtualFrames runs each animation frame callback on a 16 ms timer, which
// the virtual clock of a --virtual-time-budget render always reaches.
const virtualFrames = `window.requestAnimationFrame=function(cb){return setTimeout(function(){cb(performance.now())},16)};` +
	`window.cancelAnimationFrame=function(id){clearTimeout(id)};`

// clickedReceiptText renders page in headless Chrome after clicking the first
// "Open receipt" control, and returns the document's visible text. The click is
// a test-only script; with EVIDENCEBOOK_CHROME unset the test is skipped.
func clickedReceiptText(t *testing.T, page []byte) string {
	t.Helper()
	chrome := os.Getenv("EVIDENCEBOOK_CHROME")
	if chrome == "" {
		t.Skip("EVIDENCEBOOK_CHROME is not set; the receipt control is drawn and opened by the page's runtime in a browser")
	}
	click := `setTimeout(function(){var b=document.querySelector('[data-receipt="open"]');if(b)b.click();},3000);`
	// Every claim is listed (depth L2), and the click is added: both change
	// the page's scripts, whose hashes the content security policy pins, so
	// the policy is dropped from this render-only copy, as the reason test does.
	require.Contains(t, string(page), `{"audience":"*"`)
	html := strings.Replace(string(page), `{"audience":"*"`, `{"audience":"*","depth":"L2"`, 1)
	html = regexp.MustCompile(`<meta http-equiv="Content-Security-Policy"[^>]*>`).ReplaceAllString(html, "")
	html = strings.Replace(html, "</body>", "<script>"+click+"</script></body>", 1)
	// --dump-dom takes the document when the virtual time budget runs out,
	// and frames do not follow the virtual clock: on a busy machine the budget
	// can end before the next real frame. The page's banner and the carried
	// receipt's check are drawn on the frame after render (capsule-viewer
	// f9fff24b, #492), so this copy delivers frames on the virtual clock, in
	// the order they were asked for. The viewer's own browser tests hold its
	// frame timing (capsule-viewer ts/test/banner-frame-browser.test.ts).
	require.Contains(t, html, "<head>")
	html = strings.Replace(html, "<head>", "<head><script>"+virtualFrames+"</script>", 1)
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, []byte(html), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--no-sandbox",
		"--use-mock-keychain", "--password-store=basic", "--user-data-dir="+filepath.Join(dir, "profile"), "--disable-dev-shm-usage", "--window-size=1280,1000", "--virtual-time-budget=30000",
		"--dump-dom", "file://"+file)
	cmd.Stdin = nil
	out, err := cmd.Output()
	if err != nil && !strings.HasSuffix(strings.TrimSpace(string(out)), "</html>") {
		require.NoError(t, err, "headless Chrome")
	}
	text := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(regexp.MustCompile(`(?s)<(script|style)\b.*?</(script|style)>`).ReplaceAllString(string(out), ""), "\n")
	return strings.Join(strings.Fields(stdhtml.UnescapeString(text)), " ")
}

// capsule-viewer's receipt module, in a real browser, opens the carried
// receipt under the claim of its deal and verifies it (the page checks the
// copy's standalone report itself, capsule-viewer#398), and a receipt the
// share policy holds reads as held: Sherlock2's settled sentence, not "no
// record".
func TestTheBrowserOpensACarriedReceiptAndReadsAHeldOne(t *testing.T) {
	carried, _, err := buildSettlement(t, dealExchangeBundle, "--receipts", receiptsFile(t, []map[string]any{{"exchange_capsule_id": dealExchange(t), "receipt": json.RawMessage(mustRead(t, dealReceipt))}}))
	require.NoError(t, err)
	text := clickedReceiptText(t, carried)
	assert.Contains(t, text, "Close receipt", "the control opened")
	assert.Contains(t, text, "Checked in this browser by the page's verifier", "the receipt module drew the carried receipt with its top line")
	assert.Contains(t, text, "Shared copy", "carried in a report, the owner's copy reads as a shared copy")
	assert.Contains(t, text, "Nothing from their side is in this receipt.", "at the strength the receipt has: the other side's record is not in it")
	assert.NotContains(t, text, "This page has no viewer for this kind of receipt")
	assert.Contains(t, text, "This page checked it itself: signed by the deal's last step, matching its Capsule, and made at this deal's checkpoint.", "the page says it checked the copy's standalone report itself (capsule-viewer#410)")
	assert.NotContains(t, text, "This page did not check the signature itself", "no line credits capsulectl with a check the page made")
	// Nine, not ten: the bundle digest is shown as a value and not counted as passed (actionstate#4013).
	assert.Contains(t, text, "9 of 9 checks passed · 6 top-level records", "the page verified the receipt bundle it carries")
	assert.NotContains(t, text, "Receipt not carried with this page")

	held, _, err := buildSettlement(t, dealExchangeBundle, "--receipts", receiptsFile(t, []map[string]any{{"exchange_capsule_id": dealExchange(t), "held": true}}))
	require.NoError(t, err)
	assert.Contains(t, clickedReceiptText(t, held), "The holder's disclosure policy keeps this receipt off this page.")

	notClosed, _, err := buildSettlement(t, dealExchangeBundle, "--receipts", receiptsFile(t, []map[string]any{{"exchange_capsule_id": dealExchange(t), "not_closed": true}}))
	require.NoError(t, err)
	closedText := clickedReceiptText(t, notClosed)
	assert.Contains(t, closedText, "No receipt: this deal had not closed when this page was built.", "Sherlock2's locked line (capsule-viewer#358), not the built-wrong one")
	assert.NotContains(t, closedText, "Receipt not carried with this page")

	none, _, err := buildSettlement(t, dealExchangeBundle, "--receipts", receiptsFile(t, []map[string]any{}))
	require.NoError(t, err)
	assert.Contains(t, clickedReceiptText(t, none), "Receipt not carried with this page.")
}

// deal verify's INCOMPLETE is admitted only for a producer selection: interval
// coverage withheld as selection_not_checkable and nothing else unmet, with
// the deal section read and passing (evidencebook#870's narrow exception).
func TestDealVerifyAdmitsOnlyAProducerSelection(t *testing.T) {
	pass := claimStatus{Status: "pass", Findings: []string{}}
	selection := claimStatus{Status: "withheld", Findings: []string{"selection_not_checkable"}}
	base := func() dealVerifyResult {
		r := dealVerifyResult{Verdict: "INCOMPLETE", GraphClosure: pass, IntervalCoverage: selection, PerRecordMembership: pass, Checkpoint: pass, ProducerSignatures: pass}
		r.Extensions = []dealVerifyExtension{{Kind: "producer-key/v1", Status: "uninterpreted"}, {Kind: "x-deal-v0", Status: "pass"}}
		return r
	}
	assert.True(t, base().producerSelection())
	earlier := base()
	earlier.IntervalCoverage.Findings = []string{"selection_not_checkable", "checkpoint_earlier_form"}
	earlier.PerRecordMembership.Findings = []string{"checkpoint_earlier_form"}
	earlier.Checkpoint.Findings = []string{"checkpoint_earlier_form"}
	earlier.Extensions = append(earlier.Extensions, dealVerifyExtension{Kind: "x-cadence-witness/v0", Status: "pass", Findings: []string{"checkpoint_earlier_form"}})
	assert.True(t, earlier.producerSelection(), "an older log's receipt")

	cases := map[string]func(*dealVerifyResult){
		"INVALID":                func(r *dealVerifyResult) { r.Verdict = "INVALID" },
		"other coverage finding": func(r *dealVerifyResult) { r.IntervalCoverage.Findings = []string{"range_proof_missing"} },
		"two coverage findings":  func(r *dealVerifyResult) { r.IntervalCoverage.Findings = []string{"selection_not_checkable", "x"} },
		"only the earlier form":  func(r *dealVerifyResult) { r.IntervalCoverage.Findings = []string{"checkpoint_earlier_form"} },
		"graph closure":          func(r *dealVerifyResult) { r.GraphClosure.Status = "fail" },
		"membership":             func(r *dealVerifyResult) { r.PerRecordMembership.Status = "fail" },
		"checkpoint":             func(r *dealVerifyResult) { r.Checkpoint.Status = "fail" },
		"signatures":             func(r *dealVerifyResult) { r.ProducerSignatures.Status = "fail" },
		"deal section failed":    func(r *dealVerifyResult) { r.Extensions[1].Status = "fail" },
		"no deal section read":   func(r *dealVerifyResult) { r.Extensions = r.Extensions[:1] },
		"deal section passes with a finding": func(r *dealVerifyResult) {
			r.Extensions[1].Findings = []string{"unchecked_thing"}
		},
		"a reader claim not shown": func(r *dealVerifyResult) {
			r.ReaderClaims = append(r.ReaderClaims, struct {
				Status   string   `json:"status"`
				Findings []string `json:"findings"`
			}{"not_shown", []string{"sale_not_shown"}})
		},
		"a reader claim passing with a finding": func(r *dealVerifyResult) {
			r.ReaderClaims = append(r.ReaderClaims, struct {
				Status   string   `json:"status"`
				Findings []string `json:"findings"`
			}{"pass", []string{"x"}})
		},
		"another extension not passing": func(r *dealVerifyResult) {
			r.Extensions = append(r.Extensions, dealVerifyExtension{Kind: "x-deal-sale/v0", Status: "not_shown"})
		},
		"a composed member": func(r *dealVerifyResult) {
			r.Extensions = append(r.Extensions, dealVerifyExtension{Kind: "composed/v1", Status: "pass", Composed: json.RawMessage(`{"status":"pass"}`)})
		},
	}
	for name, change := range cases {
		r := base()
		change(&r)
		assert.False(t, r.producerSelection(), name)
	}
}

// A Mesh node's receipt, a producer selection that deal verify calls
// INCOMPLETE, passes the real deal verify's check; the same receipt with a
// record changed after it was sealed does not (report/go/testdata/viewer-receipts).
func TestDealVerifyTakesAMeshProducerSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CAPSULECTL_BIN", filepath.Join(installedCapsulectl(t), "capsulectl"))
	mesh := mustRead(t, "../../testdata/viewer-receipts/mesh-payer.bundle.json")
	require.NoError(t, dealVerify(mesh))

	var bundle map[string]any
	require.NoError(t, json.Unmarshal(mesh, &bundle))
	bundle["records"].([]any)[0].(map[string]any)["timestamp"] = "2001-01-01T00:00:00Z"
	tampered, err := json.Marshal(bundle)
	require.NoError(t, err)
	assert.Error(t, dealVerify(tampered))
}

// evidencebook#2481: the node's no_deal and refused entries.
func TestNoDealAndRefusedEntries(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CAPSULECTL_BIN", filepath.Join(installedCapsulectl(t), "capsulectl"))
	id := settlementExchange(t)
	build := func(entry map[string]any, args ...string) ([]byte, error) {
		page, _, err := buildSettlement(t, "bundle.json", append([]string{"--receipts", receiptsFile(t, []map[string]any{entry})}, args...)...)
		return page, err
	}
	page, err := build(map[string]any{"exchange_capsule_id": id, "no_deal": true, "reason": "served"}, "--require-receipt-state")
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"state": "unsealed", "reason": "served"}, pageOptions(t, page)["receipts"].(map[string]any)["d1"])

	refused := map[string]any{"exchange_capsule_id": id, "refused": "padding"}
	_, err = build(refused, "--require-receipt-state")
	assert.ErrorContains(t, err, "padding")
	_, err = build(refused, "--require-receipt-state", "--accept-refused-receipt", id, "--accept-refused-receipt", id)
	assert.NoError(t, err)
	_, err = build(refused, "--accept-refused-receipt", id)
	assert.ErrorContains(t, err, "needs --receipts and --require-receipt-state")

	for want, entry := range map[string]map[string]any{
		"reason comes only with no_deal":             {"exchange_capsule_id": id, "held": true, "reason": "served"},
		`"paid", "missed", "served" or "no_invoice"`: {"exchange_capsule_id": id, "no_deal": true, "reason": "other"},
	} {
		_, err := build(entry)
		assert.ErrorContains(t, err, want)
	}
}
