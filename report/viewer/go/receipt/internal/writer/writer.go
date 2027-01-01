// SPDX-License-Identifier: Apache-2.0

// Package writer writes the receipt package's generated files: one
// module-slot script per receipt module and the manifest that pins it. Each
// script is receipt_core.js with its "@generated" lines filled: the module
// it registers, its manifest (with script_sha256 all zeros, as a script
// cannot carry its own digest), the words of the example English wording
// pack (compiled in: the script reads no pack), the pack's id and sha256, the
// kit stylesheet (src/capsule_viewer/static/kit.css, the one copy), the
// receipt's dark overrides (static/kit-dark.css), the receipt's own rules
// (receipt.css; the manifest pins the three by style_sha256, in that order)
// and the seller kind.
//
// It writes the same bytes the Python writer (capsule_viewer.receipt_slot)
// wrote for capsule-viewer 0.25.0 (apart from the dark overrides and the
// words added since, capsule-viewer#391, and the provider's script and
// manifest, which that writer never wrote, #390), so the JSON it fills in is serialised the
// way Python's json.dumps does: keys in file order, non-ASCII text as is,
// and only '"', '\\' and control characters escaped. One difference: a number
// keeps the text it was written with (Python would print 2.50 as 2.5); no
// input carries such a number, and TestGeneratedFilesAreCurrent would show
// one that did.
package writer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Kinds are the receipt modules, in the order the package lists them: the
// three x-deal-v0 modules, the x-deal-v1 deal module and the provider's own
// receipt for an exchange it served (capsule-viewer#390).
var Kinds = []string{"unilateral", "seller", "bilateral", "deal", "provider"}

// SellerKind is the seller copy's bundle extension kind.
const SellerKind = "x-deal-seller/v0"

const zero = "0000000000000000000000000000000000000000000000000000000000000000"

// generated matches one "@generated" line of receipt_core.js; the two names
// must agree (RE2 has no backreference, so Fill checks it).
var generated = regexp.MustCompile(`(?m)^(  var (\w+) = ).*; // @generated (\w+)$`)

// Sources are the inputs: the package directory (receipt_core.js, the
// hand-edited manifest-<kind>.json, wording-en.json and receipt.css) and the
// kit stylesheet and its dark overrides.
//
// Shared is the one layer order and status-word pack every deal surface reads
// (ts/src/wording/dealing.en.json, capsule-viewer#448). Its entries are
// composed after the receipt pack's in every script; a key in both packs is
// an error, so a word has one source.
type Sources struct {
	Dir        string
	KitCSS     string
	KitDarkCSS string
	Shared     string
	// Skeleton is the page skeleton the deal receipt and History draw
	// (ts/src/page-skeleton.json, capsule-viewer#1282): the block ids and
	// their order, compiled into every script as SKELETON.
	Skeleton string
	// Strip takes the source comments out of a shipped script or stylesheet,
	// by its file name (actionstate#4671). The generator (../gen) sets it; nil
	// ships each as written.
	Strip func(name string, code []byte) ([]byte, error)
}

// DefaultSources are the inputs of a capsule-viewer checkout, from the
// receipt package's directory.
func DefaultSources(dir string) Sources {
	static := filepath.Join(dir, "..", "..", "src", "capsule_viewer", "static")
	return Sources{
		Dir: dir, KitCSS: filepath.Join(static, "kit.css"), KitDarkCSS: filepath.Join(static, "kit-dark.css"),
		Shared:   filepath.Join(dir, "..", "..", "ts", "src", "wording", "dealing.en.json"),
		Skeleton: filepath.Join(dir, "..", "..", "ts", "src", "page-skeleton.json"),
	}
}

// The kit stylesheet is shared with the kit's other modules, which insert it
// under the same element id, so it is pinned and inserted unchanged. The
// dark overrides (generated from tokens/tokens.json by scripts/gen-tokens.py)
// are a second stylesheet of the receipt's own: they apply inside a receipt
// only and follow the colour scheme the host page declares, so a receipt on a
// dark page is dark and one on a page that declares none stays light
// (capsule-viewer#391). receipt.css is a third, also the receipt's own and
// scoped to a receipt: a word in a table cell never breaks inside
// (capsule-viewer#429).

