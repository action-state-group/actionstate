package pack

// A `scope.kind: admission` pack source: compiler/admission_pack.py's refusals
// (the YAML text rules and the shape the source alone shows; what the pack says
// is admission.Load's to refuse) and the two files it compiles to, byte for byte
// what the Python compiler writes (actionstate#3139).

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"gopkg.in/yaml.v3"

	"github.com/action-state-group/actionstate/engine/go/admission"
)

var (
	admissionKeys  = []string{"accept", "budget", "missing", "outcomes", "pack_id", "pack_version", "rows", "scope", "source", "tiers", "trust_roots"} // sorted
	trustRootKeys  = []string{"controllers", "witnesses", "judges", "adjudicators"}
	railKeys       = []string{"digest", "id"}
	admRowKeys     = []string{"ask", "check", "from", "id", "lift", "on_fail", "on_unread", "params", "source", "statement"} // sorted
	liftKeys       = []string{"tier", "unless_fail"}
	amountLiftKeys = []string{"max_decade", "tier"} // sorted

	decimalInt    = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)
	dottedVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	plainWords    = []string{"y", "Y", "yes", "Yes", "YES", "n", "N", "no", "No", "NO", "on", "On", "ON", "off", "Off", "OFF",
		"true", "True", "TRUE", "false", "False", "FALSE", "null", "Null", "NULL"}
)

// notAString marks a mapping key that is not a string, which shape refuses
// where a currency or a band unit is named. No string a source can hold starts
// with it: it is not UTF-8.
const notAString = "\xff"

func plainOK(v string) bool {
	return v == "" || decimalInt.MatchString(v) || dottedVersion.MatchString(v) ||
		(!strings.ContainsRune("0123456789+-.~<", []rune(v)[0]) && !slices.Contains(plainWords, v))
}

// textIssues is what the source's YAML text shows and the parsed mapping no
// longer does: anchors and aliases, explicit tags and plain scalars YAML
// readers disagree on.
func textIssues(n *yaml.Node) issueList {
	var issues issueList
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		switch {
		case n.Kind == yaml.DocumentNode:
		case n.Kind == yaml.AliasNode || n.Anchor != "":
			issues.add("line %d: anchors and aliases are not read", n.Line)
		case n.Style&yaml.TaggedStyle != 0:
			issues.add("line %d: tags are not read", n.Line)
		case n.Kind == yaml.ScalarNode && n.Style == 0 && !plainOK(n.Value):
			issues.add("line %d: quote %s: YAML readers do not all read it as the same string", n.Line, pyRepr(n.Value))
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(n)
	return issues
}

// markKeys rewrites the keys of accept and of each tier's max_decade that do
// not read as strings, so the source parses and shape can refuse them by name.
func markKeys(doc *yaml.Node) {
	mark := func(n *yaml.Node) {
		if n == nil || n.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.Style != 0 {
				continue
			}
			if v, err := fromNode(k, map[*yaml.Node]bool{}); err == nil {
				if _, ok := v.(string); !ok {
					k.Value, k.Style = notAString+pyRepr(v), yaml.DoubleQuotedStyle
				}
			}
		}
	}
	if len(doc.Content) == 0 {
		return
	}
	root := doc.Content[0]
	mark(childNode(root, "accept"))
	if tiers := childNode(root, "tiers"); tiers != nil && tiers.Kind == yaml.SequenceNode {
		for _, t := range tiers.Content {
			mark(childNode(t, "max_decade"))
		}
	}
}

type shape struct{ issueList }

func (s *shape) unknown(where string, m *pyMap, known []string, what string) {
	for _, k := range unknownKeys(m, known) {
		s.add("%s%s is not %s (known: %s)", where, k, what, pyRepr(known))
	}
}

// mapping refuses v unless it is a mapping of keys, holding every required one.
func (s *shape) mapping(where string, v any, keys []string, what string) (*pyMap, bool) {
	m, ok := v.(*pyMap)
	if !ok {
		s.add("%s must be %s", where, what)
		return nil, false
	}
	if !exactKeys(m, keys...) {
		s.add("%s must be exactly %s", where, what)
		return nil, false
	}
	return m, true
}

func (s *shape) listed(where string, v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	s.add("%s must be a list", where)
	return nil
}

// boolOutcome is the YAML 1.1 boolean an unquoted NO reads as.
func (s *shape) boolOutcome(where string, v any) {
	s.add(`%s is the boolean %s: write the outcome quoted ("NO"), since YAML 1.1 reads a plain NO as false`, where, pyRepr(v))
}

