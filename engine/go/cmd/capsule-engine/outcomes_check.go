package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/action-state-group/actionstate/engine/go/outcomes"
)

// outcomesCheck is `capsule-engine outcomes check`: one row's deterministic
// check over the request on stdin, {"clause": {"id"}, "agent_interaction",
// "policy": <path>, "booking_db": <path>}. It prints {"verdict", "rationale",
// "evidence_state"} and exits 0 whatever the verdict; a request it cannot read,
// or a clause it has no check for, is exit 2.
func outcomesCheck(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 0 {
		return fmt.Errorf("unexpected argument %s", args[0])
	}
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return failed(err)
	}
	request, err := outcomes.DecodeRequest(raw)
	if err != nil {
		return err
	}
	clause, _ := request["clause"].(map[string]any)
	if id, _ := clause["id"].(string); id != outcomes.WithinFareRulesClause {
		return fmt.Errorf("no check for clause %q", id)
	}
	return failed(json.NewEncoder(stdout).Encode(outcomes.WithinFareRules(request)))
}
