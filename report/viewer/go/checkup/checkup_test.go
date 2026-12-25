// SPDX-License-Identifier: Apache-2.0

package checkup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
)

const registration = "EvidenceGraph.registerPresentation(EvidenceGraph.checkupModule);"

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
	assert.Equal(t, "capsuleviewer.report.checkup/v0", id)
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
	assert.Contains(t, string(styles[0]), `.ck{`)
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
	assert.Contains(t, string(pageruntime.IIFE), "checkupModule")
	assert.Contains(t, string(pageruntime.IIFE), "capsuleviewer.report.checkup/v0")
}

// sealed is one signed actionstate.checkup/v0 bundle with synthetic counts, as
// ts/test/helpers/checkup-bundle.ts seals it.
const sealed = `{"bundle_version":"2","bundle_kind":"evidence-bundle/v2","completeness":{"closure_depth":2,"records_mode":"complete","payloads_mode":"all","suppressed_fields":[],"missing":[]},"root":"96d988e56fe9b6af10286b4e5abb5908ee8139477af76d0ba55979badb1034ab","records":[{"spec_version":"draft-mih-scitt-agent-action-capsule-04","format_version":"4","canonicalization_id":"jcs","action_type":"fyi","operator":"sealed-fixture","developer":"sealed-fixture@v1","timestamp":"2026-09-14T00:00:00Z","assurance":{"effect_mode":"not_applicable","attestation_mode":"self_attested","ledger_mode":"standalone"},"action_id":"checkup","key_id":"af06a3e3291714e4f356c19c9b15cd1951ec6e6662aa77be07547f289383341d","model_attestation":{"compute_attestation":{"agent_input_digest":"a82fd4287ae83932f6ab3ea5cd36cfd68d7d8b2245de986045459036c6d2386f"}},"signature":"d284584ca30378236170706c69636174696f6e2f6167656e742d616374696f6e2d63617073756c652d6964045820af06a3e3291714e4f356c19c9b15cd1951ec6e6662aa77be07547f289383341d0127a0582096d988e56fe9b6af10286b4e5abb5908ee8139477af76d0ba55979badb1034ab584037e881c4d567a0fcebf5bd19cf74acac2acf09db8aa2e06aca3f8931f859325f6ab915b179ef72ed760603222588afe17d4f2a37c1c40e1b0b761c7b1706f40c","capsule_id":"96d988e56fe9b6af10286b4e5abb5908ee8139477af76d0ba55979badb1034ab"}],"disclosures":{"96d988e56fe9b6af10286b4e5abb5908ee8139477af76d0ba55979badb1034ab":{"agent_input":{"anomalies":{"acted_against_answer":0,"differs_from_check":0,"skipped_check":0,"unapproved_disclosure":0,"unapproved_representation":0,"unsealed_approval":1},"checks":{"verdicts":{"deny":1,"pass":11,"pause":4},"rules":{"evaluated":13,"not_applicable":0,"not_configured":1,"not_evaluated":1,"partly_unanswered":1,"unrecorded":0},"rulesets":[{"ruleset_id":"asg/everyday/0.3.7","definition_digest":"c1ce0123456789abcdef","checks":14}]},"deals":3,"kind":"actionstate.checkup/v0","money":[{"currency":"USD","spent_out_minor":125050,"refunded_in_minor":0,"sold_for_minor":0}],"outcomes":{"bought":2,"sold":0,"called_off":0,"not_chosen":0,"open":1},"sales":0,"source":{"capsulectl":"capsulectl v9.9.9","deal_plugin":"v9.9.9"},"spec_version":"actionstate.checkup/v0","told":[{"class":"address","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"credential","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"email","recipients":2,"to_sellers":2,"to_buyers":0,"to_others":0},{"class":"home_address","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"id_document","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"name","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"other_contact","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"payment_card","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"phone","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"pickup_area","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"pickup_location","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0},{"class":"verification_code","recipients":0,"to_sellers":0,"to_buyers":0,"to_others":0}],"window":{"since":"2026-10-15T05:00:00Z","until":"2026-10-22T05:00:00Z"}}}},"completeness_certificate":{"log_id":"sealed-fixture-log","range_root":"68c93642af254643f593c2e8ce3ef033a8fa48e2b38b040e2248ccb61896500a","first_seq":1,"last_seq":1,"body_digests":["96d988e56fe9b6af10286b4e5abb5908ee8139477af76d0ba55979badb1034ab"],"range_proof":{"from_seq":1,"to_seq":1,"size":1,"from_index":0,"to_index":0,"witness":[]},"memberships":{"96d988e56fe9b6af10286b4e5abb5908ee8139477af76d0ba55979badb1034ab":{"log_coordinates":{"log_id":"sealed-fixture-log","seq":1,"leaf_index":0},"inclusion_proof":{"v":1,"kind":"inclusion","size":1,"leaf_index":0,"witness":[],"peaks_left":[],"peaks_right":[]}}}},"checkpoint":{"log_id":"sealed-fixture-log","root":"68c93642af254643f593c2e8ce3ef033a8fa48e2b38b040e2248ccb61896500a","mmr_size":1,"key_id":"8320a51977d8c38ca8a4927c670df5821e449761945e15e9efb26a1509d230ea","timestamp":"2026-09-14T00:00:00Z","cose":"0oRYcqQBJwN4H2FwcGxpY2F0aW9uL2NsbC1jaGVja3BvaW50K2Nib3IEWCCDIKUZd9jDjKikknxnDfWCHkSXYZReFenvsmoVCdIw6g-iAXJzZWFsZWQtZml4dHVyZS1sb2cCcnNlYWxlZC1maXh0dXJlLWxvZ6BYh6Zka2luZG5jbGwtY2hlY2twb2ludGhsb2dfc2l6ZQFpaXNzdWVkX2F0dDIwMjYtMDktMTRUMDA6MDA6MDBaaXByZXZfc2l6ZQBqY29tbWl0bWVudFggaMk2Qq8lRkP1k8Lozj7wM6j6SOKziwQOIkjMthiWUApvcHJldl9jb21taXRtZW50QFhA7YpPQJWJCD-IfQvxxRnB7_acm_JGxEQAt91aBVBSUP4w4MxRLSwm0VEv8NzuxnkIXmdXQYoIhlmRKSqH_kIVDQ"}}`

