// SPDX-License-Identifier: Apache-2.0

package guard

import (
	"reflect"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

func TestPinGuardAskGateSelectorsAndAskWickets(t *testing.T) {
	p := pack.Pack{
		Rules: []pack.Rule{
			{Check: "action_class_gate", Selector: "sel_ask", DefaultDisposition: "ASK"},
			{Check: "action_class_gate", Selector: "sel_ask", DefaultDisposition: "ASK"},
			{Check: "action_class_gate", Selector: "sel_mixed", DefaultDisposition: "ASK"},
			{Check: "action_class_gate", Selector: "sel_mixed", DefaultDisposition: "NEVER"},
			{Check: "action_class_gate", Selector: "sel_empty", DefaultDisposition: "ASK"},
			{Check: "action_class_gate", Selector: "sel_empty", DefaultDisposition: ""},
			{Check: "action_class_gate", Selector: "", DefaultDisposition: "ASK"},
			{Check: "custom_ask", DefaultDisposition: "ASK"},
			{Check: "custom_mixed", DefaultDisposition: "ASK"},
			{Check: "custom_mixed", DefaultDisposition: "DO"},
			{Check: "dedupe", DefaultDisposition: "ASK"},
			{Check: "counterparty_list", DefaultDisposition: "ASK"},
			{Check: "outside_order", DefaultDisposition: "ASK"},
		},
	}

	if got, want := askGateSelectors(p), map[string]bool{"sel_ask": true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("askGateSelectors = %v, want %v", got, want)
	}
	if got, want := askGateSelectors(pack.Pack{}), map[string]bool{}; !reflect.DeepEqual(got, want) {
		t.Fatalf("askGateSelectors empty = %v, want %v", got, want)
	}

	order := []string{"custom_ask", "custom_mixed", "dedupe", "counterparty_list", "action_class_gate"}
	if got, want := askWickets(p, order), map[string]bool{"custom_ask": true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("askWickets = %v, want %v", got, want)
	}
	if got, want := askWickets(pack.Pack{}, order), map[string]bool{}; !reflect.DeepEqual(got, want) {
		t.Fatalf("askWickets empty = %v, want %v", got, want)
	}
}