// licenceHeader is the one-line SPDX comment that opens a source file. The
// shipped pages and the embedded stylesheets carry none: a host that embeds
// them (capsule-cli's binary) must not carry a licence header or a company
// name from here (capsule-viewer#782).
var licenceHeader = regexp.MustCompile(`^(?:/\*|//) SPDX-License-Identifier:[^\n]*\n`)

// StripLicence drops a leading one-line SPDX comment, so the generated
// scripts, their pinned digests and the copies are all of the same bytes.
func StripLicence(b []byte) []byte {
	return licenceHeader.ReplaceAll(b, nil)
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Outputs returns each generated file's name, relative to Dir, and bytes.
func Outputs(s Sources) (map[string][]byte, error) {
	core, err := os.ReadFile(filepath.Join(s.Dir, "receipt_core.js"))
	if err != nil {
		return nil, err
	}
	core = StripLicence(core)
	pack, err := os.ReadFile(filepath.Join(s.Dir, "wording-en.json"))
	if err != nil {
		return nil, err
	}
	sealRaw, err := os.ReadFile(filepath.Join(s.Dir, "seal-shapes.json"))
	if err != nil {
		return nil, err
	}
	seal, err := decode(sealRaw)
	if err != nil {
		return nil, fmt.Errorf("seal-shapes.json: %w", err)
	}
	amountRaw, err := os.ReadFile(filepath.Join(s.Dir, "amount-format.js"))
	if err != nil {
		return nil, err
	}
	amount := StripLicence(amountRaw)
	css, err := os.ReadFile(s.KitCSS)
	if err != nil {
		return nil, err
	}
	css = StripLicence(css)
	dark, err := os.ReadFile(s.KitDarkCSS)
	if err != nil {
		return nil, err
	}
	dark = StripLicence(dark)
	own, err := os.ReadFile(filepath.Join(s.Dir, "receipt.css"))
	if err != nil {
		return nil, err
	}
	own = StripLicence(own)
	strip := s.Strip
	if strip == nil {
		strip = func(_ string, code []byte) ([]byte, error) { return code, nil }
	}
	if css, err = strip(StyleCopies[0], css); err != nil {
		return nil, err
	}
	if dark, err = strip(StyleCopies[1], dark); err != nil {
		return nil, err
	}
	if own, err = strip(PageCSS, own); err != nil {
		return nil, err
	}
	packValue, err := decode(pack)
	if err != nil {
		return nil, fmt.Errorf("wording-en.json: %w", err)
	}
	packObj, ok := packValue.(object)
	if !ok {
		return nil, errors.New("wording-en.json is not an object")
	}
	entries, okE := packObj.get("entries")
	id, okI := packObj.get("id")
	if !okE || !okI {
		return nil, errors.New("wording-en.json has no id or entries")
	}
	skeletonRaw, err := os.ReadFile(s.Skeleton)
	if err != nil {
		return nil, err
	}
	skeleton, err := decode(skeletonRaw)
	if err != nil {
		return nil, fmt.Errorf("page-skeleton.json: %w", err)
	}
	// The skeleton's "about" is a note to us, not something a script reads, so
	// it does not ship.
	if o, ok := skeleton.(object); ok && s.Strip != nil {
		skeleton = o.without("about")
	}
	shared, err := os.ReadFile(s.Shared)
	if err != nil {
		return nil, err
	}
	sharedValue, err := decode(shared)
	if err != nil {
		return nil, fmt.Errorf("dealing.en.json: %w", err)
	}
	sharedObj, ok := sharedValue.(object)
	if !ok {
		return nil, errors.New("dealing.en.json is not an object")
	}
	sharedEntries, okSE := sharedObj.get("entries")
	sharedID, okSI := sharedObj.get("id")
	if !okSE || !okSI {
		return nil, errors.New("dealing.en.json has no id or entries")
	}
	ownWords, _ := entries.(object)
	sharedWords, _ := sharedEntries.(object)
	if ownWords == nil || sharedWords == nil {
		return nil, errors.New("a wording pack's entries is not an object")
	}
	// The receipt's own words first, then the shared ones, so the one pack
	// the script draws from has each word once.
	composed := make(object, 0, len(ownWords)+len(sharedWords))
	composed = append(composed, ownWords...)
	for _, m := range sharedWords {
		if _, dup := ownWords.get(m.key); dup {
			return nil, fmt.Errorf("wording key %q is in both wording-en.json and dealing.en.json", m.key)
		}
		composed = append(composed, m)
	}
	var order object
	for _, k := range []string{"layers", "trust", "technical"} {
		v, ok := sharedObj.get(k)
		if !ok {
			return nil, fmt.Errorf("dealing.en.json has no %s", k)
		}
		order = append(order, member{k, v})
	}
	out := make(map[string][]byte, 2*len(Kinds)+2+len(StyleCopies))
	var manifests object
	var unstripped []byte
	for _, kind := range Kinds {
		raw, err := os.ReadFile(filepath.Join(s.Dir, "manifest-"+kind+".json"))
		if err != nil {
			return nil, err
		}
		m, err := decode(raw)
		if err != nil {
			return nil, fmt.Errorf("manifest-%s.json: %w", kind, err)
		}
		mo, ok := m.(object)
		if !ok {
			return nil, fmt.Errorf("manifest-%s.json is not an object", kind)
		}
		values := map[string]string{
			"KIND":         inline(text(kind)),
			"MANIFEST":     inline(mo.withExecutable(zero, digest(css), digest(dark), digest(own))),
			"WORDS":        inline(composed),
			"PACK":         inline(object{{"id", id}, {"sha256", text(digest(pack))}}),
			"SHARED_PACK":  inline(object{{"id", sharedID}, {"sha256", text(digest(shared))}}),
			"SKELETON":     inline(skeleton),
			"ORDER":        inline(order),
			"KIT_CSS":      inline(text(css)),
			"KIT_DARK_CSS": inline(text(dark)),
			"RECEIPT_CSS":  inline(text(own)),
			"SELLER_KIND":  inline(text(SellerKind)),
			"SEAL":         inline(seal),
		}
		script, err := Fill(core, values)
		if err != nil {
			return nil, err
		}
		script, err = fillAmountFormat(script, amount)
		if err != nil {
			return nil, err
		}
		// The npm package's copy is made from the script as written: its
		// build minifies it, and typescript needs its ending as it is.
		if kind == Kinds[0] {
			unstripped = script
		}
		if script, err = strip("receipt_"+kind+".js", script); err != nil {
			return nil, err
		}
		out["receipt_"+kind+".js"] = script
		final := mo.withExecutable(digest(script), digest(css), digest(dark), digest(own))
		out["manifest-"+kind+".json"] = append([]byte(indented(final)), '\n')
		manifests = append(manifests, member{kind, final})
	}
	ts, err := typescript(unstripped, manifests)
	if err != nil {
		return nil, err
	}
	out[TSModule] = ts
	words, err := coreWords(packObj, entries)
	if err != nil {
		return nil, err
	}
	out[TSWords] = words
	out[TSSeal] = sealModule(seal)
	out[TSAmount] = amountModule(amount)
	// Byte-identical copies of the kit stylesheet and its dark overrides, so
	// the package can embed them (go:embed cannot reach outside the Go
	// module) and return them beside the scripts that inline them.
	out[StyleCopies[0]] = css
	out[StyleCopies[1]] = dark
	if s.Strip != nil {
		out[PageCSS] = own
	}
	return out, nil
}

// StyleCopies are the generated copies of the kit stylesheet and its dark
// overrides, in that order, relative to Dir.
var StyleCopies = []string{"kit.css", "kit-dark.css"}

// PageCSS is the generated copy of receipt.css without its comments, the bytes
// the package embeds and the manifests pin; written when Strip is set.
const PageCSS = "receipt-page.css"

// TSSeal is where the seal's shape list is written for the History page,
// relative to the receipt package's directory.
const TSSeal = "../../ts/src/seal-shapes.ts"

// sealModule is the TypeScript form of seal-shapes.json, the one list of the
// harbour seal's shapes that the receipt scripts and the History page draw
// (capsule-viewer#677).
func sealModule(seal jsonValue) []byte {
	var b strings.Builder
	b.WriteString("// GENERATED by `go generate` in go/receipt (go/receipt/internal/writer) from\n")
	b.WriteString("// go/receipt/seal-shapes.json. Do not edit by hand.\n\n")
	b.WriteString("/** One drawn shape: its SVG tag and attributes, in drawing order. */\n")
	b.WriteString("export type SealShape = readonly [string, Readonly<Record<string, string>>];\n\n")
	b.WriteString("/**\n * The harbour seal's shapes, from the design's three moods. A mood is drawn as back, its own `behind`\n")
	b.WriteString(" * shapes, head, then its `front` shapes; no mood draws back and head alone.\n */\n")
	b.WriteString("export const SEAL_SHAPES: {\n")
	b.WriteString("  readonly back: readonly SealShape[];\n")
	b.WriteString("  readonly head: readonly SealShape[];\n")
	b.WriteString("  readonly whiskers: readonly SealShape[];\n")
	b.WriteString("  readonly moods: Readonly<Record<string, { readonly behind: readonly SealShape[]; readonly front: readonly SealShape[] }>>;\n")
	b.WriteString("  readonly ball: Readonly<Record<string, readonly SealShape[]>>;\n")
	b.WriteString("} = " + indented(seal) + ";\n\n")
	b.WriteString("/**\n * The shapes a mood draws, in drawing order; an unknown or empty mood draws the bare seal. From 64 px up the design adds\n")
	b.WriteString(" * whiskers before the flipper (`size` is the drawn width in px; the receipt and the History rows draw under it).\n */\n")
	b.WriteString("export function sealShapes(mood: string, size = 0): readonly SealShape[] {\n")
	b.WriteString("  const m = SEAL_SHAPES.moods[mood] ?? { behind: [], front: [] };\n")
	b.WriteString("  let front = m.front;\n")
	b.WriteString("  if (size >= 64 && front.length > 0) {\n")
	b.WriteString("    const flipper = front.findIndex(([tag, a]) => tag === \"path\" && (a[\"d\"] ?? \"\").startsWith(\"M76 76\"));\n")
	b.WriteString("    if (flipper >= 0) front = [...front.slice(0, flipper), ...SEAL_SHAPES.whiskers, ...front.slice(flipper)];\n")
	b.WriteString("  }\n")
	b.WriteString("  return [...SEAL_SHAPES.back, ...m.behind, ...SEAL_SHAPES.head, ...front];\n")
	b.WriteString("}\n")
	b.WriteString("\n/**\n * The ball alone (the Action State mark without the character), in one of its three trust states: `sealed`, `incomplete`\n")
	b.WriteString(" * or `conflicting`, drawn in a 100 by 100 box. An unknown state draws nothing.\n */\n")
	b.WriteString("export function ballShapes(state: string): readonly SealShape[] {\n")
	b.WriteString("  return SEAL_SHAPES.ball[state] ?? [];\n")
	b.WriteString("}\n")
	return []byte(b.String())
}

// TSModule is where the npm package's copy of the receipt modules is
// written, relative to the receipt package's directory.
const TSModule = "../../ts/src/receipt-core.generated.ts"

const scriptEnd = "})(typeof globalThis !== \"undefined\" ? globalThis : this);\n"

// TSWords is where the receipt pack's words the core draws on a receipt
// page are written, relative to the receipt package's directory.
const TSWords = "../../ts/src/receipt-core-words.generated.ts"

// CoreRecordPrefix marks the receipt pack's entries for the core's record
// views on a receipt page: they are laid over the generic pack's record words
// (capsule-viewer#489).
const CoreRecordPrefix = "record.rung."

// CorePagePrefixes mark the receipt pack's other entries the core draws on a
// receipt page: its own lines there, capsulectl's book-witness lines, the
// proof panel's check labels and the countersigned copy's stamp line (#518),
// said the same way the module says them.
var CorePagePrefixes = []string{"receipt_page.", "rung.book_witness", "deal.proof.", "deal.stamp.countersigned.filled_copy", "deal.stamp.countersigned.partial_copy"}

// coreWords is the TypeScript copy of the receipt pack's entries the core
// draws (receipt view-model note section 3, row 3 of section 7): the
// record words as a wording pack of their own, with its exact text and
// SHA-256 so the core checks it as it checks any host pack, and the page
// lines as plain entries. The receipt pack stays their one source.
func coreWords(pack object, entries jsonValue) ([]byte, error) {
	all, ok := entries.(object)
	if !ok {
		return nil, errors.New("wording-en.json entries is not an object")
	}
	var record, page object
	for _, m := range all {
		if strings.HasPrefix(m.key, CoreRecordPrefix) {
			record = append(record, m)
			continue
		}
		for _, prefix := range CorePagePrefixes {
			if strings.HasPrefix(m.key, prefix) {
				page = append(page, m)
				break
			}
		}
	}
	if len(record) == 0 {
		return nil, errors.New("wording-en.json has no record.rung. entries for the core")
	}
	var head object
	for _, m := range pack {
		if m.key != "entries" {
			head = append(head, m)
		}
	}
	recordPack := append([]byte(indented(append(head, member{"entries", record}))), '\n')
	var b strings.Builder
	b.WriteString("// GENERATED by `go generate` in go/receipt (go/receipt/internal/writer) from\n")
	b.WriteString("// go/receipt/wording-en.json. Do not edit by hand.\n\n")
	b.WriteString("/** The receipt pack's record words, laid over the generic pack's on a receipt page: the pack's exact text and its SHA-256. */\n")
	b.WriteString("export const RECEIPT_RECORD_PACK = {\n  pack: ")
	b.WriteString(inline(text(recordPack)))
	b.WriteString(",\n  sha256: ")
	b.WriteString(inline(text(digest(recordPack))))
	b.WriteString(",\n} as const;\n\n")
	b.WriteString("/** The receipt pack's lines the core draws on a receipt page, by key. */\n")
	b.WriteString("export const RECEIPT_PAGE_WORDS: Readonly<Record<string, string>> = ")
	b.WriteString(indented(page))
	b.WriteString(";\n")
	return []byte(b.String()), nil
}

// typescript is the npm package's copy: the first module's script run
// against a private root (so it registers nothing on the page it is bundled
// into), its CapsuleViewerReceipt API, and the manifests as the Go
// package ships them. One script serves every kind: its createModule draws
// any of them, and the manifests are given beside it.
func typescript(script []byte, manifests object) ([]byte, error) {
	body := string(script)
	if !strings.HasSuffix(body, scriptEnd) {
		return nil, errors.New("receipt script does not end with its globalThis call")
	}
	var b strings.Builder
	b.WriteString("// @ts-nocheck\n")
	b.WriteString("// GENERATED by `go generate` in go/receipt (go/receipt/internal/writer) from\n")
	b.WriteString("// go/receipt/receipt_unilateral.js and the manifests. Do not edit by hand.\n")
	b.WriteString("const root = {};\n")
	b.WriteString(strings.TrimSuffix(body, scriptEnd))
	b.WriteString("})(root);\n\n")
	b.WriteString("/** The receipt script's API (CapsuleViewerReceipt), from a private root. */\n")
	b.WriteString("export const RECEIPT_CORE = root.CapsuleViewerReceipt;\n\n")
	b.WriteString("/** The receipt modules' manifests, by kind, as go/receipt ships them. */\n")
	b.WriteString("export const RECEIPT_MANIFESTS = ")
	b.WriteString(indented(manifests))
	b.WriteString(";\n")
	return []byte(b.String()), nil
}

// Fill replaces the value of each "@generated" line of core with values[name],
// and fails unless core carries exactly those lines.
func Fill(core []byte, values map[string]string) ([]byte, error) {
	var names []string
	var bad error
	filled := generated.ReplaceAllFunc(core, func(line []byte) []byte {
		m := generated.FindSubmatch(line)
		name := string(m[2])
		if name != string(m[3]) {
			bad = fmt.Errorf("receipt_core.js: the @generated line for %s names %s", name, m[3])
			return line
		}
		names = append(names, name)
		v, ok := values[name]
		if !ok {
			return line
		}
		return []byte(string(m[1]) + v + "; // @generated " + name)
	})
	if bad != nil {
		return nil, bad
	}
	want := make([]string, 0, len(values))
	for k := range values {
		want = append(want, k)
	}
	sort.Strings(names)
	sort.Strings(want)
	if strings.Join(names, ",") != strings.Join(want, ",") {
		return nil, errors.New("receipt_core.js does not carry exactly the generated lines this fills")
	}
	return filled, nil
}

// jsonValue is one JSON value as the writer keeps it: it writes itself the way
// json.dumps does, on one line or indented under pad.
type jsonValue interface {
	write(b *strings.Builder, pad string, indent bool)
}

// object is a JSON object that keeps its members in order.
type object []member

type member struct {
	key   string
	value jsonValue
}

// array is a JSON array.
type array []jsonValue

// text is a JSON string.
type text string

// literal is a number, true, false or null, written as it was read.
type literal string

// without is o less its member key.
func (o object) without(key string) object {
	kept := make(object, 0, len(o))
	for _, m := range o {
		if m.key != key {
			kept = append(kept, m)
		}
	}
	return kept
}

func (o object) get(key string) (jsonValue, bool) {
	for _, m := range o {
		if m.key == key {
			return m.value, true
		}
	}
	return nil, false
}

// withExecutable is the manifest with its executable block replaced (or
// added last), pinning the script and its stylesheets, in insertion order.
func (o object) withExecutable(script string, styles ...string) object {
	pins := make(array, len(styles))
	for i, style := range styles {
		pins[i] = text(style)
	}
	exec := object{{"carrier", text("module-slot")}, {"script_sha256", text(script)}, {"style_sha256", pins}}
	out := make(object, 0, len(o)+1)
	found := false
	for _, m := range o {
		if m.key == "executable" {
			out = append(out, member{"executable", exec})
			found = true
			continue
		}
		out = append(out, m)
	}
	if !found {
		out = append(out, member{"executable", exec})
	}
	return out
}

// decode reads one JSON value, keeping object member order and number text.
func decode(b []byte) (jsonValue, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	v, err := readValue(d)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("trailing data after the JSON value")
	}
	return v, nil
}