// blank is live_pack.blank_issues.
func (s *shape) blank(where string, v any) {
	switch x := v.(type) {
	case string:
		if strip(x) == "" {
			s.add("%s must be a non-empty string", where)
		}
	case *pyMap:
		for _, k := range x.keys {
			if strip(k) == "" {
				s.add("%s has a blank key; it must be a non-empty string", where)
			} else {
				s.blank(where+"."+k, x.get(k))
			}
		}
	case []any:
		for i, e := range x {
			s.blank(fmt.Sprintf("%s[%d]", where, i), e)
		}
	}
}

func isBool(v any) bool { _, ok := v.(bool); return ok }

// shapeIssues is admission_pack.shape_issues.
func shapeIssues(source *pyMap) issueList {
	s := &shape{}
	s.unknown("", source, admissionKeys, "an admission pack field")
	for _, k := range []string{"pack_id", "pack_version", "missing"} {
		switch {
		case !source.has(k):
			s.add("%s is required", k)
		case isBool(source.get(k)):
			s.boolOutcome(k, source.get(k))
		}
	}
	if source.has("source") {
		if _, ok := source.get("source").(string); !ok {
			s.add("source must be provenance text (a string)")
		}
	}
	for i, o := range s.listed("outcomes", source.get("outcomes")) {
		if isBool(o) {
			s.boolOutcome(fmt.Sprintf("outcomes[%d]", i), o)
		}
	}
	if accept, ok := source.get("accept").(*pyMap); !ok {
		s.add("accept must map at least one currency to its band unit")
	} else {
		for _, cur := range accept.keys {
			name, marked := strings.CutPrefix(cur, notAString)
			if marked {
				s.add("accept: the currency %s must be written as a string (quote it)", name)
			}
			s.mapping("accept."+name, accept.get(cur), []string{"band", "scale"}, "{band: <unit>, scale: <integer>}")
		}
	}
	for i, v := range s.listed("tiers", source.get("tiers")) {
		t, ok := s.mapping(fmt.Sprintf("tiers[%d]", i), v, []string{"id", "max_decade"}, "{id, max_decade}")
		if !ok {
			continue
		}
		decades, ok := t.get("max_decade").(*pyMap)
		if !ok {
			s.add("tiers[%d].max_decade must map band units to integer decades", i)
			continue
		}
		for _, band := range decades.keys {
			if name, marked := strings.CutPrefix(band, notAString); marked {
				s.add("tier %s: the band unit %s must be written as a string (quote it)", pyStr(t.get("id")), name)
			}
		}
	}
	s.mapping("budget", source.get("budget"), []string{"max_asks", "deadline_s"}, "{max_asks, deadline_s}")
	s.trustRoots(source)
	for i, v := range s.listed("rows", source.get("rows")) {
		s.row(i, v)
	}
	if len(s.issueList) == 0 { // the loader takes some blank names
		for _, k := range []string{"accept", "tiers", "trust_roots", "rows"} {
			s.blank(k, source.get(k))
		}
	}
	return s.issueList
}

func (s *shape) trustRoots(source *pyMap) {
	if !source.has("trust_roots") {
		return
	}
	roots, ok := source.get("trust_roots").(*pyMap)
	if !ok || len(unknownKeys(roots, append(slices.Clone(trustRootKeys), "rails"))) > 0 ||
		slices.ContainsFunc(roots.keys, func(k string) bool { _, ok := roots.get(k).([]any); return !ok }) {
		s.add("trust_roots must map some of %s to lists of names, and may pin rails", pyRepr(trustRootKeys))
		return
	}
	rails, _ := roots.get("rails").([]any)
	for i, pin := range rails {
		s.mapping(fmt.Sprintf("trust_roots.rails[%d]", i), pin, railKeys, "{id: <declaration id>, digest: <64 lowercase hex>}")
	}
}

