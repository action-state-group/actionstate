package pack

// The eu-ai-act-obligations-report/v2 template of pack_compile.py: the fields
// it adds to a source (_validate_eu_ai_act_fields) and its page words
// (_eu_ai_act_wording).

import (
	"fmt"
	"slices"
	"strings"
)

var (
	findingKeys     = []string{"id", "observed", "owner_due"}
	bindsValues     = []string{"yes", "only_if_provider", "only_if_condition", "only_if_high_risk", "not_an_ai_act_duty"}
	decidableValues = []string{"yes", "partly", "no"}
	classifications = []string{"not_high_risk", "high_risk"}
	preconditions   = []string{"intended_purpose", "classification", "basis", "changes_if", "declared_by", "declared_at"}
)

// extraKeys is m's keys that are not in known, sorted.
// euAIActHeading is the heading the obligations layout's default words give
// (report/viewer contract-report-eu-ai-act.en.json).
const euAIActHeading = "EU AI Act obligations report"

func extraKeys(m *pyMap, known []string) []string {
	var extra []string
	for _, k := range m.keys {
		if !slices.Contains(known, k) {
			extra = append(extra, k)
		}
	}
	slices.Sort(extra)
	return extra
}

func validatePrecondition(source *pyMap, issues *issueList) {
	v := source.get("precondition")
	if v == nil {
		return
	}
	pre, ok := v.(*pyMap)
	if !ok {
		issues.add("precondition must be a mapping")
		return
	}
	for _, key := range preconditions {
		if _, ok := str(pre.get(key)); !ok {
			issues.add("precondition.%s must be a non-empty string", key)
		}
	}
	for _, extra := range extraKeys(pre, preconditions) {
		issues.add("precondition.%s is not a precondition member", extra)
	}
	if !oneOfValue(pre.get("classification"), classifications) {
		issues.add("precondition.classification must be one of %s", pyRepr(classifications))
	}
	if at, ok := pre.get("declared_at").(string); ok && !isISODate(at) {
		issues.add("precondition.declared_at must be a date, YYYY-MM-DD")
	}
}

func validateRetired(source *pyMap, issues *issueList) {
	v := source.get("retired")
	if v == nil {
		return
	}
	retired, ok := v.([]any)
	if !ok {
		issues.add("retired must be a list")
		return
	}
	live := map[string]bool{}
	checks, _ := source.get("checks").([]any)
	for _, c := range checks {
		check, ok := c.(*pyMap)
		if !ok {
			continue
		}
		criteria, _ := check.get("criteria").([]any)
		for _, k := range criteria {
			if crit, ok := k.(*pyMap); ok {
				live[pyStr(check.get("id"))+"."+pyStr(crit.get("id"))] = true
			}
		}
	}
	for i, v := range retired {
		where := fmt.Sprintf("retired[%d]", i)
		row, _ := v.(*pyMap)
		if !exactKeys(row, "id", "was_row", "article", "reason") {
			issues.add("%s must be a mapping with exactly id, was_row, article and reason", where)
			continue
		}
		for _, key := range []string{"id", "article", "reason"} {
			if _, ok := str(row.get(key)); !ok {
				issues.add("%s.%s must be a non-empty string", where, key)
			}
		}
		if _, ok := row.get("was_row").(int64); !ok {
			issues.add("%s.was_row must be an integer", where)
		}
		if id, ok := row.get("id").(string); ok && live[id] {
			issues.add("%s.id %s is retired and still a row of the pack", where, pyRepr(id))
		}
	}
}

// validateRowColumns is _validate_row_columns: what a row says about whom it
// binds and whether a transcript can decide it.
func validateRowColumns(source, crit *pyMap, at string, noCitation bool, issues *issueList) {
	for _, column := range []struct {
		key     string
		allowed []string
	}{{"binds", bindsValues}, {"decidable", decidableValues}} {
		col, _ := crit.get(column.key).(*pyMap)
		if !exactKeys(col, "value", "reason") {
			issues.add("%s.%s must be a mapping with exactly value and reason", at, column.key)
			continue
		}
		if !oneOfValue(col.get("value"), column.allowed) {
			issues.add("%s.%s.value must be one of %s, got %s", at, column.key, pyRepr(column.allowed), pyRepr(col.get("value")))
		}
		if _, ok := str(col.get("reason")); !ok {
			issues.add("%s.%s.reason must be a non-empty string", at, column.key)
		}
	}
	var binds any
	if col, ok := crit.get("binds").(*pyMap); ok {
		binds = col.get("value")
	}
	if noCitation != (binds == "not_an_ai_act_duty") {
		issues.add("%s: binds.value not_an_ai_act_duty belongs to a check with no_citation, and only to one", at)
	}
	if !crit.has("applies_if") {
		if binds == "only_if_high_risk" {
			issues.add("%s: binds.value only_if_high_risk needs applies_if: high_risk", at)
		}
		return
	}
	if crit.get("applies_if") != "high_risk" {
		issues.add("%s.applies_if must be 'high_risk', got %s", at, pyRepr(crit.get("applies_if")))
	}
	if binds != "only_if_high_risk" {
		issues.add("%s: applies_if high_risk needs binds.value only_if_high_risk", at)
	}
	if pre, ok := source.get("precondition").(*pyMap); !ok || !oneOfValue(pre.get("classification"), classifications) {
		issues.add("%s.applies_if needs the pack's precondition with classification in %s", at, pyRepr(classifications))
	}
}

