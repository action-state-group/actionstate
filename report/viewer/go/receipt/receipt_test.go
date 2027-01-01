// SPDX-License-Identifier: Apache-2.0

package receipt

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	"github.com/action-state-group/actionstate/report/viewer/go/receipt/internal/writer"
)

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// The committed scripts and manifests are what `go generate` writes from
// receipt_core.js, the manifests, the wording pack and the kit stylesheet.
func TestGeneratedFilesAreCurrent(t *testing.T) {
	out, err := writer.Outputs(writer.DefaultSources("."))
	require.NoError(t, err)
	require.Len(t, out, 2*len(Kinds)+4+len(writer.StyleCopies))
	for name, want := range out {
		got, err := os.ReadFile(name)
		require.NoError(t, err)
		assert.Equal(t, string(want), string(got), "%s is stale: run go generate ./receipt", name)
	}
}

func TestModulePinsItsScriptAndStylesheet(t *testing.T) {
	src := writer.DefaultSources(".")
	// The kit stylesheet, pinned unchanged (the kit's other modules share it),
	// then the receipt's dark overrides, scoped to a receipt (#391), then the
	// receipt's own rules, also scoped to a receipt (#429).
	kit, err := os.ReadFile(src.KitCSS)
	require.NoError(t, err)
	kit = writer.StripLicence(kit)
	dark, err := os.ReadFile(src.KitDarkCSS)
	require.NoError(t, err)
	dark = writer.StripLicence(dark)
	assert.Contains(t, string(dark), "@supports (color: light-dark(#000, #fff)) {\n  [data-receipt-module] {")
	assert.Contains(t, string(dark), "--cv-color-surface: light-dark(#ffffff, ")
	own, err := os.ReadFile(filepath.Join(src.Dir, "receipt.css"))
	require.NoError(t, err)
	assert.Contains(t, string(own), "[data-receipt-module] .cv-receipt-word { overflow-wrap: normal; }")
	ids := map[string]string{
		Unilateral: "capsuleviewer.receipt.unilateral/v0",
		Seller:     "capsuleviewer.receipt.seller/v0",
		Bilateral:  "capsuleviewer.receipt.bilateral/v0",
		Deal:       "capsuleviewer.receipt.deal/v1",
		Provider:   "capsuleviewer.receipt.provider/v0",
	}
	for _, kind := range Kinds {
		m, err := Module(kind)
		require.NoError(t, err)
		assert.Equal(t, sum(m.Code), m.SHA256, kind)
		assert.Equal(t, []string{sum(kit), sum(dark), sum(own)}, m.StyleSHA256, kind)
		id, err := ID(kind)
		require.NoError(t, err)
		assert.Equal(t, ids[kind], id)
		// The script registers its own module and no other.
		assert.Contains(t, string(m.Code), `var KIND = "`+kind+`"; // @generated KIND`)
		var manifest map[string]interface{}
		require.NoError(t, json.Unmarshal(m.Manifest, &manifest))
		assert.Equal(t, "module-slot", manifest["executable"].(map[string]interface{})["carrier"])
	}
}

// A caller's change to the returned module never reaches the next caller.
func TestModuleReturnsCopies(t *testing.T) {
	a, err := Module(Unilateral)
	require.NoError(t, err)
	a.Code[0] = 'X'
	a.Manifest[0] = 'X'
	a.StyleSHA256[0] = "x"
	b, err := Module(Unilateral)
	require.NoError(t, err)
	assert.NotEqual(t, byte('X'), b.Code[0])
	assert.NotEqual(t, byte('X'), b.Manifest[0])
	assert.NotEqual(t, "x", b.StyleSHA256[0])
}

