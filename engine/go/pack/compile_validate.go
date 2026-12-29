package pack

// pack_compile.py's validate_source for an after_the_fact source, with its
// refusal texts.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	compileScopeKinds  = []string{"live", "after_the_fact", "admission", "deal", "conduct", "disclosure", "negotiation"}
	compileTiers       = []string{"judged", "recomputed"}
	compileMeasurable  = []string{"declared_not_measured", "measured"}
	compileReqTiers    = []string{"informational", "must_have"}
	compileEvaluators  = []string{"inference_deals"}
	compileOnCodeFail  = []string{"judge"}
	compileOnCodeNA    = []string{"judge", "rule_not_applicable"}
	periodPolicyKeys   = []string{"epoch", "length_s", "min_length_s", "floor", "suppression"}
	compileInputFields = []string{"amount_minor", "checkout_domain", "cited_mandate_capsule_id", "counterparty_account_ref", "currency",
		"equivalence_key", "instruction_source", "model_id", "outgoing_content", "provider",
		"rail", "recurrence", "refund_terms", "shop_domain", "target",
		"user_control_state"}

	refForbidden = regexp.MustCompile(`[@\s\v\x{1c}-\x{1f}\x{85}\p{Z}]`)
	isoDate      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	epochForm    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
)

// capsulectlTimeout bounds one capsulectl question.
var capsulectlTimeout = 60 * time.Second

type issueList []string

func (l *issueList) add(format string, args ...any) { *l = append(*l, fmt.Sprintf(format, args...)) }

// str is v when it is a string that is not blank.
func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok && strip(s) != ""
}

func isMap(v any) bool { _, ok := v.(*pyMap); return ok }

func oneOfValue(v any, allowed []string) bool {
	s, ok := v.(string)
	return ok && slices.Contains(allowed, s)
}

// exactKeys says m's keys are exactly want.
func exactKeys(m *pyMap, want ...string) bool {
	if m == nil || len(m.keys) != len(want) {
		return false
	}
	return !slices.ContainsFunc(want, func(k string) bool { return !m.has(k) })
}

func positiveInt(v any) bool { i, ok := v.(int64); return ok && i >= 1 }

func scopeIssues(source *pyMap) issueList {
	var issues issueList
	if !source.has("scope") {
		issues.add("scope is required: state scope.kind, one of %s", pyRepr(compileScopeKinds))
		return issues
	}
	scope, ok := source.get("scope").(*pyMap)
	if !ok {
		issues.add("scope must be a mapping with a kind")
		return issues
	}
	for _, k := range scope.keys {
		if k != "kind" {
			issues.add("scope.%s is not a known scope field (only kind)", k)
		}
	}
	if !scope.has("kind") {
		issues.add("scope.kind is required: one of %s", pyRepr(compileScopeKinds))
	} else if !oneOfValue(scope.get("kind"), compileScopeKinds) {
		issues.add("scope.kind %s must be one of %s", pyRepr(scope.get("kind")), pyRepr(compileScopeKinds))
	}
	return issues
}

