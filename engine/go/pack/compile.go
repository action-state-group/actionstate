package pack

// The after_the_fact half of compiler/pack_compile.py (actionstate#2877; a
// deal source is compile_deal.go):
// validate a pack source and write its compiled files, byte for byte what the
// Python compiler writes. A deterministic pack (one naming an evaluator)
// compiles to compiled.json; a pack with a judge to six files
// (compile_judged.go).

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// packTitles is each pack's name for people, which report titles use. It is
// not in the pack source: the pack_source_digest is over the whole source.
var packTitles = map[string]string{
	"airline-support-outcomes":    "Airline support outcomes",
	"eu-ai-act-obligations":       "EU AI Act obligations",
	"uk-fca-handbook-obligations": "UK FCA Handbook obligations",
	"asg/everyday-rules":          "Everyday Rules",
	"inference-deals":             "Inference deals",
}

// Compiled is a pack source that passed validation.
type Compiled struct{ source *pyMap }

// CompileSummary is what `compile` prints.
type CompileSummary struct{ doc *pyMap }

// JSON is the summary as the Python compiler prints it.
func (s CompileSummary) JSON() []byte { return indentedJSON(s.doc) }

// ValidationJSON is what `validate`, and a refused `compile`, print.
func ValidationJSON(issues []string) []byte {
	return indentedJSON(newMap("valid", len(issues) == 0, "issues", append([]string{}, issues...)))
}

// ValidateSource reads and validates a pack source. It returns every issue
// found; the Compiled is usable only when there is none.
func ValidateSource(text []byte) (Compiled, []string, error) {
	return ValidateSourceWith(text, Host{})
}

// ValidateSourceWith is ValidateSource with host answering what it can.
func ValidateSourceWith(text []byte, host Host) (Compiled, []string, error) {
	v, lint, err := readSource(text)
	if err != nil {
		if len(lint) > 0 { // the text rules say more than the parser's refusal
			return Compiled{}, lint, nil
		}
		return Compiled{}, nil, err
	}
	// Only a source that is after_the_fact as written is stripped: " live "
	// stays as written and is refused.
	if m, ok := v.(*pyMap); ok {
		scope, _ := m.get("scope").(*pyMap)
		if kind := scope.get("kind"); !scope.has("kind") || kind == "after_the_fact" || kind == "conduct" {
			v = stripStrings(v)
		}
	}
	if issues := append(lint, validateSource(v, host)...); len(issues) > 0 {
		return Compiled{}, issues, nil
	}
	return Compiled{v.(*pyMap)}, nil, nil
}

// ResolveOutDir is resolve_out_dir: out must be inside root, at least two
// segments deep. It returns out's absolute path and its path from root.
func ResolveOutDir(root, out string) (string, string, error) {
	root, err := realPath(root)
	if err != nil {
		return "", "", err
	}
	abs := out
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(root, abs)
	}
	real, err := realPath(abs)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("--out must be inside the repo root (%s)", root)
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return "", "", fmt.Errorf("--out must not be the repo root itself (%s): a compiled pack's four files would land directly among the repo's own top-level files", root)
	}
	if !strings.Contains(rel, "/") {
		return "", "", fmt.Errorf("--out must be at least two path segments deep (got %s): write_pack() always writes its four files directly into --out, "+
			"so a single top-level segment would write them straight into (and over anything already in) one of this repo's own top-level directories", pyRepr(rel))
	}
	return abs, rel, nil
}

// realPath resolves the symlinks of the part of path that exists.
func realPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) && filepath.Dir(path) != path {
		parent, err := realPath(filepath.Dir(path))
		return filepath.Join(parent, filepath.Base(path)), err
	}
	return real, err
}

