package deal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// A witness Receipt that verifies but asserts no cll-continuity says only that
// the witness registered the checkpoint: it is shown as registered only and
// never counted as witnessed (#2894). A first checkpoint (status 0) asserts
// continuity and counts. The claim is read by AAC's verifier, never here.
const (
	stateRegisteredOnly = "registered_only"
	registeredOnlyText  = "registered only: the witness did not check that this continues the earlier log"
)

// receiptsAssertContinuity is whether a receipt of entries verifies for
// statement under directory and asserts continuity.
func receiptsAssertContinuity(entries interface{}, statement []byte, directory witness.Directory) bool {
	signed, err := evidencebook.ParseSignedCheckpoint(statement)
	if err != nil {
		return false
	}
	_, _, results := witness.VerifyReceipts(entries, &signed, statement, directory)
	for _, r := range results {
		if r.Status == witness.StatusPass && r.Continuity != witness.ContinuityNotAsserted {
			return true
		}
	}
	return false
}

// chainAssertsContinuity is receiptsAssertContinuity for the cadence
// checkpoint a witnessed chain names.
func chainAssertsContinuity(chain map[string]interface{}, directory witness.Directory) bool {
	inner, _ := chain["cadence"].(map[string]interface{})
	cp, _ := inner["checkpoint"].(map[string]interface{})
	cose, _ := cp["cose"].(string)
	statement, err := base64.RawURLEncoding.DecodeString(cose)
	if err != nil {
		return false
	}
	// As a reader gets it: numbers as json.Number.
	raw, err := json.Marshal(inner["witnesses"])
	if err != nil {
		return false
	}
	var entries []interface{}
	if unmarshalUseNumber(raw, &entries) != nil {
		return false
	}
	return receiptsAssertContinuity(entries, statement, directory)
}

// registeredOnly is the cadence state to word for the user: a witnessed chain
// whose receipts assert no continuity is registered only. The chain itself,
// which a page is handed, is not changed.
func (s *dealSession) registeredOnly(ctx context.Context, p cli.Profile, cadence map[string]interface{}) (map[string]interface{}, error) {
	if cadence["state"] != "witnessed" {
		return cadence, nil
	}
	directory, err := pinnedWitnessDirectory(p)
	if err != nil {
		return nil, err
	}
	if chainAssertsContinuity(cadence, directory) {
		return cadence, nil
	}
	// Witnessed in part: the earlier checkpoint does not count, and the
	// current one stands at its own state.
	if rest, ok := cadence["rest"].(map[string]interface{}); ok && cadence["extent"] == "part" {
		return rest, nil
	}
	return map[string]interface{}{"state": stateRegisteredOnly, "text": registeredOnlyText}, nil
}

// copyReceiptsKey is the member of a producer state that says which of a
// copy's own receipts may be shown as witnessing it.
const copyReceiptsKey = "copy_receipts"

// copyReceipts are the receipts a copy carries that verify under the
// profile's witness and assert continuity, and, when none does, the state to
// show instead.
// Each keeps what it covers: a chain's its tick and steps, the copy's own
// checkpoint neither.
type copyReceipts struct {
	chain, own []interface{}
	state      string
}

// markCopyReceipts checks the receipts b itself carries (its own checkpoint's,
// and a witnessed chain's) against the profile's witness before any line about
// b says witnessed: a copy is read as written, by whoever wrote it (#2894). It
// returns producer, marked when some receipt does not count.
func (s *dealSession) markCopyReceipts(b, producer map[string]interface{}) (map[string]interface{}, error) {
	type carried struct {
		// earlier: the receipts cover an earlier checkpoint only, so they
		// say nothing of where the current one stands.
		fromChain, earlier bool
		checkpoint         map[string]interface{}
		entries            interface{}
	}
	var held []carried
	if chain := CadenceChainOf(b); chain != nil {
		inner, _ := chain["cadence"].(map[string]interface{})
		cp, _ := inner["checkpoint"].(map[string]interface{})
		held = append(held, carried{true, chain["extent"] == "part", cp, inner["witnesses"]})
	}
	cp, _ := b["checkpoint"].(map[string]interface{})
	held = append(held, carried{false, false, cp, cp["witnesses"]})

	var directory witness.Directory
	loaded := false
	var mark copyReceipts
	total, current, verified := 0, 0, false
	for _, h := range held {
		// As a reader gets it: numbers as json.Number.
		raw, err := json.Marshal(h.entries)
		if err != nil {
			return nil, err
		}
		var entries []interface{}
		if err := unmarshalUseNumber(raw, &entries); err != nil || len(entries) == 0 {
			continue
		}
		total += len(entries)
		if !h.earlier {
			current += len(entries)
		}
		if !loaded {
			if directory, err = pinnedWitnessDirectory(s.p); err != nil {
				return nil, err
			}
			loaded = true
		}
		cose, _ := h.checkpoint["cose"].(string)
		statement, err := base64.RawURLEncoding.DecodeString(cose)
		if err != nil {
			continue
		}
		signed, err := evidencebook.ParseSignedCheckpoint(statement)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			_, _, results := witness.VerifyReceipts([]interface{}{entry}, &signed, statement, directory)
			for _, r := range results {
				if r.Status != witness.StatusPass {
					continue
				}
				verified = verified || !h.earlier
				switch {
				case r.Continuity == witness.ContinuityNotAsserted:
				case h.fromChain:
					mark.chain = append(mark.chain, entry)
				default:
					mark.own = append(mark.own, entry)
				}
			}
		}
	}
	if total == len(mark.chain)+len(mark.own) {
		return producer, nil
	}
	switch {
	case verified:
		mark.state = stateRegisteredOnly
	case current > 0:
		mark.state = "unverified"
	}
	marked := map[string]interface{}{copyReceiptsKey: mark}
	for k, v := range producer {
		marked[k] = v
	}
	return marked, nil
}

// unmarshalUseNumber decodes raw with numbers kept as json.Number.
func unmarshalUseNumber(raw []byte, v interface{}) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(v)
}
