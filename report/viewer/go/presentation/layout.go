// SPDX-License-Identifier: BSD-3-Clause

package presentation

// The contract-report layout document and its checker
// (docs/design/contract-report-custom-layouts.md sections 4.1 and 4.2,
// capsule-viewer#1231). This file is the Go reference; ts/src/
// contract-report-layout.ts is its port. Both run the shared vectors in
// vectors/contract-report-layout/, which are normative for both: a refusal
// that differs from a vector is a bug in the implementation, not in the
// vector.
//
// Phase 1 keeps the format and the catalog internal: no host pack may name a
// layout, so nothing here is public until the design's phase 3.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// LayoutVersion is the constant `layout_version` of a layout document.
const LayoutVersion = "contract-report-layout/v1"

// The refusal codes of the checker (section 4.2). Every refusal names the
// JSON pointer of what it refuses.
const (
	LayoutNotJSON            = "layout-not-json"
	LayoutBadShape           = "layout-bad-shape"
	LayoutUnsupportedMember  = "layout-unsupported-member"
	LayoutDuplicateMember    = "layout-duplicate-member"
	LayoutBadID              = "layout-bad-id"
	LayoutReservedID         = "layout-reserved-id"
	LayoutUnknownBlock       = "layout-unknown-block"
	LayoutBadParameter       = "layout-bad-parameter"
	LayoutBlocksAPI          = "layout-blocks-api"
	LayoutMisplacedBlock     = "layout-misplaced-block"
	LayoutRepeatedBlock      = "layout-repeated-block"
	LayoutMissingRequirement = "layout-missing-requirement"
	LayoutNoHome             = "layout-no-home"
	LayoutMissingDisclosure  = "layout-missing-disclosure"
	LayoutL0Open             = "layout-l0open"
)

// LayoutRefusal is one refusal of a layout document: its code, the JSON
// pointer of the member it refuses ("" for the document itself) and, for a
// missing disclosure, the obligation.
type LayoutRefusal struct {
	Code       string `json:"code"`
	Pointer    string `json:"pointer"`
	Obligation string `json:"obligation,omitempty"`
}

func (r LayoutRefusal) Error() string {
	text := r.Code + " at " + r.Pointer
	if r.Obligation != "" {
		text += " (" + r.Obligation + ")"
	}
	return text
}

// LayoutLevels are the levels of a layout, in drawing order of the page.
var LayoutLevels = []string{"L0open", "L0", "L1", "L2"}

// LayoutViews are the views a layout may name, after the All view.
var LayoutViews = []string{"day", "contact", "obligation"}

// ParamSpec is the type of one block parameter: an enum, a list of enum
// values, a boolean or a small integer. No parameter is a pointer, a path, a
// selector, a URL or text.
type ParamSpec struct {
	Type   string   `json:"type"`
	Values []string `json:"values,omitempty"`
	Min    *int     `json:"min,omitempty"`
	Max    *int     `json:"max,omitempty"`
}

// BlockSpec is one entry of a catalog (section 4.3).
type BlockSpec struct {
	Name       string               `json:"name"`
	Levels     []string             `json:"levels"`
	Views      []string             `json:"views"`
	Frames     []string             `json:"frames"`
	Single     bool                 `json:"single"`
	Homes      bool                 `json:"homes"`
	Parameters map[string]ParamSpec `json:"parameters"`
	Requires   []string             `json:"requires"`
	Satisfies  []string             `json:"satisfies"`
}

// LayoutCatalog is the closed list of blocks, frames, `when` values and
// disclosure obligations a `blocks_api` names.
type LayoutCatalog struct {
	BlocksAPI string   `json:"blocks_api"`
	Frames    []string `json:"frames"`
	When      []string `json:"when"`
	// Obligations lists every disclosure obligation of the catalog;
	// Always names those every Result triggers.
	Obligations []string `json:"obligations"`
	Always      []string `json:"always"`
	// FrameSatisfies names the obligations the fixed frame and the core
	// strip meet on every page, so no layout can omit them.
	FrameSatisfies []string    `json:"frame_satisfies"`
	Blocks         []BlockSpec `json:"blocks"`
}

