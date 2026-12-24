package pack

// The values of a pack source as compiler/pack_compile.py sees them: read from
// YAML the way PyYAML (YAML 1.1) reads them, kept in source order, and written
// back the way Python's json.dumps writes them. The Go compiler is held to the
// Python compiler's bytes (compiler/tests/test_compiled_bytes.py); a YAML form
// it cannot reproduce is refused, never written differently.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"gopkg.in/yaml.v3"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// pyMap is a mapping in insertion order.
type pyMap struct {
	keys []string
	vals map[string]any
}

// pyDate is an unquoted YYYY-MM-DD: a date to PyYAML, never a string.
type pyDate string

func newMap(kv ...any) *pyMap {
	m := &pyMap{vals: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		m.set(kv[i].(string), kv[i+1])
	}
	return m
}

func (m *pyMap) set(k string, v any) {
	if _, ok := m.vals[k]; !ok {
		m.keys = append(m.keys, k)
	}
	m.vals[k] = v
}

// get is dict.get: nil for an absent key, and for a nil mapping.
func (m *pyMap) get(k string) any {
	if m == nil {
		return nil
	}
	return m.vals[k]
}

func (m *pyMap) has(k string) bool {
	if m == nil {
		return false
	}
	_, ok := m.vals[k]
	return ok
}

// truthy is Python's bool(v).
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case *pyMap:
		return len(x.keys) > 0
	}
	return true
}

// or is Python's `v or alt`.
func or(v, alt any) any {
	if truthy(v) {
		return v
	}
	return alt
}

