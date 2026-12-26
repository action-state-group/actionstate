package pack

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const disputeSource = `scope: {kind: deal}
pack_id: dispute-test
pack_version: 0.1.0
title: Test
statement: Test
evaluator: dispute_readiness
rulebook_edition: test edition
rows:
  - {id: not_received, statement: The file says what was not received, tier: recomputed, check: item_not_received,
     proves: [item_not_received], reason: "13.1", side: cardholder, rule: "0.0", rule_text: "RULE", get: Say what did not arrive.}
`

// A row's answer is carried into the compiled row, and a blank one is refused.
func TestADisputeRowNamesItsAnswer(t *testing.T) {
	source := func(answer string) []byte {
		return []byte(strings.Replace(disputeSource, `get: Say`, `answer: `+answer+`, get: Say`, 1))
	}
	if _, issues, err := ValidateSource(source("refunded")); err != nil || len(issues) > 0 {
		t.Fatal(err, issues)
	}
	_, issues, err := ValidateSource(source(`" "`))
	if err != nil || len(issues) != 1 || !strings.Contains(issues[0], "answer must be a non-empty string") {
		t.Error(issues, err)
	}
}

// The one-line rule reads line ends as compiler/deal_pack.py does, and a
// dispute pack leaves no history frame from an earlier compile behind.
func TestADisputePackIsOneRuleLineAndNoHistoryFrame(t *testing.T) {
	source := func(ruleText string) []byte { return []byte(strings.Replace(disputeSource, "RULE", ruleText, 1)) }
	compiled, issues, err := ValidateSource(source(`one line\L`))
	if err != nil || len(issues) > 0 {
		t.Fatal(err, issues)
	}
	dir := t.TempDir()
	frame := filepath.Join(dir, "history-frame.json")
	if err := os.WriteFile(frame, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiled.Write(dir, "o/c"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(frame); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the stale history frame is still there", err)
	}
	for _, two := range []string{`one\Ltwo`, `one\x1ctwo`, `one\ntwo`} {
		_, issues, err := ValidateSource(source(two))
		if err != nil || len(issues) != 1 || !strings.Contains(issues[0], "rule_text must be one line") {
			t.Error(two, issues, err)
		}
	}
}
