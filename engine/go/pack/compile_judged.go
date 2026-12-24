package pack

// The judged half of pack_compile.py: the validation of the judge and report
// template, and the files a pack with a judge compiles to.

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

const (
	outcomeTemplate = "outcome-report/v1"
	euTemplate      = "eu-ai-act-obligations-report/v2"

	wordingFile       = "wording.en.json"
	wordingDigestFile = "wording.en.sha256"
)

var (
	reportTemplates = []string{euTemplate, outcomeTemplate}
	reportKeys      = []string{"template", "percentages"}
	judgeFields     = []string{"citation_note", "evidence", "subject"}
)

// chartViewsJSON is what compiler/chart_views.py declares, by pack id: the
// "chart-views/v1" charts and the words for them. compiler/tests checks that
// the two agree and says how to rewrite this file.
//
//go:embed chart_views.json
var chartViewsJSON []byte

// chartViews is a pack's declaration, nil when it declares none.
func chartViews(packID string) *pyMap {
	all, err := parseSource(chartViewsJSON)
	if err != nil {
		panic("chart_views.json: " + err.Error())
	}
	views, _ := all.(*pyMap).get(packID).(*pyMap)
	return views
}

func validateJudge(v any, issues *issueList) {
	judge, _ := v.(*pyMap)
	if _, ok := str(judge.get("model_id")); !ok {
		issues.add("judge.model_id must be a non-empty string")
		return
	}
	if judge.has("sampling_params") && !isMap(judge.get("sampling_params")) {
		issues.add("judge.sampling_params must be a mapping")
	}
	if v := judge.get("min_confidence"); v != nil {
		var n float64
		switch x := v.(type) {
		case int64:
			n = float64(x)
		case float64:
			n = x
		}
		if !(0 < n && n <= 1) {
			issues.add("judge.min_confidence must be a number in (0, 1], or absent; got %s", pyRepr(v))
		}
	}
	if v := judge.get("reference_files"); v != nil {
		files, _ := v.(*pyMap)
		if !exactKeys(files, "policy", "booking_db") {
			issues.add("judge.reference_files must name exactly 'policy' and 'booking_db'")
		} else {
			for _, key := range []string{"booking_db", "policy"} {
				value, ok := str(files.get(key))
				switch {
				case !ok:
					issues.add("judge.reference_files.%s must be a non-empty path", key)
				case path.IsAbs(value) || slices.Contains(strings.Split(value, "/"), ".."):
					issues.add("judge.reference_files.%s must be relative to the repo root with no '..': %s", key, pyRepr(value))
				}
			}
		}
	}
	var named []string
	for _, k := range judgeFields {
		if judge.has(k) {
			named = append(named, k)
		}
	}
	switch {
	case len(named) == 0: // the legacy wording
	case len(named) != len(judgeFields):
		issues.add("judge.subject/evidence/citation_note must be named together or not at all (named only %s); "+
			"omit all three to use the legacy wording", pyRepr(named))
	default:
		if _, ok := str(judge.get("subject")); !ok {
			issues.add("judge.subject must be a non-empty string: what the judge is given one of per " +
				"request (e.g. 'one recorded conversation', 'one disclosed evidence bundle')")
		}
		evidence, ok := judge.get("evidence").([]any)
		if !ok || len(evidence) == 0 || slices.ContainsFunc(evidence, func(e any) bool { _, ok := str(e); return !ok }) {
			issues.add("judge.evidence must be a non-empty list of non-empty strings naming what the " +
				"judge is given to decide from")
		}
		if _, ok := str(judge.get("citation_note")); !ok {
			issues.add("judge.citation_note must be a non-empty string: what the judge should cite, " +
				"in this pack's own evidence vocabulary (turns and tool results, disclosed " +
				"bundle records, ...)")
		}
	}
}

func validateTemplate(source, report *pyMap, issues *issueList) {
	if !oneOfValue(report.get("template"), reportTemplates) {
		issues.add("report.template %s is not a known template; known: %s", pyRepr(report.get("template")), pyRepr(reportTemplates))
	} else if report.get("template") == euTemplate {
		validateEUFields(source, issues)
	}
	if report.has("percentages") {
		if _, ok := report.get("percentages").(bool); !ok {
			issues.add("report.percentages must be a boolean")
		}
	}
	keys := slices.Clone(report.keys)
	slices.Sort(keys)
	for _, key := range keys {
		if !slices.Contains(reportKeys, key) {
			issues.add("report.%s is not a report setting (known: %s); anything beyond presenting outcomes belongs to a "+
				"product that consumes the report", key, pyRepr(reportKeys))
		}
	}
}

