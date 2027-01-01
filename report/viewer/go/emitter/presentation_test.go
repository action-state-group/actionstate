// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const marker = "/*IIFE_MARKER*/"

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return string(raw)
}

func wordingOf(text string) *Wording {
	sum := sha256.Sum256([]byte(text))
	return &Wording{Pack: text, SHA256: hex.EncodeToString(sum[:])}
}

// The token and the offline file come from ts/test/presentation-builder-goldens.test.ts
// ("the Go twin's goldens"): a sealed Result bundle scoped to its root for a
// counterparty, at depth L1, with a theme and a wording pack.
func TestOfflineHTMLFromFragmentMatchesTypeScript(t *testing.T) {
	token := strings.TrimSpace(readTestdata(t, "offline-fragment.txt"))
	got, err := OfflineHTMLFromFragment(token, []byte(marker), nil)
	require.NoError(t, err)
	requireSameAsTypeScript(t, got == readTestdata(t, "expected-offline.html"), "Go offline file differs from TypeScript's")
}

func TestBuildOfflineHTMLMatchesTypeScript(t *testing.T) {
	payload, err := DecodePresentationFragment(strings.TrimSpace(readTestdata(t, "offline-fragment.txt")), 0)
	require.NoError(t, err)
	require.Equal(t, "counterparty", payload.Audience)
	got, err := BuildOfflineHTML(payload.Bundle, []byte(marker), OfflineOptions{
		Audience: payload.Audience,
		Depth:    payload.Depth,
		ThemeCSS: payload.ThemeCSS,
		Wording:  payload.Wording,
	})
	require.NoError(t, err)
	requireSameAsTypeScript(t, got == readTestdata(t, "expected-offline.html"), "Go offline file differs from TypeScript's")
	require.Contains(t, got, "<title>Résumé &lt;/script&gt; &amp; co</title>")
	require.NotContains(t, got, "</script> & co")
}

func TestBuildOfflineHTMLDefaultIsTheEmitterPage(t *testing.T) {
	week := loadWeekBundle(t)
	got, err := BuildOfflineHTML(week, []byte(marker), OfflineOptions{Audience: "*"})
	require.NoError(t, err)
	want, err := EmitEvidenceGraphHTML(week, []byte(marker))
	require.NoError(t, err)
	require.True(t, got == want)
	requireSameAsTypeScript(t, got == readTestdata(t, "expected.html"), "Go offline file differs from TypeScript's")
}

func TestOfflineHTMLFromFragmentRefusesOtherCode(t *testing.T) {
	token := strings.TrimSpace(readTestdata(t, "offline-fragment.txt"))
	_, err := OfflineHTMLFromFragment(token, []byte("/*other*/"), nil)
	require.ErrorContains(t, err, "not the one the fragment was built with")
	module := []byte("/*m*/")
	_, err = OfflineHTMLFromFragment(token, []byte(marker), []Module{{Code: module, SHA256: hexPinOf(string(module))}})
	require.ErrorContains(t, err, "not the ones the fragment was built with")
}

func TestPresentationFragmentLimitsAndShape(t *testing.T) {
	_, err := DecodePresentationFragment(strings.Repeat("A", 9), 8)
	require.ErrorContains(t, err, "refused, never truncated")
	_, err = DecodePresentationFragment(strings.Repeat("A", FragmentTokenMaxLength+1), 0)
	require.ErrorContains(t, err, "over the 1046528-character maximum")

	encode := func(v map[string]interface{}) string {
		token, err := bundle.EncodeFragment(v)
		require.NoError(t, err)
		return token
	}
	base := func() map[string]interface{} {
		return map[string]interface{}{
			"fragment_version": PresentationFragmentVersion, "audience": "a", "presentation": "auto",
			"core_runtime_sha256": strings.Repeat("a", 64), "module_sha256": []interface{}{}, "bundle": map[string]interface{}{},
		}
	}
	_, err = DecodePresentationFragment("#"+encode(base()), 0)
	require.NoError(t, err)
	for member, value := range map[string]interface{}{
		"extra": json.Number("1"), "depth": "L3", "core_runtime_sha256": "A", "fragment_version": "v1",
	} {
		v := base()
		v[member] = value
		_, err = DecodePresentationFragment(encode(v), 0)
		require.Error(t, err, member)
	}
	v := base()
	delete(v, "bundle")
	_, err = DecodePresentationFragment(encode(v), 0)
	require.ErrorContains(t, err, "bundle is missing")
}

