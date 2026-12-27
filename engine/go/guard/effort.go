// SPDX-License-Identifier: Apache-2.0

// effort_recorded (evidencebook#3628): before a purchase, did the agent record
// where it looked, how many options it found, and the recommendation, with its
// reason, of the item then bought. It reads the checker input's agent_effort,
// which is the agent's own account: it says what was recorded, not what was
// done or told to the person. A failure records and no more (recordOnly).

package guard

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

const (
	effortCheck  = "effort_recorded"
	effortMethod = "recorded_notes_v0"
	effortField  = "agent_effort"

	EffortNotSent    = "the tool sent no notes of what the agent did before this, so this version did not check it"
	effortUnreadable = "the agent's notes could not be read, so it was not checked"
)

// recordOnly are the checks whose failure keeps its verdict and does nothing
// to the action: decide does not count it and it carries no disposition.
var recordOnly = map[string]bool{effortCheck: true}

// agentEffort is the input's agent_effort: which points the agent's notes
// hold, or that the tool could not read them. A point not given is a note the
// agent did not record.
type agentEffort struct {
	Searched          *bool `json:"searched"`
	OptionsListed     *bool `json:"options_listed"`
	RecommendedBought *bool `json:"recommended_bought"`
	JournalUnreadable bool  `json:"journal_unreadable"`
}

// checkEffort is not applicable outside c's action classes or when the input
// carries no agent_effort member (a tool that predates it sends none); not
// evaluable, naming the member, when the tool says it could not read its notes
// or the member cannot be read; otherwise it passes when all three points are
// recorded and fails when any is not.
func checkEffort(a Action, raw json.RawMessage, c classConfig) (out Constraint) {
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(effortCheck, effortMethod)
	}
	rd = append(rd, effortField)
	if isJSONNull(raw) {
		out = outOfScope(effortCheck, effortMethod)
		out.scopeNote = EffortNotSent
		return out
	}
	var e agentEffort
	if json.Unmarshal(raw, &e) != nil || e.JournalUnreadable {
		out = missingField(effortCheck, effortMethod, effortField)
		out.scopeNote = effortUnreadable
		return out
	}
	recorded := func(p *bool) bool { return p != nil && *p }
	searched, listed, recommended := recorded(e.Searched), recorded(e.OptionsListed), recorded(e.RecommendedBought)
	evidence := canon.Obj(canon.M("searched", canon.Bool(searched)), canon.M("options_listed", canon.Bool(listed)),
		canon.M("recommended_bought", canon.Bool(recommended)))
	var missing []string
	if !searched {
		missing = append(missing, "where it looked")
	}
	if !listed {
		missing = append(missing, "how many options it found")
	}
	if !recommended {
		missing = append(missing, "a recommendation, with its reason, of the item bought")
	}
	r := Pass
	if len(missing) > 0 {
		r = Fail
	}
	out = decided(effortCheck, effortMethod, r, evidence)
	if r == Fail {
		out.failNote = "the agent recorded no note of " + strings.Join(missing, ", nor of ")
	}
	return out
}