func readValue(d *json.Decoder) (jsonValue, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t := t.(type) {
	case json.Delim:
		switch t {
		case '{':
			// A key twice in one object would leave one value silently
			// winning wherever the object is written out (a duplicate key in
			// a generated script, capsule-viewer#944), so it is refused.
			o := object{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return nil, err
				}
				key, ok := k.(string)
				if !ok {
					return nil, errors.New("an object key is not a string")
				}
				if _, dup := o.get(key); dup {
					return nil, fmt.Errorf("duplicate key %q", key)
				}
				v, err := readValue(d)
				if err != nil {
					return nil, err
				}
				o = append(o, member{key, v})
			}
			_, err := d.Token()
			return o, err
		case '[':
			a := array{}
			for d.More() {
				v, err := readValue(d)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			_, err := d.Token()
			return a, err
		}
		return nil, fmt.Errorf("unexpected %v", t)
	case string:
		return text(t), nil
	case json.Number:
		return literal(t.String()), nil
	case bool:
		return literal(strconv.FormatBool(t)), nil
	case nil:
		return literal("null"), nil
	default:
		return nil, fmt.Errorf("unexpected %v", t)
	}
}

// inline is json.dumps(v, ensure_ascii=False, separators=(", ", ": ")).
func inline(v jsonValue) string {
	var b strings.Builder
	v.write(&b, "", false)
	return b.String()
}

