// SPDX-License-Identifier: Apache-2.0

// The replay of one recorded rules check, reported as an Evidence Result
// (evidencebook#1379). The record a replay reads, rules_check_input, is
// specified in dealprofile/x-deal-v1/PROFILE.md.

package agentact

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/action-state-group/actionstate/engine/go/guard/external"
	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
)

// RulesInputRecordType is the record type that holds what a rules checker
// read: no statement and one payload, a RulesInput.
const RulesInputRecordType = "rules_check_input"

// RulesInput is a rules_check_input record's payload.
type RulesInput struct {
	DealID string `json:"deal_id"`
	// Nonce is 32 fresh random bytes in lowercase hex, so the record's
	// digest cannot be used to test a guess of what the record holds.
	Nonce string `json:"nonce"`
	// Input is the exact bytes the checker read on its standard input.
	Input []byte `json:"input"`
	// Arguments are the arguments after the executable, as pinned.
	Arguments []string `json:"arguments"`
	// Files are the bytes the checker was given for each file the arguments
	// name.
	Files []RulesInputFile `json:"files"`
}

// RulesInputFile is one file the arguments name.
type RulesInputFile struct {
	// Flag is the flag that names the file: --limits.
	Flag  string `json:"flag"`
	Bytes []byte `json:"bytes"`
}

// LimitsFlag is the one flag of a supported invocation that names a file.
const LimitsFlag = "--limits"

// hex64 is 32 bytes in lowercase hex: a nonce or a SHA-256 digest.
var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Encode is r in the canonical (JCS) form a record holds.
func (r RulesInput) Encode() ([]byte, error) {
	if !hex64.MatchString(r.Nonce) {
		return nil, fmt.Errorf("the %s nonce is not 32 bytes in lowercase hex", RulesInputRecordType)
	}
	if r.Arguments == nil {
		r.Arguments = []string{}
	}
	if r.Files == nil {
		r.Files = []RulesInputFile{}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	decoded, err := evidencerequest.DecodeJSON(raw)
	if err != nil {
		return nil, err
	}
	return evidencerequest.EncodeJCS(decoded)
}

// DecodeRulesInput reads a rules_check_input payload. It refuses any bytes
// that are not the canonical form of exactly a RulesInput's members.
func DecodeRulesInput(payload []byte) (RulesInput, error) {
	var r RulesInput
	d := json.NewDecoder(bytes.NewReader(payload))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return RulesInput{}, fmt.Errorf("the %s payload cannot be read: %w", RulesInputRecordType, err)
	}
	again, err := r.Encode()
	if err != nil {
		return RulesInput{}, err
	}
	if !bytes.Equal(again, payload) {
		return RulesInput{}, fmt.Errorf("the %s payload is not in its canonical form", RulesInputRecordType)
	}
	return r, nil
}

// CheckInvocation is what a supported checker invocation says.
type CheckInvocation struct {
	// Pack is --pack; "" leaves the choice to the input.
	Pack string
	// Limits is the path --limits names; "" names no file.
	Limits string
	// Unchecked are the caps periods --unchecked-caps names.
	Unchecked []string
	// Subcommand is how many arguments come before the flags.
	Subcommand int
}

// checkSubcommands are the two spellings of the one check: capsule-engine's
// `guard check` and the rules plugin's `check --emit external-check-result/v0`
// (plugin/go/internal/check Check), which reads the same flags after it.
var checkSubcommands = [][]string{
	{"guard", "check"},
	{"check", "--emit", "external-check-result/v0"},
}

// ErrUnsupportedInvocation is the refusal of checker arguments that are not
// one of checkSubcommands with no flags but --pack, --limits and
// --unchecked-caps: only that invocation can be replayed.
var ErrUnsupportedInvocation = errors.New("the rules checker's invocation is not `guard check` or `check --emit external-check-result/v0` with only [--pack ID] [--limits FILE] [--unchecked-caps PERIODS]")

