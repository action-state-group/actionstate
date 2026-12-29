package dealprofile

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixedRecords pins what Record.MarshalJSON writes and refuses for every body
// type (actionstate#4053). The expected values were written by
// actionstate/v0.51.0: set PIN_PRINT=1 to print what this code writes.
func pin(t *testing.T, name, got string) {
	t.Helper()
	if os.Getenv("PIN_PRINT") != "" {
		fmt.Printf("PIN\t%q: %q,\n", name, got)
	}
	assert.Equal(t, fixedRecords[name], got, name)
}

func marshalled(r Record) string {
	raw, err := json.Marshal(r)
	if err != nil {
		return "error: " + err.Error()
	}
	return string(raw)
}

// Every body type, as a pointer, a value and a nil pointer, on its own record
// type and on another.
func TestFixedBytesOfARecordOfEveryBody(t *testing.T) {
	bodies := []struct{ pointer, value, none Body }{
		{&IntentBody{}, IntentBody{}, (*IntentBody)(nil)},
		{&BaselineBody{}, BaselineBody{}, (*BaselineBody)(nil)},
		{&MessageBody{}, MessageBody{}, (*MessageBody)(nil)},
		{&Claim{}, Claim{}, (*Claim)(nil)},
		{&EvidenceBody{}, EvidenceBody{}, (*EvidenceBody)(nil)},
		{&DetailChangeBody{}, DetailChangeBody{}, (*DetailChangeBody)(nil)},
		{&CheckBody{}, CheckBody{}, (*CheckBody)(nil)},
		{&VerdictBody{}, VerdictBody{}, (*VerdictBody)(nil)},
		{&ApprovalBody{}, ApprovalBody{}, (*ApprovalBody)(nil)},
		{&ActionBody{}, ActionBody{}, (*ActionBody)(nil)},
		{&OutcomeBody{}, OutcomeBody{}, (*OutcomeBody)(nil)},
		{&CloseBody{}, CloseBody{}, (*CloseBody)(nil)},
		{&DisclosureBody{}, DisclosureBody{}, (*DisclosureBody)(nil)},
		{&SaleBody{}, SaleBody{}, (*SaleBody)(nil)},
		{&CounterpartyProfileBody{}, CounterpartyProfileBody{}, (*CounterpartyProfileBody)(nil)},
		{&ThreadBody{}, ThreadBody{}, (*ThreadBody)(nil)},
		{&RulesVerdictBody{}, RulesVerdictBody{}, (*RulesVerdictBody)(nil)},
		{&OutcomeNoteBody{}, OutcomeNoteBody{}, (*OutcomeNoteBody)(nil)},
		{&ClaimAuthorityBody{}, ClaimAuthorityBody{}, (*ClaimAuthorityBody)(nil)},
		{&ThreadOpenedBody{}, ThreadOpenedBody{}, (*ThreadOpenedBody)(nil)},
		{&SaleCutBody{}, SaleCutBody{}, (*SaleCutBody)(nil)},
		{&SaleCloseBody{}, SaleCloseBody{}, (*SaleCloseBody)(nil)},
		{&SaleUnpostBody{}, SaleUnpostBody{}, (*SaleUnpostBody)(nil)},
		{&AgentMoveBody{}, AgentMoveBody{}, (*AgentMoveBody)(nil)},
	}
	require.Len(t, bodies, len(RecordTypes()), "every record type has a body here")
	for _, b := range bodies {
		rt := b.value.RecordType()
		for _, c := range []struct {
			form string
			body Body
		}{{"pointer", b.pointer}, {"value", b.value}, {"nil pointer", b.none}} {
			pin(t, rt+" "+c.form, marshalled(Record{Block: Block{Profile: Profile, RecordType: rt, Seq: 1}, Body: c.body, CounterpartyClass: "x"}))
			pin(t, rt+" "+c.form+" on another type", marshalled(Record{Block: Block{RecordType: "deal_note"}, Body: c.body}))
		}
	}
	pin(t, "no body", marshalled(Record{Block: Block{RecordType: TypeClose}}))
}

// A nil pointer to a type of another package that embeds a body type is no
// body either.
type embedded struct{ CheckBody }

