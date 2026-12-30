// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/disclosure"
	"github.com/action-state-group/agent-action-capsule/go/envelope"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
)

// The members of the x-standard-history/v0 block, and of its as_of, this
// version knows. Any other is named as not checked.
var (
	cardBlockMembers = []string{"policy", "as_of", "deals"}
	cardAsOfMembers  = []string{"anchor", "anchor_time", "first_checkpoint_time", "coverage_start_time", "checkpoint", "receipts"}
)

// bundleCard is the History card a card bundle's root record discloses: the
// plugin's card Capsule, signed, with its payload matching its seal.
func bundleCard(value map[string]interface{}, result aacbundle.VerificationResult, signatures map[string]string) (map[string]interface{}, bool) { //nolint:antislop // the file's decoded JSON, as the core's reader hands it over
	rootID, _ := value["root"].(string)
	matched := false
	for _, d := range result.Disclosures {
		if d.CapsuleID == rootID && d.Member == "agent_input" && d.Status == disclosure.Match {
			matched = true
		}
	}
	isCard := false
	records, _ := value["records"].([]interface{})
	for _, raw := range records {
		r, _ := raw.(map[string]interface{})
		if r["capsule_id"] == rootID && r["action_id"] == shActionID {
			isCard = true
		}
	}
	if !matched || !isCard || signatures[rootID] != envelope.Authored {
		return nil, false
	}
	disclosures, _ := value["disclosures"].(map[string]interface{})
	d, _ := disclosures[rootID].(map[string]interface{})
	card, ok := d["agent_input"].(map[string]interface{})
	return card, ok
}

// disclosedRoot is the payload the bundle's root record discloses and its
// seal matches, or nil. A card written by another producer is read too: its
// record's signature is the core's check.
func disclosedRoot(value map[string]interface{}, result aacbundle.VerificationResult) map[string]interface{} { //nolint:antislop // the file's decoded JSON, as the core's reader hands it over
	rootID, _ := value["root"].(string)
	for _, d := range result.Disclosures {
		if d.CapsuleID == rootID && d.Member == "agent_input" && d.Status == disclosure.Match {
			disclosures, _ := value["disclosures"].(map[string]interface{})
			own, _ := disclosures[rootID].(map[string]interface{})
			card, _ := own["agent_input"].(map[string]interface{})
			return card
		}
	}
	return nil
}