// Write writes the compiled files into dir, whose repository-relative name is
// rel. All of them are built before any is written.
func (c Compiled) Write(dir, rel string) (CompileSummary, error) {
	source := c.source
	switch scope, _ := source.get("scope").(*pyMap); scope.get("kind") {
	case "deal":
		return c.writeDeal(dir, rel)
	case "admission":
		return c.writeAdmission(dir, rel)
	case "negotiation":
		return c.writeNegotiation(dir, rel)
	case "disclosure":
		return c.writeDisclosure(dir, rel)
	}
	var compiled *pyMap
	type file struct {
		name string
		data []byte
	}
	var files []file
	var documents []any
	if source.get("evaluator") != nil {
		compiled = c.deterministic()
		documents = []any{compiled}
		files = []file{{"compiled.json", indentedJSON(compiled)}}
	} else {
		compiled = c.judged(rel)
		axes := c.axesDocument()
		presentation := newMap("contract-report/v1", newMap())
		if views := chartViews(text(source, "pack_id")); views != nil {
			presentation.set("chart-views/v1", newMap("charts", views.get("charts")))
		}
		_, words, collisions := wordingPack(source)
		if len(collisions) > 0 {
			return CompileSummary{}, errors.New(strings.Join(collisions, "; "))
		}
		documents = []any{compiled, axes}
		files = []file{
			{"compiled.json", indentedJSON(compiled)},
			{"axes.json", indentedJSON(axes)},
			{"judge-prompt.md", []byte(c.judgePrompt(rel))},
			{"presentation.json", indentedJSON(presentation)},
			{wordingFile, words},
			{wordingDigestFile, []byte(digestHex(words) + "\n")},
		}
	}
	if hasDate(documents) {
		return CompileSummary{}, errors.New("an unquoted date cannot be written to compiled.json: quote it")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CompileSummary{}, err
	}
	var names []string
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.data, 0o644); err != nil {
			return CompileSummary{}, err
		}
		names = append(names, rel+"/"+f.name)
	}
	doc := newMap("valid", true)
	for _, k := range []string{"pack_id", "pack_version", "rubric_version"} {
		doc.set(k, source.get(k))
	}
	for _, k := range []string{"contract", "contract_ref", "pack_source_digest"} {
		doc.set(k, compiled.get(k))
	}
	doc.set("clauses", len(compiled.get("clauses").([]any)))
	doc.set("out", rel)
	doc.set("files", names)
	return CompileSummary{doc}, nil
}

// header is what every compiled.json starts with.
func (c Compiled) header() *pyMap {
	s := c.source
	str := func(k string) string { return s.get(k).(string) }
	compiled := newMap(
		"contract", str("pack_id")+"/v1",
		"contract_version", "rubric-v"+str("rubric_version"),
		"contract_ref", str("pack_id")+"@"+str("pack_version"),
	)
	for _, k := range []string{"outcome_statement", "resolution_rule", "counterparty"} {
		compiled.set(k, s.get(k))
	}
	for _, k := range []string{"counterparty_note", "source", "decision_note"} {
		var v any = ""
		if s.has(k) {
			v = s.get(k)
		}
		compiled.set(k, v)
	}
	return compiled
}

// deterministic is build_deterministic_compiled_json.
func (c Compiled) deterministic() *pyMap {
	s := c.source
	clauses := buildClauses(s)
	i := 0
	for _, crit := range criteria(s) {
		clauses[i].(*pyMap).set("fold_id", crit.crit.get("fold_id"))
		i++
	}
	compiled := c.header()
	compiled.set("evaluator", s.get("evaluator"))
	compiled.set("window", s.get("window"))
	compiled.set("clauses", clauses)
	compiled.set("presentation", newMap("card", s.get("report").(*pyMap).get("card")))
	compiled.set("disclosure", or(s.get("disclosure"), newMap("suppress", []any{})))
	compiled.set("pack_source_digest", sourceDigest(s))
	if title, ok := packTitles[s.get("pack_id").(string)]; ok {
		compiled.set("title", title)
	}
	if truthy(s.get("switches")) {
		compiled.set("switches", s.get("switches"))
	}
	return compiled
}

type criterion struct{ check, crit *pyMap }

// criteria is every criterion of a validated source, in order.
func criteria(source *pyMap) []criterion {
	var out []criterion
	for _, c := range source.get("checks").([]any) {
		check := c.(*pyMap)
		for _, k := range check.get("criteria").([]any) {
			out = append(out, criterion{check, k.(*pyMap)})
		}
	}
	return out
}

// ruleText is rule_text: text, then register_note when there is one.
func ruleText(crit *pyMap) string {
	text := crit.get("text").(string)
	if note, ok := crit.get("register_note").(string); ok && note != "" {
		return strip(text) + " " + strip(note)
	}
	return text
}