// Styles returns, for every kind, exactly the stylesheets its manifest pins,
// in style_sha256 order, and the generated copies are the sources' bytes.
func TestStylesAreThoseTheManifestPins(t *testing.T) {
	src := writer.DefaultSources(".")
	kit, err := os.ReadFile(src.KitCSS)
	require.NoError(t, err)
	kit = writer.StripLicence(kit)
	dark, err := os.ReadFile(src.KitDarkCSS)
	require.NoError(t, err)
	dark = writer.StripLicence(dark)
	own, err := os.ReadFile(filepath.Join(src.Dir, "receipt.css"))
	require.NoError(t, err)
	for _, kind := range Kinds {
		m, err := Module(kind)
		require.NoError(t, err)
		styles, err := Styles(kind)
		require.NoError(t, err)
		require.Len(t, styles, len(m.StyleSHA256), kind)
		for i, s := range styles {
			assert.Equal(t, m.StyleSHA256[i], sum(s), "%s style %d", kind, i)
		}
		assert.Equal(t, [][]byte{kit, dark, own}, styles, kind)
	}
}

func TestStylesReturnsCopies(t *testing.T) {
	a, err := Styles(Deal)
	require.NoError(t, err)
	want := sum(a[0])
	a[0][0] ^= 0xff
	a[1] = nil
	b, err := Styles(Deal)
	require.NoError(t, err)
	assert.Equal(t, want, sum(b[0]))
	assert.NotEmpty(t, b[1])
}

func TestUnknownKindIsRefused(t *testing.T) {
	_, err := Module("payer")
	assert.ErrorContains(t, err, `no "payer" receipt module`)
	_, err = ID("")
	assert.Error(t, err)
	styles, err := Styles("payer")
	assert.ErrorContains(t, err, `no "payer" receipt module`)
	assert.Nil(t, styles)
}

// Each module goes into an offline page as go/emitter checks it: the manifest
// pins the script and the stylesheet, and the page carries the script whole.
// The bundle is a Mesh node's keep copy (tests/testdata/receipt).
func TestOfflinePageCarriesEachModule(t *testing.T) {
	bundle := meshKeepCopy(t)
	for _, kind := range Kinds {
		m, err := Module(kind)
		require.NoError(t, err)
		page, err := emitter.BuildOfflineHTML(bundle, pageruntime.IIFE, emitter.OfflineOptions{
			Audience: "keep", CoreRuntimeSHA256: pageruntime.SHA256, Modules: []emitter.Module{m},
		})
		require.NoError(t, err, kind)
		assert.True(t, strings.Contains(page, `var KIND = "`+kind+`"`), kind)
	}
}

// A manifest that does not pin its script is refused by the offline builder,
// so a stale pin cannot reach a page.
func TestOfflinePageRefusesAWrongPin(t *testing.T) {
	bundle := meshKeepCopy(t)
	m, err := Module(Unilateral)
	require.NoError(t, err)
	m.Code = append(m.Code, ' ')
	m.SHA256 = sum(m.Code)
	_, err = emitter.BuildOfflineHTML(bundle, pageruntime.IIFE, emitter.OfflineOptions{
		Audience: "keep", CoreRuntimeSHA256: pageruntime.SHA256, Modules: []emitter.Module{m},
	})
	assert.Error(t, err)
}

// meshKeepCopy is a Mesh node's keep copy of a deal receipt.
func meshKeepCopy(t *testing.T) map[string]interface{} {
	t.Helper()
	return fixture(t, "mesh-payer-selected")
}

// fixture is a receipt bundle from tests/testdata/receipt, numbers kept as
// their JSON text.
func fixture(t *testing.T, name string) map[string]interface{} {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "tests", "testdata", "receipt", name+".bundle.json"))
	require.NoError(t, err)
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var bundle map[string]interface{}
	require.NoError(t, d.Decode(&bundle))
	return bundle
}