var (
	yamlNull      = regexp.MustCompile(`^(?:~|null|Null|NULL|)$`)
	yamlBool      = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	yamlInt       = regexp.MustCompile(`^[-+]?(?:0b[0-1_]+|0[0-7_]+|(?:0|[1-9][0-9_]*)|0x[0-9a-fA-F_]+|[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	yamlFloat     = regexp.MustCompile(`^(?:[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+][0-9]+)?|\.[0-9][0-9_]*(?:[eE][-+][0-9]+)?|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	yamlDateOnly  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	yamlTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}(?:[Tt]|[ \t]+)[0-9]{1,2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9]{1,2}(?::[0-9]{2})?))?$`)
)

// pyYAMLInt is PyYAML's reading of a YAML 1.1 integer: binary, octal (a leading
// 0), hexadecimal or base 60, with underscores anywhere. false when it does not
// fit 64 bits.
func pyYAMLInt(s string) (int64, bool) {
	digits := strings.ReplaceAll(s, "_", "")
	sign := ""
	if digits[0] == '-' || digits[0] == '+' {
		sign, digits = digits[:1], digits[1:]
	}
	base := 10
	switch {
	case strings.HasPrefix(digits, "0b"):
		base, digits = 2, digits[2:]
	case strings.HasPrefix(digits, "0x"):
		base, digits = 16, digits[2:]
	case strings.Contains(digits, ":"):
		total := new(big.Int)
		for _, part := range strings.Split(digits, ":") {
			n, ok := new(big.Int).SetString(part, 10)
			if !ok {
				return 0, false
			}
			total.Add(total.Mul(total, big.NewInt(60)), n)
		}
		digits = total.String()
	case len(digits) > 1 && digits[0] == '0':
		base = 8
	}
	i, err := strconv.ParseInt(sign+digits, base, 64)
	return i, err == nil
}

// parseSource reads a pack source's YAML.
func parseSource(text []byte) (any, error) {
	v, _, err := readSource(text)
	return v, err
}

// readSource is parseSource and, for an admission source, what the text rules
// refuse in it (textIssues).
func readSource(text []byte) (any, issueList, error) {
	dec := yaml.NewDecoder(bytes.NewReader(text))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	var more yaml.Node
	switch err := dec.Decode(&more); {
	case err == nil:
		return nil, nil, errors.New("a pack source is one YAML document")
	case !errors.Is(err, io.EOF):
		return nil, nil, err
	}
	// fromNode names a recursive alias itself, with its line.
	if err := canon.CheckExpansion(&doc); errors.Is(err, canon.ErrExpansion) {
		return nil, nil, err
	}
	var lint issueList
	if isAdmissionNode(&doc) {
		lint = textIssues(&doc)
		markKeys(&doc)
	}
	v, err := fromNode(&doc, map[*yaml.Node]bool{})
	return v, lint, err
}

// isAdmissionNode says the document states scope.kind admission. It reads the
// nodes, never decoding them: the decoder panics on some hostile mappings.
func isAdmissionNode(doc *yaml.Node) bool {
	if len(doc.Content) == 0 {
		return false
	}
	kind := childNode(childNode(doc.Content[0], "scope"), "kind")
	return kind != nil && kind.Kind == yaml.ScalarNode && kind.Value == "admission"
}

// childNode is the value of key in the mapping n, aliases resolved on both
// sides; nil when there is none.
func childNode(n *yaml.Node, key string) *yaml.Node {
	resolve := func(n *yaml.Node) *yaml.Node {
		if n != nil && n.Kind == yaml.AliasNode {
			return n.Alias
		}
		return n
	}
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if resolve(n.Content[i]).Value == key {
			return resolve(n.Content[i+1])
		}
	}
	return nil
}

func fromNode(n *yaml.Node, open map[*yaml.Node]bool) (any, error) {
	unsupported := func(what string) error {
		return fmt.Errorf("line %d: %s is not supported by the Go compiler", n.Line, what)
	}
	if n.Style&yaml.TaggedStyle != 0 {
		return nil, unsupported("an explicit YAML tag")
	}
	switch n.Kind {
	case yaml.DocumentNode:
		return fromNode(n.Content[0], open)
	case yaml.AliasNode:
		if open[n.Alias] {
			return nil, unsupported("a recursive alias")
		}
		return fromNode(n.Alias, open)
	case yaml.SequenceNode:
		open[n] = true
		defer delete(open, n)
		items := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := fromNode(c, open)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		return items, nil
	case yaml.MappingNode:
		open[n] = true
		defer delete(open, n)
		m := newMap()
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, err := fromNode(n.Content[i], open)
			if err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, unsupported("a mapping key that is not a string")
			}
			if m.has(key) {
				return nil, unsupported("a repeated mapping key")
			}
			v, err := fromNode(n.Content[i+1], open)
			if err != nil {
				return nil, err
			}
			m.set(key, v)
		}
		return m, nil
	case yaml.ScalarNode:
		if n.Style != 0 { // quoted or block: a string
			return n.Value, nil
		}
		s := n.Value
		switch {
		case yamlNull.MatchString(s):
			return nil, nil
		case yamlBool.MatchString(s):
			l := strings.ToLower(s)
			return l == "yes" || l == "true" || l == "on", nil
		case yamlInt.MatchString(s):
			i, ok := pyYAMLInt(s)
			if !ok {
				return nil, unsupported("an integer this large")
			}
			return i, nil
		case yamlFloat.MatchString(s):
			f, err := strconv.ParseFloat(s, 64)
			if err != nil || math.IsInf(f, 0) || math.IsNaN(f) || strings.ContainsAny(s, "_:") {
				return nil, unsupported("the number " + s)
			}
			return f, nil
		case yamlDateOnly.MatchString(s):
			if !isISODate(s) {
				return nil, unsupported("the date " + s + ", which is no calendar day,")
			}
			return pyDate(s), nil
		case yamlTimestamp.MatchString(s):
			return nil, unsupported("an unquoted timestamp")
		case s == "<<" || s == "=":
			return nil, unsupported("the YAML key " + s)
		}
		return s, nil
	}
	return nil, unsupported("this YAML node")
}

// pySpace is what Python's str.strip and str.split treat as white space.
func pySpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

func strip(s string) string { return strings.TrimFunc(s, pySpace) }

// stripStrings is pack_compile.py's _strip_strings.
func stripStrings(v any) any {
	switch x := v.(type) {
	case string:
		return strip(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = stripStrings(e)
		}
		return out
	case *pyMap:
		out := newMap()
		for _, k := range x.keys {
			out.set(k, stripStrings(x.vals[k]))
		}
		return out
	}
	return v
}

// jsonString writes s as json.dumps does with ensure_ascii.
func jsonString(b *strings.Builder, s string) { writeString(b, s, false) }

// writeString is a JSON string as json.dumps writes it, with ensure_ascii=False
// when utf8Out.
func writeString(b *strings.Builder, s string, utf8Out bool) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			switch {
			case r >= 0x20 && (r < 0x7f || utf8Out):
				b.WriteRune(r)
			case r > 0xffff:
				hi, lo := utf16.EncodeRune(r)
				fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
			default:
				fmt.Fprintf(b, `\u%04x`, r)
			}
		}
	}
	b.WriteByte('"')
}

// pyFloat is Python's repr of a finite float.
func pyFloat(f float64) string {
	if a := math.Abs(f); a != 0 && (a < 1e-4 || a >= 1e16) {
		return strconv.FormatFloat(f, 'e', -1, 64)
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// writeJSON and writeValue write v. With indent >= 0 it is json.dumps(v, indent=2); with
// indent < 0 it is json.dumps(v, sort_keys=True, default=str), on one line.
func writeJSON(b *strings.Builder, v any, indent int) { writeValue(b, v, indent, false) }

func writeValue(b *strings.Builder, v any, indent int, utf8Out bool) {
	pretty := indent >= 0
	sep := func(i int) {
		switch {
		case pretty:
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString("\n" + strings.Repeat("  ", indent+1))
		case i > 0:
			b.WriteString(", ")
		}
	}
	next := -1
	if pretty {
		next = indent + 1
	}
	end := func(n int, c byte) {
		if pretty && n > 0 {
			b.WriteString("\n" + strings.Repeat("  ", indent))
		}
		b.WriteByte(c)
	}
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case float64:
		b.WriteString(pyFloat(x))
	case string:
		writeString(b, x, utf8Out)
	case pyDate:
		writeString(b, string(x), utf8Out)
	case []string:
		items := make([]any, len(x))
		for i, s := range x {
			items[i] = s
		}
		writeValue(b, items, indent, utf8Out)
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			sep(i)
			writeValue(b, e, next, utf8Out)
		}
		end(len(x), ']')
	case *pyMap:
		keys := x.keys
		if !pretty {
			keys = slices.Clone(keys)
			slices.Sort(keys) // byte order of UTF-8 is code point order, Python's
		}
		b.WriteByte('{')
		for i, k := range keys {
			sep(i)
			writeString(b, k, utf8Out)
			b.WriteString(": ")
			writeValue(b, x.vals[k], next, utf8Out)
		}
		end(len(keys), '}')
	}
}

// indentedUTF8JSON is indentedJSON with ensure_ascii=False.
func indentedUTF8JSON(v any) []byte {
	var b strings.Builder
	writeValue(&b, v, 0, true)
	b.WriteByte('\n')
	return []byte(b.String())
}

// indentedJSON is json.dumps(v, indent=2) with the final newline the compiler writes.
func indentedJSON(v any) []byte {
	var b strings.Builder
	writeJSON(&b, v, 0)
	b.WriteByte('\n')
	return []byte(b.String())
}

// pyRepr is Python's repr of a source value, which refusal texts quote.
func pyRepr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return pyFloat(x)
	case pyDate:
		var y, m, d int
		fmt.Sscanf(string(x), "%d-%d-%d", &y, &m, &d)
		return fmt.Sprintf("datetime.date(%d, %d, %d)", y, m, d)
	case string:
		return pyReprString(x)
	case []string:
		parts := make([]string, len(x))
		for i, s := range x {
			parts[i] = pyReprString(s)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = pyRepr(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *pyMap:
		parts := make([]string, len(x.keys))
		for i, k := range x.keys {
			parts[i] = pyReprString(k) + ": " + pyRepr(x.vals[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

func pyReprString(s string) string {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.WriteRune(quote)
	for _, r := range s {
		switch {
		case r == quote || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteRune(quote)
	return b.String()
}