// judgeClaim is judge_claim: what the judge reads for one criterion.
func judgeClaim(crit *pyMap) any {
	question := crit.get("judge_question")
	if !truthy(question) {
		return ruleText(crit)
	}
	// claimIssues refused any of these that is not a string.
	text := func(k string) string { s, _ := crit.get(k).(string); return strip(s) }
	parts := []string{strip(ruleText(crit)), "", "Question: " + text("judge_question")}
	for _, p := range []struct{ key, head string }{
		{"met_means", "Answer met when: "}, {"not_met_means", "Answer not_met when: "}, {"out_of_scope_means", "Answer out_of_scope when: "},
	} {
		if truthy(crit.get(p.key)) {
			parts = append(parts, p.head+text(p.key)+".")
		}
	}
	if truthy(crit.get("scope_note")) {
		parts = append(parts, "Scope: "+strings.Join(strings.FieldsFunc(text("scope_note"), pySpace), " "))
	}
	return strings.Join(parts, "\n")
}

// buildClauses is build_clauses.
func buildClauses(source *pyMap) []any {
	var clauses []any
	for _, c := range criteria(source) {
		check, crit := c.check, c.crit
		note := any("")
		if crit.has("recompute_note") {
			note = crit.get("recompute_note")
		}
		clause := newMap(
			"id", check.get("id").(string)+"."+crit.get("id").(string),
			"check_id", check.get("id"),
			"check_question", check.get("question"),
			"label", crit.get("label"),
			"claim", judgeClaim(crit),
			"tier", crit.get("tier"),
			"recompute_eligible", truthy(crit.get("recompute_eligible")),
			"recompute_note", note,
		)
		if truthy(crit.get("never_out_of_scope")) {
			clause.set("never_out_of_scope", true)
		}
		if ask, ok := crit.get("ask").(*pyMap); ok {
			clause.set("ask", newMap("derivation", ask.get("derivation")))
		}
		if crit.get("requirement_tier") == "informational" {
			clause.set("requirement_tier", "informational")
		}
		for _, k := range []string{"rule_id", "measurability"} {
			if truthy(crit.get(k)) {
				clause.set(k, crit.get(k))
			}
		}
		set := func(keys ...string) {
			for _, k := range keys {
				if truthy(crit.get(k)) {
					clause.set(k, crit.get(k))
				}
			}
		}
		if truthy(crit.get("rule_half")) {
			clause.set("rule_half", true)
		}
		if crit.has("on_code_not_applicable") {
			clause.set("on_code_not_applicable", crit.get("on_code_not_applicable"))
		}
		if truthy(crit.get("asks_first")) {
			clause.set("asks_first", true)
		}
		set("asked_about", "on_code_fail")
		set("scope_note", "recompute_precheck")
		if truthy(crit.get("applies_if")) {
			// The gate reads the declared classification from the clause itself.
			clause.set("applies_if", crit.get("applies_if"))
			declared := source.get("precondition").(*pyMap)
			clause.set("precondition", newMap("classification", declared.get("classification"),
				"declared_by", declared.get("declared_by"), "declared_at", declared.get("declared_at")))
		}
		set("judge_input_refs", "tier_switch", "claim_switch")
		clauses = append(clauses, clause)
	}
	return clauses
}

// sourceDigest is source_digest: the SHA-256 of the whole source as
// json.dumps(sort_keys=True, default=str) writes it, without any criterion's
// effective_from.
func sourceDigest(source *pyMap) string {
	stripped := clone(source)
	if checks, ok := source.get("checks").([]any); ok {
		out := make([]any, len(checks))
		for i, c := range checks {
			out[i] = c
			check, _ := c.(*pyMap)
			list, ok := check.get("criteria").([]any)
			if !ok {
				continue
			}
			kept := make([]any, len(list))
			for j, k := range list {
				kept[j] = without(k, "effective_from")
			}
			copied := clone(check)
			copied.set("criteria", kept)
			out[i] = copied
		}
		stripped.set("checks", out)
	}
	var b strings.Builder
	writeJSON(&b, stripped, -1)
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// clone is a shallow copy of m.
func clone(m *pyMap) *pyMap {
	out := newMap()
	for _, k := range m.keys {
		out.set(k, m.get(k))
	}
	return out
}

// hasDate says v holds an unquoted date, which the Python compiler cannot
// write as JSON.
func hasDate(v any) bool {
	switch x := v.(type) {
	case pyDate:
		return true
	case []any:
		return slices.ContainsFunc(x, hasDate)
	case *pyMap:
		return slices.ContainsFunc(x.keys, func(k string) bool { return hasDate(x.get(k)) })
	}
	return false
}

// without is a copy of the mapping v without key; anything else is v.
func without(v any, key string) any {
	m, ok := v.(*pyMap)
	if !ok {
		return v
	}
	out := newMap()
	for _, k := range m.keys {
		if k != key {
			out.set(k, m.get(k))
		}
	}
	return out
}
