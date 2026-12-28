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
	// A page that is not JSON is read whole.
	assert.Equal(t, "open.who.name", named(`<p>Tallbrook</p>`))
	// A member's name is not a value of the page.
	assert.Empty(t, named(`{"Tallbrook":"buyer"}`))
	// An allowed id is taken out of a value as it is written.
	noted := append(events, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "481516"}}})
	s2, w2, p2 := gateSecrets(noted)
	assert.NotContains(t, gateRefusedFields([]byte(`{"order":"ORD-481516","operator":"ard-tallbrook"}`), noted, s2, w2, p2, []string{"ORD-481516"}), "message")
	// Nor when folding would break the JSON.
	assert.Empty(t, named(`{"Tallbrook":"buyer","note":"15%22"}`))
	// Nor in a page that carries its bundle as a script.
	bundle := func(value string) string {
		return `<p>deal</p><script>window.__BUNDLE__ = ` + value + `;</script>`
	}
	assert.Empty(t, named(bundle(`{"Tallbrook":"buyer"}`)))
	assert.Equal(t, "open.who.name", named(bundle(`{"note":"Tallbrook"}`)))
	// A long text is not traced.
	long := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-1", Open: &dealOpen{Who: dealWho{Name: strings.Repeat("Tallbrook ", 40)}}}}}
	assert.Empty(t, gateRefusedFields([]byte(`{"a":"`+strings.Repeat("Tallbrook ", 40)+`"}`), long, secrets, words, placeWords, nil))
	// A page that does not hold the value blames no field.
	assert.Empty(t, named(`{"note":"nothing here"}`))
	// A value the gate allows is not blamed.
	assert.Empty(t, gateRefusedFields([]byte(`{"a":"Tallbrook"}`), events, secrets, words, placeWords, []string{"Tallbrook"}))

	err := dealPageGate([]byte(`{"operator":"ard-tallbrook"}`), events)
	assert.ErrorContains(t, err, "(it is recorded at open.who.name)")
	assert.NotContains(t, err.Error(), "Tallbrook")
}