// validateSource is every issue found. A `conduct` source (private: judged only for its owner) has the
// after_the_fact form; a `deal` source its own (compile_deal.go), an `admission` one its own
// (compile_admission.go), a `negotiation` one its own (compile_negotiation.go), a `disclosure` one its own
// (compile_disclosure.go); any other scope is one "not supported" issue.
func validateSource(v any, host Host) issueList {
	source, ok := v.(*pyMap)
	if !ok {
		return issueList{"pack source must be a mapping"}
	}
	if issues := scopeIssues(source); len(issues) > 0 {
		return issues
	}
	kind := source.get("scope").(*pyMap).get("kind").(string)
	switch kind {
	case "deal":
		return validateDeal(source)
	case "admission":
		return validateAdmission(source)
	case "negotiation":
		return validateNegotiation(source)
	case "disclosure":
		return validateDisclosure(source)
	}
	if kind != "after_the_fact" && kind != "conduct" {
		return issueList{fmt.Sprintf("scope.kind %s is not supported by the Go compiler: use compiler/pack_compile.py", pyRepr(kind))}
	}

	var issues issueList
	for _, key := range []string{"pack_id", "pack_version", "rubric_version", "outcome_statement", "resolution_rule", "counterparty"} {
		if _, ok := str(source.get(key)); !ok {
			issues.add("%s must be a non-empty string", key)
		}
	}
	for _, key := range []string{"pack_id", "pack_version"} {
		if s, ok := source.get(key).(string); ok && refForbidden.MatchString(s) {
			issues.add("%s must not contain '@' or whitespace (used verbatim in contract_ref: <pack_id>@<pack_version>)", key)
		}
	}

	if source.has("code_check_ruleset") {
		if id, ok := str(source.get("code_check_ruleset")); !ok || !strings.HasSuffix(id, "/") {
			issues.add("code_check_ruleset must be a non-empty string ending in '/'")
		}
	}

	switches := newMap()
	if v := source.get("switches"); v != nil {
		if m, ok := v.(*pyMap); !ok {
			issues.add("switches must be a mapping of flag name -> boolean")
		} else {
			switches = m
			for _, flag := range m.keys {
				if _, ok := m.get(flag).(bool); !ok {
					issues.add("switches.%s must be a boolean, got %s", flag, pyRepr(m.get(flag)))
				}
			}
			if m.has("not_applicable_verdict") {
				issues.add("switches.not_applicable_verdict is a retired name: use out_of_scope_verdict " +
					"(the criterion does not apply here -- never met, never not_met)")
			}
		}
	}
	if source.has("judge_batch") {
		if _, ok := source.get("judge_batch").(bool); !ok {
			issues.add("judge_batch must be a boolean")
		}
	}

	checks, ok := source.get("checks").([]any)
	if !ok || len(checks) == 0 {
		issues.add("checks must be a non-empty list")
		checks = nil
	}
	validateChecks(source, switches, checks, &issues)
	if source.get("evaluator") != nil {
		validateDeterministic(source, checks, host, &issues)
	} else {
		validateJudge(source.get("judge"), &issues)
	}
	validateReport(source, host, &issues)

	if v := source.get("reason_code_overrides"); v != nil && !isMap(v) {
		issues.add("reason_code_overrides must be a mapping")
	}
	if v := source.get("disclosure"); v != nil {
		if m, ok := v.(*pyMap); !ok {
			issues.add("disclosure must be a mapping")
		} else if m.has("suppress") {
			if _, ok := m.get("suppress").([]any); !ok {
				issues.add("disclosure.suppress must be a list")
			}
		}
	}
	if v := source.get("sample_policy"); v != nil && !isMap(v) {
		issues.add("sample_policy must be a mapping")
	}
	if len(issues) > 0 {
		return issues
	}
	// The words the page will read, checked only for an otherwise valid source.
	if source.get("evaluator") == nil {
		if issues := wordingIssues(source, host); len(issues) > 0 {
			return issues
		}
	}
	return claimIssues(source)
}

// claimIssues is what goes into the claim a judge reads and is not text. The
// Python compiler fails on it only while compiling, after its validation, so
// these are looked for only in a source that validation accepts.
func claimIssues(source *pyMap) issueList {
	var issues issueList
	for i, c := range source.get("checks").([]any) {
		for j, k := range c.(*pyMap).get("criteria").([]any) {
			crit := k.(*pyMap)
			if !truthy(crit.get("judge_question")) {
				continue
			}
			for _, key := range []string{"judge_question", "met_means", "not_met_means"} {
				if _, ok := crit.get(key).(string); !ok && truthy(crit.get(key)) {
					issues.add("checks[%d].criteria[%d].%s must be a string", i, j, key)
				}
			}
		}
	}
	return issues
}

func validateChecks(source, switches *pyMap, checks []any, issues *issueList) {
	seenChecks, seenClauses, seenRules := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, c := range checks {
		where := fmt.Sprintf("checks[%d]", i)
		check, ok := c.(*pyMap)
		if !ok {
			issues.add("%s must be a mapping", where)
			continue
		}
		checkID, ok := str(check.get("id"))
		switch {
		case !ok:
			issues.add("%s.id must be a non-empty string", where)
			checkID = ""
		case strings.Contains(checkID, "::"):
			issues.add("%s.id %s contains '::', the separator a day document's claim ids use between case id and clause id", where, pyRepr(checkID))
			checkID = ""
		case seenChecks[checkID]:
			issues.add("duplicate check id: %s", pyRepr(checkID))
		default:
			seenChecks[checkID] = true
		}
		if _, ok := str(check.get("question")); !ok {
			issues.add("%s.question must be a non-empty string", where)
		}
		criteria, ok := check.get("criteria").([]any)
		if !ok || len(criteria) == 0 {
			issues.add("%s.criteria must be a non-empty list", where)
			criteria = nil
		}
		for j, c := range criteria {
			cwhere := fmt.Sprintf("%s.criteria[%d]", where, j)
			crit, ok := c.(*pyMap)
			if !ok {
				issues.add("%s must be a mapping", cwhere)
				continue
			}
			critID := validateCriterion(source, switches, crit, cwhere, seenRules, issues)
			if checkID != "" && critID != "" {
				full := checkID + "." + critID
				if seenClauses[full] {
					issues.add("duplicate criterion id across the pack: %s", pyRepr(full))
				}
				seenClauses[full] = true
			}
		}
	}
}