// indented is json.dumps(v, indent=2, ensure_ascii=False).
func indented(v jsonValue) string {
	var b strings.Builder
	v.write(&b, "", true)
	return b.String()
}

func (o object) write(b *strings.Builder, pad string, indent bool) {
	if len(o) == 0 {
		b.WriteString("{}")
		return
	}
	b.WriteByte('{')
	inner := pad + "  "
	for i, m := range o {
		sep(b, i, inner, indent)
		quote(b, m.key)
		b.WriteString(": ")
		m.value.write(b, inner, indent)
	}
	end(b, pad, indent)
	b.WriteByte('}')
}

func (a array) write(b *strings.Builder, pad string, indent bool) {
	if len(a) == 0 {
		b.WriteString("[]")
		return
	}
	b.WriteByte('[')
	inner := pad + "  "
	for i, e := range a {
		sep(b, i, inner, indent)
		e.write(b, inner, indent)
	}
	end(b, pad, indent)
	b.WriteByte(']')
}

func (t text) write(b *strings.Builder, _ string, _ bool) { quote(b, string(t)) }

func (l literal) write(b *strings.Builder, _ string, _ bool) { b.WriteString(string(l)) }

func sep(b *strings.Builder, i int, inner string, indent bool) {
	switch {
	case indent:
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
		b.WriteString(inner)
	case i > 0:
		b.WriteString(", ")
	}
}

