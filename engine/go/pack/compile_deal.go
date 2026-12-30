package pack

// A `scope.kind: deal` pack source: compiler/deal_pack.py's validate_deal with
// its refusal texts, and the four files a deal pack compiles to, byte for byte
// what the Python compiler wrote (actionstate#3139).

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

var (
	dealTopKeys    = []string{"scope", "pack_id", "pack_version", "title", "statement", "evaluator", "rows", "judge", "sample_policy"}
	dealRowKeys    = []string{"ask", "check", "id", "proves", "statement", "tier"} // sorted
	dealTiers      = []string{"recomputed", "judged"}
	dealFields     = []string{"offered_price", "accepted_price", "paid_at", "delivered_at"}
	dealEvaluators = []string{disputeEvaluator, "transaction"}

	// A dispute readiness pack (actionstate#3420) has its own members, and
	// every row is recomputed. These are compiler/evaluators/dispute_readiness.py.
	disputeTopKeys      = []string{"scope", "pack_id", "pack_version", "title", "statement", "evaluator", "rows", "rulebook_edition"}
	disputeOptionalFact = "return_details"
	disputeRowKeys      = []string{"answer", "check", "get", "id", "limits", "proves", "reason", "rule", "rule_text", "side", "statement", "tier"} // sorted
	disputeReasons      = []string{"10.4", "13.1", "13.3", "13.6", "13.7"}
	disputeSides        = []string{"cardholder", "merchant"}
	disputeFacts        = []string{
		"attempt_to_resolve", "authenticated_or_earlier_purchases", "cancellation_date", "claim_answered", "credit_due",
		"credit_issued", "date_received", "delivery_proof", "expected_date_or_address", "item_description",
		"item_not_received", "limited_policy_shown", "matched_description", "participation_denied",
		"policy_not_followed", "problem_described", "purchase_description", "return_details", "return_made",
	}
	disputeLimits = []string{"max_age_days", "min_age_days", "min_matching_identifiers", "min_prior_purchases"}

	dealID      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	dealVersion = regexp.MustCompile(`^\p{Nd}+\.\p{Nd}+\.\p{Nd}+$`)
	dealCheck   = regexp.MustCompile(`^([a-z_]+)(?:\((\p{Nd}+)\))?$`)
)

// transactionChecks is compiler/evaluators/transaction.py's CHECKS and READS:
// whether a check takes a number of days, and the sale fields it reads.
var transactionChecks = map[string]struct {
	takesArg bool
	reads    []string
}{
	"delivered_within_days": {true, []string{"paid_at", "delivered_at"}},
	"paid_before_delivered": {false, []string{"paid_at", "delivered_at"}},
	"price_as_offered":      {false, []string{"offered_price", "accepted_price"}},
}

var transactionCheckNames = []string{"delivered_within_days", "paid_before_delivered", "price_as_offered"}

const disputeEvaluator = "dispute_readiness"

// lineBreaks is compiler/deal_pack.py's LINE_BREAKS.
const lineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

func isDispute(source *pyMap) bool { return source.get("evaluator") == disputeEvaluator }

// disputeRowIssues is _dispute_row_issues, after the checks every row has.
func disputeRowIssues(where string, row *pyMap) issueList {
	var issues issueList
	if row.get("tier") != "recomputed" {
		issues.add("%s.tier must be recomputed: no model decides what a record holds", where)
	}
	for _, m := range []struct {
		key   string
		known []string
	}{{"reason", disputeReasons}, {"side", disputeSides}, {"check", disputeFacts}} {
		if v, ok := str(row.get(m.key)); !ok || !slices.Contains(m.known, v) {
			issues.add("%s.%s must be one of %s", where, m.key, pyRepr(m.known))
		}
	}
	for _, key := range []string{"rule", "rule_text", "get"} {
		if !nonempty(row.get(key)) {
			issues.add("%s.%s must be a non-empty string", where, key)
		}
	}
	if s, ok := str(row.get("rule_text")); ok && strings.ContainsAny(strip(s), lineBreaks) {
		issues.add("%s.rule_text must be one line, our own summary of the rule", where)
	}
	if check, ok := str(row.get("check")); ok {
		if proves, _ := row.get("proves").([]any); len(proves) != 1 || proves[0] != check {
			issues.add("%s.proves must be the one fact its check names", where)
		}
	}
	if row.has("answer") && !nonempty(row.get("answer")) {
		issues.add("%s.answer must be a non-empty string", where)
	}
	if !row.has("limits") {
		return issues
	}
	limits, _ := row.get("limits").(*pyMap)
	if limits == nil || len(limits.keys) == 0 || len(unknownKeys(limits, disputeLimits)) > 0 {
		issues.add("%s.limits must be a mapping of %s", where, pyRepr(disputeLimits))
		return issues
	}
	for _, key := range disputeLimits {
		if !limits.has(key) {
			continue
		}
		statement, _ := str(row.get("statement"))
		switch n, ok := limits.get(key).(int64); {
		case !ok || n < 1 || n > 100000:
			issues.add("%s.limits.%s must be a whole number from 1 to 100000", where, key)
		case !saysNumber(statement, strconv.FormatInt(n, 10)):
			issues.add("%s.statement must say %d, its limit %s", where, n, key)
		}
	}
	return issues
}

