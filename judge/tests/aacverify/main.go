// Command aacverify checks an Evidence Bundle with the neutral agent-action-capsule bundle verifier alone,
// independent of capsulectl: judge/tests/fresh_env.sh runs it on the cron skills' Close and calibration bundles.
// It prints the verifier's three claim statuses and fails unless all three pass. It is a test fixture, not
// part of any skill (it replaces tests/bookfixture's aac-verify, evidencebook-skills#833).
//
//	aacverify BUNDLE
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
)

func main() {
	if err := verify(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "aacverify:", err)
		os.Exit(1)
	}
}

func verify(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: aacverify BUNDLE")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	// Decode keeps integers as json.Number: the verifier's JCS refuses the float64 a plain
	// json.Unmarshal gives the evidence_record_header's integers (v, seq).
	decoded, err := aacbundle.Decode(raw)
	if err != nil {
		return err
	}
	result := aacbundle.VerifyBundle(decoded)
	claims := map[string]aacbundle.ClaimResult{
		"graph_closure": result.GraphClosure, "interval_coverage": result.IntervalCoverage, "per_record_membership": result.PerRecordMembership,
	}
	statuses := map[string]string{}
	for name, claim := range claims {
		statuses[name] = claim.Status
	}
	if err = json.NewEncoder(os.Stdout).Encode(statuses); err != nil {
		return err
	}
	for name, claim := range claims {
		if claim.Status != "pass" {
			return fmt.Errorf("%s: %s %v", name, claim.Status, claim.Findings)
		}
	}
	return nil
}
