// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"fmt"
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
)

// ChangesDetails is the test the authorization applies to each journal record
// between a check and its act: the five kinds match, and others do not.
func TestChangesDetailsMatchesTheFiveKinds(t *testing.T) {
	rec := func(recordType string, body Body, cp bool) Record {
		b := Block{RecordType: recordType}
		if cp {
			b.Counterparty = &dealprofile.Counterparty{}
		}
		return Record{Block: b, Body: body}
	}
	for name, c := range map[string]struct {
		r    Record
		want bool
	}{
		"detail_change":                    {rec(TypeDetailChange, nil, false), true},
		"message naming the counterparty":  {rec(TypeMessage, nil, true), true},
		"message":                          {rec(TypeMessage, nil, false), false},
		"evidence with facts":              {rec(TypeEvidence, &dealprofile.EvidenceBody{CounterpartyFacts: &dealprofile.CounterpartyFacts{}}, false), true},
		"evidence":                         {rec(TypeEvidence, &dealprofile.EvidenceBody{Source: "rail"}, false), false},
		"evidence naming the counterparty": {rec(TypeEvidence, &dealprofile.EvidenceBody{Source: "rail"}, true), true},
		"intent starting a leg":            {rec(TypeIntent, &IntentBody{IntentBody: dealprofile.IntentBody{}}, true), true},
		"intent picking the item":          {rec(TypeIntent, &IntentBody{IntentBody: dealprofile.IntentBody{Move: "pick", Asked: &dealprofile.Terms{Item: "lamp"}}}, false), true},
		"intent":                           {rec(TypeIntent, &IntentBody{IntentBody: dealprofile.IntentBody{}}, false), false},
		"intent with an item, no move":     {rec(TypeIntent, &IntentBody{IntentBody: dealprofile.IntentBody{Asked: &dealprofile.Terms{Item: "lamp"}}}, false), false},
		"chose":                            {rec(TypeAgentMove, &dealprofile.AgentMoveBody{Move: "chose"}, false), true},
		"agent_move with no body":          {rec(TypeAgentMove, nil, false), false},
		"searched":                         {rec(TypeAgentMove, &dealprofile.AgentMoveBody{Move: "searched"}, false), false},
		"check":                            {rec(TypeCheck, nil, false), false},
	} {
		assert.Equal(t, c.want, ChangesDetails(c.r), name)
	}
}

// A new pick by place is checked against the latest options step when it is
// sealed; a journal that lacks the list is replayed without that check.
func TestCheckNewPickReadsTheLatestOptionsStep(t *testing.T) {
	flow := func(shown int, place int64) []Record {
		f := &authFlow{t: t}
		f.intent("pay")
		items := make([]dealprofile.AgentMoveBodyOptionsItem, shown)
		for i := range items {
			items[i] = dealprofile.AgentMoveBodyOptionsItem{ItemCommitment: label(fmt.Sprint("option ", i))}
		}
		found := int64(shown)
		if shown > 0 {
			f.seal(TypeAgentMove, true, &dealprofile.AgentMoveBody{Move: "options", Options: items, Found: &found})
		}
		f.seal(TypeIntent, false, &IntentBody{IntentBody: dealprofile.IntentBody{VerbatimCommitment: label("pick"), Move: "picked", AskedOption: place}})
		return f.journal
	}
	assert.NoError(t, CheckNewPick(flow(2, 2)), "a place the list shows")
	assert.Error(t, CheckNewPick(flow(2, 3)), "a place beyond the list")
	assert.Error(t, CheckNewPick(flow(0, 1)), "no list held")
	assert.NoError(t, CheckNewPick(nil))
}