// The page's resolution (go/presentation, the Go twin of the runtime's
// registry) picks these modules as the reference runtime would: each
// registers beside the built-ins without ambiguity, and each Mesh fixture
// resolves to the module below. A Mesh provider's receipt is not a deal (no
// x-deal-v0 block): only the provider module takes it, and only for its
// owner (capsule-viewer#390).
func TestResolutionPicksTheReceiptModule(t *testing.T) {
	registry, err := presentation.NewBuiltinRegistry(presentation.ReferenceRuntime())
	require.NoError(t, err)
	for _, kind := range Kinds {
		m, err := Module(kind)
		require.NoError(t, err)
		manifest, err := presentation.ParseManifest(m.Manifest)
		require.NoError(t, err, kind)
		_, err = registry.Register(manifest)
		require.NoError(t, err, kind)
	}
	assert.Empty(t, registry.Refused())

	// A payer's keep copy is the unilateral receipt at the owner's audience
	// and at "*", the audience a report opens a carried receipt for (#383:
	// the module then draws it as a shared copy). A provider's receipt is
	// the provider module's at the owner's audience only, as the Python twin's
	// manifest says; at any other the built-in page shows it.
	cases := []struct{ name, audience, want string }{
		{"mesh-payer-selected", "keep", "capsuleviewer.receipt.unilateral/v0"},
		{"mesh-payer-selected", "*", "capsuleviewer.receipt.unilateral/v0"},
		{"mesh-provider-selected", "keep", "capsuleviewer.receipt.provider/v0"},
		{"mesh-provider-selected", "*", "aac.builtin.no-aggregate/v0"},
		{"mesh-provider-selected", "counterparty", "aac.builtin.no-aggregate/v0"},
	}
	for _, c := range cases {
		d, _ := presentation.DescribeBundle(fixture(t, c.name))
		got, err := registry.Resolve(d, c.audience, presentation.FormatHTML)
		require.NoError(t, err, c.name)
		require.Equal(t, presentation.ResolutionModule, got.Kind, c.name)
		assert.Equal(t, c.want, got.Manifest.ID, "%s at %s", c.name, c.audience)
	}
}

// The Python package's receipt files are frozen at 0.25.0 (#383): this
// package's copies are the ones that change. The one exception is the
// Python pack's id, capsuleviewer.receipt.wording.en/v1 like this package's
// (evidencebook#956, #439), so the scripts and manifests the Python writer
// made from it changed with it. The pins keep an edit to the frozen copies,
// or a rerun of the Python writer, from passing unseen. The email headings and
// sentences changed here too (actionstate#3568, Sherlock's words): no page
// calls a sender "the merchant".
func TestFrozenPythonCopiesStayFrozen(t *testing.T) {
	pins := map[string]string{
		"static/receipt_core.js":                "1e0f98f27a36f8dbf4dfcc4f1dbbc6f98396704add1cba33634bd349baa455d8",
		"static/receipt_unilateral.js":          "0455258ae61abf38679206a4ef64f235eef440a656c69fbaef346d761c8758c7",
		"static/receipt_seller.js":              "eb8f8f29b0f7a13a7d3f488ac59b67d35f4682a456ed21597428cff6151657e5",
		"static/receipt_bilateral.js":           "a40e3bf069b7c710ad862e71d7b01a5d58be001ae75567d98c2984df7f342329",
		"static/receipt_deal.js":                "942afe5df8f70d2b3994c2faf93c3883735df2a7488b6f9669fab65000ab99ba",
		"receipt_slot/manifest-unilateral.json": "7afcc05a14a3b04f9ab115eb06ab52e7126fef7aabf86a669bb37cc187fe55c6",
		"receipt_slot/manifest-seller.json":     "d2605e9e8a2315bd5afe8b48452acdefa6e8406a833ab4382d9a68ea8905b9f5",
		"receipt_slot/manifest-bilateral.json":  "f086b5d77ad75299d8f79a5391a96d8631863919ecc9c59732a66038af2e5884",
		"receipt_slot/manifest-deal.json":       "e5ded67e7224a85401811f7328d0784b6e85dc0b680e21a639be99a9057f3f08",
		"receipt_slot/wording-en.json":          "66c1840e9fefc658aa26d30792789ec36a56c506e18c8389f9364c6565c6bbb2",
	}
	for name, pin := range pins {
		b, err := os.ReadFile(filepath.Join("..", "..", "src", "capsule_viewer", filepath.FromSlash(name)))
		require.NoError(t, err)
		assert.Equal(t, pin, sum(b), "%s is frozen at 0.25.0: change go/receipt instead", name)
	}
}