// validateCriterion returns the criterion's id, "" when it has no usable one.
func validateCriterion(source, switches, crit *pyMap, at string, seenRules map[string]bool, issues *issueList) string {
	id, ok := str(crit.get("id"))
	switch {
	case !ok:
		issues.add("%s.id must be a non-empty string", at)
		id = ""
	case strings.Contains(id, "::"):
		issues.add("%s.id %s contains '::', the separator a day document's claim ids use between case id and clause id", at, pyRepr(id))
		id = ""
	}
	nonEmpty := func(key string) {
		if _, ok := str(crit.get(key)); !ok && crit.has(key) {
			issues.add("%s.%s must be a non-empty string", at, key)
		}
	}
	boolean := func(key string) {
		if _, ok := crit.get(key).(bool); !ok && crit.has(key) {
			issues.add("%s.%s must be a boolean", at, key)
		}
	}
	for _, key := range []string{"label", "text"} {
		if _, ok := str(crit.get(key)); !ok {
			issues.add("%s.%s must be a non-empty string", at, key)
		}
	}
	if crit.has("requirement_tier") && !oneOfValue(crit.get("requirement_tier"), compileReqTiers) {
		issues.add("%s.requirement_tier must be one of %s, got %s", at, pyRepr(compileReqTiers), pyRepr(crit.get("requirement_tier")))
	}
	tier := crit.get("tier")
	if !oneOfValue(tier, compileTiers) {
		issues.add("%s.tier must be one of %s, got %s", at, pyRepr(compileTiers), pyRepr(tier))
	} else if tier == "recomputed" && !truthy(crit.get("fold_id")) {
		issues.add("%s: tier 'recomputed' needs a fold_id naming the capsulectl-engine fold that answers it -- "+
			"a recomputed clause naming none is rejected here rather than approximated with a judge "+
			"(skills/outcome-pack-author/SKILL.md's own rule for this tier). This only checks that a fold_id is named, "+
			"not that it matches a real, registered fold -- the capsulectl-engine plugin that would run one "+
			"doesn't exist yet (skills/README.md, \"Still pending\").", at)
	}
	boolean("recompute_eligible")
	if crit.has("ask") {
		ask, _ := crit.get("ask").(*pyMap)
		_, named := str(ask.get("derivation"))
		if tier != "judged" {
			issues.add("%s.ask is for a judged criterion: it names what a judge that could not decide asks for", at)
		} else if !exactKeys(ask, "derivation") || !named {
			issues.add("%s.ask must be exactly {derivation: <name>}", at)
		}
	}
	boolean("never_out_of_scope")
	if crit.has("never_not_applicable") {
		issues.add("%s.never_not_applicable is a retired name: use never_out_of_scope", at)
	}
	rule, isRule := str(crit.get("rule_id"))
	switch {
	case crit.has("rule_id") && !isRule:
		issues.add("%s.rule_id must be a non-empty string", at)
	case isRule && seenRules[rule]:
		issues.add("duplicate rule_id across the pack: %s", pyRepr(rule))
	case isRule:
		seenRules[rule] = true
	}
	if crit.has("effective_from") && !isISODate(crit.get("effective_from")) {
		issues.add("%s.effective_from must be a date, YYYY-MM-DD", at)
	}
	if crit.has("measurability") && !oneOfValue(crit.get("measurability"), compileMeasurable) {
		issues.add("%s.measurability must be one of %s, got %s", at, pyRepr(compileMeasurable), pyRepr(crit.get("measurability")))
	}
	boolean("rule_half")
	if crit.has("on_code_not_applicable") {
		if v := crit.get("on_code_not_applicable"); !oneOfValue(v, compileOnCodeNA) {
			issues.add("%s.on_code_not_applicable must be one of %s, got %s", at, pyRepr(compileOnCodeNA), pyRepr(v))
		} else if crit.get("rule_half") != true {
			issues.add("%s.on_code_not_applicable is for a rule_half criterion", at)
		}
	} else if crit.get("rule_half") == true && source.has("code_check_ruleset") {
		// No silent default: the pack says what a code check's does-not-apply means.
		issues.add("%s.on_code_not_applicable is required on a rule_half criterion when the pack sets code_check_ruleset", at)
	}
	boolean("asks_first")
	nonEmpty("asked_about")
	if crit.has("on_code_fail") {
		if v := crit.get("on_code_fail"); !oneOfValue(v, compileOnCodeFail) {
			issues.add("%s.on_code_fail must be one of %s, got %s", at, pyRepr(compileOnCodeFail), pyRepr(v))
		} else if crit.get("rule_half") != true {
			issues.add("%s.on_code_fail is for a rule_half criterion", at)
		}
	}
	for _, key := range []string{"scope_note", "card_label", "card_detail", "register_note"} {
		nonEmpty(key)
	}
	report, _ := source.get("report").(*pyMap)
	if crit.has("applies_if") && report.get("template") != "eu-ai-act-obligations-report/v2" {
		issues.add("%s.applies_if is read only by the eu-ai-act-obligations-report/v2 template", at)
	}
	if crit.has("recompute_precheck") {
		if _, ok := str(crit.get("recompute_precheck")); !ok {
			issues.add("%s.recompute_precheck must be a non-empty string", at)
		} else if tier != "judged" {
			issues.add("%s.recompute_precheck applies only to a tier 'judged' criterion", at)
		}
	}
	if crit.has("out_of_scope_means") {
		if _, ok := str(crit.get("out_of_scope_means")); !ok {
			issues.add("%s.out_of_scope_means must be a non-empty string", at)
		} else if !truthy(switches.get("out_of_scope_verdict")) {
			issues.add("%s.out_of_scope_means is set but switches.out_of_scope_verdict is off: the judge is never offered out_of_scope", at)
		} else if truthy(crit.get("never_out_of_scope")) {
			issues.add("%s.out_of_scope_means contradicts never_out_of_scope", at)
		}
	}
	if crit.has("judge_input_refs") {
		validateInputRefs(crit.get("judge_input_refs"), at, issues)
	}
	for _, name := range []string{"tier_switch", "claim_switch"} {
		if v := crit.get(name); v != nil {
			validateSwitch(name, v, switches, at, issues)
		}
	}
	return id
}

