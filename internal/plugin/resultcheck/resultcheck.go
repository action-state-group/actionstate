// Package resultcheck is the gate over an Evidence Result v0: what `result
// build` checks before it seals one, without the command that does it, so a
// library that only checks a Result does not link the command-line program
// (evidencebook#3778).
package resultcheck

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// CheckedResult is what the gate establishes about a Result: the contracts
// its claims name and its claims as evidenceresult reads them. ContractRef
// is the contract --contract named, or the one contract every claim names;
// a Result whose claims span contracts (a requirement claim beside a close
// claim, as the upstream vectors do) has none.
type CheckedResult struct {
	Contracts   []string
	ContractRef string
	Claims      []evidenceresult.Claim
}

// refusal is a Result the gate refused. It shows one fixed line, never a
// finding's text, which carries member names and claim ids the file chose
// (evidencebook#2536); the findings stay reachable with errors.As.
type refusal struct {
	shown    error
	findings *evidenceresult.Error
}

func (r refusal) Error() string   { return r.shown.Error() }
func (r refusal) Unwrap() []error { return []error{r.shown, r.findings} }

// refusalText is the fixed wording for a gate refusal: the check that failed
// and how many findings it made.
func refusalText(refused *evidenceresult.Error) string {
	if refused.Schema {
		return fmt.Sprintf("the Result does not satisfy %s: %d schema finding(s)", evidenceresult.Version, len(refused.Findings))
	}
	return fmt.Sprintf("the Result does not cross-check: %d finding(s)", len(refused.Findings))
}

// claimPositions names claims by their position in the document, the first
// shownPositions of them and a count of the rest (evidencebook#2804). A
// position is not the file's text.
func claimPositions(indexes []int) string {
	const shownPositions = 5
	shown := make([]string, 0, shownPositions)
	for _, i := range indexes[:min(len(indexes), shownPositions)] {
		shown = append(shown, fmt.Sprintf("claims[%d]", i))
	}
	out := strings.Join(shown, ", ")
	if rest := len(indexes) - len(shown); rest > 0 {
		out += fmt.Sprintf(" and %d more", rest)
	}
	return out
}

// CheckResult is the whole document gate: evidenceresult.CheckRecords over
// doc and the records a bundle rooted on it would carry, each keyed by the
// digest the Result cites it by (a Capsule ID) with its disclosed payload
// or marked withheld, then the --contract match, when contract is given.
// The caller resolves each record's identity and disclosure; the gate reads
// records only for a close or calibration claim. A refusal is an input error
// that names the check and a count; a caller reads the gate's findings with
// errors.As(err, *evidenceresult.Error).
func CheckResult(doc map[string]interface{}, contract string, records []evidenceresult.Record) (CheckedResult, error) { //nolint:antislop // doc is the parsed Result file, the map evidenceresult.CheckRecords takes
	claims, err := evidenceresult.CheckRecords(doc, records)
	var refused *evidenceresult.Error
	if errors.As(err, &refused) {
		return CheckedResult{}, refusal{shown: cli.Hint(cli.ErrInput, refusalText(refused)), findings: refused}
	}
	if err != nil {
		return CheckedResult{}, err
	}
	result := CheckedResult{Claims: claims, ContractRef: contract}
	contracts := make(map[string]bool)
	var mismatched []int
	for _, claim := range claims {
		contracts[claim.ContractRef] = true
		if contract != "" && claim.ContractRef != contract {
			mismatched = append(mismatched, claim.Index)
		}
	}
	for name := range contracts {
		result.Contracts = append(result.Contracts, name)
	}
	sort.Strings(result.Contracts)
	if contract == "" && len(result.Contracts) == 1 {
		result.ContractRef = result.Contracts[0]
	}
	if len(mismatched) > 0 {
		return CheckedResult{}, cli.Hint(cli.ErrInput, fmt.Sprintf("the Result does not match --contract: %d claim(s) name another contract (%s)", len(mismatched), claimPositions(mismatched)))
	}
	return result, nil
}
