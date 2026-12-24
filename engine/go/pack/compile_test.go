package pack

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// cardsStub stands in for capsulectl: it answers `book report cards`.
const cardsStub = `if [ "$3" = check-wording ]; then echo "{\"wording_sha256\":\"$7\"}"; exit 0; fi
echo '{"cards":["attribution","human_role","obligation","outcome","process","quality","settlement"]}'`

func stubCapsulectl(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "capsulectl")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAPSULECTL", path)
	return path
}

func readPackSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "packs", name, "pack-source.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Each case of testdata/compile/refusals.json is a change to the
// pack's source (inference-deals when it names none) and the issues the Python compiler reports for it;
// compiler/tests/test_compiled_bytes.py holds Python to the same file.
func TestCompileRefusals(t *testing.T) {
	type refusal struct {
		Name, Append, Pack string
		Source             *string
		Edits              [][2]string
		Stub               json.RawMessage
		Prefix             bool
		Issues             []string
	}
	var cases []refusal
	for _, name := range []string{"refusals.json", "refusals_deal.json", "refusals_admission.json"} {
		raw, err := os.ReadFile("testdata/compile/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var more []refusal
		if err := json.Unmarshal(raw, &more); err != nil {
			t.Fatal(err)
		}
		cases = append(cases, more...)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Pack == "" {
				c.Pack = "inference-deals"
			}
			text := readPackSource(t, c.Pack)
			if c.Source != nil {
				text = *c.Source
			}
			for _, e := range c.Edits {
				if !strings.Contains(text, e[0]) {
					t.Fatalf("the source no longer holds %q", e[0])
				}
				text = strings.Replace(text, e[0], e[1], 1)
			}
			binary := stubCapsulectl(t, cardsStub)
			if c.Stub != nil {
				var script *string
				if err := json.Unmarshal(c.Stub, &script); err != nil {
					t.Fatal(err)
				}
				if script == nil {
					binary = "/nonexistent/capsulectl"
					t.Setenv("CAPSULECTL", binary)
				} else {
					binary = stubCapsulectl(t, *script)
				}
			}
			_, issues, err := ValidateSource([]byte(text + c.Append))
			if err != nil {
				t.Fatal(err)
			}
			for i := range issues {
				issues[i] = strings.ReplaceAll(issues[i], binary, "{capsulectl}")
			}
			if !slices.Equal(issues, c.Issues) {
				t.Errorf("issues\n got %q\nwant %q", issues, c.Issues)
			}
		})
	}
}

// pack_source_digest is over Python's one-line sorted JSON: ", " and ": ",
// escapes for what is not ASCII, a date as its text, and no effective_from.
func TestSourceDigest(t *testing.T) {
	v, err := parseSource([]byte("b: ['é<', \"𝄞\\u007f\", 1.0, 2026-01-02, null, true, off, {}, []]\na: 1\n" +
		"checks: [{id: c, criteria: [{id: x, effective_from: '2026-01-01'}]}]\n"))
	if err != nil {
		t.Fatal(err)
	}
	// python3: sha256(json.dumps(<the value without effective_from>, sort_keys=True, default=str))
	const want = "d91ba2dd6beaafbf60b445a6c890d857a38007bd0d266e4190eed08d9271d45c"
	if got := sourceDigest(v.(*pyMap)); got != want {
		t.Errorf("digest %s, want %s", got, want)
	}
}

func TestParseSourceRefusesWhatItCannotReproduce(t *testing.T) {
	for _, text := range []string{"a: !!str 1", "1: a", "a: 1\na: 2", "a: 2026-01-01 10:00:00",
		"a: .inf", "a: 2026-02-30", "a: 0000-01-01", "a: 1\n---\n[", "a: &x [*x]", "<<: {a: 1}", "a: 1\n---\nb: 2"} {
		if _, err := parseSource([]byte(text)); err == nil {
			t.Errorf("%q was read", text)
		}
	}
}