func validateInputRefs(v any, at string, issues *issueList) {
	list, ok := v.([]any)
	var refs []string
	for _, e := range list {
		s, isString := e.(string)
		ok = ok && isString
		refs = append(refs, s)
	}
	if !ok || len(refs) == 0 {
		issues.add("%s.judge_input_refs must be a non-empty list of strings", at)
		return
	}
	slices.Sort(refs)
	all := len(refs)
	refs = slices.Compact(refs)
	var bad []string
	for _, r := range refs {
		if !slices.Contains(compileInputFields, r) {
			bad = append(bad, r)
		}
	}
	if len(bad) > 0 {
		issues.add("%s.judge_input_refs names %s, not in capsule-engine's own normalized action fields %s", at, pyRepr(bad), pyRepr(compileInputFields))
	}
	if len(refs) != all {
		issues.add("%s.judge_input_refs lists a field more than once", at)
	}
}

func validateSwitch(name string, v any, switches *pyMap, at string, issues *issueList) {
	sw, ok := v.(*pyMap)
	if !ok {
		issues.add("%s.%s must be a mapping", at, name)
		return
	}
	if flag, ok := str(sw.get("flag")); !ok {
		issues.add("%s.%s.flag must be a non-empty string", at, name)
	} else if !switches.has(flag) {
		issues.add("%s.%s.flag %s is not declared in the top-level switches block -- a switch no one can ever turn on "+
			"compiles to a silently inert field", at, name, pyRepr(flag))
	}
	if name == "tier_switch" {
		if !oneOfValue(sw.get("tier_when_on"), compileTiers) {
			issues.add("%s.tier_switch.tier_when_on must be one of %s", at, pyRepr(compileTiers))
		}
	} else if _, ok := str(sw.get("claim_when_on")); !ok {
		issues.add("%s.claim_switch.claim_when_on must be a non-empty string", at)
	}
}