func (c *LayoutCatalog) block(name string) *BlockSpec {
	for i := range c.Blocks {
		if c.Blocks[i].Name == name {
			return &c.Blocks[i]
		}
	}
	return nil
}

// LayoutOptions are the parts of a check that depend on who carries the
// document.
type LayoutOptions struct {
	// Shipped is true for a document the viewer ships: only it may use the
	// reserved `aac.` prefix.
	Shipped bool
}

// LayoutBlock is one placed block of a checked layout.
type LayoutBlock struct {
	// Pointer is the JSON pointer of the entry.
	Pointer string `json:"pointer"`
	Name    string `json:"name"`
	When    string `json:"when"`
	// Level is "" for a view; View is "" for a level.
	Level string `json:"level"`
	View  string `json:"view"`
	// Params are the entry's parameters as the document wrote them.
	Params map[string]json.RawMessage `json:"params"`
}

// Layout is a document that passed the checker.
type Layout struct {
	ID        string
	BlocksAPI string
	Frame     string
	Blocks    []LayoutBlock
	// SHA256 is over the document's exact UTF-8 bytes.
	SHA256 string
}

// LayoutSHA256 is the lowercase hex SHA-256 of a document's exact bytes, as
// distributed and never re-serialized.
func LayoutSHA256(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// ---------------------------------------------------------------------------
// An ordered JSON reader: a duplicate member and a member's place in the
// document are both part of what the checker answers for, which a decoded
// map cannot give.
// ---------------------------------------------------------------------------

type jnode struct {
	kind    byte // 'o' object, 'a' array, 's' string, 'n' number, 'b' bool, 'z' null
	members []jmember
	items   []*jnode
	str     string
	raw     string
}

type jmember struct {
	name string
	val  *jnode
}

func (n *jnode) get(name string) *jnode {
	for _, m := range n.members {
		if m.name == name {
			return m.val
		}
	}
	return nil
}

const maxJSONDepth = 32

var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

type jreader struct {
	s   string
	pos int
}

func (r *jreader) space() {
	for r.pos < len(r.s) {
		switch r.s[r.pos] {
		case ' ', '\t', '\n', '\r':
			r.pos++
		default:
			return
		}
	}
}

func (r *jreader) value(depth int) (*jnode, bool) {
	if depth > maxJSONDepth {
		return nil, false
	}
	r.space()
	if r.pos >= len(r.s) {
		return nil, false
	}
	switch c := r.s[r.pos]; {
	case c == '{':
		r.pos++
		n := &jnode{kind: 'o'}
		r.space()
		if r.pos < len(r.s) && r.s[r.pos] == '}' {
			r.pos++
			return n, true
		}
		for {
			r.space()
			if r.pos >= len(r.s) || r.s[r.pos] != '"' {
				return nil, false
			}
			name, ok := r.str()
			if !ok {
				return nil, false
			}
			r.space()
			if r.pos >= len(r.s) || r.s[r.pos] != ':' {
				return nil, false
			}
			r.pos++
			v, ok := r.value(depth + 1)
			if !ok {
				return nil, false
			}
			n.members = append(n.members, jmember{name, v})
			r.space()
			if r.pos >= len(r.s) {
				return nil, false
			}
			if r.s[r.pos] == ',' {
				r.pos++
				continue
			}
			if r.s[r.pos] == '}' {
				r.pos++
				return n, true
			}
			return nil, false
		}
	case c == '[':
		r.pos++
		n := &jnode{kind: 'a'}
		r.space()
		if r.pos < len(r.s) && r.s[r.pos] == ']' {
			r.pos++
			return n, true
		}
		for {
			v, ok := r.value(depth + 1)
			if !ok {
				return nil, false
			}
			n.items = append(n.items, v)
			r.space()
			if r.pos >= len(r.s) {
				return nil, false
			}
			if r.s[r.pos] == ',' {
				r.pos++
				continue
			}
			if r.s[r.pos] == ']' {
				r.pos++
				return n, true
			}
			return nil, false
		}
	case c == '"':
		s, ok := r.str()
		if !ok {
			return nil, false
		}
		return &jnode{kind: 's', str: s}, true
	case c == 't' && strings.HasPrefix(r.s[r.pos:], "true"):
		r.pos += 4
		return &jnode{kind: 'b', raw: "true"}, true
	case c == 'f' && strings.HasPrefix(r.s[r.pos:], "false"):
		r.pos += 5
		return &jnode{kind: 'b', raw: "false"}, true
	case c == 'n' && strings.HasPrefix(r.s[r.pos:], "null"):
		r.pos += 4
		return &jnode{kind: 'z', raw: "null"}, true
	case c == '-' || (c >= '0' && c <= '9'):
		start := r.pos
		for r.pos < len(r.s) && strings.IndexByte("+-.eE0123456789", r.s[r.pos]) >= 0 {
			r.pos++
		}
		raw := r.s[start:r.pos]
		if !jsonNumber.MatchString(raw) {
			return nil, false
		}
		return &jnode{kind: 'n', raw: raw}, true
	}
	return nil, false
}

// str reads the string token at the position and returns its decoded value.
func (r *jreader) str() (string, bool) {
	start := r.pos
	r.pos++
	for r.pos < len(r.s) {
		switch c := r.s[r.pos]; {
		case c == '"':
			r.pos++
			var out string
			if json.Unmarshal([]byte(r.s[start:r.pos]), &out) != nil {
				return "", false
			}
			return out, true
		case c == '\\':
			r.pos += 2
		case c < 0x20:
			return "", false
		default:
			r.pos++
		}
	}
	return "", false
}

func parseJSONDocument(text string) (*jnode, bool) {
	if !utf8.ValidString(text) {
		return nil, false
	}
	r := &jreader{s: text}
	n, ok := r.value(0)
	if !ok {
		return nil, false
	}
	r.space()
	return n, r.pos == len(r.s)
}

func pointerToken(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

func indexPointer(base string, i int) string {
	return base + "/" + itoa(i)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

// firstDuplicate walks the document in order and returns the pointer of the
// first member whose name an earlier member of the same object already used.
func firstDuplicate(n *jnode, pointer string) (string, bool) {
	switch n.kind {
	case 'o':
		seen := map[string]bool{}
		for _, m := range n.members {
			p := pointer + "/" + pointerToken(m.name)
			if seen[m.name] {
				return p, true
			}
			seen[m.name] = true
			if q, ok := firstDuplicate(m.val, p); ok {
				return q, true
			}
		}
	case 'a':
		for i, it := range n.items {
			if q, ok := firstDuplicate(it, indexPointer(pointer, i)); ok {
				return q, true
			}
		}
	}
	return "", false
}

// ---------------------------------------------------------------------------
// The checker
// ---------------------------------------------------------------------------

var layoutID = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)*/v[1-9][0-9]*$`)

func in(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func refuse(code, pointer string) *LayoutRefusal {
	return &LayoutRefusal{Code: code, Pointer: pointer}
}

// unknownMember is the first member of `n`, in document order, that is not
// among `allowed`.
func unknownMember(n *jnode, pointer string, allowed func(string) bool) *LayoutRefusal {
	for _, m := range n.members {
		if !allowed(m.name) {
			return refuse(LayoutUnsupportedMember, pointer+"/"+pointerToken(m.name))
		}
	}
	return nil
}

// CheckLayout checks the text of a layout document against a catalog. It
// returns the first refusal in the fixed order of the design note: the
// reader (not JSON, then a duplicate member), the document's own members,
// its id, its `blocks_api` and frame, each level and view in order (a block
// entry's members, its block, `when`, parameters, placement, `L0open`,
// repetition), then the composition checks (requirements, a home for every
// claim, the disclosures every Result triggers).
func CheckLayout(text string, catalog *LayoutCatalog, opts LayoutOptions) (*Layout, *LayoutRefusal) {
	root, ok := parseJSONDocument(text)
	if !ok || root.kind != 'o' {
		return nil, refuse(LayoutNotJSON, "")
	}
	if p, dup := firstDuplicate(root, ""); dup {
		return nil, refuse(LayoutDuplicateMember, p)
	}
	top := map[string]bool{"layout_version": true, "id": true, "blocks_api": true, "frame": true, "levels": true, "views": true}
	if r := unknownMember(root, "", func(s string) bool { return top[s] }); r != nil {
		return nil, r
	}
	str := func(name string) (string, *LayoutRefusal) {
		v := root.get(name)
		if v == nil || v.kind != 's' {
			return "", refuse(LayoutBadShape, "/"+name)
		}
		return v.str, nil
	}
	version, r := str("layout_version")
	if r != nil {
		return nil, r
	}
	if version != LayoutVersion {
		return nil, refuse(LayoutBadShape, "/layout_version")
	}
	id, r := str("id")
	if r != nil {
		return nil, r
	}
	api, r := str("blocks_api")
	if r != nil {
		return nil, r
	}
	frame, r := str("frame")
	if r != nil {
		return nil, r
	}
	if !layoutID.MatchString(id) {
		return nil, refuse(LayoutBadID, "/id")
	}
	if strings.HasPrefix(id, "aac.") && !opts.Shipped {
		return nil, refuse(LayoutReservedID, "/id")
	}
	if api != catalog.BlocksAPI {
		return nil, refuse(LayoutBlocksAPI, "/blocks_api")
	}
	if !in(catalog.Frames, frame) {
		return nil, refuse(LayoutBadShape, "/frame")
	}
	levels := root.get("levels")
	if levels == nil || levels.kind != 'o' {
		return nil, refuse(LayoutBadShape, "/levels")
	}
	if r := unknownMember(levels, "/levels", func(s string) bool { return in(LayoutLevels, s) }); r != nil {
		return nil, r
	}
	views := root.get("views")
	if views != nil {
		if views.kind != 'o' {
			return nil, refuse(LayoutBadShape, "/views")
		}
		if r := unknownMember(views, "/views", func(s string) bool { return in(LayoutViews, s) }); r != nil {
			return nil, r
		}
	}
	out := &Layout{ID: id, BlocksAPI: api, Frame: frame, SHA256: LayoutSHA256(text)}
	placed := map[string]bool{}
	entry := func(n *jnode, pointer, level, view string) *LayoutRefusal {
		if n.kind != 'o' {
			return refuse(LayoutBadShape, pointer)
		}
		name := n.get("block")
		if name == nil || name.kind != 's' {
			return refuse(LayoutBadShape, pointer+"/block")
		}
		spec := catalog.block(name.str)
		if spec == nil {
			// An unknown member is reported before an unknown block only
			// when it is not a parameter name of any block: a member of an
			// unknown block cannot be told from a parameter.
			return refuse(LayoutUnknownBlock, pointer+"/block")
		}
		if r := unknownMember(n, pointer, func(s string) bool {
			if s == "block" || s == "when" {
				return true
			}
			_, ok := spec.Parameters[s]
			return ok
		}); r != nil {
			return r
		}
		block := LayoutBlock{Pointer: pointer, Name: spec.Name, Level: level, View: view, Params: map[string]json.RawMessage{}}
		if w := n.get("when"); w != nil {
			if w.kind != 's' || !in(catalog.When, w.str) {
				return refuse(LayoutBadParameter, pointer+"/when")
			}
			block.When = w.str
		}
		for _, m := range n.members {
			if m.name == "block" || m.name == "when" {
				continue
			}
			if !paramOK(spec.Parameters[m.name], m.val) {
				return refuse(LayoutBadParameter, pointer+"/"+pointerToken(m.name))
			}
			block.Params[m.name] = json.RawMessage(rawOf(m.val))
		}
		if level != "" {
			if level == "L0open" && !in(spec.Levels, "L0open") {
				return refuse(LayoutL0Open, pointer)
			}
			if !in(spec.Levels, level) {
				return refuse(LayoutMisplacedBlock, pointer)
			}
		} else if !in(spec.Views, view) {
			return refuse(LayoutMisplacedBlock, pointer)
		}
		if len(spec.Frames) > 0 && !in(spec.Frames, frame) {
			return refuse(LayoutMisplacedBlock, pointer)
		}
		if spec.Single && placed[spec.Name] {
			return refuse(LayoutRepeatedBlock, pointer)
		}
		placed[spec.Name] = true
		out.Blocks = append(out.Blocks, block)
		return nil
	}
	for _, level := range LayoutLevels {
		list := levels.get(level)
		if list == nil {
			continue
		}
		base := "/levels/" + level
		if list.kind != 'a' {
			return nil, refuse(LayoutBadShape, base)
		}
		if level == "L0open" && len(list.items) > 1 {
			return nil, refuse(LayoutL0Open, indexPointer(base, 1))
		}
		for i, it := range list.items {
			if r := entry(it, indexPointer(base, i), level, ""); r != nil {
				return nil, r
			}
		}
	}
	if views != nil {
		for _, view := range LayoutViews {
			v := views.get(view)
			if v == nil {
				continue
			}
			if r := entry(v, "/views/"+view, "", view); r != nil {
				return nil, r
			}
		}
	}
	for _, caseSet := range []bool{true, false} {
		if r := layoutComposition(out, catalog, LayoutContext{CaseSet: caseSet}, nil); r != nil {
			return nil, r
		}
	}
	return out, nil
}

func rawOf(n *jnode) string {
	switch n.kind {
	case 's':
		b, _ := json.Marshal(n.str)
		return string(b)
	case 'a':
		parts := make([]string, 0, len(n.items))
		for _, it := range n.items {
			parts = append(parts, rawOf(it))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case 'o':
		return "{}"
	default:
		return n.raw
	}
}

func paramOK(spec ParamSpec, v *jnode) bool {
	switch spec.Type {
	case "enum":
		return v.kind == 's' && in(spec.Values, v.str)
	case "enum-list":
		if v.kind != 'a' || len(v.items) == 0 {
			return false
		}
		seen := map[string]bool{}
		for _, it := range v.items {
			if it.kind != 's' || !in(spec.Values, it.str) || seen[it.str] {
				return false
			}
			seen[it.str] = true
		}
		return true
	case "bool":
		return v.kind == 'b'
	case "int":
		if v.kind != 'n' || strings.ContainsAny(v.raw, ".eE") {
			return false
		}
		n, ok := atoiSmall(v.raw)
		if !ok {
			return false
		}
		if spec.Min != nil && n < *spec.Min {
			return false
		}
		if spec.Max != nil && n > *spec.Max {
			return false
		}
		return true
	}
	return false
}

func atoiSmall(raw string) (int, bool) {
	neg := strings.HasPrefix(raw, "-")
	digits := strings.TrimPrefix(raw, "-")
	if len(digits) == 0 || len(digits) > 9 {
		return 0, false
	}
	n := 0
	for _, c := range digits {
		n = n*10 + int(c-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}

// LayoutContext is what the checker reads of a Result at render time: the
// one condition a block's `when` can name today.
type LayoutContext struct {
	CaseSet bool
}

// ActiveBlocks are the blocks of a checked layout that draw for this Result:
// those with no `when`, or one this context meets.
func (l *Layout) ActiveBlocks(ctx LayoutContext) []LayoutBlock {
	var out []LayoutBlock
	for _, b := range l.Blocks {
		switch b.When {
		case "":
		case "case_set":
			if !ctx.CaseSet {
				continue
			}
		case "not_case_set":
			if ctx.CaseSet {
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// CheckLayoutForResult runs the composition checks again at render time,
// against the blocks active for this Result and the disclosure obligations
// it triggers (a dependency present in the document but switched off by
// `when` does not count). A nil refusal means the layout may draw it.
func CheckLayoutForResult(l *Layout, catalog *LayoutCatalog, ctx LayoutContext, triggered []string) *LayoutRefusal {
	return layoutComposition(l, catalog, ctx, triggered)
}

func layoutComposition(l *Layout, catalog *LayoutCatalog, ctx LayoutContext, triggered []string) *LayoutRefusal {
	active := l.ActiveBlocks(ctx)
	// A block's dependency is a block in the same level.
	for _, b := range active {
		spec := catalog.block(b.Name)
		for _, need := range spec.Requires {
			found := false
			for _, o := range active {
				if o.Level == b.Level && o.Name == need {
					found = true
				}
			}
			if !found {
				return refuse(LayoutMissingRequirement, b.Pointer)
			}
		}
	}
	home := false
	for _, b := range active {
		if b.Level == "L1" && catalog.block(b.Name).Homes {
			home = true
		}
	}
	if !home {
		return refuse(LayoutNoHome, "/levels/L1")
	}
	obligations := triggered
	if obligations == nil {
		obligations = catalog.Always
	}
	for _, ob := range obligations {
		met := in(catalog.FrameSatisfies, ob)
		for _, b := range active {
			if in(catalog.block(b.Name).Satisfies, ob) {
				met = true
			}
		}
		if !met {
			return &LayoutRefusal{Code: LayoutMissingDisclosure, Pointer: "/levels", Obligation: ob}
		}
	}
	return nil
}

// genericPart is one block of the generic body cut into its parts
// (capsule-viewer#1232), at one level.
func genericPart(name string, levels, satisfies []string, homes bool, requires ...string) BlockSpec {
	if satisfies == nil {
		satisfies = []string{}
	}
	if requires == nil {
		requires = []string{}
	}
	return BlockSpec{Name: name, Levels: levels, Views: []string{}, Frames: []string{"generic"}, Single: true, Homes: homes, Parameters: map[string]ParamSpec{}, Requires: requires, Satisfies: satisfies}
}

// genericView is a generic block that supplies one view's source.
func genericView(name, view string) BlockSpec {
	return BlockSpec{Name: name, Levels: []string{}, Views: []string{view}, Frames: []string{"generic"}, Single: true, Homes: false, Parameters: map[string]ParamSpec{}, Requires: []string{}, Satisfies: []string{}}
}

// outcomesPart is one block of the Outcomes body cut into its parts
// (capsule-viewer#1232), at one level or in one view.
func outcomesPart(name string, levels, views, satisfies []string, homes bool, requires ...string) BlockSpec {
	if satisfies == nil {
		satisfies = []string{}
	}
	if requires == nil {
		requires = []string{}
	}
	return BlockSpec{Name: name, Levels: levels, Views: views, Frames: []string{"outcomes"}, Single: true, Homes: homes, Parameters: map[string]ParamSpec{}, Requires: requires, Satisfies: satisfies}
}

// euPart is one block of the EU AI Act body cut into its parts
// (capsule-viewer#1232), at one level or in one view.
func euPart(name string, levels, views, satisfies []string, homes bool, requires ...string) BlockSpec {
	if satisfies == nil {
		satisfies = []string{}
	}
	if requires == nil {
		requires = []string{}
	}
	return BlockSpec{Name: name, Levels: levels, Views: views, Frames: []string{"eu-ai-act"}, Single: true, Homes: homes, Parameters: map[string]ParamSpec{}, Requires: requires, Satisfies: satisfies}
}

// InternalLayoutCatalog is catalog v1 as it ships so far: the Outcomes,
// EU AI Act and generic bodies cut into their parts, plus the EU
// totals caveats, which sit in front of the EU body. It stays internal until phase 3 makes the catalog public.
// vectors/contract-report-layout/catalog.json is this value, generated from
// the TypeScript catalog; a test holds the two equal.
func InternalLayoutCatalog() *LayoutCatalog {
	return &LayoutCatalog{
		BlocksAPI:      "aac.contract-report-blocks/internal-1",
		Frames:         []string{"outcomes", "eu-ai-act", "generic"},
		When:           []string{"case_set", "not_case_set"},
		Obligations:    []string{"provenance", "judge.named", "judge.placeholder", "checks.human", "readiness", "run.what-ran"},
		Always:         []string{"provenance"},
		FrameSatisfies: []string{"judge.placeholder"},
		Blocks: []BlockSpec{
			outcomesPart("outcomes.headline.counts", []string{"L0open"}, []string{}, nil, false),
			outcomesPart("tiles.cases", []string{"L0"}, []string{}, nil, false),
			outcomesPart("outcomes.title", []string{"L0"}, []string{}, nil, false),
			outcomesPart("meta.pack", []string{"L0"}, []string{}, nil, false),
			outcomesPart("lines.report", []string{"L0"}, []string{}, nil, false),
			outcomesPart("canvas-notes", []string{"L0"}, []string{}, nil, false),
			outcomesPart("rules", []string{"L1"}, []string{}, nil, false),
			outcomesPart("outcomes.not-yet-in-force", []string{"L1"}, []string{}, []string{"readiness"}, false),
			outcomesPart("outcomes.human-checks", []string{"L1"}, []string{}, []string{"checks.human"}, false),
			outcomesPart("outcomes.trust", []string{"L1"}, []string{}, []string{"provenance", "judge.named"}, false),
			outcomesPart("outcomes.conversation-list", []string{"L1"}, []string{}, nil, true, "rules"),
			outcomesPart("proofs.cases", []string{"L2"}, []string{}, nil, false),
			outcomesPart("proofs.terms", []string{"L2"}, []string{}, nil, false),
			outcomesPart("outcomes.proofs.what-ran", []string{"L2"}, []string{}, []string{"run.what-ran"}, false),
			outcomesPart("outcomes.obligation.rows", []string{}, []string{"obligation"}, nil, false),
			outcomesPart("contact.history", []string{}, []string{"contact"}, nil, false, "outcomes.obligation.rows"),
			euPart("eu.headline.counts", []string{"L0open"}, []string{}, nil, false),
			euPart("eu.title", []string{"L0"}, []string{}, nil, false),
			euPart("eu.meta.pack", []string{"L0"}, []string{}, nil, false),
			euPart("pins", []string{"L0"}, []string{}, nil, false),
			euPart("reports-compared", []string{"L0"}, []string{}, nil, false),
			euPart("eu.tiles", []string{"L0"}, []string{}, nil, false),
			euPart("summary.tiers", []string{"L1"}, []string{}, nil, false),
			euPart("eu.not-yet-in-force", []string{"L1"}, []string{}, []string{"readiness"}, false),
			euPart("findings", []string{"L1"}, []string{}, nil, false),
			euPart("eu.canvas-notes", []string{"L1"}, []string{}, nil, false),
			euPart("judge-checked", []string{"L1"}, []string{}, []string{"checks.human"}, false),
			euPart("eu.human-checks", []string{"L1"}, []string{}, []string{"checks.human"}, false),
			euPart("eu.trust", []string{"L1"}, []string{}, []string{"provenance", "judge.named"}, false),
			euPart("eu.conversation-list", []string{"L1"}, []string{}, nil, true, "summary.tiers"),
			euPart("legend", []string{"L2"}, []string{}, nil, false),
			euPart("eu.proofs.cases", []string{"L2"}, []string{}, nil, false),
			euPart("proofs.obligations", []string{"L2"}, []string{}, nil, false),
			euPart("proofs.quality", []string{"L2"}, []string{}, nil, false),
			euPart("eu.proofs.what-ran", []string{"L2"}, []string{}, []string{"run.what-ran"}, false),
			euPart("obligation.cards", []string{}, []string{"obligation"}, nil, false),
			euPart("day.calendar-decorated", []string{}, []string{"day"}, nil, false),
			genericPart("headline.counts", []string{"L0open"}, nil, false),
			genericPart("title", []string{"L0"}, nil, false),
			genericPart("rows", []string{"L1"}, nil, false),
			genericPart("not-yet-in-force", []string{"L1"}, []string{"readiness"}, false),
			genericPart("notes.producer", []string{"L1"}, nil, false),
			genericPart("human-checks", []string{"L1"}, []string{"checks.human"}, false),
			genericPart("trust", []string{"L1"}, []string{"provenance", "judge.named"}, false),
			genericPart("conversation-list", []string{"L1"}, nil, true, "rows"),
			genericPart("proofs.what-ran", []string{"L2"}, []string{"run.what-ran"}, false),
			genericView("obligation.rows", "obligation"),
			{Name: "totals.caveats", Levels: []string{"L0"}, Views: []string{}, Frames: []string{"eu-ai-act"}, Single: true, Homes: false, Parameters: map[string]ParamSpec{}, Requires: []string{}, Satisfies: []string{}},
		},
	}
}