func (s *shape) row(i int, v any) {
	where := fmt.Sprintf("rows[%d]", i)
	r, ok := v.(*pyMap)
	if id, isString := r.lookup("id").(string); isString {
		where += " (" + pyRepr(id) + ")"
	}
	if !ok {
		s.add("%s must be a mapping", where)
		return
	}
	s.unknown(where+".", r, admRowKeys, "a row field")
	for _, k := range []string{"id", "statement", "source", "check", "from", "on_fail"} {
		if !r.has(k) {
			s.add("%s.%s is required", where, k)
		}
	}
	if isBool(r.get("on_fail")) {
		s.boolOutcome(where+".on_fail", r.get("on_fail"))
	}
	if r.has("params") && !isMap(r.get("params")) {
		s.add("%s.params must map names to integers", where)
	}
	if r.get("ask") != nil {
		s.mapping(where+".ask", r.get("ask"), []string{"derivation"}, "{derivation: <name>}")
	}
	if r.has("lift") {
		name := "rows[" + pyRepr(r.get("id")) + "].lift"
		if l, _ := r.get("lift").(*pyMap); l != nil && l.has("max_decade") {
			if lift, ok := s.mapping(name, l, amountLiftKeys, "{tier: <tier>, max_decade: {<band>: <decade>}}"); ok && !isMap(lift.get("max_decade")) {
				s.add("%s.max_decade must map band units to integers", name)
			}
		} else if lift, ok := s.mapping(name, r.get("lift"), liftKeys, "{tier: <tier>, unless_fail: [<row id>]}"); ok {
			s.listed(name+".unless_fail", lift.get("unless_fail"))
		}
	}
}

// lookup is get on a mapping that may be nil.
func (m *pyMap) lookup(k string) any {
	if m == nil {
		return nil
	}
	return m.get(k)
}

// compilePack is compile_pack: the pinned artifact, from a source shape took.
func compilePack(source *pyMap) *pyMap {
	m := func(v any) *pyMap { out, _ := v.(*pyMap); return out }
	pick := func(from *pyMap, keys ...string) *pyMap {
		out := newMap()
		for _, k := range keys {
			out.set(k, from.lookup(k))
		}
		return out
	}
	list := func(v any) []any { out, _ := v.([]any); return append([]any{}, out...) }
	roots := m(source.get("trust_roots"))
	trust := newMap()
	for _, k := range trustRootKeys[:3] {
		trust.set(k, list(roots.lookup(k)))
	}
	if truthy(roots.lookup("adjudicators")) {
		trust.set("adjudicators", list(roots.get("adjudicators")))
	}
	if truthy(roots.lookup("rails")) {
		var pins []any
		for _, p := range list(roots.get("rails")) {
			pins = append(pins, pick(m(p), "id", "digest"))
		}
		trust.set("rails", pins)
	}
	accept := newMap()
	units := m(source.get("accept"))
	for _, cur := range units.keys {
		accept.set(cur, pick(m(units.get(cur)), "band", "scale"))
	}
	tiers := []any{}
	for _, t := range list(source.get("tiers")) {
		tiers = append(tiers, pick(m(t), "id", "max_decade"))
	}
	doc := newMap("format", admission.CompiledFormat, "pack_id", source.get("pack_id"), "pack_version", source.get("pack_version"),
		"outcomes", list(source.get("outcomes")), "missing", source.get("missing"), "accept", accept, "tiers", tiers,
		"budget", pick(m(source.get("budget")), "max_asks", "deadline_s"), "trust_roots", trust, "rows", []any{})
	if source.has("source") {
		doc.set("source", source.get("source"))
	}
	rows := []any{}
	for _, v := range list(source.get("rows")) {
		r := m(v)
		row := pick(r, "id", "statement", "source", "check")
		params := m(r.get("params"))
		if params == nil {
			params = newMap()
		}
		row.set("params", params)
		row.set("from", r.get("from"))
		row.set("on_fail", r.get("on_fail"))
		if r.get("on_unread") != nil {
			row.set("on_unread", r.get("on_unread"))
		}
		if r.get("ask") != nil {
			row.set("ask", pick(m(r.get("ask")), "derivation"))
		}
		if r.get("lift") != nil {
			if l := m(r.get("lift")); l.has("max_decade") {
				row.set("lift", pick(l, "tier", "max_decade"))
			} else {
				row.set("lift", pick(l, "tier", "unless_fail"))
			}
		}
		rows = append(rows, row)
	}
	doc.set("rows", rows)
	return doc
}