// What the Python compiler fails on is refused, and what it keeps is kept.
func TestCompileWhatPythonCannotWrite(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	source := readPackSource(t, "inference-deals")
	_, issues, err := ValidateSource([]byte(strings.Replace(source, "        requirement_tier: must_have\n",
		"        requirement_tier: must_have\n        judge_question: true\n", 1)))
	if err != nil || !slices.Equal(issues, []string{"checks[0].criteria[0].judge_question must be a string"}) {
		t.Errorf("issues %q, err %v", issues, err)
	}
	dated := strings.Replace(source, "source: \"", "source: 2026-01-01\nx_source: \"", 1)
	compiled, issues, err := ValidateSource([]byte(dated))
	if err != nil || len(issues) != 0 {
		t.Fatalf("issues %q, err %v", issues, err)
	}
	dir := filepath.Join(t.TempDir(), "out")
	if _, err := compiled.Write(dir, "a/out"); err == nil || !strings.Contains(err.Error(), "unquoted date") {
		t.Errorf("err %v", err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("a refused pack wrote its directory")
	}
}

// pack_source_digest keeps every key of a check, an empty one too.
func TestSourceDigestKeepsAnEmptyKey(t *testing.T) {
	digest := func(text string) string {
		v, err := parseSource([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return sourceDigest(v.(*pyMap))
	}
	if digest("checks: [{'': 1, criteria: []}]") == digest("checks: [{criteria: []}]") {
		t.Error("the empty key was dropped")
	}
}

func TestCompileUnsupported(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	source := strings.Replace(readPackSource(t, "everyday-rules"), "kind: after_the_fact", "kind: disclosure", 1)
	_, issues, err := ValidateSource([]byte(source))
	if err != nil || len(issues) != 1 || !strings.Contains(issues[0], "scope.kind 'disclosure' is not supported") {
		t.Errorf("issues %q, err %v", issues, err)
	}
}

// A conduct pack compiles to the bytes compiler/pack_compile.py wrote for it (at c8d619039, before its
// after-the-fact writer was deleted, actionstate#2937): the SHA-256 of each file.
func TestCompileConductAsPythonDid(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "vectors", "skills", "terms-samples", "conduct", "pack-source.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	compiled, issues, err := ValidateSource(source)
	if err != nil || len(issues) != 0 {
		t.Fatalf("issues %q, err %v", issues, err)
	}
	dir := t.TempDir()
	if _, err := compiled.Write(dir, "examples/conduct/compiled"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"axes.json":         "09ee55539494a56deef173b1934a9ec550ea15555ea0f4a4c93b9ab2a1229deb",
		"compiled.json":     "c8f7411d077d72d9c776ff8db601e68d2e08884456c2f123f9553ac5145b8e8d",
		"judge-prompt.md":   "f4fbc563a5450ed3e99212a0f2add8c323aef77cca31e74b8f2e890d29bebd80",
		"presentation.json": "44bf2b8115665c0209f3518757f15a6a5c2ef25bc0b8daf6907ab8ed7669676e",
		"wording.en.json":   "e407ec84e17df5316074adcb6cd9900591e8032409982a7831ae7d0f890a14bd",
		"wording.en.sha256": "b7d8aec640f76a6a9ed813ef6c609d556a762f185358b45c4cdc1bd064f1d22b",
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(want) {
		t.Fatalf("%d files, want %d, err %v", len(entries), len(want), err)
	}
	for name, digest := range want {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != digest {
			t.Errorf("%s is %s, want %s", name, got, digest)
		}
	}
}

// What the Python compiler fails on without a refusal of its own.
func TestCompileQualityProtocolNotAMapping(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	source := readPackSource(t, "eu-ai-act-obligations")
	source = strings.Replace(source, "quality_protocol:\n", "quality_protocol: blind\nx_protocol:\n", 1)
	_, issues, err := ValidateSource([]byte(source))
	if err != nil || len(issues) != 1 || issues[0] != "quality_protocol must be a mapping" {
		t.Errorf("issues %q, err %v", issues, err)
	}
}

func TestParseSourceIntegersAsPyYAMLReadsThem(t *testing.T) {
	v, err := parseSource([]byte("a: [012, -0b1_1, +0x1F, 1:30, 1_000, 0, 08, 2026-1-2]\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []any{int64(10), int64(-3), int64(31), int64(90), int64(1000), int64(0), "08", "2026-1-2"}
	if got := v.(*pyMap).get("a").([]any); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestCompileOnCodeNotApplicable(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	const first = "        tier: judged\n"
	source := everydayWithoutCodeChecks(t)
	compile := func(member string) (Compiled, []string) {
		c, issues, err := ValidateSource([]byte(strings.Replace(source, first, first+member, 1)))
		if err != nil {
			t.Fatal(err)
		}
		return c, issues
	}
	source = strings.Replace(source, "        rule_half: true\n", "", -1)
	for member, want := range map[string]string{
		"        rule_half: true\n        on_code_not_applicable: never\n": "must be one of ['judge', 'rule_not_applicable'], got 'never'",
		"        on_code_not_applicable: rule_not_applicable\n":            "is for a rule_half criterion",
	} {
		if _, issues := compile(member); len(issues) != 1 || !strings.Contains(issues[0], want) {
			t.Errorf("%q: issues %q", member, issues)
		}
	}
	c, issues := compile("        rule_half: true\n        on_code_not_applicable: rule_not_applicable\n")
	if len(issues) != 0 {
		t.Fatalf("issues %q", issues)
	}
	clause := buildClauses(c.source)[0].(*pyMap)
	if clause.get("on_code_not_applicable") != "rule_not_applicable" || clause.keys[slices.Index(clause.keys, "on_code_not_applicable")-1] != "rule_half" {
		t.Errorf("clause keys %v", clause.keys)
	}
	c, _ = compile("")
	if clause := buildClauses(c.source)[0].(*pyMap); clause.has("on_code_not_applicable") {
		t.Errorf("an absent member was written: %v", clause.keys)
	}
}

func TestCompileCodeCheckRuleset(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	source := strings.ReplaceAll(everydayWithoutCodeChecks(t), "        rule_half: true\n", "")
	issuesOf := func(text string) (Compiled, []string) {
		c, issues, err := ValidateSource([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return c, issues
	}
	for _, member := range []string{"code_check_ruleset: ''\n", "code_check_ruleset: 1\n", "code_check_ruleset: asg/everyday\n"} {
		_, issues := issuesOf(source + member)
		if len(issues) != 1 || issues[0] != "code_check_ruleset must be a non-empty string ending in '/'" {
			t.Errorf("%q: issues %q", member, issues)
		}
	}
	const first = "        tier: judged\n"
	half := strings.Replace(source, first, first+"        rule_half: true\n", 1)
	_, issues := issuesOf(half + "code_check_ruleset: asg/everyday/\n")
	if len(issues) != 1 || !strings.HasSuffix(issues[0], "is required on a rule_half criterion when the pack sets code_check_ruleset") {
		t.Errorf("a rule_half row that says nothing: issues %q", issues)
	}
	c, issues := issuesOf(source + "code_check_ruleset: asg/everyday/\n")
	if len(issues) != 0 {
		t.Fatalf("issues %q", issues)
	}
	keys := c.judged("packs/x/compiled").keys
	if i := slices.Index(keys, "code_check_ruleset"); i < 0 || keys[i+1] != "judge_batch" {
		t.Errorf("compiled keys %v", keys)
	}
}

func TestCompileAsksFirst(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	const first = "        tier: judged\n"
	source := everydayWithoutCodeChecks(t)
	var kept []string
	for _, line := range strings.SplitAfter(source, "\n") {
		if key, _, _ := strings.Cut(strings.TrimSpace(line), ":"); key != "asks_first" {
			kept = append(kept, line)
		}
	}
	source = strings.Join(kept, "")
	clauseWith := func(member string) (*pyMap, []string) {
		c, issues, err := ValidateSource([]byte(strings.Replace(source, first, first+member, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if len(issues) > 0 {
			return nil, issues
		}
		return buildClauses(c.source)[0].(*pyMap), nil
	}
	if _, issues := clauseWith("        asks_first: 1\n"); len(issues) != 1 || !strings.HasSuffix(issues[0], ".asks_first must be a boolean") {
		t.Errorf("issues %q", issues)
	}
	if clause, issues := clauseWith("        asks_first: true\n"); len(issues) != 0 || clause.get("asks_first") != true {
		t.Errorf("issues %q", issues)
	}
	for _, member := range []string{"        asks_first: false\n", ""} {
		if clause, issues := clauseWith(member); len(issues) != 0 || clause.has("asks_first") {
			t.Errorf("%q wrote the member: issues %q", member, issues)
		}
	}
}

func TestCompileAskedAboutAndOnCodeFail(t *testing.T) {
	stubCapsulectl(t, cardsStub)
	const first = "        tier: judged\n"
	var kept []string
	for _, line := range strings.SplitAfter(everydayWithoutCodeChecks(t), "\n") {
		switch key, _, _ := strings.Cut(strings.TrimSpace(line), ":"); key {
		case "asks_first", "asked_about", "on_code_fail", "rule_half":
		default:
			kept = append(kept, line)
		}
	}
	source := strings.Join(kept, "")
	clauseWith := func(member string) (*pyMap, []string) {
		c, issues, err := ValidateSource([]byte(strings.Replace(source, first, first+member, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if len(issues) > 0 {
			return nil, issues
		}
		return buildClauses(c.source)[0].(*pyMap), nil
	}
	for member, want := range map[string]string{
		"        asked_about: ''\n":     ".asked_about must be a non-empty string",
		"        asked_about: 1\n":      ".asked_about must be a non-empty string",
		"        on_code_fail: never\n": ".on_code_fail must be one of ['judge'], got 'never'",
		"        on_code_fail: judge\n": ".on_code_fail is for a rule_half criterion",
	} {
		if _, issues := clauseWith(member); len(issues) != 1 || !strings.HasSuffix(issues[0], want) {
			t.Errorf("%q: issues %q", member, issues)
		}
	}
	clause, issues := clauseWith("        rule_half: true\n        asks_first: true\n        asked_about: a refund\n        on_code_fail: judge\n")
	if len(issues) != 0 {
		t.Fatalf("issues %q", issues)
	}
	i := slices.Index(clause.keys, "asks_first")
	if i < 0 || !slices.Equal(clause.keys[i:i+3], []string{"asks_first", "asked_about", "on_code_fail"}) {
		t.Errorf("clause keys %v", clause.keys)
	}
	clause, issues = clauseWith("")
	if len(issues) != 0 || clause.has("on_code_fail") || clause.has("asked_about") {
		t.Errorf("unset members: issues %q", issues)
	}
}

// everydayWithoutCodeChecks is the everyday-rules source without the optional
// members about code checks and asking, so a test states its own.
func everydayWithoutCodeChecks(t *testing.T) string {
	t.Helper()
	var kept []string
	dropped := -1 // the indent of a removed member whose value may go on below it
	for _, line := range strings.SplitAfter(readPackSource(t, "everyday-rules"), "\n") {
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if dropped >= 0 && indent > dropped && strings.TrimSpace(line) != "" {
			continue
		}
		dropped = -1
		key, _, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch key {
		case "code_check_ruleset", "on_code_not_applicable", "on_code_fail", "asks_first", "asked_about":
			dropped = indent
		default:
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "")
}

// No source reaches this: the template writes none of the chart words' keys.
func TestFoldWordingCollision(t *testing.T) {
	entries := newMap("report.contract_ref", "a@1", "calendar.x", "same", "calendar.y", "one")
	issues := foldWording(entries, newMap("report.contract_ref", "a@1", "calendar.x", "same", "calendar.y", "two", "calendar.z", "new"))
	want := []string{
		"the pack's chart wording 'report.contract_ref' collides with the report template's own entry",
		"the pack's chart wording 'calendar.y' collides with the report template's own entry",
	}
	if !slices.Equal(issues, want) || entries.get("calendar.y") != "one" || entries.get("calendar.z") != "new" {
		t.Errorf("issues %q, entries %v", issues, entries.keys)
	}
}

func TestCompileCapsulectlTimeout(t *testing.T) {
	old := capsulectlTimeout
	capsulectlTimeout = 100 * time.Millisecond
	t.Cleanup(func() { capsulectlTimeout = old })
	for pack, want := range map[string]string{
		"inference-deals": "cannot run", "everyday-rules": "did not answer within",
	} {
		stubCapsulectl(t, "exec sleep 5")
		_, issues, err := ValidateSource([]byte(readPackSource(t, pack)))
		if err != nil || len(issues) != 1 || !strings.Contains(issues[0], want) {
			t.Errorf("%s: issues %q, err %v", pack, issues, err)
		}
	}
}

func TestResolveOutDir(t *testing.T) {
	root := t.TempDir()
	if _, rel, err := ResolveOutDir(root, "packs/x/compiled"); err != nil || rel != "packs/x/compiled" {
		t.Errorf("rel %q, err %v", rel, err)
	}
	for out, want := range map[string]string{t.TempDir(): "inside the repo root", ".": "repo root itself", "packs": "two path segments"} {
		if _, _, err := ResolveOutDir(root, out); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", out, err, want)
		}
	}
}