func fixture(t *testing.T) map[string]interface{} {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(sealed))
	d.UseNumber()
	var bundle map[string]interface{}
	require.NoError(t, d.Decode(&bundle))
	return bundle
}

func options(m emitter.Module) emitter.OfflineOptions {
	return emitter.OfflineOptions{
		Audience: "keep", CoreRuntimeSHA256: pageruntime.SHA256, Modules: []emitter.Module{m},
	}
}

// A Checkup goes into an offline page as go/emitter checks it: the manifest
// pins the script and the stylesheet, the page carries the script whole, and
// the stylesheet pin is on the page's style-src.
func TestOfflinePageCarriesTheModule(t *testing.T) {
	m, err := Module()
	require.NoError(t, err)
	pin, err := emitter.CSPHashSourceFromHex(m.StyleSHA256[0])
	require.NoError(t, err)
	page, err := emitter.BuildOfflineHTML(fixture(t), pageruntime.IIFE, options(m))
	require.NoError(t, err)
	assert.Contains(t, page, registration)
	assert.Contains(t, page, pin, "the style pin is in the CSP")
}

// A manifest that does not pin its script, or whose stylesheet pins differ
// from the module's, is refused by the offline builder.
func TestOfflinePageRefusesAWrongPin(t *testing.T) {
	m, err := Module()
	require.NoError(t, err)
	m.Code = append(m.Code, ' ')
	m.SHA256 = sum(m.Code)
	_, err = emitter.BuildOfflineHTML(fixture(t), pageruntime.IIFE, options(m))
	assert.Error(t, err)

	m, err = Module()
	require.NoError(t, err)
	m.StyleSHA256 = []string{sum([]byte("other"))}
	_, err = emitter.BuildOfflineHTML(fixture(t), pageruntime.IIFE, options(m))
	assert.Error(t, err)
}

// The page's resolution takes this module for a Checkup at the owner's
// audience, and never for a copy made for another reader.
func TestResolutionPicksTheModuleForTheOwnersCheckup(t *testing.T) {
	registry, err := presentation.NewBuiltinRegistry(presentation.ReferenceRuntime())
	require.NoError(t, err)
	m, err := Module()
	require.NoError(t, err)
	manifest, err := presentation.ParseManifest(m.Manifest)
	require.NoError(t, err)
	_, err = registry.Register(manifest)
	require.NoError(t, err)
	assert.Empty(t, registry.Refused())

	d, _ := presentation.DescribeBundle(fixture(t))
	got, err := registry.Resolve(d, "keep", presentation.FormatHTML)
	require.NoError(t, err)
	require.Equal(t, presentation.ResolutionModule, got.Kind)
	assert.Equal(t, "capsuleviewer.report.checkup/v0", got.Manifest.ID)

	other, err := registry.Resolve(d, "counterparty", presentation.FormatHTML)
	require.NoError(t, err)
	if other.Manifest != nil {
		assert.NotEqual(t, "capsuleviewer.report.checkup/v0", other.Manifest.ID)
	}
}