// ParseGuardCheck reads the arguments after the executable, as either spelling
// of the check (checkSubcommands) itself reads its flags.
func ParseGuardCheck(arguments []string) (CheckInvocation, error) {
	n := 0
	for _, subcommand := range checkSubcommands {
		if len(arguments) >= len(subcommand) && slices.Equal(arguments[:len(subcommand)], subcommand) {
			n = len(subcommand)
		}
	}
	if n == 0 {
		return CheckInvocation{}, ErrUnsupportedInvocation
	}
	fs := flag.NewFlagSet("guard check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	packID := fs.String("pack", "", "")
	limits := fs.String("limits", "", "")
	unchecked := fs.String("unchecked-caps", "", "")
	if err := fs.Parse(arguments[n:]); err != nil || fs.NArg() > 0 {
		return CheckInvocation{}, ErrUnsupportedInvocation
	}
	in := CheckInvocation{Pack: *packID, Limits: *limits, Subcommand: n}
	if *unchecked != "" {
		in.Unchecked = strings.Split(*unchecked, ",")
	}
	return in, nil
}

// SealedFinding is a finding as a verdict seals it: the members a replay is
// held to.
type SealedFinding struct {
	ID string `json:"id"`
	// Check and Disposition are nil when the verdict has no such member.
	Check       *string         `json:"check,omitempty"`
	Verdict     string          `json:"verdict"`
	Disposition *string         `json:"disposition,omitempty"`
	Limit       json.RawMessage `json:"limit,omitempty"`
	Value       json.RawMessage `json:"value,omitempty"`
}

// RulesReplay is one recorded rules check: what the checker read, what its
// verdict sealed, and what a Result over it says of itself.
type RulesReplay struct {
	Input RulesInput
	// RulesetID, DefinitionDigest and Findings are the verdict's rules block.
	RulesetID        string
	DefinitionDigest string
	Findings         []SealedFinding
	// InputRecordID and VerdictDigest are the two digests every claim cites:
	// the rules_check_input record, and the verdict that names it.
	InputRecordID string
	VerdictDigest string
	GeneratedAt   time.Time
}

var (
	// ErrUnknownPack is the refusal of a verdict whose ruleset is no
	// embedded pack at the sealed definition digest.
	ErrUnknownPack = errors.New("no embedded pack has the sealed ruleset id and definition digest")
	// ErrReplayDiffers is the refusal of a replay whose findings are not the
	// ones the verdict sealed.
	ErrReplayDiffers = errors.New("the replay does not reproduce the sealed findings")
	// ErrNoRuleApplies says no rule of the pack applies to the recorded
	// action, so there is no claim to report.
	ErrNoRuleApplies = errors.New("no rule of the pack applies to the recorded action")
)

// RulesResult replays r with capsule-engine's one evaluation of `guard check`
// (external.CheckRules) and reports each rule of the pinned pack as a claim
// of an Evidence Result v0, as EvaluatePack reports an act: a rule that does
// not apply has no claim and counts in
// aggregate.coverage.excluded_not_applicable, and requirements_covered lists
// every rule with a claim or an exclusion. It returns the Result and its
// contract_ref, and seals nothing.
//
// It refuses with ErrUnsupportedInvocation, ErrUnknownPack or
// ErrReplayDiffers; ErrNoRuleApplies is not a refusal of the input.
func RulesResult(r RulesReplay) (json.RawMessage, string, error) {
	if !hex64.MatchString(r.InputRecordID) || !hex64.MatchString(r.VerdictDigest) {
		return nil, "", errors.New("agentact: a rules replay cites the input record and the verdict, each by its SHA-256 digest")
	}
	invocation, err := ParseGuardCheck(r.Input.Arguments)
	if err != nil {
		return nil, "", err
	}
	var limits []byte
	switch {
	case invocation.Limits == "" && len(r.Input.Files) == 0:
	case invocation.Limits != "" && len(r.Input.Files) == 1 && r.Input.Files[0].Flag == LimitsFlag:
		// Empty, not nil: nil would mean no limits file.
		limits = append([]byte{}, r.Input.Files[0].Bytes...)
	default:
		return nil, "", fmt.Errorf("%w: the recorded files are not the ones the arguments name", ErrUnsupportedInvocation)
	}
	p, err := embeddedPack(r.RulesetID, r.DefinitionDigest)
	if err != nil {
		return nil, "", err
	}
	contract, err := packContractRef(p.ID)
	if err != nil {
		return nil, "", err
	}
	if invocation.Pack != "" && invocation.Pack != r.RulesetID {
		return nil, "", fmt.Errorf("%w: the arguments name %s", ErrReplayDiffers, invocation.Pack)
	}
	if invocation.Pack == "" && !pinAllows(r.Input.Input, r.RulesetID, r.DefinitionDigest) {
		return nil, "", fmt.Errorf("%w: the input pins other rules than %s", ErrReplayDiffers, r.RulesetID)
	}
	// The sealed pack is named, so a later change of the checker's default
	// pack does not change what an earlier check is replayed with.
	replayed, rows, err := external.CheckRules(r.Input.Input, r.RulesetID, limits, invocation.Unchecked)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrReplayDiffers, err)
	}
	if replayed.RulesetID != r.RulesetID || replayed.DefinitionDigest != r.DefinitionDigest {
		return nil, "", fmt.Errorf("%w: the replay ran %s", ErrReplayDiffers, replayed.RulesetID)
	}
	if !slices.EqualFunc(replayed.Findings, r.Findings, sameFinding) {
		return nil, "", ErrReplayDiffers
	}

	result, err := resultOfRows(p, contract, rows, []string{r.InputRecordID, r.VerdictDigest}, r.GeneratedAt)
	if err != nil {
		return nil, "", err
	}
	return result, contract, nil
}