// The provider's own receipt names the other party only as keeping its own
// record (#460, Sherlock2's wording): in these records a countersignature is
// a third party re-checking a bundle (the countersign.* lines), never the
// other party signing, so no provider.* line uses the word.
// The witness check has one name across the module and the core (#494,
// Sherlock2 on #493, spelled "time-stamp" since #1378): "Witness time-stamp", as receipt_page.check.witnesses
// says it. "Outside" read as someone independent of the parties, while the
// default witness is ours and not independent (u523).
func TestWitnessCheckHasOneName(t *testing.T) {
	b, err := os.ReadFile("wording-en.json")
	require.NoError(t, err)
	var pack struct {
		Entries map[string]string `json:"entries"`
	}
	require.NoError(t, json.Unmarshal(b, &pack))
	noun := pack.Entries["receipt_page.check.witnesses"]
	require.Equal(t, "Witness time-stamp", noun)
	// rung.unwitnessed is the v0 pages' line, which keeps the frozen Python
	// pack's words (TestFrozenPythonCopiesStayFrozen); the deal page says
	// deal.rung.unwitnessed instead.
	for key, words := range pack.Entries {
		if key == "rung.unwitnessed" {
			continue
		}
		assert.NotContains(t, strings.ToLower(words), "outside time-stamp", key)
	}
	assert.True(t, strings.HasPrefix(pack.Entries["deal.rung.unwitnessed"], "No "+strings.ToLower(noun[:1])+noun[1:]+":"))
	for _, state := range []string{"filled", "open", "not_checked", "failed", "filled_checked"} {
		assert.True(t, strings.HasPrefix(pack.Entries["deal.proof.witness."+state], noun+":"), state)
	}
}

func TestProviderWordsNeverCallTheOtherPartyACountersigner(t *testing.T) {
	b, err := os.ReadFile("wording-en.json")
	require.NoError(t, err)
	var pack struct {
		Entries map[string]string `json:"entries"`
	}
	require.NoError(t, json.Unmarshal(b, &pack))
	seen := 0
	for key, words := range pack.Entries {
		// The trust section (#832) says whether the file carries a countersignature at all, in
		// Sherlock2's words (u332-1); it never names the other party as one.
		if !strings.HasPrefix(key, "provider.") || strings.HasPrefix(key, "provider.trust.") {
			continue
		}
		seen++
		assert.NotContains(t, strings.ToLower(words), "countersign", key)
	}
	assert.Positive(t, seen, "the pack has provider.* words")
	assert.Equal(t, "No countersignature", pack.Entries["provider.trust.fact.no_countersignature"])
	assert.Equal(t, "This file carries a countersignature this page could not check.", pack.Entries["provider.trust.row.countersigned.carried"])
	assert.Equal(t,
		"This is this node's own record of its half of the exchange. It is not a joint record: the other party keeps its own.",
		pack.Entries["provider.own_half"])
}

// A failed or dispatched exchange's page is drawn in Sherlock2's words
// (#465): its labels and title never say it was served, a failed record's
// reason is one of the five classes the plugin writes, in words, and only
// provider.status.failed_reason and its _unpaid twin take a {reason}.
func TestProviderNotServedWords(t *testing.T) {
	b, err := os.ReadFile("wording-en.json")
	require.NoError(t, err)
	var pack struct {
		Entries map[string]string `json:"entries"`
	}
	require.NoError(t, json.Unmarshal(b, &pack))
	e := pack.Entries
	assert.Equal(t, "Your record of an exchange you were asked to serve", e["provider.title_asked"])
	assert.Equal(t, "Model asked for", e["provider.model_asked"])
	assert.Equal(t, "Recorded at", e["provider.recorded_at"])
	assert.Equal(t, "This node's record says the exchange failed: {reason}. It was not served. Any payment this node received for it is listed below.", e["provider.status.failed_reason"])
	assert.Equal(t, strings.Replace(e["provider.status.failed_reason"], ": {reason}", "", 1), e["provider.status.failed"])
	assert.Equal(t, "This node's record says the request was sent on, but the host reported no response. It does not show that the exchange was served.", e["provider.status.dispatched"])
	// A failed exchange with no payment (Sherlock2, #470): its own status
	// line, no-content line and records line; the page draws no Received
	// section, so none of its lines speaks of a payment listed or received.
	assert.Equal(t, "This node's record says the exchange failed: {reason}. It was not served. This node received no payment for it.", e["provider.status.failed_reason_unpaid"])
	assert.Equal(t, strings.Replace(e["provider.status.failed_reason_unpaid"], ": {reason}", "", 1), e["provider.status.failed_unpaid"])
	assert.Equal(t, "It names the model. It holds no request or response text.", e["provider.no_content_unpaid"])
	assert.Equal(t, "The exchange is a record of its own:", e["provider.records_note_unpaid"])
	for _, key := range []string{"provider.status.failed_unpaid", "provider.status.failed_reason_unpaid", "provider.no_content_unpaid", "provider.records_note_unpaid"} {
		assert.NotContains(t, e[key], "Received", key)
		assert.NotContains(t, e[key], "listed below", key)
		assert.NotContains(t, e[key], "0 msat", key)
	}
	reasons := map[string]string{}
	for key, words := range e {
		if class, ok := strings.CutPrefix(key, "provider.reason."); ok {
			reasons[class] = words
		}
		// The trust section's (#832) placeholders are a count, a key or a witness address.
		if strings.HasPrefix(key, "provider.") && !strings.HasPrefix(key, "provider.trust.") && key != "provider.status.failed_reason" && key != "provider.status.failed_reason_unpaid" && key != "provider.received_count" && key != "provider.check.download.command" {
			assert.NotContains(t, words, "{", key)
		}
	}
	assert.Equal(t, map[string]string{
		"payment_required": "payment required",
		"refused":          "refused",
		"upstream_error":   "upstream error",
		"timeout":          "timed out",
		"dropped":          "dropped",
	}, reasons)
}