func text(m *pyMap, key string) string { s, _ := m.get(key).(string); return s }

// outcomeWording is _outcome_wording.
func outcomeWording(source *pyMap) *pyMap {
	entries := newMap("layout.grouping", "lines")
	for _, c := range source.get("checks").([]any) {
		check := c.(*pyMap)
		entries.set("group."+text(check, "id")+".title", check.get("question"))
		for _, k := range check.get("criteria").([]any) {
			crit := k.(*pyMap)
			entries.set("row."+text(check, "id")+"."+text(crit, "id")+".label", crit.get("label"))
		}
	}
	return entries
}

// foldWording adds the pack's chart words to entries. A key both write, with
// another word, is an issue: neither silently wins.
func foldWording(entries, declared *pyMap) issueList {
	var issues issueList
	if declared == nil {
		return nil
	}
	for _, key := range declared.keys {
		if key == "report.contract_ref" || entries.has(key) && entries.get(key) != declared.get(key) {
			issues.add("the pack's chart wording %s collides with the report template's own entry", pyRepr(key))
			continue
		}
		entries.set(key, declared.get(key))
	}
	return issues
}

// wordingPack is the pack's aac.wording-pack/v0, in the bytes the page pins,
// and every collision among its words.
func wordingPack(source *pyMap) (*pyMap, []byte, issueList) {
	template := outcomeWording
	if source.get("report").(*pyMap).get("template") == euTemplate {
		template = euWording
	}
	entries := template(source)
	entries.set("report.contract_ref", text(source, "pack_id")+"@"+text(source, "pack_version"))
	declared, _ := chartViews(text(source, "pack_id")).get("wording").(*pyMap)
	issues := foldWording(entries, declared)
	return entries, indentedJSON(newMap(
		"wording_pack_version", "aac.wording-pack/v0",
		"id", "evidencebook-skills.wording."+text(source, "pack_id")+"/v0",
		"locale", "en",
		"entries", entries,
	)), issues
}

// wordingIssues is _wording_issues: what would stop every report on these
// words, refused before anything is written.
func wordingIssues(source *pyMap, host Host) issueList {
	// The Python compiler fails on this one, here, without a refusal of its own.
	euPage := source.get("report").(*pyMap).get("template") == euTemplate
	if v := source.get("quality_protocol"); euPage && truthy(v) && !isMap(v) {
		return issueList{"quality_protocol must be a mapping"}
	}
	entries, raw, issues := wordingPack(source)
	for _, key := range entries.keys {
		if word, ok := entries.get(key).(string); ok && strip(word) == "" {
			return append(issues, fmt.Sprintf("the word for %s must not be blank, got %s", pyRepr(key), pyRepr(word)))
		}
	}
	if hasDate(entries) {
		return append(issues, "the wording for the page is not JSON text (Object of type date is not JSON serializable)")
	}
	if err := host.checkWording(raw); err != nil {
		return append(issues, err.Error())
	}
	return issues
}

func digestHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// checkWording asks `capsulectl book report check-wording` about the exact
// bytes, as compiler/wording_pack.py does, so there is no second copy of the
// page's rules.
func checkWording(raw []byte) error {
	binary := capsulectlBinary()
	dir, err := os.MkdirTemp("", "wording-pack-")
	if err != nil {
		return fmt.Errorf("cannot make room to check the wording pack (%w)", err)
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, wordingFile)
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		return fmt.Errorf("cannot write a copy of the wording pack to check it (%w)", err)
	}
	digest := digestHex(raw)
	run := runCapsulectl(binary, "book", "report", "check-wording", "--wording", file, "--wording-digest", digest)
	switch {
	case run.timedOut:
		return fmt.Errorf("%s book report check-wording did not answer within %d s", binary, int(capsulectlTimeout/time.Second))
	case run.startErr != nil:
		return fmt.Errorf("cannot run %s to check the wording pack (%v): the pack check is `capsulectl book report check-wording`, "+
			"so put a capsulectl that has it on PATH or set CAPSULECTL", binary, pyOSError(run.startErr, binary))
	case run.code != 0:
		return errors.New(strings.ReplaceAll(wordingFile+": "+run.detail(), file, wordingFile))
	}
	var answer map[string]any
	if json.Unmarshal([]byte(run.stdout), &answer) != nil || answer["wording_sha256"] != digest {
		return fmt.Errorf("%s has no `capsulectl book report check-wording` (it printed no check result): "+
			"use capsulectl v0.1.15 or later, on PATH or through CAPSULECTL", binary)
	}
	return nil
}