// pinnedBytes is compiled_bytes: RFC 8785 JCS, no trailing newline.
func pinnedBytes(source *pyMap) ([]byte, error) {
	var b strings.Builder
	if err := writeDealJCS(&b, compilePack(source)); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

// validateAdmission is validate_admission: shape, then that the source compiles
// to JCS at all, then the evaluator's own loader over those bytes.
func validateAdmission(source *pyMap) issueList {
	if issues := shapeIssues(source); len(issues) > 0 {
		return issues
	}
	pinned, err := pinnedBytes(source)
	if err != nil {
		return issueList{"the pack does not compile to JCS: " + err.Error()}
	}
	if _, err := admission.Load(pinned); err != nil {
		return issueList{"capsule-engine: " + oneLine(err.Error())}
	}
	return nil
}

// oneLine is the loader's refusal as `capsule-engine admission validate` prints it.
func oneLine(msg string) string {
	msg = strings.ReplaceAll(msg, "\r\n", "\n")
	var b strings.Builder
	for _, r := range msg {
		switch {
		case r == '\n':
			b.WriteString("; ")
		case r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == ' ' || r == ' ':
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// admissionRequirements is from_admission's requirements: each row, its
// statement and its rule in words.
func admissionRequirements(source *pyMap) []any {
	var out []any
	for _, v := range source.get("rows").([]any) {
		r := v.(*pyMap)
		rule := "admission check " + text(r, "check")
		if params, _ := r.get("params").(*pyMap); params != nil && len(params.keys) > 0 {
			var parts []string
			for _, k := range sortedCopy(params.keys) {
				parts = append(parts, k+" "+pyStr(params.get(k)))
			}
			rule += " (" + strings.Join(parts, ", ") + ")"
		}
		rule += ", from tier " + text(r, "from")
		switch onFail := r.get("on_fail").(type) {
		case *pyMap:
			rule += "; a failure caps the tier at " + pyStr(onFail.get("cap"))
		case string:
			if onFail == "record" {
				rule += "; recorded, deciding nothing"
			} else {
				rule += "; a failure gives " + onFail
			}
		}
		switch r.get("on_unread") {
		case "record":
			rule += "; when the card verified but carries no dispute tally, recorded, deciding nothing"
		case "no_card":
			rule += "; when no card was received, recorded, deciding nothing"
		}
		if lift, _ := r.get("lift").(*pyMap); truthy(r.get("lift")) && lift.has("max_decade") {
			decades, _ := lift.get("max_decade").(*pyMap)
			var bands []string
			for _, b := range slices.Sorted(slices.Values(decades.keys)) {
				bands = append(bands, b+" decade "+pyStr(decades.get(b)))
			}
			rule += fmt.Sprintf("; when it and every card row up to tier %s pass, that tier holds amounts up to %s",
				pyStr(lift.get("tier")), strings.Join(bands, ", "))
		} else if truthy(r.get("lift")) {
			var others []string
			for _, o := range lift.get("unless_fail").([]any) {
				others = append(others, pyStr(o))
			}
			rule += fmt.Sprintf("; when it passes and none of %s fails, a counterparty that served no card is not limited by its card rows for a deal up to tier %s",
				strings.Join(others, ", "), pyStr(lift.get("tier")))
		}
		if ask, _ := r.get("ask").(*pyMap); ask != nil {
			rule += "; asks for " + pyStr(ask.get("derivation"))
		}
		forward, backward := "DETERMINISTIC", "DETERMINISTIC"
		if r.get("source") == "judged" {
			forward, backward = "UNAVAILABLE-MODEL-REQUIRED", "MODEL-ASSISTED"
		}
		out = append(out, newMap("id", r.get("id"), "profile", "outcome", "statement", r.get("statement"), "tier", "must_have",
			"evidence_rule", rule, "forward_verdict", forward, "backward_verdict", backward))
	}
	return out
}

// writeAdmission writes contract.json and pack-definition.json and returns the summary.
func (c Compiled) writeAdmission(dir, rel string) (CompileSummary, error) {
	s := c.source
	pinned, err := pinnedBytes(s)
	if err != nil {
		return CompileSummary{}, err
	}
	contract := indentedUTF8JSON(newMap("id", s.get("pack_id"), "version", s.get("pack_version"), "requirements", admissionRequirements(s)))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CompileSummary{}, err
	}
	for name, data := range map[string][]byte{"contract.json": contract, "pack-definition.json": pinned} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return CompileSummary{}, err
		}
	}
	sum := sha256.Sum256(pinned)
	return CompileSummary{newMap("valid", true, "pack_id", s.get("pack_id"), "pack_version", s.get("pack_version"), "scope", "admission",
		"out", rel, "files", []string{rel + "/contract.json", rel + "/pack-definition.json"},
		"definition_digest", hex.EncodeToString(sum[:]))}, nil
}

// utf16Less is JCS's member order.
func utf16Less(a, b string) int {
	return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
}
