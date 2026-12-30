// SPDX-License-Identifier: Apache-2.0

package writer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sample = "{\"a\": \"q\\\"\\\\\\n\\r\\t\\b\\f\\u0001\\u001f é ✓   /\", \"b\": [1, true, null, {}, []], \"c\": {\"d\": []}}"

// The serialisations are Python's, byte for byte: these strings are what
// json.dumps(value, ensure_ascii=False, separators=(", ", ": ")) and
// json.dumps(value, indent=2, ensure_ascii=False) print for the same value.
func TestSerialisationIsPythons(t *testing.T) {
	v, err := decode([]byte(sample))
	require.NoError(t, err)
	assert.Equal(t, sample, inline(v))
	assert.Equal(t, "{\n  \"a\": \"q\\\"\\\\\\n\\r\\t\\b\\f\\u0001\\u001f é ✓   /\",\n  \"b\": [\n    1,\n    true,\n    null,\n    {},\n    []\n  ],\n  \"c\": {\n    \"d\": []\n  }\n}", indented(v))
}

// A number keeps its written text, unlike Python's 2.50 -> 2.5 (see the
// package comment).
func TestDecodeKeepsOrderAndRefusesTrailingData(t *testing.T) {
	v, err := decode([]byte(`{"z": 1, "a": 2.50}`))
	require.NoError(t, err)
	assert.Equal(t, `{"z": 1, "a": 2.50}`, inline(v))
	_, err = decode([]byte(`{} {}`))
	assert.Error(t, err)
	_, err = decode([]byte(`{"a": `))
	assert.Error(t, err)
}

// A key twice in one object is refused, at any depth (capsule-viewer#944);
// the same key in two sibling objects is not a duplicate.
func TestDecodeRefusesADuplicateKey(t *testing.T) {
	_, err := decode([]byte(`{"a": 1, "a": 1}`))
	assert.EqualError(t, err, `duplicate key "a"`)
	_, err = decode([]byte(`{"x": [{"b": 1, "c": 2, "b": 3}]}`))
	assert.EqualError(t, err, `duplicate key "b"`)
	v, err := decode([]byte(`{"x": {"a": 1}, "y": {"a": 1}}`))
	require.NoError(t, err)
	assert.Equal(t, `{"x": {"a": 1}, "y": {"a": 1}}`, inline(v))
}

func TestWithExecutableReplacesInPlaceOrAppends(t *testing.T) {
	v, err := decode([]byte(`{"id": "m", "executable": {"x": 1}, "z": true}`))
	require.NoError(t, err)
	assert.Equal(t, `{"id": "m", "executable": {"carrier": "module-slot", "script_sha256": "s", "style_sha256": ["c"]}, "z": true}`,
		inline(v.(object).withExecutable("s", "c")))
	v, err = decode([]byte(`{"id": "m"}`))
	require.NoError(t, err)
	assert.Equal(t, `{"id": "m", "executable": {"carrier": "module-slot", "script_sha256": "s", "style_sha256": ["c"]}}`,
		inline(v.(object).withExecutable("s", "c")))
}

func TestFill(t *testing.T) {
	core := []byte("a\n  var KIND = \"x\"; // @generated KIND\n  var WORDS = {}; // @generated WORDS\nb\n")
	got, err := Fill(core, map[string]string{"KIND": `"seller"`, "WORDS": `{"k": "v"}`})
	require.NoError(t, err)
	assert.Equal(t, "a\n  var KIND = \"seller\"; // @generated KIND\n  var WORDS = {\"k\": \"v\"}; // @generated WORDS\nb\n", string(got))

	// A line this does not fill, or a value with no line, is refused.
	_, err = Fill(core, map[string]string{"KIND": `"seller"`})
	assert.ErrorContains(t, err, "exactly the generated lines")
	_, err = Fill(core, map[string]string{"KIND": `"a"`, "WORDS": `{}`, "PACK": `{}`})
	assert.ErrorContains(t, err, "exactly the generated lines")
	// The variable and the marker must name the same thing.
	_, err = Fill([]byte("  var KIND = 1; // @generated WORDS\n"), map[string]string{"KIND": "2"})
	assert.ErrorContains(t, err, "names WORDS")
}

func TestOutputsRefusesMissingInputs(t *testing.T) {
	_, err := Outputs(Sources{Dir: t.TempDir(), KitCSS: "nope.css"})
	assert.Error(t, err)
	// The dark overrides are an input too: a checkout without them fails.
	src := DefaultSources(filepath.Join("..", ".."))
	src.KitDarkCSS = filepath.Join(t.TempDir(), "nope.css")
	_, err = Outputs(src)
	assert.Error(t, err)
}