func capsulectlBinary() string {
	if binary := os.Getenv("CAPSULECTL"); binary != "" {
		return binary
	}
	return "capsulectl"
}

type capsulectlRun struct {
	stdout, stderr string
	code           int
	timedOut       bool
	startErr       error
}

// pyOSError is a failure to start binary as Python words its OSError.
func pyOSError(err error, binary string) string {
	var errno syscall.Errno
	if errors.Is(err, exec.ErrNotFound) {
		// A PATH search that met the file but may not run it: Python says
		// so, Go only says it found nothing.
		errno = syscall.ENOENT
		if slices.ContainsFunc(filepath.SplitList(os.Getenv("PATH")), func(dir string) bool {
			_, err := os.Stat(filepath.Join(dir, binary))
			return err == nil
		}) {
			errno = syscall.EACCES
		}
	} else if !errors.As(err, &errno) {
		return err.Error()
	}
	why := errno.Error()
	return fmt.Sprintf("[Errno %d] %s: %s", int(errno), strings.ToUpper(why[:1])+why[1:], pyReprString(binary))
}

// detail is what a failed or unreadable run said.
func (r capsulectlRun) detail() string {
	for _, s := range []string{r.stderr, r.stdout} {
		if s = strip(s); s != "" {
			return s
		}
	}
	return fmt.Sprintf("exited %d with no message", r.code)
}

func runCapsulectl(binary string, args ...string) capsulectlRun {
	ctx, cancel := context.WithTimeout(context.Background(), capsulectlTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.WaitDelay = time.Second
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	run := capsulectlRun{stdout: stdout.String(), stderr: stderr.String(), timedOut: ctx.Err() != nil}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		run.code = exit.ExitCode()
		// Python's return code for a signal is its negated number.
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			run.code = -int(status.Signal())
		}
	case err != nil:
		run.startErr = err
	}
	return run
}

// judged is build_compiled_json.
func (c Compiled) judged(rel string) *pyMap {
	s := c.source
	judge := s.get("judge").(*pyMap)
	compiled := c.header()
	compiled.set("clauses", buildClauses(s))
	block := newMap(
		"prompt", rel+"/judge-prompt.md",
		"axes", rel+"/axes.json",
		"model_id", judge.get("model_id"),
		"sampling_params", or(judge.get("sampling_params"), newMap()),
	)
	compiled.set("judge", block)
	compiled.set("sample_policy", or(s.get("sample_policy"), newMap()))
	compiled.set("disclosure", or(s.get("disclosure"), newMap("suppress", []any{})))
	compiled.set("pack_source_digest", sourceDigest(s))
	for _, k := range []string{"min_confidence", "reference_files"} {
		if v := judge.get(k); v != nil {
			block.set(k, v)
		}
	}
	if title, ok := packTitles[text(s, "pack_id")]; ok {
		compiled.set("title", title)
	}
	for _, k := range []string{"switches", "switches_note"} {
		if truthy(s.get(k)) {
			compiled.set(k, s.get(k))
		}
	}
	if truthy(s.get("code_check_ruleset")) {
		compiled.set("code_check_ruleset", s.get("code_check_ruleset"))
	}
	if s.has("judge_batch") {
		compiled.set("judge_batch", s.get("judge_batch"))
	}
	if truthy(s.get("judge_batch_note")) {
		compiled.set("judge_batch_note", s.get("judge_batch_note"))
	}
	return compiled
}

// changeFirst is s with f applied to its first character. upperFirst and
// lowerFirst use Unicode's full case mappings, as Python's str does: "ß" is
// "SS" in upper case.
func changeFirst(s string, c cases.Caser) string {
	_, n := utf8.DecodeRuneInString(s)
	return c.String(s[:n]) + s[n:]
}

func upperFirst(s string) string { return changeFirst(s, cases.Upper(language.Und)) }

func lowerFirst(s string) string { return changeFirst(s, cases.Lower(language.Und)) }