func TestCheckWordingPack(t *testing.T) {
	good := `{"entries":{"page.title":"T"},"id":"org.example.w/v0","locale":"en","wording_pack_version":"aac.wording-pack/v0"}`
	entries, err := CheckWordingPack(*wordingOf(good))
	require.NoError(t, err)
	require.Equal(t, "T", entries["page.title"])
	_, err = CheckWordingPack(Wording{Pack: good, SHA256: strings.Repeat("0", 64)})
	require.ErrorContains(t, err, "do not hash")
	for _, bad := range []string{
		`{"entries":{"Bad Key":"x"},"id":"org.example.w/v0","locale":"en","wording_pack_version":"aac.wording-pack/v0"}`,
		`{"entries":{},"id":"org.example.w/v0","locale":"en","wording_pack_version":"aac.wording-pack/v0"}`,
		good + ` {}`,
	} {
		_, err = CheckWordingPack(*wordingOf(bad))
		require.Error(t, err, bad)
	}
}

// The fragment codec agrees with capsule-viewer's fragment.py on the shared
// vectors: the same token for ASCII JSON, and each reads the other's.
func TestFragmentCodecMatchesFragmentPyVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "ts", "test", "testdata", "aac-vectors", "bundle", "fragment", "vectors.json"))
	require.NoError(t, err)
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var doc struct {
		Cases []struct {
			Name       string      `json:"name"`
			ASCIIJSON  bool        `json:"ascii_json"`
			FragmentPy string      `json:"fragment_py"`
			Payload    interface{} `json:"payload"`
		} `json:"cases"`
	}
	require.NoError(t, decoder.Decode(&doc))
	require.NotEmpty(t, doc.Cases)
	for _, c := range doc.Cases {
		token, err := bundle.EncodeFragment(c.Payload)
		require.NoError(t, err, c.Name)
		if c.ASCIIJSON {
			require.Equal(t, c.FragmentPy, token, c.Name)
		}
		decoded, err := bundle.DecodeFragment(c.FragmentPy)
		require.NoError(t, err, c.Name)
		require.Equal(t, c.Payload, decoded, c.Name)
	}
}

// styledModule is a module-slot script with stylesheet pins and, when
// manifestStyles is not nil, a manifest declaring those style_sha256.
func styledModule(t *testing.T, carried []string, manifestStyles []string) Module {
	t.Helper()
	code := "window.moduleRan=true;"
	module := Module{Code: []byte(code), SHA256: hexPinOf(code), StyleSHA256: carried}
	if manifestStyles == nil {
		return module
	}
	executable := map[string]interface{}{"carrier": "module-slot", "script_sha256": module.SHA256}
	if len(manifestStyles) > 0 {
		executable["style_sha256"] = manifestStyles
	}
	raw, err := json.Marshal(map[string]interface{}{
		"spec_version": "aac.presentation-manifest/v0", "id": "org.example.styled/v0",
		"presentation_api": "aac.presentation-api/v0", "runtime_min": "0.1.0",
		"trust_class": "trusted-executable", "requires": map[string]interface{}{"bundle_kind": "evidence-bundle/v2"},
		"audiences": []string{"*"}, "formats": []string{"html"}, "fallback": false, "priority": 1,
		"executable": executable,
	})
	require.NoError(t, err)
	module.Manifest = raw
	return module
}