func TestANilPointerToAnEmbeddingBodyIsNoBody(t *testing.T) {
	_, err := json.Marshal(Record{Block: Block{RecordType: TypeCheck}, Body: (*embedded)(nil)})
	assert.ErrorContains(t, err, "has no body")
}

// A body that embeds a body type and writes itself as null is still a body.
type writesNull struct{ CheckBody }

func (writesNull) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

func TestABodyThatWritesNullIsABody(t *testing.T) {
	got, err := json.Marshal(Record{Block: Block{RecordType: TypeCheck}, Body: &writesNull{}})
	require.NoError(t, err)
	assert.Contains(t, string(got), `"body":null`)
}

// A body holding itself, outside its JSON, is written without being walked.
type holdsItself struct {
	CheckBody
	Self cycle `json:"-"`
}

type cycle map[string]cycle

func TestABodyThatHoldsItselfIsWritten(t *testing.T) {
	self := cycle{}
	self["self"] = self
	_, err := json.Marshal(Record{Block: Block{RecordType: TypeCheck}, Body: holdsItself{Self: self}})
	require.NoError(t, err)
}

// A record the rules cannot read is a refusal, not a panic: the text for a
// seq that is no number, one that is no integer, and none.
func TestFixedRefusalsOfARecordTheChainRulesCannotRead(t *testing.T) {
	for name, record := range map[string]string{
		"no number":  `{"x-deal-v0":{"record_type":"baseline","seq":"one"},"body":{}}`,
		"no integer": `{"x-deal-v0":{"record_type":"baseline","seq":1.5},"body":{}}`,
		"no seq":     `{"x-deal-v0":{"record_type":"baseline"},"body":{}}`,
	} {
		err := CheckChain([]any{[]byte(record)})
		var refused *StageError
		require.ErrorAs(t, err, &refused, name)
		assert.Equal(t, StageChain, refused.Stage, name)
		pin(t, "chain "+name, fmt.Sprint(err))
	}
}

