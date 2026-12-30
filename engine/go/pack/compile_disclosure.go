package pack

// compiler/disclosure_pack.py (actionstate#4148): a `scope.kind: disclosure`
// source says what a holder answers, to whom and how often, and compiles to one
// file, compiled.json: the policy member of the disclosure pack profile
// (docs/disclosure-pack-profile-v0.md). Refusal texts and bytes are the Python
// compiler's.

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	disclosureTiers   = []string{"stranger", "identified", "counterparty"}
	disclosurePrivate = []string{"payload_content", "amounts", "counterparty_identities", "free_text", "reasoning",
		"other_customers", "exact_timestamps"}
	// The most each tier may be answered (profile section 3): each tier holds
	// the ones below it.
	strangerCeiling   = []string{"checkpoints", "checkpoint_range", "history_card/1", "history_card/2"}
	identifiedCeiling = slices.Concat(strangerCeiling, []string{"standard_history/5", "standard_history/6"})
	disclosureCeiling = map[string][]string{
		"stranger":     strangerCeiling,
		"identified":   identifiedCeiling,
		"counterparty": slices.Concat(identifiedCeiling, []string{"record", "exchange", "correlation", "deal_half", "adjudication"}),
	}
	disclosureKeys = []string{"scope", "pack_id", "pack_version", "title", "statement", "tiers", "max_request_bytes", "private_extra"}

	disclosureID       = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	disclosureVersion  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	disclosureClass    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	disclosureDuration = regexp.MustCompile(`^P(?:[0-9]+D)?(?:T(?:[0-9]+H)?(?:[0-9]+M)?(?:[0-9]+S)?)?$`)
)

// wholeAboveZero says m[k] is an integer above 0 that JSON carries exactly.
func wholeAboveZero(m *pyMap, k string) bool {
	i, ok := m.get(k).(int64)
	return ok && i > 0 && i <= 1<<53-1
}