func TestBuildOfflineHTMLPassesModuleStylePins(t *testing.T) {
	first, second := hexPinOf(".m{color:red}"), hexPinOf(".n{color:blue}")
	week := loadWeekBundle(t)
	for _, module := range []Module{
		styledModule(t, []string{first, second}, nil),
		styledModule(t, []string{first, second}, []string{first, second}),
		// A set: order and repetition decide nothing.
		styledModule(t, []string{second, first, second}, []string{first, second}),
	} {
		got, err := BuildOfflineHTML(week, []byte(marker), OfflineOptions{Audience: "*", Modules: []Module{module}})
		require.NoError(t, err)
		bare := module
		bare.Manifest = nil
		want, err := EmitEvidenceGraphHTMLWithOptions(week, []byte(marker), Options{Modules: []Module{bare}})
		require.NoError(t, err)
		require.True(t, got == want, "the builder's page is the emitter's page for the same module")
		styles := policyOf(t, got)["style-src"]
		require.Contains(t, styles, sourceOf(".m{color:red}"))
		require.Contains(t, styles, sourceOf(".n{color:blue}"))
	}
}

func TestBuildOfflineHTMLRefusesManifestStyleMismatch(t *testing.T) {
	first, second := hexPinOf(".m{color:red}"), hexPinOf(".n{color:blue}")
	week := loadWeekBundle(t)
	for _, c := range []struct {
		carried, declared []string
	}{
		{[]string{first}, []string{first, second}},
		{[]string{first, second}, []string{first}},
		{[]string{first}, []string{second}},
		{[]string{first}, []string{}}, // the manifest declares no stylesheet
		{nil, []string{first}},
	} {
		_, err := BuildOfflineHTML(week, []byte(marker), OfflineOptions{
			Audience: "*", Modules: []Module{styledModule(t, c.carried, c.declared)},
		})
		var mismatch *StylePinsError
		require.ErrorAs(t, err, &mismatch)
		require.Equal(t, "org.example.styled/v0", mismatch.Module)
		require.Equal(t, fmt.Sprintf("module manifest org.example.styled/v0 style_sha256 [%s] does not equal the module's style pins [%s] as a set; no page is written",
			strings.Join(c.declared, ", "), strings.Join(c.carried, ", ")), err.Error())
	}
	// Both empty is equal.
	_, err := BuildOfflineHTML(week, []byte(marker), OfflineOptions{
		Audience: "*", Modules: []Module{styledModule(t, nil, []string{})},
	})
	require.NoError(t, err)
	// A manifest that does not pin the script is refused before the styles.
	other := styledModule(t, []string{first}, []string{first})
	other.SHA256 = hexPinOf("other")
	other.Code = []byte("other")
	_, err = BuildOfflineHTML(week, []byte(marker), OfflineOptions{Audience: "*", Modules: []Module{other}})
	require.ErrorContains(t, err, "does not pin this module-slot script")
}

func contractOf(text string) *Contract {
	sum := sha256.Sum256([]byte(text))
	return &Contract{Text: text, SHA256: hex.EncodeToString(sum[:])}
}

// The vectors ts/test/evidence-contract.test.ts reads too: both builders
// accept and refuse the same contracts, for the same reason.
func TestCheckContractVectors(t *testing.T) {
	var doc struct {
		Vectors []struct {
			Name   string            `json:"name"`
			Text   string            `json:"text"`
			SHA256 string            `json:"sha256"`
			Error  string            `json:"error"`
			Ref    string            `json:"ref"`
			Tiers  map[string]string `json:"tiers"`
		} `json:"vectors"`
	}
	require.NoError(t, json.Unmarshal([]byte(readTestdata(t, "contract-vectors.json")), &doc))
	require.NotEmpty(t, doc.Vectors)
	for _, v := range doc.Vectors {
		got, err := CheckContract(Contract{Text: v.Text, SHA256: v.SHA256})
		if v.Error != "" {
			require.ErrorContains(t, err, v.Error, v.Name)
			continue
		}
		require.NoError(t, err, v.Name)
		require.Equal(t, v.Ref, got.ID+"@"+got.Version, v.Name)
		require.Equal(t, v.Tiers, got.Tiers, v.Name)
	}
}