var fixedRecords = map[string]string{
	"chain no integer":                                 "[chain] a record the chain rules cannot read: float at $.x-deal-v0.seq: §5.1 forbids floating-point values in digest-bearing fields",
	"chain no number":                                  "[chain] a record the chain rules cannot read: one is not a number",
	"chain no seq":                                     "[chain] a record the chain rules cannot read: <nil> is not a number",
	"intent pointer":                                   "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"intent\",\"seq\":1,\"at\":\"\"},\"body\":{\"verbatim_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"intent pointer on another type":                   "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: intent body on a deal_note record",
	"intent value":                                     "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"intent\",\"seq\":1,\"at\":\"\"},\"body\":{\"verbatim_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"intent value on another type":                     "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: intent body on a deal_note record",
	"intent nil pointer":                               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a intent record has no body",
	"intent nil pointer on another type":               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"baseline pointer":                                 "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"baseline\",\"seq\":1,\"at\":\"\"},\"body\":{\"deal_type\":\"\",\"intent\":{\"verbatim_commitment\":\"\"},\"terms\":{}},\"counterparty_class\":\"x\"}",
	"baseline pointer on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: baseline body on a deal_note record",
	"baseline value":                                   "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"baseline\",\"seq\":1,\"at\":\"\"},\"body\":{\"deal_type\":\"\",\"intent\":{\"verbatim_commitment\":\"\"},\"terms\":{}},\"counterparty_class\":\"x\"}",
	"baseline value on another type":                   "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: baseline body on a deal_note record",
	"baseline nil pointer":                             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a baseline record has no body",
	"baseline nil pointer on another type":             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"message pointer":                                  "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"message\",\"seq\":1,\"at\":\"\"},\"body\":{\"from\":\"\",\"content_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"message pointer on another type":                  "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: message body on a deal_note record",
	"message value":                                    "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"message\",\"seq\":1,\"at\":\"\"},\"body\":{\"from\":\"\",\"content_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"message value on another type":                    "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: message body on a deal_note record",
	"message nil pointer":                              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a message record has no body",
	"message nil pointer on another type":              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"claim pointer":                                    "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"claim\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"claim pointer on another type":                    "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: claim body on a deal_note record",
	"claim value":                                      "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"claim\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"claim value on another type":                      "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: claim body on a deal_note record",
	"claim nil pointer":                                "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a claim record has no body",
	"claim nil pointer on another type":                "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"evidence pointer":                                 "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"evidence\",\"seq\":1,\"at\":\"\"},\"body\":{\"source\":\"\",\"verified\":false},\"counterparty_class\":\"x\"}",
	"evidence pointer on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: evidence body on a deal_note record",
	"evidence value":                                   "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"evidence\",\"seq\":1,\"at\":\"\"},\"body\":{\"source\":\"\",\"verified\":false},\"counterparty_class\":\"x\"}",
	"evidence value on another type":                   "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: evidence body on a deal_note record",
	"evidence nil pointer":                             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a evidence record has no body",
	"evidence nil pointer on another type":             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"detail_change pointer":                            "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"detail_change\",\"seq\":1,\"at\":\"\"},\"body\":{\"source\":\"\",\"changed\":null},\"counterparty_class\":\"x\"}",
	"detail_change pointer on another type":            "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: detail_change body on a deal_note record",
	"detail_change value":                              "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"detail_change\",\"seq\":1,\"at\":\"\"},\"body\":{\"source\":\"\",\"changed\":null},\"counterparty_class\":\"x\"}",
	"detail_change value on another type":              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: detail_change body on a deal_note record",
	"detail_change nil pointer":                        "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a detail_change record has no body",
	"detail_change nil pointer on another type":        "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"check pointer":                                    "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"check\",\"seq\":1,\"at\":\"\"},\"body\":{\"action\":\"\"},\"counterparty_class\":\"x\"}",
	"check pointer on another type":                    "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: check body on a deal_note record",
	"check value":                                      "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"check\",\"seq\":1,\"at\":\"\"},\"body\":{\"action\":\"\"},\"counterparty_class\":\"x\"}",
	"check value on another type":                      "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: check body on a deal_note record",
	"check nil pointer":                                "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a check record has no body",
	"check nil pointer on another type":                "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"verdict pointer":                                  "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"verdict\",\"seq\":1,\"at\":\"\"},\"body\":{\"result\":\"\",\"differences\":null,\"options\":null},\"counterparty_class\":\"x\"}",
	"verdict pointer on another type":                  "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: verdict body on a deal_note record",
	"verdict value":                                    "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"verdict\",\"seq\":1,\"at\":\"\"},\"body\":{\"result\":\"\",\"differences\":null,\"options\":null},\"counterparty_class\":\"x\"}",
	"verdict value on another type":                    "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: verdict body on a deal_note record",
	"verdict nil pointer":                              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a verdict record has no body",
	"verdict nil pointer on another type":              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"approval pointer":                                 "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"approval\",\"seq\":1,\"at\":\"\"},\"body\":{\"choice\":\"\",\"proceed\":false,\"approver\":\"\"},\"counterparty_class\":\"x\"}",
	"approval pointer on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: approval body on a deal_note record",
	"approval value":                                   "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"approval\",\"seq\":1,\"at\":\"\"},\"body\":{\"choice\":\"\",\"proceed\":false,\"approver\":\"\"},\"counterparty_class\":\"x\"}",
	"approval value on another type":                   "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: approval body on a deal_note record",
	"approval nil pointer":                             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a approval record has no body",
	"approval nil pointer on another type":             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"action pointer":                                   "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"action\",\"seq\":1,\"at\":\"\"},\"body\":{\"action\":\"\"},\"counterparty_class\":\"x\"}",
	"action pointer on another type":                   "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: action body on a deal_note record",
	"action value":                                     "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"action\",\"seq\":1,\"at\":\"\"},\"body\":{\"action\":\"\"},\"counterparty_class\":\"x\"}",
	"action value on another type":                     "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: action body on a deal_note record",
	"action nil pointer":                               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a action record has no body",
	"action nil pointer on another type":               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"outcome pointer":                                  "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"outcome\",\"seq\":1,\"at\":\"\"},\"body\":{\"status\":\"\",\"outcome\":\"\",\"differences\":null},\"counterparty_class\":\"x\"}",
	"outcome pointer on another type":                  "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: outcome body on a deal_note record",
	"outcome value":                                    "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"outcome\",\"seq\":1,\"at\":\"\"},\"body\":{\"status\":\"\",\"outcome\":\"\",\"differences\":null},\"counterparty_class\":\"x\"}",
	"outcome value on another type":                    "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: outcome body on a deal_note record",
	"outcome nil pointer":                              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a outcome record has no body",
	"outcome nil pointer on another type":              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"close pointer":                                    "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"close\",\"seq\":1,\"at\":\"\"},\"body\":{\"outcome\":\"\",\"unchecked_actions\":0},\"counterparty_class\":\"x\"}",
	"close pointer on another type":                    "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: close body on a deal_note record",
	"close value":                                      "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"close\",\"seq\":1,\"at\":\"\"},\"body\":{\"outcome\":\"\",\"unchecked_actions\":0},\"counterparty_class\":\"x\"}",
	"close value on another type":                      "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: close body on a deal_note record",
	"close nil pointer":                                "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a close record has no body",
	"close nil pointer on another type":                "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"disclosure pointer":                               "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"disclosure\",\"seq\":1,\"at\":\"\"},\"body\":{\"to\":\"\",\"fields\":null,\"authority\":\"\"},\"counterparty_class\":\"x\"}",
	"disclosure pointer on another type":               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: disclosure body on a deal_note record",
	"disclosure value":                                 "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"disclosure\",\"seq\":1,\"at\":\"\"},\"body\":{\"to\":\"\",\"fields\":null,\"authority\":\"\"},\"counterparty_class\":\"x\"}",
	"disclosure value on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: disclosure body on a deal_note record",
	"disclosure nil pointer":                           "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a disclosure record has no body",
	"disclosure nil pointer on another type":           "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"sale pointer":                                     "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale\",\"seq\":1,\"at\":\"\"},\"body\":{\"deal_type\":\"\",\"intent\":{\"verbatim_commitment\":\"\"},\"terms\":{},\"recourse\":{},\"item_ref_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"sale pointer on another type":                     "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale body on a deal_note record",
	"sale value":                                       "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale\",\"seq\":1,\"at\":\"\"},\"body\":{\"deal_type\":\"\",\"intent\":{\"verbatim_commitment\":\"\"},\"terms\":{},\"recourse\":{},\"item_ref_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"sale value on another type":                       "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale body on a deal_note record",
	"sale nil pointer":                                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a sale record has no body",
	"sale nil pointer on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"counterparty_profile pointer":                     "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"counterparty_profile\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"counterparty_profile pointer on another type":     "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: counterparty_profile body on a deal_note record",
	"counterparty_profile value":                       "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"counterparty_profile\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"counterparty_profile value on another type":       "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: counterparty_profile body on a deal_note record",
	"counterparty_profile nil pointer":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a counterparty_profile record has no body",
	"counterparty_profile nil pointer on another type": "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"thread pointer":                                   "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"thread\",\"seq\":1,\"at\":\"\"},\"body\":{\"thread_ref_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"thread pointer on another type":                   "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: thread body on a deal_note record",
	"thread value":                                     "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"thread\",\"seq\":1,\"at\":\"\"},\"body\":{\"thread_ref_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"thread value on another type":                     "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: thread body on a deal_note record",
	"thread nil pointer":                               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a thread record has no body",
	"thread nil pointer on another type":               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"thread_opened pointer":                            "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"thread_opened\",\"seq\":1,\"at\":\"\"},\"body\":{\"task_authority_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"thread_opened pointer on another type":            "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: thread_opened body on a deal_note record",
	"thread_opened value":                              "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"thread_opened\",\"seq\":1,\"at\":\"\"},\"body\":{\"task_authority_commitment\":\"\"},\"counterparty_class\":\"x\"}",
	"thread_opened value on another type":              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: thread_opened body on a deal_note record",
	"thread_opened nil pointer":                        "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a thread_opened record has no body",
	"thread_opened nil pointer on another type":        "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"sale_cut pointer":                                 "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale_cut\",\"seq\":1,\"at\":\"\"},\"body\":{\"thread_heads\":null},\"counterparty_class\":\"x\"}",
	"sale_cut pointer on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale_cut body on a deal_note record",
	"sale_cut value":                                   "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale_cut\",\"seq\":1,\"at\":\"\"},\"body\":{\"thread_heads\":null},\"counterparty_class\":\"x\"}",
	"sale_cut value on another type":                   "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale_cut body on a deal_note record",
	"sale_cut nil pointer":                             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a sale_cut record has no body",
	"sale_cut nil pointer on another type":             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"sale_close pointer":                               "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale_close\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"sale_close pointer on another type":               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale_close body on a deal_note record",
	"sale_close value":                                 "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale_close\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"sale_close value on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale_close body on a deal_note record",
	"sale_close nil pointer":                           "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a sale_close record has no body",
	"sale_close nil pointer on another type":           "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"sale_unpost pointer":                              "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale_unpost\",\"seq\":1,\"at\":\"\"},\"body\":{\"platform\":\"\"},\"counterparty_class\":\"x\"}",
	"sale_unpost pointer on another type":              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale_unpost body on a deal_note record",
	"sale_unpost value":                                "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"sale_unpost\",\"seq\":1,\"at\":\"\"},\"body\":{\"platform\":\"\"},\"counterparty_class\":\"x\"}",
	"sale_unpost value on another type":                "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: sale_unpost body on a deal_note record",
	"sale_unpost nil pointer":                          "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a sale_unpost record has no body",
	"sale_unpost nil pointer on another type":          "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"agent_move pointer":                               "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"agent_move\",\"seq\":1,\"at\":\"\"},\"body\":{\"move\":\"\"},\"counterparty_class\":\"x\"}",
	"agent_move pointer on another type":               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: agent_move body on a deal_note record",
	"agent_move value":                                 "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"agent_move\",\"seq\":1,\"at\":\"\"},\"body\":{\"move\":\"\"},\"counterparty_class\":\"x\"}",
	"agent_move value on another type":                 "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: agent_move body on a deal_note record",
	"agent_move nil pointer":                           "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a agent_move record has no body",
	"agent_move nil pointer on another type":           "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"rules_verdict pointer":                            "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"rules_verdict\",\"seq\":1,\"at\":\"\"},\"body\":{\"word\":\"\",\"pack_digest\":\"\"},\"counterparty_class\":\"x\"}",
	"rules_verdict pointer on another type":            "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: rules_verdict body on a deal_note record",
	"rules_verdict value":                              "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"rules_verdict\",\"seq\":1,\"at\":\"\"},\"body\":{\"word\":\"\",\"pack_digest\":\"\"},\"counterparty_class\":\"x\"}",
	"rules_verdict value on another type":              "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: rules_verdict body on a deal_note record",
	"rules_verdict nil pointer":                        "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a rules_verdict record has no body",
	"rules_verdict nil pointer on another type":        "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"outcome_note pointer":                             "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"outcome_note\",\"seq\":1,\"at\":\"\"},\"body\":{\"outcome\":\"\",\"reason\":\"\"},\"counterparty_class\":\"x\"}",
	"outcome_note pointer on another type":             "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: outcome_note body on a deal_note record",
	"outcome_note value":                               "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"outcome_note\",\"seq\":1,\"at\":\"\"},\"body\":{\"outcome\":\"\",\"reason\":\"\"},\"counterparty_class\":\"x\"}",
	"outcome_note value on another type":               "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: outcome_note body on a deal_note record",
	"outcome_note nil pointer":                         "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a outcome_note record has no body",
	"outcome_note nil pointer on another type":         "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"claim_authority pointer":                          "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"claim_authority\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"claim_authority pointer on another type":          "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: claim_authority body on a deal_note record",
	"claim_authority value":                            "{\"x-deal-v0\":{\"profile\":\"x-deal-v0\",\"canonicalization\":\"\",\"deal_id\":\"\",\"record_type\":\"claim_authority\",\"seq\":1,\"at\":\"\"},\"body\":{},\"counterparty_class\":\"x\"}",
	"claim_authority value on another type":            "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: claim_authority body on a deal_note record",
	"claim_authority nil pointer":                      "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a claim_authority record has no body",
	"claim_authority nil pointer on another type":      "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a deal_note record has no body",
	"no body": "error: json: error calling MarshalJSON for type *dealprofile.Record: dealprofile: a close record has no body",
}