// axesDocument is build_axes_json.
func (c Compiled) axesDocument() *pyMap {
	s := c.source
	var checks, axes []any
	for _, v := range s.get("checks").([]any) {
		check := v.(*pyMap)
		checks = append(checks, newMap("id", check.get("id"), "question", check.get("question")))
	}
	for _, k := range criteria(s) {
		pass := lowerFirst(strings.TrimRight(ruleText(k.crit), "."))
		axes = append(axes, newMap("id", text(k.check, "id")+"."+text(k.crit, "id"), "check_id", k.check.get("id"),
			"role", "required", "pass", pass))
	}
	rule := fmt.Sprintf("all %d axes required -- resolved only when every one passes", len(axes))
	if s.get("report").(*pyMap).get("template") == euTemplate {
		rule = fmt.Sprintf("%d tests, each reported as a count of sessions; no resolved roll-up", len(axes))
	}
	return newMap(
		"outcome", s.get("pack_id"),
		"outcome_statement", s.get("outcome_statement"),
		"rule", rule,
		"checks", checks,
		"axes", axes,
	)
}

var verdictBullets = []string{
	"- `met` -- the evidence shows the criterion was satisfied.",
	"- `not_met` -- the evidence shows it was not.",
	"- `not_evaluable` -- the evidence does not contain enough information to decide either " +
		"way. Use this only when the evidence genuinely is not there, not as a hedge.",
}

// What a judge that names no subject, evidence and citation_note is given:
// airline-support-outcomes' wording, which its judge pin hashes.
const (
	legacySubject      = "one recorded conversation"
	legacyCitationNote = "Cite the specific turns and tool results you relied on."
)

var (
	legacyEvidence = []any{
		"the conversation (`agent_interaction.messages` -- customer and agent turns, tool calls and their " +
			"results, in order)",
		"the airline policy (`airline-data/policy.md`, passed to you as text)",
	}
	legacyVerdictBullets = []string{
		"- `met` -- the transcript shows the criterion was satisfied.",
		"- `not_met` -- the transcript shows it was not.",
		"- `not_evaluable` -- the transcript does not contain enough evidence to decide either " +
			"way. Use this only when the evidence genuinely is not there, not as a hedge.",
	}
)

// judgePrompt is build_judge_prompt.
func (c Compiled) judgePrompt(rel string) string {
	s := c.source
	judge := s.get("judge").(*pyMap)
	checks := s.get("checks").([]any)
	n := len(criteria(s))
	subject, given, note, bullets := legacySubject, legacyEvidence, legacyCitationNote, legacyVerdictBullets
	if judge.has("subject") {
		subject, given, note, bullets = text(judge, "subject"), judge.get("evidence").([]any), text(judge, "citation_note"), verdictBullets
	}
	var evidence []string
	for _, e := range given {
		evidence = append(evidence, e.(string))
	}
	joined := evidence[0]
	if last := len(evidence) - 1; last > 0 {
		joined = strings.Join(evidence[:last], ", ") + " and " + evidence[last]
	}
	lines := []string{
		fmt.Sprintf("You judge %s against one criterion, one of the %d that make up %s rubric v%s (`%s/compiled.json`). "+
			"The overall outcome these %d exist to test: \"%s\". %s -- you are answering for exactly one of them, never the whole outcome.",
			subject, n, text(s, "pack_id"), text(s, "rubric_version"), rel, n, text(s, "outcome_statement"),
			upperFirst(text(s, "resolution_rule"))),
		"",
		fmt.Sprintf("The %d sit under %d checks:", n, len(checks)),
		"",
	}
	for _, v := range checks {
		check := v.(*pyMap)
		var labels []string
		for _, k := range check.get("criteria").([]any) {
			labels = append(labels, lowerFirst(text(k.(*pyMap), "label")))
		}
		lines = append(lines, fmt.Sprintf("- **%s** -- \"%s\" %s.", text(check, "id"), text(check, "question"),
			upperFirst(strings.Join(labels, "; "))))
	}
	lines = append(lines,
		"",
		fmt.Sprintf("Your request names one clause (`clause.id`, `clause.check_id`, `clause.claim`) from `%s/axes.json`'s %d axes -- "+
			"judge that claim, and that claim only.", rel, n),
		"",
		fmt.Sprintf("Evidence you may use: %s. You are not given, and must not look for, any graded outcome or answer key.", joined),
		"",
		"Answer with exactly one verdict:",
		"")
	lines = append(lines, bullets...)
	lines = append(lines, "", note, "")
	return strings.Join(lines, "\n")
}