// pyInt is v as Python's isinstance(v, int) takes it: a boolean is 0 or 1.
func pyInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// validateDeterministic is _validate_deterministic.
func validateDeterministic(source *pyMap, checks []any, host Host, issues *issueList) {
	if !oneOfValue(source.get("evaluator"), compileEvaluators) {
		issues.add("evaluator must be one of %s, got %s", pyRepr(compileEvaluators), pyRepr(source.get("evaluator")))
	}
	if source.has("judge") || source.has("judge_batch") {
		issues.add("a deterministic pack names an evaluator and no judge: drop judge/judge_batch")
	}
	for i, c := range checks {
		check, _ := c.(*pyMap)
		criteria, _ := check.get("criteria").([]any)
		for j, c := range criteria {
			crit, ok := c.(*pyMap)
			if !ok {
				continue
			}
			if crit.get("tier") != "recomputed" {
				issues.add("checks[%d].criteria[%d].tier must be 'recomputed' in a deterministic pack", i, j)
			}
			if truthy(crit.get("tier_switch")) || truthy(crit.get("recompute_precheck")) {
				issues.add("checks[%d].criteria[%d]: tier_switch and recompute_precheck need a judge", i, j)
			}
		}
	}
	window, _ := source.get("window").(*pyMap)
	if !exactKeys(window, "months", "period_policy") {
		issues.add("window must be exactly {months, period_policy}")
		return
	}
	if months := window.get("months"); !positiveInt(months) {
		issues.add("window.months must be a positive integer, got %s", pyRepr(months))
	}
	policy, _ := window.get("period_policy").(*pyMap)
	if !exactKeys(policy, periodPolicyKeys...) {
		issues.add("window.period_policy must have exactly %s", pyRepr(periodPolicyKeys))
		return
	}
	for _, key := range []string{"length_s", "min_length_s", "floor"} {
		if !positiveInt(policy.get(key)) {
			issues.add("window.period_policy.%s must be a positive integer, got %s", key, pyRepr(policy.get(key)))
		}
	}
	length, ok1 := pyInt(policy.get("length_s"))
	least, ok2 := pyInt(policy.get("min_length_s"))
	if ok1 && ok2 && length < least {
		issues.add("window.period_policy.length_s must be at least min_length_s")
	}
	if policy.get("suppression") != "complementary" {
		issues.add("window.period_policy.suppression must be 'complementary'")
	}
	if epoch, ok := policy.get("epoch").(string); !ok || !epochForm.MatchString(epoch) {
		issues.add("window.period_policy.epoch must be an RFC 3339 UTC time like 2026-01-05T00:00:00Z")
	}
}

func validateReport(source *pyMap, host Host, issues *issueList) {
	report, ok := source.get("report").(*pyMap)
	if !ok {
		issues.add("report must be a mapping")
		return
	}
	if source.get("evaluator") == nil {
		validateTemplate(source, report, issues)
		return
	}
	cards, err := host.cards()
	if err != nil {
		issues.add("%s", err)
		return
	}
	if card, ok := report.get("card").(string); !exactKeys(report, "card") || !ok || !slices.Contains(cards, card) {
		slices.Sort(cards)
		issues.add("report must be exactly {card: <one of %s>} in a deterministic pack: it has no report template", pyRepr(cards))
	}
}

// reportCards asks capsulectl ($CAPSULECTL, else PATH) for the cards a report
// may name, as pack_compile.py does, so there is one list.
func reportCards() ([]string, error) {
	binary := capsulectlBinary()
	run := runCapsulectl(binary, "book", "report", "cards")
	if run.timedOut || run.startErr != nil {
		var why string
		if run.timedOut {
			why = context.DeadlineExceeded.Error()
		} else {
			why = pyOSError(run.startErr, binary)
		}
		return nil, fmt.Errorf("cannot run %s to list the report cards (%s): put a capsulectl with the book plugin on PATH or set CAPSULECTL", binary, why)
	}
	if run.code == 0 {
		if cards, ok := cardList(run.stdout); ok {
			return cards, nil
		}
	}
	return nil, fmt.Errorf("%s book report cards listed no report cards: %s", binary, run.detail())
}

// cardList is the "cards" of capsulectl's answer: exactly that key, a
// non-empty list of strings.
func cardList(out string) ([]string, bool) {
	var answer map[string]any
	if json.Unmarshal([]byte(out), &answer) != nil {
		return nil, false
	}
	list, _ := answer["cards"].([]any)
	cards := make([]string, len(list))
	for i, v := range list {
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		cards[i] = s
	}
	return cards, len(cards) > 0
}

// isISODate is _is_iso_date: a real calendar date written as a string.
func isISODate(v any) bool {
	s, ok := v.(string)
	if !ok || !isoDate.MatchString(s) {
		return false
	}
	_, err := time.Parse(time.DateOnly, s)
	return err == nil && !strings.HasPrefix(s, "0000")
}