// stringList is m[k] when it is a list of strings.
func stringList(m *pyMap, k string) ([]string, bool) {
	list, ok := m.get(k).([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(list))
	for i, e := range list {
		if out[i], ok = e.(string); !ok {
			return nil, false
		}
	}
	return out, true
}

func repeats(list []string) bool {
	sorted := slices.Sorted(slices.Values(list))
	return len(slices.Compact(sorted)) != len(list)
}

func validateDisclosure(source *pyMap) issueList {
	var issues issueList
	for _, k := range unknownKeys(source, disclosureKeys) {
		issues.add("%s is not a disclosure pack member", k)
	}
	for _, key := range []string{"pack_id", "pack_version", "title", "statement"} {
		if _, ok := str(source.get(key)); !ok {
			issues.add("%s must be a non-empty string", key)
		}
	}
	if id, ok := str(source.get("pack_id")); ok && !disclosureID.MatchString(id) {
		issues.add("pack_id must be lowercase letters, digits, - and _")
	}
	if v, ok := str(source.get("pack_version")); ok && !disclosureVersion.MatchString(v) {
		issues.add("pack_version must look like 0.1.0")
	}
	if !wholeAboveZero(source, "max_request_bytes") {
		issues.add("max_request_bytes must be a whole number above 0")
	}
	if source.has("private_extra") {
		extra, ok := stringList(source, "private_extra")
		switch {
		case !ok || slices.ContainsFunc(extra, func(e string) bool { return !disclosureClass.MatchString(e) }):
			issues.add("private_extra must be a list of class names: lowercase letters, digits and _")
		case repeats(extra) || slices.ContainsFunc(extra, func(e string) bool { return slices.Contains(disclosurePrivate, e) }):
			issues.add("private_extra names each further class once, and none of the baseline's")
		}
	}
	tiers, _ := source.get("tiers").(*pyMap)
	if !exactKeys(tiers, disclosureTiers...) {
		issues.add("tiers must have exactly %s (under_contract stays empty until contracts name it)", pyRepr(disclosureTiers))
		return issues
	}
	for _, name := range disclosureTiers {
		disclosureTierIssues(name, tiers, &issues)
	}
	return issues
}

func disclosureTierIssues(name string, tiers *pyMap, issues *issueList) {
	where := "tiers." + name
	tier, ok := tiers.get(name).(*pyMap)
	if !ok {
		issues.add("%s must be a mapping", where)
		return
	}
	for _, k := range unknownKeys(tier, []string{"answers", "budget"}) {
		issues.add("%s.%s is not a tier member (only ['answers', 'budget'])", where, k)
	}
	if answers, ok := stringList(tier, "answers"); !ok {
		issues.add("%s.answers must be a list of names", where)
	} else {
		for _, a := range answers {
			if !slices.Contains(disclosureCeiling[name], a) {
				issues.add("%s.answers: %s is above this tier's ceiling", where, pyRepr(a))
			}
		}
		if repeats(answers) {
			issues.add("%s.answers lists a name twice", where)
		}
	}
	budget, _ := tier.get("budget").(*pyMap)
	if !exactKeys(budget, "asks", "per") {
		issues.add("%s.budget must have exactly asks and per", where)
		return
	}
	if asks := budget.get("asks"); asks != nil && !wholeAboveZero(budget, "asks") {
		issues.add("%s.budget.asks must be a whole number above 0, or null for no limit", where)
	}
	// A duration names a part ("P" and "PT" do not) and is not zero.
	per, ok := budget.get("per").(string)
	if !ok || !disclosureDuration.MatchString(per) || strings.HasSuffix(per, "T") || !strings.ContainsAny(per, "123456789") {
		issues.add("%s.budget.per must be a nonzero ISO 8601 duration in days, hours, minutes or seconds", where)
	}
}

// disclosureMember is the policy member of a validated source.
func disclosureMember(source *pyMap) *pyMap {
	// validateDisclosure: tiers, each tier and each budget are mappings.
	sourceTiers := source.get("tiers").(*pyMap)
	tiers := newMap()
	for _, name := range disclosureTiers {
		// validateDisclosure: each of the three tiers is a mapping.
		tier := sourceTiers.get(name).(*pyMap)
		// validateDisclosure: its budget is a mapping of asks and per.
		written := tier.get("budget").(*pyMap)
		budget := newMap()
		for _, k := range written.keys {
			budget.set(k, written.get(k))
		}
		budget.set("placeholder", true)
		// Strangers have no identity: a finite budget is one bucket (profile section 4).
		if name == "stranger" && budget.get("asks") != nil {
			budget.set("shared", true)
		}
		tiers.set(name, newMap("answers", tier.get("answers"), "budget", budget))
	}
	tiers.set("under_contract", newMap("answers", []any{}))
	private := []any{}
	for _, class := range disclosurePrivate {
		private = append(private, class)
	}
	extra, _ := source.get("private_extra").([]any)
	return newMap("profile", "disclosure-pack/0", "baseline", "disclosure-baseline@1", "private", append(private, extra...),
		"tiers", tiers, "judged", []any{}, "max_request_bytes", source.get("max_request_bytes"))
}

// writeDisclosure writes compiled.json and returns the summary, whose
// definition_digest is the profile's policy digest: SHA-256 of the member's JCS.
func (c Compiled) writeDisclosure(dir, rel string) (CompileSummary, error) {
	s := c.source
	member := disclosureMember(s)
	var canonical strings.Builder
	if err := writeDealJCS(&canonical, member); err != nil {
		return CompileSummary{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CompileSummary{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "compiled.json"), indentedJSON(member), 0o644); err != nil {
		return CompileSummary{}, err
	}
	sum := sha256.Sum256([]byte(canonical.String()))
	return CompileSummary{newMap("valid", true, "pack_id", s.get("pack_id"), "pack_version", s.get("pack_version"), "scope", "disclosure",
		"out", rel, "files", []string{rel + "/compiled.json"}, "definition_digest", hex.EncodeToString(sum[:]))}, nil
}
