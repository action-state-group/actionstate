package deal

import (
	"strings"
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
	assert.Equal(t, "open.who.name", named(`<p>Tallbrook</p>`))
	// A value the gate does not mind where it sits is not blamed, also when
	// another one refuses the page: "side" as a member name, beside an address.
	placed := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Tallbrook"}}}},
		{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "side"}}},
	}
	s1, w1, p1 := gateSecrets(placed)
	assert.Equal(t, "open.who.name", gateRefusedFields([]byte(`{"side":"buyer","note":"Tallbrook"}`), placed, s1, w1, p1, nil))
	// A long text is not traced.
	long := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-1", Open: &dealOpen{Who: dealWho{Name: strings.Repeat("Tallbrook ", 40)}}}}}
	assert.Empty(t, gateRefusedFields([]byte(`{"a":"`+strings.Repeat("Tallbrook ", 40)+`"}`), long, secrets, words, placeWords, nil))
	// A page that does not hold the value blames no field.
	assert.Empty(t, named(`{"note":"nothing here"}`))
	// A value the gate allows is not blamed.
	assert.Empty(t, gateRefusedFields([]byte(`{"a":"Tallbrook"}`), events, secrets, words, placeWords, []string{"Tallbrook"}))

	// An allowed id beside the value changes nothing.
	noted := append(events, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "481516"}}})
	s2, w2, p2 := gateSecrets(noted)
	assert.NotContains(t, gateRefusedFields([]byte(`{"note":"ORD-481516 ard-tallbrook"}`), noted, s2, w2, p2, []string{"ORD-481516"}), "message")
	// Two values, both needed: both fields are named.
	two := append(events, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "Juniperfield"}}},
		sealedEvent{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Juniperfield"}}}})
	s3, w3, p3 := gateSecrets(two)
	assert.Equal(t, "message.text, open.who.name", gateRefusedFields([]byte(`{"a":"Tallbrook","b":"Juniperfield"}`), two, s3, w3, p3, nil))
	err := dealPageGate([]byte(`{"operator":"ard-tallbrook"}`), events)
	assert.ErrorContains(t, err, "(it is recorded at open.who.name)")
	assert.NotContains(t, err.Error(), "Tallbrook")
}
