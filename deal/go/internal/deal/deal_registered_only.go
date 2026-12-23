package deal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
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
	signed, err := witness.ParseSignedCheckpoint(statement)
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
	return map[string]interface{}{"state": stateRegisteredOnly, "text": registeredOnlyText}, nil
}

// unmarshalUseNumber decodes raw with numbers kept as json.Number.
func unmarshalUseNumber(raw []byte, v interface{}) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(v)
}
