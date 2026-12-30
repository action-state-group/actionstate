package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// A dispute copy read by `deal verify --bundle` (actionstate#3542, test
// build): the copy is checked whole, then the one question a bank asks of it,
// whether the other side signed the agreement.

const theirKeyFlag = "their-key"

// The sentences a reader is shown (Sherlock). No match is "not confirmed",
// never "forged": a key published today may not be the one of the purchase day.
const (
	otherSideUnchecked = "The seller's side is signed too, with a key the buyer says is the shop's. This page could not check whose key it is."
	otherSideBuyer     = "The buyer's side is signed too, with a key the seller says is the buyer's. This page could not check whose key it is."
	otherSideMatched   = "Both sides signed these terms, checked here."
	otherSideNoMatch   = "Whose key signed the other side is not confirmed."
	otherSideAbsent    = "The other side's signature is not in this copy."
	otherSideWhere     = "To look: the shop publishes its record keys at https://DOMAIN/.well-known/ucp, with DOMAIN taken from your own records, not from this copy. No match means not confirmed. The key to compare: "
)

// otherSide is what a dispute copy says of the other side's signature.
type otherSide struct {
	Status string   `json:"status"` // key_not_checked, key_matched, key_not_confirmed or not_in_copy
	Key    string   `json:"key,omitempty"`
	Say    []string `json:"say"`
}

// otherSideOf words the other side's signature for a reader who trusts keys.
func otherSideOf(read xdealv1.DisputeRead, holder string, trusted []string) otherSide {
	key := read.OtherSideKey
	if key == "" {
		return otherSide{Status: "not_in_copy", Say: []string{otherSideAbsent}}
	}
	if slices.Contains(trusted, key) {
		return otherSide{Status: "key_matched", Key: key, Say: []string{otherSideMatched}}
	}
	unchecked := otherSideUnchecked
	if holder == xdealv1.RoleSeller {
		unchecked = otherSideBuyer
	}
	out := otherSide{Status: "key_not_checked", Key: key, Say: []string{unchecked, otherSideWhere + key}}
	if len(trusted) > 0 {
		out.Status = "key_not_confirmed"
		out.Say = append(out.Say, otherSideNoMatch)
	}
	return out
}

// disputeAudienceOf says whether the bundle's report is a dispute copy's.
func disputeAudienceOf(bundle []byte) bool {
	var b struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	var x struct {
		AgentInput struct {
			Audience string `json:"audience"`
		} `json:"agent_input"`
	}
	if json.Unmarshal(bundle, &b) != nil || json.Unmarshal(b.Extensions[dealprofile.ReportExtension], &x) != nil {
		return false
	}
	return x.AgentInput.Audience == dealprofile.AudienceDispute
}

var errDisputeCopyInvalid = errors.New("dispute copy verification failed")

// verifyDisputeBundle checks a dispute copy and prints what it shows. The row
// set is not evaluable: the reader gives no pack definition here.
func verifyDisputeBundle(c *cobra.Command, bundle []byte) error {
	trusted, _ := c.Flags().GetStringArray(theirKeyFlag)
	read, err := xdealv1.VerifyDisputeCopy(bundle, nil)
	if err == nil {
		err = disputeProofs(bundle)
	}
	result := map[string]any{"verdict": "VALID", "audience": dealprofile.AudienceDispute}
	if err != nil {
		result["verdict"], result["reason"] = "INVALID", err.Error()+". Do not rely on this file."
	} else {
		result["reader"] = read.Yes.Reader
		result["rows"] = read.RowSet
		result["other_side_signature"] = otherSideOf(read, read.Role, trusted)
	}
	enc := json.NewEncoder(c.OutOrStdout())
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if encErr := enc.Encode(result); encErr != nil {
		return encErr
	}
	if err != nil {
		return cli.Hint(errDisputeCopyInvalid, err.Error())
	}
	return nil
}

// disputeProofs refuses a bundle whose own proofs fail.
func disputeProofs(bundle []byte) error {
	var value map[string]any
	dec := json.NewDecoder(bytes.NewReader(bundle))
	dec.UseNumber()
	if err := dec.Decode(&value); err != nil {
		return err
	}
	result := aacbundle.VerifyBundle(value)
	if result.GraphClosure.Status == "fail" || result.IntervalCoverage.Status == "fail" || result.PerRecordMembership.Status == "fail" {
		return errors.New("the bundle's own proofs do not hold")
	}
	for _, d := range result.Disclosures {
		if d.Status == "fail" {
			return errors.New("a disclosed part is not what its record commits to")
		}
	}
	return nil
}