func TestBuildOfflineHTMLRefusesABadContract(t *testing.T) {
	week := loadWeekBundle(t)
	bad := contractOf(`{"id":"c","version":"1","requirements":[{"id":"a","tier":"optional"}]}`)
	_, err := BuildOfflineHTML(week, []byte(marker), OfflineOptions{Audience: "*", Contract: bad})
	require.ErrorContains(t, err, "tier is not must_have or informational")
	_, err = BuildPresentationFragment(week, []byte(marker), FragmentOptions{OfflineOptions: OfflineOptions{Audience: "*", Contract: bad}})
	require.ErrorContains(t, err, "tier is not must_have or informational")
	other := *contractOf(`{"id":"c","version":"1","requirements":[]}`)
	other.SHA256 = strings.Repeat("0", 64)
	_, err = BuildOfflineHTML(week, []byte(marker), OfflineOptions{Audience: "*", Contract: &other})
	require.ErrorContains(t, err, "do not hash to its contract_sha256")
}

// The token and the offline file come from ts/test/presentation-builder-goldens.test.ts
// ("the Go twin's goldens", with a contract): the same build with the
// compiled contract as a setting.
func TestOfflineHTMLWithContractMatchesTypeScript(t *testing.T) {
	token := strings.TrimSpace(readTestdata(t, "offline-fragment-contract.txt"))
	want := readTestdata(t, "expected-offline-contract.html")
	got, err := OfflineHTMLFromFragment(token, []byte(marker), nil)
	require.NoError(t, err)
	requireSameAsTypeScript(t, got == want, "Go offline file from the fragment differs from TypeScript's")

	payload, err := DecodePresentationFragment(token, 0)
	require.NoError(t, err)
	require.NotNil(t, payload.Contract)
	got, err = BuildOfflineHTML(payload.Bundle, []byte(marker), OfflineOptions{
		Audience: payload.Audience,
		Depth:    payload.Depth,
		ThemeCSS: payload.ThemeCSS,
		Wording:  payload.Wording,
		Contract: payload.Contract,
	})
	require.NoError(t, err)
	requireSameAsTypeScript(t, got == want, "Go offline file differs from TypeScript's")
	require.Contains(t, got, `"contract":{"sha256":"`+payload.Contract.SHA256)

	rebuilt, err := BuildPresentationFragment(payload.Bundle, []byte(marker), FragmentOptions{
		OfflineOptions: OfflineOptions{
			Audience: payload.Audience,
			Depth:    payload.Depth,
			ThemeCSS: payload.ThemeCSS,
			Wording:  payload.Wording,
			Contract: payload.Contract,
		},
		Presentation: payload.Presentation,
		MaxLength:    FragmentTokenMaxLength,
	})
	require.NoError(t, err)
	require.Equal(t, token, rebuilt.Fragment)
}

func TestPresentationFragmentContractShape(t *testing.T) {
	encode := func(contract interface{}) string {
		token, err := bundle.EncodeFragment(map[string]interface{}{
			"fragment_version": PresentationFragmentVersion, "audience": "a", "presentation": "auto",
			"core_runtime_sha256": strings.Repeat("a", 64), "module_sha256": []interface{}{}, "bundle": map[string]interface{}{},
			"contract": contract,
		})
		require.NoError(t, err)
		return token
	}
	got, err := DecodePresentationFragment(encode(map[string]interface{}{"text": "{}", "sha256": strings.Repeat("b", 64)}), 0)
	require.NoError(t, err)
	require.Equal(t, &Contract{Text: "{}", SHA256: strings.Repeat("b", 64)}, got.Contract)
	for name, bad := range map[string]interface{}{
		"not an object": "x",
		"extra member":  map[string]interface{}{"text": "{}", "sha256": strings.Repeat("b", 64), "id": "c"},
		"no text":       map[string]interface{}{"sha256": strings.Repeat("b", 64)},
		"bad digest":    map[string]interface{}{"text": "{}", "sha256": "B"},
	} {
		_, err := DecodePresentationFragment(encode(bad), 0)
		require.ErrorContains(t, err, "contract is not {text, sha256}", name)
	}
}