// The shared layer order and status words (capsule-viewer#448) are composed into every script after the receipt's
// own words; a word in both packs is refused, and the page names both packs.
func TestOutputsComposesTheSharedPack(t *testing.T) {
	src := DefaultSources(filepath.Join("..", ".."))
	out, err := Outputs(src)
	require.NoError(t, err)
	script := string(out["receipt_deal.js"])
	assert.Contains(t, script, `"trust.rewritten.met": "Unchanged since it was logged"`)
	assert.Contains(t, script, `var SHARED_PACK = {"id": "capsuleviewer.dealing.wording/v0"`)
	assert.Contains(t, script, `var ORDER = {"layers": ["verdict", "facts", "trust", "technical"]`)
	// A changed shared pack changes every script, so a stale one is caught.
	dir := t.TempDir()
	changed := filepath.Join(dir, "dealing.en.json")
	raw, err := os.ReadFile(src.Shared)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(changed, []byte(strings.Replace(string(raw), `"noun.deal": "Deal"`, `"noun.deal": "Trade"`, 1)), 0o600))
	src.Shared = changed
	out2, err := Outputs(src)
	require.NoError(t, err)
	assert.NotEqual(t, string(out["receipt_deal.js"]), string(out2["receipt_deal.js"]))
	assert.Contains(t, string(out2["receipt_deal.js"]), `"noun.deal": "Trade"`)
}

func TestOutputsRefusesAWordInBothPacks(t *testing.T) {
	src := DefaultSources(filepath.Join("..", ".."))
	raw, err := os.ReadFile(src.Shared)
	require.NoError(t, err)
	// deal.dash is the receipt pack's own.
	clash := strings.Replace(string(raw), `"noun.deal": "Deal"`, `"deal.dash": "-", "noun.deal": "Deal"`, 1)
	path := filepath.Join(t.TempDir(), "dealing.en.json")
	require.NoError(t, os.WriteFile(path, []byte(clash), 0o600))
	src.Shared = path
	_, err = Outputs(src)
	assert.ErrorContains(t, err, `"deal.dash" is in both`)
}

// go generate refuses a wording pack with a key twice, naming the pack and the
// key, so no generated script carries a duplicate (capsule-viewer#944).
func TestOutputsRefusesADuplicateKeyInAWordingPack(t *testing.T) {
	src := DefaultSources(filepath.Join("..", ".."))
	dir := t.TempDir()
	// Outputs reads these from Dir before it decodes wording-en.json.
	for _, name := range []string{"receipt_core.js", "seal-shapes.json", "receipt.css", "amount-format.js"} {
		raw, err := os.ReadFile(filepath.Join(src.Dir, name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), raw, 0o600))
	}
	raw, err := os.ReadFile(filepath.Join(src.Dir, "wording-en.json"))
	require.NoError(t, err)
	dup := strings.Replace(string(raw), `"deal.dash": "-",`, `"deal.dash": "-", "deal.dash": "-",`, 1)
	require.NotEqual(t, string(raw), dup)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "wording-en.json"), []byte(dup), 0o600))
	own := src
	own.Dir = dir
	_, err = Outputs(own)
	assert.EqualError(t, err, `wording-en.json: duplicate key "deal.dash"`)

	raw, err = os.ReadFile(src.Shared)
	require.NoError(t, err)
	dup = strings.Replace(string(raw), `"noun.deal": "Deal"`, `"noun.deal": "Deal", "noun.deal": "Deal"`, 1)
	require.NotEqual(t, string(raw), dup)
	path := filepath.Join(t.TempDir(), "dealing.en.json")
	require.NoError(t, os.WriteFile(path, []byte(dup), 0o600))
	src.Shared = path
	_, err = Outputs(src)
	assert.EqualError(t, err, `dealing.en.json: duplicate key "noun.deal"`)
}

// Every kind of JSON value is written back as it was read, numbers with their text.
func TestEveryKindOfValueIsWrittenBack(t *testing.T) {
	v, err := decode([]byte(`{"a":[1.50,-2e3,true,false,null,"<é>"],"b":{},"c":[]}`))
	require.NoError(t, err)
	assert.Equal(t, `{"a": [1.50, -2e3, true, false, null, "<é>"], "b": {}, "c": []}`, inline(v))
}