// The shipped scripts, manifests and stylesheets carry no licence header and
// no company name: a host that embeds them, capsule-cli's binary, must not
// (capsule-viewer#782).
func TestShippedModulesCarryNoLicenceHeaderOrCompanyName(t *testing.T) {
	for _, kind := range Kinds {
		m, err := Module(kind)
		require.NoError(t, err)
		styles, err := Styles(kind)
		require.NoError(t, err)
		parts := [][]byte{m.Code, m.Manifest}
		parts = append(parts, styles...)
		for i, b := range parts {
			assert.NotContains(t, string(b), "SPDX-License-Identifier", "%s part %d", kind, i)
			assert.NotContains(t, string(b), "Action State", "%s part %d", kind, i)
		}
	}
}

// The deal receipt draws the blocks of the shared page skeleton
// (ts/src/page-skeleton.json, capsule-viewer#1282), in its order, and marks
// each one only through block(), which reads the generated SKELETON: a
// template that writes the marker by hand, leaves a block out or reorders
// them fails here. The browser test over the drawn page is
// ts/test/page-structure-checks-browser.test.ts.
func TestDealReceiptDrawsThePageSkeleton(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "ts", "src", "page-skeleton.json"))
	require.NoError(t, err)
	var skeleton struct {
		Attribute string `json:"attribute"`
		Blocks    []struct {
			ID string `json:"id"`
		} `json:"blocks"`
	}
	require.NoError(t, json.Unmarshal(raw, &skeleton))
	require.NotEmpty(t, skeleton.Blocks)
	want := make([]string, 0, len(skeleton.Blocks))
	for _, b := range skeleton.Blocks {
		want = append(want, b.ID)
	}

	src, err := os.ReadFile("receipt_core.js")
	require.NoError(t, err)
	core := string(src)
	start := strings.Index(core, "function drawDealTagged(")
	require.GreaterOrEqual(t, start, 0)
	end := strings.Index(core[start:], "// ---- drawing")
	require.Greater(t, end, 0)
	page := core[start : start+end]
	var got []string
	for _, m := range regexp.MustCompile(`block(?:Attrs\(|\(d, )"([a-z]+)"`).FindAllStringSubmatch(page, -1) {
		got = append(got, m[1])
	}
	assert.Equal(t, want, got, "the deal page's blocks, in the order of the shared page skeleton")
	assert.NotContains(t, core, `"`+skeleton.Attribute+`"`, "a template marks a block only through block()")

	deal, err := Module(Deal)
	require.NoError(t, err)
	assert.Contains(t, string(deal.Code), `"attribute": "`+skeleton.Attribute+`"`, "the deal script carries the skeleton it was generated from")
}
