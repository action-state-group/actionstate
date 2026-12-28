package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A refusal names the record field the value sits in, never the value.
func TestARefusalCanNameWhereThePrivateValueSits(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-1", Open: &dealOpen{Who: dealWho{Name: "Tallbrook"}}}}}
	secrets, words, placeWords := gateSecrets(events)
	named := func(page string) string {
		return gateRefusedFields([]byte(page), events, secrets, words, placeWords, nil)
	}
	assert.Equal(t, "open.who.name", named(`{"operator":"ard-tallbrook"}`))
	// A page that does not hold the value blames no field.
	assert.Empty(t, named(`{"note":"nothing here"}`))
	// A value the gate allows is not blamed.
	assert.Empty(t, gateRefusedFields([]byte(`{"a":"Tallbrook"}`), events, secrets, words, placeWords, []string{"Tallbrook"}))

	err := dealPageGate([]byte(`{"operator":"ard-tallbrook"}`), events)
	assert.ErrorContains(t, err, "(it is recorded at open.who.name)")
	assert.NotContains(t, err.Error(), "Tallbrook")
}
