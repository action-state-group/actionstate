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
)

// recordOnly are the checks whose failure keeps its verdict and does nothing
// to the action: decide does not count it and it carries no disposition.
var recordOnly = map[string]bool{effortCheck: true}

// agentEffort is the input's agent_effort: which points the agent's notes
// hold. All three are required, so a partial member is not read as "not met".
type agentEffort struct {
	Searched          *bool `json:"searched"`
	OptionsListed     *bool `json:"options_listed"`
	RecommendedBought *bool `json:"recommended_bought"`
}

// checkEffort is not applicable outside c's action classes or when the input
// carries no agent_effort member; not evaluable, naming it, when the member is
// not whole; otherwise it passes when all three points are recorded and fails when any is not.
func checkEffort(a Action, raw json.RawMessage, c classConfig) (out Constraint) {
	rd := []string{"action_class"}
	defer func() { out.reads = rd }()
	if !slices.Contains(c.ActionClasses, a.class()) {
		return outOfScope(effortCheck, effortMethod)
	}
	rd = append(rd, effortField)
	// No member at all is a caller that predates it: the rule does not apply,
	// so a released tool is not asked about something it never sends.
	if isJSONNull(raw) {
		return outOfScope(effortCheck, effortMethod)
	}
	var e agentEffort
	if json.Unmarshal(raw, &e) != nil ||
		e.Searched == nil || e.OptionsListed == nil || e.RecommendedBought == nil {
		return missingField(effortCheck, effortMethod, effortField)
	}
	evidence := canon.Obj(canon.M("searched", canon.Bool(*e.Searched)), canon.M("options_listed", canon.Bool(*e.OptionsListed)),
		canon.M("recommended_bought", canon.Bool(*e.RecommendedBought)))
	var missing []string
	if !*e.Searched {
		missing = append(missing, "where it looked")
	}
	if !*e.OptionsListed {
		missing = append(missing, "how many options it found")
	}
	if !*e.RecommendedBought {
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