// parseCheck is transaction.parse_check. arg is the number in ASCII digits
// without leading zeros, or "" when there is none.
func parseCheck(v any) (name, arg string, ok bool) {
	s, _ := v.(string)
	m := dealCheck.FindStringSubmatch(s)
	if m == nil {
		return "", "", false
	}
	if m[2] != "" {
		var digits strings.Builder
		for _, r := range m[2] {
			digits.WriteByte(byte('0' + digitValue(r)))
		}
		if arg = strings.TrimLeft(digits.String(), "0"); arg == "" {
			arg = "0"
		}
	}
	return m[1], arg, true
}

// digitValue is the value of a Unicode decimal digit: its place in its run of
// digits, each run being tens that start at a zero.
func digitValue(r rune) int {
	n := 0
	for unicode.IsDigit(r - rune(n) - 1) {
		n++
	}
	return n % 10
}

// saysNumber is re.search(rf"(?<!\d){arg}(?!\d)", statement).
func saysNumber(statement, arg string) bool {
	for i := 0; ; i++ {
		j := strings.Index(statement[i:], arg)
		if j < 0 {
			return false
		}
		i += j
		before, _ := utf8.DecodeLastRuneInString(statement[:i])
		after, _ := utf8.DecodeRuneInString(statement[i+len(arg):])
		if !unicode.IsDigit(before) && !unicode.IsDigit(after) {
			return true
		}
	}
}

func nonempty(v any) bool { _, ok := str(v); return ok }