// resultOfRows is the Result over the engine's rows for the pack's own rules.
// The engine's other rows, such as its reference check, are no requirement of
// the pack's contract.
func resultOfRows(p pack.Pack, contract string, rows []guard.RuleResult, evidence []string, generatedAt time.Time) (json.RawMessage, error) {
	out := newResult()
	cited := make([]actDigest, len(evidence))
	for i, digest := range evidence {
		cited[i] = actDigest{DigestAlg: "SHA-256", Digest: digest}
	}
	ofPack := make(map[string]bool, len(p.Rules))
	for _, rule := range p.Rules {
		ofPack[rule.ID] = true
	}
	for _, row := range rows {
		if !ofPack[row.Rule] {
			continue
		}
		out.Aggregate.Coverage.RequirementsCovered = append(out.Aggregate.Coverage.RequirementsCovered,
			requirementRef{ContractRef: contract, RequirementRef: row.Rule})
		if err := out.add(row.Rule, contract, row, cited); err != nil {
			return nil, err
		}
	}
	if len(out.Claims) == 0 {
		return nil, ErrNoRuleApplies
	}
	out.GeneratedAt = generatedAt.UTC().Truncate(time.Second).Format(time.RFC3339)
	result, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	doc, err := evidenceresult.Decode(result)
	if err == nil {
		_, err = evidenceresult.Check(doc, nil)
	}
	if err != nil {
		return nil, fmt.Errorf("agentact: the Result over the recorded check is not a valid Evidence Result v0: %w", err)
	}
	return result, nil
}

// pinAllows says the input's rules_pin, which chooses the pack when no --pack
// does, allows the sealed one. An input the checker would not read is refused
// by the replay itself.
func pinAllows(input []byte, id, digest string) bool {
	var envelope struct {
		RulesPin *struct {
			Pack              string   `json:"pack"`
			DefinitionDigests []string `json:"definition_digests"`
		} `json:"rules_pin"`
	}
	if err := json.Unmarshal(input, &envelope); err != nil || envelope.RulesPin == nil {
		return true
	}
	pin := envelope.RulesPin
	return (pin.Pack == "" || pin.Pack == id) && (len(pin.DefinitionDigests) == 0 || slices.Contains(pin.DefinitionDigests, digest))
}