func validateEUFields(source *pyMap, issues *issueList) {
	validatePrecondition(source, issues)
	validateRetired(source, issues)
	checks, _ := source.get("checks").([]any)
	for i, c := range checks {
		check, ok := c.(*pyMap)
		if !ok {
			continue
		}
		where := fmt.Sprintf("checks[%d]", i)
		hasArticle, noCitation := check.has("article"), check.has("no_citation")
		if hasArticle == noCitation {
			issues.add("%s needs exactly one of article and no_citation", where)
		}
		cites := "no_citation"
		if hasArticle {
			cites = "article"
		}
		for _, key := range []string{"title", "plain", "method", cites} {
			if _, ok := str(check.get(key)); !ok {
				issues.add("%s.%s must be a non-empty string (eu-ai-act-obligations-report/v2 requires it)", where, key)
			}
		}
		applicability, ok := check.get("applicability").(*pyMap)
		if !ok || !oneOfValue(applicability.get("status"), []string{"in_force", "future"}) {
			issues.add("%s.applicability must be a mapping with status in_force|future", where)
		} else if _, ok := str(applicability.get("note")); !ok {
			issues.add("%s.applicability.note must be a non-empty string", where)
		}
		if _, ok := check.get("judged_terms").([]any); !ok && check.has("judged_terms") {
			issues.add("%s.judged_terms must be a list", where)
		}
		criteria, _ := check.get("criteria").([]any)
		for j, k := range criteria {
			crit, ok := k.(*pyMap)
			if !ok {
				continue
			}
			at := fmt.Sprintf("%s.criteria[%d]", where, j)
			validateRowColumns(source, crit, at, noCitation, issues)
			validateFinding(crit.get("finding"), at, issues)
		}
	}
}

func validateFinding(v any, at string, issues *issueList) {
	if v == nil {
		return
	}
	finding, ok := v.(*pyMap)
	if !ok {
		issues.add("%s.finding must be a mapping", at)
		return
	}
	for _, key := range findingKeys {
		if _, ok := str(finding.get(key)); !ok {
			issues.add("%s.finding.%s must be a non-empty string", at, key)
		}
	}
	for _, key := range extraKeys(finding, findingKeys) {
		issues.add("%s.finding.%s is not a finding member (allowed: %s)", at, key, strings.Join(findingKeys, ", "))
	}
}

// pyStr is Python's str() of a source value.
func pyStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case pyDate:
		return string(x)
	}
	return pyRepr(v)
}

// sentence is _sentence: text as compared for repetition, spacing and a final
// full stop aside.
func sentence(v any) string {
	return strings.TrimRight(strings.Join(strings.FieldsFunc(pyStr(v), pySpace), " "), ".")
}

// euWording is _eu_ai_act_wording.
func euWording(source *pyMap) *pyMap {
	regulation := any("Regulation (EU) 2024/1689")
	if source.has("regulation") {
		regulation = source.get("regulation")
	}
	entries := newMap("layout.grouping", "groups", "report.regulation", regulation)
	if v := source.get("rubric_version"); truthy(v) {
		entries.set("report.rubric_version", pyStr(v))
	}
	// The page's heading and title are the pack's own name. The layout's default
	// words are the EU AI Act pack's, so only a pack with another name writes them.
	name := text(source, "pack_id")
	if title, ok := packTitles[name]; ok {
		name = title
	}
	if heading := name + " report"; heading != euAIActHeading {
		entries.set("groups.kicker", heading)
		entries.set("page.title", heading)
	}
	protocol, _ := source.get("quality_protocol").(*pyMap)
	for _, m := range []struct{ member, key string }{
		{"protocol", "report.quality_protocol"}, {"cadence", "report.quality_cadence"}, {"note", "report.quality_note"},
	} {
		if v := protocol.get(m.member); truthy(v) {
			entries.set(m.key, pyStr(v))
		}
	}
	for _, c := range source.get("checks").([]any) {
		check := c.(*pyMap)
		group := "group." + text(check, "id")
		entries.set(group+".title", check.get("title"))
		entries.set(group+".citation", or(check.get("article"), check.get("no_citation")))
		entries.set(group+".summary", check.get("plain"))
		entries.set(group+".method", check.get("method"))
		entries.set(group+".applicability", check.get("applicability").(*pyMap).get("note"))
		terms, _ := check.get("judged_terms").([]any)
		for i, term := range terms {
			entries.set(fmt.Sprintf("%s.judged_term.%d", group, i+1), term)
		}
		for _, k := range check.get("criteria").([]any) {
			crit := k.(*pyMap)
			row := "row." + text(check, "id") + "." + text(crit, "id")
			label := or(crit.get("card_label"), crit.get("label"))
			entries.set(row+".label", label)
			if detail := or(crit.get("card_detail"), crit.get("text")); sentence(detail) != sentence(label) {
				entries.set(row+".detail", detail)
			}
			if v := crit.get("not_evaluable_note"); truthy(v) {
				entries.set(row+".not_evaluable", v)
			}
			if v := crit.get("rule_id"); truthy(v) {
				entries.set(row+".rule_id", v)
			}
			if finding, ok := crit.get("finding").(*pyMap); ok {
				entries.set(row+".finding_id", finding.get("id"))
				entries.set(row+".finding", finding.get("observed"))
				entries.set(row+".finding_owner", finding.get("owner_due"))
			}
		}
	}
	return entries
}
