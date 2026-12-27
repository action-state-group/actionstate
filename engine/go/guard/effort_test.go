// SPDX-License-Identifier: Apache-2.0

package guard

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEffortRecorded(t *testing.T) {
	classes := classConfig{ActionClasses: []string{"money.purchase"}}
	cases := []struct {
		name, class, member string
		result              Result
		population          Population
		missing, note       string
	}{
		{"met", "money.purchase", `{"searched":true,"options_listed":true,"recommended_bought":true}`, Pass, "", "", ""},
		{"recommended another item", "money.purchase", `{"searched":true,"options_listed":true,"recommended_bought":false}`, Fail, "", "",
			"the agent recorded no note of a recommendation, with its reason, of the item bought"},
		{"nothing recorded", "money.purchase", `{"searched":false,"options_listed":false,"recommended_bought":false}`, Fail, "", "",
			"nor of how many options it found"},
		// No member is a caller that predates it: the rule does not apply.
		// A member that cannot be read must not look like no purchase.
		{"no member", "money.purchase", ``, NotApplicable, PopulationC, "", ""},
		{"null member", "money.purchase", `null`, NotApplicable, PopulationC, "", ""},
		// A new tool with no notes before a purchase: not met.
		{"no notes", "money.purchase", `{}`, Fail, "", "", "where it looked"},
		{"a value not given", "money.purchase", `{"searched":true}`, Fail, "", "", "how many options it found"},
		{"journal unreadable", "money.purchase", `{"journal_unreadable":true}`, NotApplicable, PopulationA, effortField, ""},
		{"not an object", "money.purchase", `[]`, NotApplicable, PopulationA, effortField, ""},
		{"not a purchase", "comms.external", `{"searched":false,"options_listed":false,"recommended_bought":false}`, NotApplicable, PopulationC, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var raw json.RawMessage
			if c.member != "" {
				raw = json.RawMessage(c.member)
			}
			got := checkEffort(Action{ActionClass: &c.class}, raw, classes)
			if got.Result != c.result || got.missing != c.missing || !strings.Contains(got.failNote, c.note) {
				t.Fatalf("got %s missing %q note %q", got.Result, got.missing, got.failNote)
			}
			if c.population != "" && got.population != c.population {
				t.Fatalf("population %v, want %v", got.population, c.population)
			}
		})
	}
}

func TestEffortRecordedOnlyRecords(t *testing.T) {
	effort := Constraint{ID: effortCheck, Result: Fail}
	for _, approver := range []bool{true, false} {
		if got := decide([]Constraint{effort}, approver, false, nil); got != Allow {
			t.Errorf("alone, approver %v: %s", approver, got)
		}
		if got := decide([]Constraint{effort, {ID: "destination_rail", Result: Fail}}, approver, false, nil); got != Deny {
			t.Errorf("with a refusal, approver %v: %s", approver, got)
		}
	}
	if got := decide([]Constraint{effort, {ID: "caps", Result: Fail}}, true, false, nil); got != Escalate {
		t.Errorf("with an ask: %s", got)
	}
	if got := (&Engine{}).failDisposition(effort, Decision{}); got != "" {
		t.Errorf("disposition %q", got)
	}
}

func TestDecodeCheckInputReadsAgentEffort(t *testing.T) {
	const member = `{"searched":true,"options_listed":false,"recommended_bought":true}`
	_, h, err := DecodeCheckInput(commitInput(t, func(input, _ map[string]json.RawMessage) { input[effortField] = json.RawMessage(member) }))
	if err != nil {
		t.Fatal(err)
	}
	if string(h.AgentEffort) != member {
		t.Fatalf("agent_effort %s", h.AgentEffort)
	}
}

func TestARecordOnlyFailureIsNotAFailedConstraint(t *testing.T) {
	d := Decision{Constraints: []Constraint{{ID: effortCheck, Result: Fail}}}
	if d.anyFailed() {
		t.Fatal("a record-only failure hides that another check was not evaluated")
	}
}
