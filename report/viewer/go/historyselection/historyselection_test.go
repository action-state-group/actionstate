// SPDX-License-Identifier: Apache-2.0

package historyselection

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
)

const registration = "EvidenceGraph.registerPresentation(EvidenceGraph.historySelectionModule);"

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// The script is the one registering line and nothing else: the page's code
// is the runtime's, so Go carries no second copy of it.
func TestModuleIsTheRegistrationLine(t *testing.T) {
	m, err := Module()
	require.NoError(t, err)
	assert.Equal(t, registration, string(m.Code))
	assert.Equal(t, sum(m.Code), m.SHA256)
	id, err := ID()
	require.NoError(t, err)
	assert.Equal(t, "capsuleviewer.history-selection/v0", id)
}

// The manifest pins this script and this stylesheet, and says it rides in the
// module slot; Styles returns exactly what style_sha256 pins.
func TestManifestPinsTheScriptAndStylesheet(t *testing.T) {
	m, err := Module()
	require.NoError(t, err)
	var manifest struct {
		Executable struct {
			Carrier      string   `json:"carrier"`
			ScriptSHA256 string   `json:"script_sha256"`
			StyleSHA256  []string `json:"style_sha256"`
		} `json:"executable"`
	}
	require.NoError(t, json.Unmarshal(m.Manifest, &manifest))
	assert.Equal(t, "module-slot", manifest.Executable.Carrier)
	assert.Equal(t, sum(m.Code), manifest.Executable.ScriptSHA256)
	styles := Styles()
	require.Len(t, styles, len(manifest.Executable.StyleSHA256))
	require.Len(t, styles, 1)
	for i, s := range styles {
		assert.Equal(t, manifest.Executable.StyleSHA256[i], sum(s), "style %d", i)
	}
	assert.Equal(t, manifest.Executable.StyleSHA256, m.StyleSHA256)
	assert.Contains(t, string(styles[0]), `[data-hs="page"]`)
}

// A caller's change to what Module and Styles return never reaches the next
// caller.
func TestReturnsCopies(t *testing.T) {
	a, err := Module()
	require.NoError(t, err)
	a.Code[0] = 'X'
	a.Manifest[0] = 'X'
	a.StyleSHA256[0] = "x"
	s := Styles()
	s[0][0] ^= 0xff
	b, err := Module()
	require.NoError(t, err)
	assert.Equal(t, registration, string(b.Code))
	assert.Equal(t, byte('{'), b.Manifest[0])
	assert.NotEqual(t, "x", b.StyleSHA256[0])
	assert.Equal(t, b.StyleSHA256[0], sum(Styles()[0]))
}

// The page runtime go/pageruntime ships registers the module the script
// names; a runtime built before the module existed would draw nothing.
func TestRuntimeCarriesTheModule(t *testing.T) {
	assert.Contains(t, string(pageruntime.IIFE), "historySelectionModule")
	assert.Contains(t, string(pageruntime.IIFE), "capsuleviewer.history-selection/v0")
}

// fixture is a History bundle from tests/testdata/history, numbers kept as
// their JSON text.
func fixture(t *testing.T, name string) map[string]interface{} {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "tests", "testdata", "history", name+".bundle.json"))
	require.NoError(t, err)
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var bundle map[string]interface{}
	require.NoError(t, d.Decode(&bundle))
	return bundle
}

// Each History fixture goes into an offline page as go/emitter checks it: the
// manifest pins the script and the stylesheet, the page carries the script
// whole, and the stylesheet pin is on the page's style-src. The sent
// Histories and the refused mutants both package; the module's reader rule
// (TypeScript) decides at draw time which of them draws rows, as
// ts/test/go-history-selection-page-browser.test.ts opens in a browser.
func TestOfflinePageCarriesTheModule(t *testing.T) {
	m, err := Module()
	require.NoError(t, err)
	pin, err := emitter.CSPHashSourceFromHex(m.StyleSHA256[0])
	require.NoError(t, err)
	for _, name := range []string{
		"history-history",
		"history-two-buyers",
		"mutant-audience-not-history",
		"mutant-counterparty-member",
		"mutant-flipped-status",
		"mutant-not-in-selection",
		"mutant-payload-disclosed",
		"mutant-recipient-missing",
	} {
		page, err := emitter.BuildOfflineHTML(fixture(t, name), pageruntime.IIFE, emitter.OfflineOptions{
			Audience: "history", CoreRuntimeSHA256: pageruntime.SHA256, Modules: []emitter.Module{m},
		})
		require.NoError(t, err, name)
		assert.Contains(t, page, registration, name)
		assert.Contains(t, page, pin, "%s: the style pin is in the CSP", name)
	}
}

// A manifest that does not pin its script, or whose stylesheet pins differ
// from the module's, is refused by the offline builder, so a stale pin cannot
// reach a page.
func TestOfflinePageRefusesAWrongPin(t *testing.T) {
	bundle := fixture(t, "history-history")
	opts := func(m emitter.Module) emitter.OfflineOptions {
		return emitter.OfflineOptions{
			Audience: "history", CoreRuntimeSHA256: pageruntime.SHA256, Modules: []emitter.Module{m},
		}
	}
	m, err := Module()
	require.NoError(t, err)
	m.Code = append(m.Code, ' ')
	m.SHA256 = sum(m.Code)
	_, err = emitter.BuildOfflineHTML(bundle, pageruntime.IIFE, opts(m))
	assert.Error(t, err)

	m, err = Module()
	require.NoError(t, err)
	m.StyleSHA256 = []string{sum([]byte("other"))}
	_, err = emitter.BuildOfflineHTML(bundle, pageruntime.IIFE, opts(m))
	assert.Error(t, err)
}

// The page's resolution (go/presentation, the Go twin of the runtime's
// registry) takes this module for a sent History and, beside the receipt
// modules and the x-standard-history module, without ambiguity.
func TestResolutionPicksTheModuleForAHistory(t *testing.T) {
	registry, err := presentation.NewBuiltinRegistry(presentation.ReferenceRuntime())
	require.NoError(t, err)
	m, err := Module()
	require.NoError(t, err)
	manifest, err := presentation.ParseManifest(m.Manifest)
	require.NoError(t, err)
	_, err = registry.Register(manifest)
	require.NoError(t, err)
	assert.Empty(t, registry.Refused())

	// A History sent to a person resolves to this module at the audience it
	// was cut for and at "*".
	for _, name := range []string{"history-history", "history-two-buyers"} {
		d, _ := presentation.DescribeBundle(fixture(t, name))
		for _, audience := range []string{"history", "*"} {
			got, err := registry.Resolve(d, audience, presentation.FormatHTML)
			require.NoError(t, err, name)
			require.Equal(t, presentation.ResolutionModule, got.Kind, name)
			assert.Equal(t, "capsuleviewer.history-selection/v0", got.Manifest.ID, "%s at %s", name, audience)
		}
	}
}