// embeddedPack is capsule-engine's embedded pack with that id and definition
// digest.
func embeddedPack(id, digest string) (pack.Pack, error) {
	for _, e := range pack.Embedded() {
		p, err := e.Load()
		if err != nil {
			return pack.Pack{}, err
		}
		if p.ID == id && p.DefinitionDigest == digest {
			return p, nil
		}
	}
	return pack.Pack{}, fmt.Errorf("%w: %q", ErrUnknownPack, id)
}

// sameFinding says the replayed finding has the sealed one's members, absent
// ones included. The checker's reason is not sealed, so it is not compared.
func sameFinding(replayed external.Finding, sealed SealedFinding) bool {
	number := func(n *int64) string {
		if n == nil {
			return ""
		}
		return strconv.FormatInt(*n, 10)
	}
	// The checker leaves an empty member out, so a sealed empty one differs.
	text := func(s string, sealed *string) bool {
		if sealed == nil {
			return s == ""
		}
		return s != "" && s == *sealed
	}
	return replayed.ID == sealed.ID && text(replayed.Check, sealed.Check) && replayed.Verdict == sealed.Verdict &&
		text(replayed.Disposition, sealed.Disposition) && number(replayed.Limit) == string(sealed.Limit) && number(replayed.Value) == string(sealed.Value)
}

// requirementRef is one entry of aggregate.coverage.requirements_covered.
type requirementRef struct {
	ContractRef    string `json:"contract_ref"`
	RequirementRef string `json:"requirement_ref"`
}

// newResult is an Evidence Result v0 with no claim yet.
func newResult() actResult {
	var out actResult
	out.ResultVersion = "evidence-result-v0"
	out.Claims = []actClaim{}
	out.Aggregate.Buckets.Met, out.Aggregate.Buckets.NotMet, out.Aggregate.Buckets.NotEvaluable = []string{}, []string{}, []string{}
	return out
}

// add puts one rule's verdict in the Result: the one mapping from an engine
// verdict to a claim, with sufficiency and bucket. A rule that does not apply
// is counted and has no claim.
func (out *actResult) add(id, contract string, rule guard.RuleResult, cited []actDigest) error {
	claim := actClaim{
		ID:          id,
		ContractRef: contract, RequirementRef: rule.Rule,
		Tier: "recomputed", Grade: "self-attested",
		Evidence: cited, Proofs: []actDigest{},
	}
	switch rule.Verdict {
	case guard.VerdictNotApplicable:
		out.Aggregate.Coverage.ExcludedNotApplicable++
		return nil
	case guard.VerdictPass:
		claim.Sufficiency, claim.Verdict = "SATISFIED", "met"
		out.Aggregate.Buckets.Met = append(out.Aggregate.Buckets.Met, claim.ID)
	case guard.VerdictFail:
		claim.Sufficiency, claim.Verdict = "SATISFIED", "not_met"
		out.Aggregate.Buckets.NotMet = append(out.Aggregate.Buckets.NotMet, claim.ID)
	case guard.VerdictNotEvaluable:
		claim.Sufficiency, claim.Verdict = "INSUFFICIENT", "not_evaluable"
		out.Aggregate.Buckets.NotEvaluable = append(out.Aggregate.Buckets.NotEvaluable, claim.ID)
	default:
		return fmt.Errorf("agentact: the rules engine gave rule %s the verdict %q, which no Result verdict maps", rule.Rule, rule.Verdict)
	}
	claim.Presentation = actCarrier{Kind: "disclosure", Status: claim.Sufficiency, Evidence: cited}
	out.Claims = append(out.Claims, claim)
	out.Aggregate.Coverage.EvaluatedPopulation++
	return nil
}