func unknownKeys(m *pyMap, known []string) []string {
	var out []string
	for _, k := range m.keys {
		if !slices.Contains(known, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// dealRowIssues is one row of validate_deal; seen holds the ids already used.
func dealRowIssues(i int, v any, seen map[string]bool, dispute bool) issueList {
	rowKeys := dealRowKeys
	if dispute {
		rowKeys = disputeRowKeys
	}
	var issues issueList
	where := fmt.Sprintf("rows[%d]", i)
	row, ok := v.(*pyMap)
	if !ok {
		issues.add("%s must be a mapping", where)
		return issues
	}
	if nonempty(row.get("id")) {
		where += " (" + pyRepr(row.get("id")) + ")"
	}
	for _, k := range unknownKeys(row, rowKeys) {
		issues.add("%s.%s is not a row member (only %s)", where, k, pyRepr(rowKeys))
	}
	id, ok := str(row.get("id"))
	switch {
	case !ok || !dealID.MatchString(id):
		issues.add("%s.id must be lowercase letters, digits and _", where)
	case dispute && strings.HasSuffix(id, "_one_answer"):
		// The contract's own required rows take these ids.
		issues.add("%s.id must not end in _one_answer", where)
	case seen[id]:
		issues.add("%s.id is used twice", where)
	default:
		seen[id] = true
	}
	if !nonempty(row.get("statement")) {
		issues.add("%s.statement must be the term in words", where)
	}
	if dispute {
		return append(issues, disputeRowIssues(where, row)...)
	}
	if !oneOfValue(row.get("tier"), dealTiers) {
		issues.add("%s.tier must be one of %s", where, pyRepr(dealTiers))
	}
	if row.get("tier") == "judged" {
		return append(issues, judgedRowIssues(where, row)...)
	}
	if row.get("ask") != nil {
		issues.add("%s.ask is for a judged row; a recomputed row is decided from the records", where)
	}
	hasCheck := nonempty(row.get("check"))
	name, arg, parsed := parseCheck(row.get("check"))
	check, known := transactionChecks[name]
	if !hasCheck {
		issues.add("%s has no check: every row needs one of %s", where, pyRepr(transactionCheckNames))
	} else {
		named := fmt.Sprintf("row %s: ", pyRepr(row.get("id")))
		switch {
		case !parsed || !known:
			issues.add("%scheck %s must be one of %s", named, pyRepr(row.get("check")), pyRepr(transactionCheckNames))
		case check.takesArg && (arg == "" || arg == "0"):
			issues.add("%s%s needs a whole number of days, as %s(2)", named, name, name)
		case !check.takesArg && arg != "":
			issues.add("%s%s takes no argument", named, name)
		}
	}
	proves, ok := row.get("proves").([]any)
	if !ok || len(proves) == 0 || slices.ContainsFunc(proves, func(p any) bool { return !oneOfValue(p, dealFields) }) {
		issues.add("%s.proves must list fields from %s", where, pyRepr(dealFields))
	} else if hasCheck && parsed {
		// str(statement): a date prints as its ISO form, not as its repr.
		var statement string
		switch x := row.get("statement").(type) {
		case string:
			statement = x
		case pyDate:
			statement = string(x)
		default:
			statement = pyRepr(x)
		}
		if arg != "" && !saysNumber(statement, arg) {
			issues.add("%s.statement must say %s, the number in its check %s", where, arg, pyRepr(row.get("check")))
		}
		if known && !slices.Equal(sortedStrings(proves), sortedCopy(check.reads)) {
			issues.add("%s.proves must be %s, the fields %s reads", where, pyRepr(check.reads), name)
		}
	}
	return issues
}

func sortedCopy(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func sortedStrings(values []any) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i], _ = v.(string)
	}
	slices.Sort(out)
	return out
}

func judgedRowIssues(where string, row *pyMap) issueList {
	var issues issueList
	if row.has("check") {
		issues.add("%s.check is for a recomputed row; a judged row is decided by the pack's judge", where)
	}
	proves, ok := row.get("proves").([]any)
	if !ok || len(proves) == 0 || slices.ContainsFunc(proves, func(p any) bool {
		s, ok := p.(string)
		return !ok || !dealID.MatchString(s)
	}) {
		issues.add("%s.proves must list the sale fields the judge reads (lowercase letters, digits and _)", where)
	}
	if ask := row.get("ask"); ask != nil {
		m, _ := ask.(*pyMap)
		if !exactKeys(m, "derivation") || !nonempty(m.get("derivation")) {
			issues.add("%s.ask must be exactly {derivation: <name>}", where)
		}
	}
	return issues
}

func judgeIssues(source *pyMap, anyJudged bool) issueList {
	var issues issueList
	if !anyJudged {
		for _, k := range []string{"judge", "sample_policy"} {
			if source.has(k) {
				issues.add("%s is for a pack with a judged row", k)
			}
		}
		return issues
	}
	judge, _ := source.get("judge").(*pyMap)
	if judge == nil || !nonempty(judge.get("model_id")) || len(unknownKeys(judge, []string{"model_id", "min_confidence"})) > 0 {
		issues.add("judge must be {model_id, min_confidence?} when a row is judged")
	} else if judge.has("min_confidence") {
		var c float64
		switch x := judge.get("min_confidence").(type) {
		case int64:
			c = float64(x)
		case float64:
			c = x
		}
		if !(c > 0 && c <= 1) {
			issues.add("judge.min_confidence must be a number above 0 and at most 1")
		}
	}
	if v := source.get("sample_policy"); v != nil {
		policy, _ := v.(*pyMap)
		if !exactKeys(policy, "sales", "seed") || !nonempty(policy.get("seed")) || !positiveInt(policy.get("sales")) {
			issues.add("sample_policy must be {sales: a whole number of at least 1, seed: text}")
		}
	}
	return issues
}

// validateDeal is validate_deal.
func validateDeal(source *pyMap) issueList {
	var issues issueList
	dispute := isDispute(source)
	topKeys := dealTopKeys
	if dispute {
		topKeys = disputeTopKeys
	}
	for _, k := range unknownKeys(source, topKeys) {
		issues.add("%s is not a deal pack member", k)
	}
	for _, key := range []string{"pack_id", "pack_version", "title", "statement", "evaluator"} {
		if !nonempty(source.get(key)) {
			issues.add("%s must be a non-empty string", key)
		}
	}
	if dispute && !nonempty(source.get("rulebook_edition")) {
		issues.add("rulebook_edition must be a non-empty string")
	}
	if id, ok := str(source.get("pack_id")); ok && !dealID.MatchString(strings.ReplaceAll(id, "-", "_")) {
		issues.add("pack_id must be lowercase letters, digits, - and _")
	}
	if v, ok := str(source.get("pack_version")); ok && !dealVersion.MatchString(v) {
		issues.add("pack_version must look like 0.1.0")
	}
	if e, ok := str(source.get("evaluator")); ok && !slices.Contains(dealEvaluators, e) {
		issues.add("evaluator must be one of %s, got %s", pyRepr(dealEvaluators), pyRepr(e))
	}
	rows, ok := source.get("rows").([]any)
	if !ok || len(rows) == 0 {
		issues.add("rows must be a non-empty list")
		return issues
	}
	seen := map[string]bool{}
	anyJudged := false
	for i, row := range rows {
		issues = append(issues, dealRowIssues(i, row, seen, dispute)...)
		m, _ := row.(*pyMap)
		anyJudged = anyJudged || m.get("tier") == "judged"
	}
	if dispute {
		return issues
	}
	issues = append(issues, judgeIssues(source, anyJudged)...)
	if len(issues) == 0 {
		// A row statement is a wording string of the history frame, which is
		// never one the counting table carries (HF 5.3).
		carried := carriedWords(countingTable(source, ""))
		for i, r := range rows {
			if s := r.(*pyMap).get("statement").(string); carried[s] {
				issues.add("rows[%d].statement is %s, a word the history frame's counting table carries; say it in other words", i, pyRepr(s))
			}
		}
	}
	return issues
}

// carriedWords is every key and string of the counting table, its header aside.
func carriedWords(table *pyMap) map[string]bool {
	words := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			words[x] = true
		case []any:
			for _, e := range x {
				walk(e)
			}
		case *pyMap:
			for _, k := range x.keys {
				words[k] = true
				walk(x.get(k))
			}
		}
	}
	for _, k := range table.keys {
		if k != "document" && k != "frame" && k != "instance" {
			words[k] = true
			walk(table.get(k))
		}
	}
	return words
}