// Every pack of the shared core-key cases is checked at load with its correct
// wording_sha256: one that carries a core. key is refused as a digest
// mismatch is (contract 7.4), whether or not the schema was run; the rest load.
func TestCheckWordingPackCoreKeyCases(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schemas", "examples", "presentation-manifest-v0", "wording-pack-core-key-cases.json"))
	require.NoError(t, err)
	var doc struct {
		Packs []struct {
			ID          string          `json:"id"`
			Pack        json.RawMessage `json:"pack"`
			SchemaValid bool            `json:"schema_valid"`
		} `json:"packs"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.NotEmpty(t, doc.Packs)
	refused := 0
	for _, c := range doc.Packs {
		_, err := CheckWordingPack(*wordingOf(string(c.Pack)))
		if c.SchemaValid {
			require.NoError(t, err, c.ID)
			continue
		}
		refused++
		require.ErrorContains(t, err, "reserved key", c.ID)
	}
	require.NotZero(t, refused)
}

// The shared cases the TypeScript check answers alike (capsule-viewer#851).
func TestCheckWordingPackSharedCases(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "vectors", "wording-pack-check", "cases.json"))
	require.NoError(t, err)
	var doc struct {
		Packs []struct {
			Name  string          `json:"name"`
			Valid bool            `json:"valid"`
			Pack  json.RawMessage `json:"pack"`
		} `json:"packs"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.NotEmpty(t, doc.Packs)
	for _, c := range doc.Packs {
		_, err := CheckWordingPack(*wordingOf(string(c.Pack)))
		require.Equal(t, c.Valid, err == nil, "%s: %v", c.Name, err)
	}
}

// A pack that names a layout document is refused at build, as the TypeScript
// builder refuses it, so no page carries its title (capsule-viewer#1231).
func TestCheckWordingPackRefusesLayoutSelectors(t *testing.T) {
	for _, key := range []string{"layout.id", "layout.sha256"} {
		pack := `{"wording_pack_version":"aac.wording-pack/v0","id":"t/p@1","locale":"en","entries":{"page.title":"Refused title","` + key + `":"x"}}`
		_, err := CheckWordingPack(*wordingOf(pack))
		require.ErrorContains(t, err, "layout document", key)
	}
	ok := `{"wording_pack_version":"aac.wording-pack/v0","id":"t/p@1","locale":"en","entries":{"page.title":"Fine","layout.grouping":"generic"}}`
	_, err := CheckWordingPack(*wordingOf(ok))
	require.NoError(t, err)
}

// actionstate#2566: the writer's ML-DSA public keys reach the page as
// `candidateKeys`, marked as the page's; a page without them carries neither.
func TestBuildOfflineHTMLCarriesCandidateKeys(t *testing.T) {
	bundle := chartBundle(t)
	key := cosekey.Key{Kty: 7, Alg: -49, Pub: []byte{1, 255}}
	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", CandidateKeys: []cosekey.Key{key}})
	require.NoError(t, err)
	options := bootstrapOptions(t, got)
	require.Equal(t, "page", options["candidateKeysSource"])
	require.Equal(t, []interface{}{map[string]interface{}{"kty": float64(7), "alg": float64(-49), "crv": float64(0), "pub": []interface{}{float64(1), float64(255)}}}, options["candidateKeys"])

	plain, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*"})
	require.NoError(t, err)
	require.NotContains(t, plain, `"candidateKeys"`)
}

// #3208: the x-deal-v1 receipt page's options reach renderOptions under the
// viewer's names, each alone too.
func TestBuildOfflineHTMLCarriesTheReceiptPageOptions(t *testing.T) {
	bundle := chartBundle(t)
	build := func(o OfflineOptions) map[string]interface{} {
		o.Audience = "*"
		got, err := BuildOfflineHTML(bundle, []byte(marker), o)
		require.NoError(t, err)
		return bootstrapOptions(t, got)
	}
	for name, c := range map[string]struct {
		o    OfflineOptions
		want interface{}
	}{
		"countersignedCopy": {OfflineOptions{CountersignedCopy: `{"a":1}`}, map[string]interface{}{"a": float64(1)}},
		"heldOrders":        {OfflineOptions{HeldOrders: `[{"a":"b"}]`}, []interface{}{map[string]interface{}{"a": "b"}}},
		"keptDocuments":     {OfflineOptions{KeptDocuments: `[{"a":"b"}]`}, []interface{}{map[string]interface{}{"a": "b"}}},
		"judged":            {OfflineOptions{Judged: `{"rows":[]}`}, map[string]interface{}{"rows": []interface{}{}}},
		"orderChecks":       {OfflineOptions{OrderChecks: `{"rows":[]}`}, map[string]interface{}{"rows": []interface{}{}}},
		"youChose":          {OfflineOptions{YouChose: []string{}}, []interface{}{}},
		"approvalNotes":     {OfflineOptions{ApprovalNotes: []string{"n"}}, []interface{}{"n"}},
		"youSaidNo":         {OfflineOptions{YouSaidNo: true}, true},
		"guestRun":          {OfflineOptions{GuestRun: true}, true},
	} {
		options := build(c.o)
		assert.EqualValues(t, c.want, options[name], name)
		for _, other := range []string{"countersignedCopy", "heldOrders", "keptDocuments", "judged", "orderChecks", "youChose", "approvalNotes", "youSaidNo", "guestRun"} {
			if other != name {
				assert.NotContains(t, options, other, name)
			}
		}
	}
}

// A shared page holds none of the holder's kept documents, even when its
// caller sets them: the emitter drops them, as the page does (actionstate#4573).
// The same value on the holder's own copy is carried.
func TestASharedPageHoldsNoKeptDocuments(t *testing.T) {
	bundle := chartBundle(t)
	const value = "kd-7f3a-distinct-terms-page"
	kept := `[{"type":"` + value + `"}]`
	for copyOf, carried := range map[string]bool{"shared": false, "private": true, "": true} {
		got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", TrustCopy: copyOf, KeptDocuments: kept})
		require.NoError(t, err, copyOf)
		assert.Equal(t, carried, strings.Contains(got, `"keptDocuments"`), "copy %q", copyOf)
		assert.Equal(t, carried, strings.Contains(got, value), "copy %q", copyOf)
	}
}

// A shared page holds none of the holder's held orders, even when its caller
// sets them: the emitter drops them, as the page does. The same value on the
// holder's own copy is carried.
func TestASharedPageHoldsNoHeldOrders(t *testing.T) {
	bundle := chartBundle(t)
	const value = "ho-7f3a-distinct-order"
	held := `[{"type":"` + value + `"}]`
	for copyOf, carried := range map[string]bool{"shared": false, "private": true, "": true} {
		got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", TrustCopy: copyOf, HeldOrders: held})
		require.NoError(t, err, copyOf)
		assert.Equal(t, carried, strings.Contains(got, `"heldOrders"`), "copy %q", copyOf)
		assert.Equal(t, carried, strings.Contains(got, value), "copy %q", copyOf)
	}
}

// A host's free text that spells one of the shell's placeholders is carried,
// and a value the page could not read refuses the build.
func TestBuildOfflineHTMLReceiptPageOptionValues(t *testing.T) {
	bundle := chartBundle(t)
	text := "see __TITLE_SLOT__ and __BUNDLE_SLOT__"
	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", ApprovalNotes: []string{text}})
	require.NoError(t, err)
	assert.Equal(t, []interface{}{text}, bootstrapOptions(t, got)["approvalNotes"])
	assert.NotContains(t, got, text)

	for name, bad := range map[string]string{
		"not JSON": "{", "two values": "{} {}", "a fraction": `{"a":0.5}`, "a prototype": `{"__proto__":{}}`,
	} {
		_, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Judged: bad})
		assert.ErrorContains(t, err, "judged", name)
		assert.True(t, err != nil && strings.Contains(err.Error(), "no page is written"), name)
	}
}
