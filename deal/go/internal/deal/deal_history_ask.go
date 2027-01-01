package deal

import (
	"encoding/json"
	"errors"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// historyAsk reports whether raw asks for the other party's History: its
// subject names full_history (actionstate#4575).
func historyAsk(raw []byte) bool {
	// Member names match exactly, as the request reader matches them.
	var members, subject map[string]json.RawMessage
	if json.Unmarshal(raw, &members) != nil || json.Unmarshal(members["subject"], &subject) != nil {
		return false
	}
	_, ok := subject[string(evidencerequest.SubjectFullHistory)]
	return ok
}

// dealAskHistory writes the History request to send to the other party. It
// names no one: the history asked for is the receiver's own. Nothing is
// recorded, as their signed answer is read by `deal admit --card`.
func dealAskHistory(c *cobra.Command, raw []byte, path string) error {
	// The request reader's strict decoder first: a member written twice is
	// refused, not settled by whichever comes last.
	if _, e := evidencerequest.Decode(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON}); e != nil {
		return cli.InputError("--request: " + e.Error())
	}
	var members map[string]json.RawMessage
	if e := json.Unmarshal(raw, &members); e != nil {
		return cli.InputError("--request: " + e.Error())
	}
	for name, value := range map[string]string{"profile": evidencerequest.ProfileID, "derivation": standardhistory.Derivation6} {
		if _, given := members[name]; !given {
			members[name], _ = json.Marshal(value)
		}
	}
	filled, e := json.Marshal(members)
	if e != nil {
		return e
	}
	check := evidencerequest.ParseRequest(evidencerequest.Message{Octets: filled, MediaType: evidencerequest.MediaTypeJSON})
	derivation := check.Request.Derivation
	if why := unsupportedProfile(check); why != "" || check.Reason != "" {
		return cli.InputError(`--request is not a History request (` + check.Reason + ` ` + why + check.Why + `). Write {"subject":{"full_history":null},"coverage":{"min_freshness":1}}: full_history takes null, as the history asked for is the receiver's own`)
	}
	if derivation != standardhistory.Derivation && !keptCard(derivation) {
		return cli.InputError("--request: derivation is " + standardhistory.Derivation6 + " (the default), /7, /8 or /5, or " + standardhistory.Derivation + " for x-deal-v0 deals")
	}
	data, e := evidencerequest.EncodeRequest(check.Request, evidencerequest.MediaTypeJSON)
	if e != nil {
		return e
	}
	result := map[string]any{"request_digest": evidencerequest.Digest(data), "output": path,
		"next": "Send this file to the other party. They answer it with `deal respond`, if they answer History card requests, and send back the answer and the file beside it. Read it with `deal admit --card ANSWER --card-anchor ANSWER" + cardAnchorSuffix + "`."}
	if e = cli.AtomicFile(path, data, false); e != nil {
		delete(result, "output")
		result["request"] = string(data)
		return errors.Join(e, cli.Output(c, result))
	}
	return cli.Output(c, result)
}