// rowDigest is row_digest: SHA-256 over the JCS bytes of the row's members.
func rowDigest(row *pyMap) (string, error) {
	members := newMap()
	// A row that validates holds only its own evaluator's members.
	keys := slices.Concat(dealRowKeys, disputeRowKeys)
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		if row.has(k) {
			members.set(k, row.get(k))
		}
	}
	return jcsDigest(members)
}

func definitionDigest(source *pyMap) (string, error) {
	body := newMap("pack_id", source.get("pack_id"), "pack_version", source.get("pack_version"), "rows", source.get("rows"))
	for _, k := range []string{"judge", "sample_policy", "rulebook_edition"} {
		if truthy(source.get(k)) {
			body.set(k, source.get(k))
		}
	}
	return jcsDigest(body)
}

func jcsDigest(v any) (string, error) {
	var b strings.Builder
	if err := writeDealJCS(&b, v); err != nil {
		return "", err
	}
	return digestHex([]byte(b.String())), nil
}

// Refusal is a source that validates and cannot be compiled: `compile` reports
// it as an issue, in the Python compiler's words.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// writeDealJCS is RFC 8785 over a source's values. canon holds no floats, and
// judge.min_confidence may be one, so it is written here.
func writeDealJCS(b *strings.Builder, v any) error {
	const safe = 1<<53 - 1
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case int64:
		if x > safe || x < -safe {
			return Refusal(fmt.Sprintf("%d exceeds safe integer domain for JSON floats", x))
		}
		b.WriteString(strconv.FormatInt(x, 10))
	case float64:
		b.WriteString(esNumber(x))
	case string:
		s, err := canon.JCS(canon.Str(x))
		if err != nil {
			return err
		}
		b.WriteString(s)
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeDealJCS(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case *pyMap:
		keys := slices.Clone(x.keys)
		slices.SortFunc(keys, utf16Less)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeDealJCS(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := writeDealJCS(b, x.get(k)); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("%s cannot be written in a digest: quote it", pyRepr(v))
	}
	return nil
}

// esNumber is ECMAScript's Number to string, which RFC 8785 prescribes.
func esNumber(f float64) string {
	if a := math.Abs(f); a == 0 {
		return "0"
	} else if a < 1e-6 || a >= 1e21 {
		s := strconv.FormatFloat(f, 'e', -1, 64)
		return strings.Replace(strings.Replace(s, "e-0", "e-", 1), "e+0", "e+", 1)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// dealRequirements is from_deal: one Evidence Contract requirement per row.
func dealRequirements(source *pyMap) []any {
	var out []any
	for _, v := range source.get("rows").([]any) {
		r := v.(*pyMap)
		var reads []string
		for _, p := range r.get("proves").([]any) {
			reads = append(reads, p.(string))
		}
		list := strings.Join(reads, ", ")
		var rule, forward, backward string
		tier := "must_have"
		if isDispute(source) {
			rule = fmt.Sprintf("Recomputed with no model from the deal's own records: %s, for reason %s, %s side (rule %s, edition %s).",
				text(r, "check"), text(r, "reason"), text(r, "side"), text(r, "rule"), text(source, "rulebook_edition"))
			forward, backward = "DETERMINISTIC", "DETERMINISTIC"
			// How a return was sent never blocks, and no one row of an
			// alternative answer is required on its own.
			if text(r, "check") == disputeOptionalFact {
				tier = "informational"
			}
			if r.has("answer") {
				tier = "informational"
				rule += fmt.Sprintf(" Part of the answer '%s': one whole answer of this reason and side is enough.", text(r, "answer"))
			}
		} else if r.get("tier") == "judged" {
			model := text(source.get("judge").(*pyMap), "model_id")
			rule = fmt.Sprintf("Judged by %s from the sale's own records (%s).", model, list)
			forward, backward = "UNAVAILABLE-MODEL-REQUIRED", "MODEL-ASSISTED"
		} else {
			name, arg, _ := parseCheck(r.get("check"))
			rule = fmt.Sprintf("Recomputed with no model from the sale's own records (%s) by %s", list, name)
			if arg != "" {
				rule += " with " + arg + " day(s)"
			}
			rule += "."
			forward, backward = "DETERMINISTIC", "DETERMINISTIC"
		}
		out = append(out, newMap("id", r.get("id"), "profile", "outcome", "statement", r.get("statement"), "tier", tier,
			"evidence_rule", rule, "forward_verdict", forward, "backward_verdict", backward))
	}
	if isDispute(source) {
		out = append(out, oneAnswerRequirements(source)...)
	}
	return out
}

// oneAnswerRequirements is one_answer_requirements: one required row per
// reason and side that has alternative answers. Its own rows are
// informational, so without it the side would count nothing
// (actionstate#3465). deal/go/readiness decides it (Answer.OneAnswer).
func oneAnswerRequirements(source *pyMap) []any {
	var sides [][2]string
	answers := map[[2]string][]string{}
	// The source passed the deal pack's checks, which refuse rows that are not a list.
	for _, v := range source.get("rows").([]any) {
		// and every row that is not a mapping.
		r := v.(*pyMap)
		if !r.has("answer") || text(r, "check") == disputeOptionalFact {
			continue
		}
		side := [2]string{text(r, "reason"), text(r, "side")}
		if _, seen := answers[side]; !seen {
			sides = append(sides, side)
		}
		if name := text(r, "answer"); !slices.Contains(answers[side], name) {
			answers[side] = append(answers[side], name)
		}
	}
	var out []any
	for _, side := range sides {
		reason, party := side[0], side[1]
		rule := fmt.Sprintf("Recomputed with no model from the deal's own records, for reason %s, %s side: every row of one answer is met (edition %s). A side that cannot be checked yet is never met.",
			reason, party, text(source, "rulebook_edition"))
		out = append(out, newMap("id", "r"+strings.ReplaceAll(reason, ".", "_")+"_"+party+"_one_answer", "profile", "outcome",
			"statement", "One whole answer is held: "+strings.Join(answers[side], ", or "), "tier", "must_have",
			"evidence_rule", rule, "forward_verdict", "DETERMINISTIC", "backward_verdict", "DETERMINISTIC"))
	}
	return out
}

// countingTable is _counting_table: one cell per row.
func countingTable(source *pyMap, instance string) *pyMap {
	var cells []any
	for _, v := range source.get("rows").([]any) {
		cells = append(cells, newMap("row", v.(*pyMap).get("id"), "counts", []any{"met", "missed", "could_not_decide"}))
	}
	return newMap("document", "counting_table", "frame", "history-frame/0", "instance", instance, "may_be_not_checked", []any{}, "cells", cells)
}

// writeDeal writes compile_targets' four files and returns the summary.
func (c Compiled) writeDeal(dir, rel string) (CompileSummary, error) {
	s := c.source
	digest, err := definitionDigest(s)
	if err != nil {
		return CompileSummary{}, err
	}
	var rows []any
	for _, v := range s.get("rows").([]any) {
		row := clone(v.(*pyMap))
		d, err := rowDigest(row)
		if err != nil {
			return CompileSummary{}, err
		}
		row.set("row_digest", d)
		rows = append(rows, row)
	}
	compiled := newMap("contract", text(s, "pack_id")+"/v1", "contract_ref", text(s, "pack_id")+"@"+text(s, "pack_version"),
		"scope", "deal", "title", s.get("title"), "statement", s.get("statement"), "evaluator", s.get("evaluator"),
		"rows", rows, "definition_digest", digest)
	for _, k := range []string{"judge", "sample_policy", "rulebook_edition"} {
		if truthy(s.get(k)) {
			compiled.set(k, s.get(k))
		}
	}
	requirements := dealRequirements(s)
	contract := newMap("id", s.get("pack_id"), "version", s.get("pack_version"), "requirements", requirements)
	contractDigest, err := jcsDigest(contract)
	if err != nil {
		return CompileSummary{}, err
	}
	obligations := newMap("kind", "receipt-obligations/v0", "pack_id", s.get("pack_id"), "pack_version", s.get("pack_version"),
		"definition_digest", digest, "obligations", requirements)

	instance := "deal-terms/" + text(s, "pack_id") + "@" + digest[:12]
	words := newMap("outcome_met", "Came through", "outcome_missed", "Did not come through", "outcome_could_not_decide", "Could not decide")
	for _, v := range s.get("rows").([]any) {
		r := v.(*pyMap)
		words.set("row_"+text(r, "id"), r.get("statement"))
	}
	table := countingTable(s, instance)
	wording := newMap("document", "wording_pack", "frame", "history-frame/0", "instance", instance, "language", "en", "strings", words)
	tableDigest, err := jcsDigest(table)
	if err != nil {
		return CompileSummary{}, err
	}
	wordingDigest, err := jcsDigest(wording)
	if err != nil {
		return CompileSummary{}, err
	}
	frame := newMap("kind", "history-frame-instance/v0", "instance", instance, "pack_id", s.get("pack_id"),
		"pack_version", s.get("pack_version"), "definition_digest", digest, "counting_table", table, "wording_pack", wording,
		"digests", newMap("counting_table", tableDigest, "wording_pack", wordingDigest))

	if hasDate(compiled) {
		return CompileSummary{}, errors.New("an unquoted date cannot be written to compiled.json: quote it")
	}
	files := []struct {
		name string
		data []byte
	}{
		{"compiled.json", indentedJSON(compiled)},
		{"contract.json", indentedUTF8JSON(contract)},
		{"receipt-obligations.json", indentedJSON(obligations)},
		{"history-frame.json", indentedJSON(frame)},
	}
	if isDispute(s) {
		files = files[:3] // no history frame: a readiness pack counts no history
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
	if isDispute(s) {
		// A directory compiled before as a sale pack keeps no stale frame.
		if err := os.Remove(filepath.Join(dir, "history-frame.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return CompileSummary{}, err
		}
	}
	return CompileSummary{newMap("valid", true, "pack_id", s.get("pack_id"), "pack_version", s.get("pack_version"), "scope", "deal",
		"out", rel, "files", names, "definition_digest", digest, "contract_digest", contractDigest)}, nil
}