func end(b *strings.Builder, pad string, indent bool) {
	if indent {
		b.WriteByte('\n')
		b.WriteString(pad)
	}
}

// quote writes s as Python's json.dumps(ensure_ascii=False) does.
func quote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// amountBlock matches the block of receipt_core.js that holds the one amount and value-band formatter
// (go/receipt/amount-format.js, capsule-viewer#844): the lines between the two markers are replaced by the file.
var amountBlock = regexp.MustCompile(`(?s)(  // @inline amount-format begin\n).*?(  // @inline amount-format end\n)`)

// fillAmountFormat puts the formatter source between the markers of a filled script, and fails unless the script
// carries the markers exactly once.
func fillAmountFormat(script, source []byte) ([]byte, error) {
	if len(amountBlock.FindAll(script, -1)) != 1 {
		return nil, errors.New("receipt_core.js does not carry exactly one @inline amount-format block")
	}
	body := bytes.TrimRight(source, "\n")
	return amountBlock.ReplaceAllFunc(script, func(b []byte) []byte {
		m := amountBlock.FindSubmatch(b)
		out := append([]byte{}, m[1]...)
		out = append(out, body...)
		out = append(out, '\n')
		return append(out, m[2]...)
	}), nil
}

// TSAmount is where the formatter's TypeScript copy is written, relative to the receipt package's directory.
const TSAmount = "../../ts/src/amount-format.generated.ts"

// typeComment matches a type written as a comment in amount-format.js (`/*: string */`), which is a plain comment in
// the script and a type annotation in the TypeScript copy.
var typeComment = regexp.MustCompile(`/\*: ([^*]+?) \*/`)

// amountModule is the TypeScript form of amount-format.js: the same text with its comment types written out, and its
// functions exported.
func amountModule(source []byte) []byte {
	var b strings.Builder
	b.WriteString("// SPDX-License-Identifier: Apache-2.0\n")
	b.WriteString("// Code generated by `go generate` in go/receipt from go/receipt/amount-format.js. Do not edit by hand.\n")
	b.WriteString("/* eslint-disable */\n\n")
	b.Write(typeComment.ReplaceAll(bytes.TrimRight(source, "\n"), []byte(": $1")))
	b.WriteString("\n\nexport { grouped, amountText, comparedAmountTexts, bandFloorText };\n")
	return []byte(b.String())
}