// cardBlockEntry checks a History card bundle's x-standard-history/v0 block
// against the card (#4132). A member that disagrees fails. Otherwise the
// entry passes only when every carried member was checked; if not, it stays
// uninterpreted and the sentence returned says what was checked and what only
// the holder states.
func cardBlockEntry(value map[string]interface{}, result aacbundle.VerificationResult, statement []byte) (map[string]any, []aacbundle.ClaimResult, string) { //nolint:antislop // the file's decoded JSON, as the core's reader hands it over
	fail := func(finding string) (map[string]any, []aacbundle.ClaimResult, string) { //nolint:antislop // the file's decoded JSON, as the core's reader hands it over
		return map[string]any{"kind": shExtension, "status": "fail", "findings": []string{finding}},
			[]aacbundle.ClaimResult{{Status: "fail", Findings: []string{finding}}}, ""
	}
	unread := func(say string) (map[string]any, []aacbundle.ClaimResult, string) { //nolint:antislop // the file's decoded JSON, as the core's reader hands it over
		return map[string]any{"kind": shExtension, "status": "uninterpreted"}, nil, say
	}
	card := disclosedRoot(value, result)
	if card == nil {
		return unread("Not checked: the History card block, since this file does not disclose its card.")
	}
	derivation, _ := card["derivation"].(string)
	if derivation != standardhistory.Derivation && !slices.Contains(shCardDerivations, derivation) {
		return unread("Not checked: this History card's counts, made by a rule this version does not read.")
	}
	exts, _ := value["extensions"].(map[string]interface{})
	block, ok := exts[shExtension].(map[string]interface{})
	if !ok {
		return fail("card_block_malformed")
	}
	// Every member of the block is optional to a reader: what is carried is
	// checked, and what is not is left unsaid.
	asOf, ok := block["as_of"].(map[string]interface{})
	if !ok && block["as_of"] != nil {
		return fail("card_block_malformed")
	}

	var checked, stated, unknown []string
	anchor, _ := card["anchor"].(string)
	if named, present := asOf["anchor"]; present && named != anchor {
		return fail("card_anchor_mismatch")
	}
	if carried, present := asOf["checkpoint"]; present {
		text, _ := carried.(string)
		octets, err := hex.DecodeString(text)
		sum := sha256.Sum256(octets)
		if err != nil || hex.EncodeToString(sum[:]) != anchor {
			return fail("card_anchor_checkpoint_mismatch")
		}
		if _, err = cli.SignedCheckpoint(octets); err != nil {
			return fail("card_anchor_checkpoint_signature_invalid")
		}
		checked = append(checked, "its checkpoint is the one it names")
		if statement == nil {
			stated = append(stated, "who signed that checkpoint")
		} else {
			own, ownErr := checkpoint.ParseRecord(statement)
			theirs, theirsErr := checkpoint.ParseRecord(octets)
			if ownErr != nil || theirsErr != nil || own.KeyID != theirs.KeyID {
				return fail("card_anchor_checkpoint_signer_differs")
			}
			checked[0] += " and was signed by the key that signed this file"
		}
	}
	checked = append(checked, "its counts follow its own rules")

	var policy *standardhistory.Policy
	var times standardhistory.AsOf
	var deals []standardhistory.Deal
	decode := func(member, into any) bool {
		raw, marshalErr := json.Marshal(member)
		return marshalErr == nil && json.Unmarshal(raw, into) == nil
	}
	if member, present := block["policy"]; present {
		policy = &standardhistory.Policy{}
		if !decode(member, policy) {
			return fail("card_block_malformed")
		}
	}
	var asOfTimes *standardhistory.AsOf
	if asOf != nil {
		if !decode(asOf, &times) {
			return fail("card_block_malformed")
		}
		asOfTimes = &times
	}
	if member, present := block["deals"]; present {
		if !decode(member, &deals) || deals == nil {
			return fail("card_block_malformed")
		}
	}
	octets, err := json.Marshal(card)
	if err != nil {
		return fail("card_block_malformed")
	}
	properties, err := standardhistory.CheckAs(derivation, octets, policy, asOfTimes, deals)
	if err != nil {
		return fail("card_block_malformed")
	}
	for _, name := range standardhistory.Properties {
		if properties[name] == standardhistory.Fail {
			return fail("card_block_" + name)
		}
	}

	// Only what was run is said: without a time the deal entries are not
	// counted again.
	if properties["window_from_policy"] == standardhistory.Pass {
		checked = append(checked, "its window is the one in the policy beside it")
	}
	recounted := properties["counts_recompute"] == standardhistory.Pass
	if recounted {
		checked = append(checked, "the counts add up from the deal entries in this copy")
		stated = append(stated, "that those deal entries match their records")
	}

	// What the block states and nothing in the bundle can confirm.
	for _, time := range []struct{ member, what string }{
		{"first_checkpoint_time", "when their records began"},
		{"coverage_start_time", "when their records began to cover deals"},
		{"anchor_time", "when the checkpoint was taken"},
		{"receipts", "the witness receipts listed with it"},
	} {
		if _, present := asOf[time.member]; present {
			stated = append(stated, time.what)
		}
	}
	for _, member := range slices.Sorted(maps.Keys(block)) {
		if !slices.Contains(cardBlockMembers, member) {
			unknown = append(unknown, member)
		}
	}
	for _, member := range slices.Sorted(maps.Keys(asOf)) {
		if !slices.Contains(cardAsOfMembers, member) {
			unknown = append(unknown, "as_of."+member)
		}
	}
	if len(stated)+len(unknown) == 0 && recounted {
		return map[string]any{"kind": shExtension, "status": "pass"}, []aacbundle.ClaimResult{{Status: "pass"}}, ""
	}
	say := "Checked on the History card: " + strings.Join(checked, "; ") + "."
	switch {
	case deals == nil:
		say += " Not checked: the counts against the deals behind them, which this copy does not carry."
	case !recounted:
		say += " Not checked: the counts against the deal entries in this copy, since it does not give the card's time."
	}
	if len(stated) > 0 {
		say += " Only the holder states: " + strings.Join(stated, "; ") + "."
	}
	if len(unknown) > 0 {
		say += " Not read: " + strings.Join(unknown, ", ") + "."
	}
	return unread(say)
}
