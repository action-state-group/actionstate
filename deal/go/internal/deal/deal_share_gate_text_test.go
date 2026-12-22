package deal

import (
	"bytes"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/receipt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderCall starts the options call emitter.BuildOfflineHTML writes.
const renderCall = `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, `

// The gates read a page's text and data, never its code (capsule-cli#247):
// a refreshed runtime, module or stylesheet whose own strings hold the
// spending limit as money ("$8.00") does not trip the share, and the same
// money in the page's data, or a card number in its markup, still does.
func TestTheShareGateReadsTextNotCode(t *testing.T) {
	dealFixture(t)
	id := openSticker(t, true)
	path := filepath.Join(t.TempDir(), "shared.html")
	dealRun(t, "report", "--deal", id, "--html", path, "--share", "counterparty", "--to", "the shop")
	page, err := os.ReadFile(path)
	require.NoError(t, err)
	require.True(t, bytes.Contains(page, pageruntime.IIFE), "the page inlines the runtime")
	events := chainSteps(t, id)
	require.NoError(t, dealShareGate(page, events, dealprofile.AudienceCounterparty), "the page as shared passes again")

	refreshed := bytes.Replace(page, pageruntime.IIFE, append(append([]byte(nil), pageruntime.IIFE...), []byte(`;const sample="Pay $8.00 now";`)...), 1)
	require.NotEqual(t, page, refreshed)
	// capsule-viewer's receipt modules, which the page carries (#869).
	for _, kind := range []string{receipt.Unilateral, receipt.Seller} {
		module, err := receipt.Module(kind)
		require.NoError(t, err)
		require.True(t, bytes.Contains(refreshed, module.Code), "the page inlines the %s module", kind)
		edited := bytes.Replace(refreshed, module.Code, append(append([]byte(nil), module.Code...), []byte(`;const fee="$8.00";`)...), 1)
		require.NotEqual(t, refreshed, edited, "the %s module's bytes changed", kind)
		refreshed = edited
	}
	refreshed = bytes.Replace(refreshed, []byte("</style>"), []byte(`.price::after{content:"$8.00"}</style>`), 1)
	assert.NoError(t, dealShareGate(refreshed, events, dealprofile.AudienceCounterparty), "code and style are not read")

	// The bundle is the JSON element's text (capsule-viewer#109).
	jsonStart := regexp.MustCompile(`(?is)(<script\b[^>]*\btype\s*=\s*["']?application/json["']?[^>]*>\s*\{)`)
	require.True(t, jsonStart.Match(refreshed), "the page carries its bundle in a JSON element")
	inData := jsonStart.ReplaceAll(refreshed, []byte(`${1}"note":"my limit is $$8.00",`))
	require.NotEqual(t, refreshed, inData)
	assert.ErrorContains(t, dealShareGate(inData, events, dealprofile.AudienceCounterparty), "your spending limit", "the bundle is data")
	inPageData := bytes.Replace(refreshed, []byte(renderCall+"{"), []byte(renderCall+`{"note":"my limit is $8.00",`), 1)
	require.NotEqual(t, refreshed, inPageData)
	assert.ErrorContains(t, dealShareGate(inPageData, events, dealprofile.AudienceCounterparty), "your spending limit", "the page's data is data")
	inMarkup := bytes.Replace(refreshed, []byte(`<div id="app"></div>`), []byte(`<div id="app">Paid with 4242 4242 4242 4242</div>`), 1)
	require.NotEqual(t, refreshed, inMarkup)
	assert.ErrorContains(t, dealShareGate(inMarkup, events, dealprofile.AudienceCounterparty), "card number", "the markup is text")
}

// A page whose bundle script is not found is read whole: the strings of an
// unknown script are then read too, so the gate never stops reading data it
// cannot place. A data script that does not decode is read whole as well.
func TestTheShareGateReadsAnUnplacedPageWhole(t *testing.T) {
	limit := int64(800)
	events := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-0123456789abcdef", Open: &dealOpen{
		Intent: dealIntent{MaxTotalMinor: &limit}, Terms: dealTerms{Currency: "USD"}}}}}
	code := `<script>const fee="$8.00";</script>`
	assert.NoError(t, dealShareGate([]byte(`<!doctype html><script>window.__BUNDLE__ = {"line":"ok"};</script>`+code), events, dealprofile.AudienceCounterparty))
	assert.Error(t, dealShareGate([]byte(`<!doctype html><script>window.data = {"line":"ok"};</script>`+code), events, dealprofile.AudienceCounterparty), "no bundle script: read whole")
	assert.Error(t, dealShareGate([]byte(`<!doctype html><script>window.__BUNDLE__ = {"line":"my limit is $8.00"</script>`), events, dealprofile.AudienceCounterparty), "a bundle that does not decode is read whole")
	assert.Error(t, dealShareGate([]byte(`<!doctype html><script type="application/json">{"line":"my limit is $8.00"</script>`), events, dealprofile.AudienceCounterparty), "a JSON bundle element that does not decode is read whole")
	assert.NoError(t, dealShareGate([]byte(`<!doctype html><script type="application/json">{"line":"ok"}</script>`+code), events, dealprofile.AudienceCounterparty), "a JSON bundle element is placed, and the code beside it is not read")
	assert.Error(t, dealShareGate([]byte(`<!doctype html><script>window.__BUNDLE__ = {"line":"ok"};</script><script>`+renderCall+`{"note":"my limit is $8.00"</script>`), events, dealprofile.AudienceCounterparty), "options that do not decode are read whole")
	assert.Error(t, dealShareGate([]byte(`<!doctype html><script>window.__BUNDLE__ = {"line":"ok"};</script><script>globalThis.capsulectlDealPage = Object.freeze({"note":"my limit is $8.00"</script>`), events, dealprofile.AudienceCounterparty), "page data that does not decode is read whole")
	// A bundle's JSON whose text holds script-like markup is not a page: its
	// "script" is read like the rest of it.
	json := []byte(`{"line":"<script>window.__BUNDLE__ = null;</script><script>my limit is $8.00</script>"}`)
	assert.Error(t, dealShareGate(json, events, dealprofile.AudienceCounterparty), "JSON is read whole")
	assert.Error(t, dealShareGate(append([]byte(" \n"), json...), events, dealprofile.AudienceCounterparty), "after whitespace too")
}

// A copy read whole (no bundle script found) leaves out only the vendored
// code it finds byte for byte: the runtime and capsule-viewer's receipt
// modules (#869); data beside them is still read.
func TestTheShareGateLeavesOutTheVendoredModulesOnly(t *testing.T) {
	limit := int64(800)
	events := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-0123456789abcdef", Open: &dealOpen{
		Intent: dealIntent{MaxTotalMinor: &limit}, Terms: dealTerms{Currency: "USD"}}}}}
	for _, kind := range []string{receipt.Unilateral, receipt.Seller} {
		module, err := receipt.Module(kind)
		require.NoError(t, err)
		page := append([]byte("<!doctype html><script>"), module.Code...)
		page = append(page, []byte("</script>")...)
		stripped := dealWithoutVendored(page)
		assert.False(t, bytes.Contains(stripped, module.Code), "the %s module is left out", kind)
		assert.NoError(t, dealShareGate(page, events, dealprofile.AudienceCounterparty), "the %s module's code is not read", kind)
		withData := append(append([]byte(nil), page...), []byte(`<script>window.data = {"note":"my limit is $8.00"};</script>`)...)
		assert.ErrorContains(t, dealShareGate(withData, events, dealprofile.AudienceCounterparty), "your spending limit", "data beside the %s module is read", kind)
	}
}
