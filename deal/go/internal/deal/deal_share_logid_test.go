package deal

import (
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
)

// A deal book's log id is random hex, and one that happens to hold a short
// private number does not refuse the copy, in whichever field the copy names
// the log (evidencebook#1342). The number anywhere else still refuses it.
func TestARandomLogIDThatSpellsAPrivateNumberIsNotRefused(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Kind: "disclosure", Disclosure: &dealDisclosure{
		Fields: []dealDisclosureField{{Class: "verification_code", Value: "4471"}}}}}}
	gate := func(data string) error {
		return dealShareGate([]byte(data), events, dealprofile.AudienceCounterparty)
	}
	own := "deal/ed32e91afcd611b1bef4a4471bcafa8c"
	other := "deal/0c1f7fb02156d0012de9b1744aec0d99" // 4471 backwards

	assert.NoError(t, gate(`{"log_id":"`+own+`","action_id":"`+own+`#12"}`))
	assert.NoError(t, gate(`{"book":{"received":{"log_id":"`+other+`"}}}`))
	for name, data := range map[string]string{
		"the number beside the id":       `{"log_id":"` + own + `","item":"locker 4471"}`,
		"the number after the id":        `{"action_id":"` + own + `#4471"}`,
		"hex one short of a log id":      `{"log_id":"deal/d32e91afcd611b1bef4a4471bcafa8c"}`,
		"hex that no deal/ goes before":  `{"ref":"ed32e91afcd611b1bef4a4471bcafa8c"}`,
		"a longer run after deal/":       `{"ref":"deal/ed32e91afcd611b1bef4a4471bcafa8cff"}`,
		"a longer run, number backwards": `{"ref":"` + other + `ff"}`,
	} {
		assert.Error(t, gate(data), name)
	}
}
