package deal

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	// A value the gate does not mind where it sits is not blamed: "side", a
	// word of the address, as a member name of a page that carries its bundle.
	placed := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Terms: dealTerms{Place: "88 Lakeside Court, side gate"}}}},
		{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "side"}}},
	}
	s1, w1, p1 := gateSecrets(placed)
	blamed := func(value string) string {
		page := `<p>deal</p><script>window.__BUNDLE__ = ` + value + `;</script>`
		return gateRefusedFields([]byte(page), placed, s1, w1, p1, nil)
	}
	assert.Contains(t, p1, "side")
	assert.NotContains(t, blamed(`{"side":"buyer","note":"Lakeside"}`), "message")
	assert.Contains(t, blamed(`{"note":"side"}`), "message.text")
	// A number taken off leaves the bundle JSON, so "side" as a member name
	// stays unblamed.
	numbered := append(slices.Clone(placed), sealedEvent{Event: dealEvent{Kind: "claim", Claim: &dealClaim{Text: "481516"}}})
	s5, w5, p5 := gateSecrets(numbered)
	page := []byte(`<p>deal</p><script>window.__BUNDLE__ = {"side":"buyer","price_minor":481516};</script>`)
	assert.Equal(t, "claim.text", gateRefusedFields(page, numbered, s5, w5, p5, nil))
	// More values than are tried: no field is named.
	many := slices.Clone(events)
	var text []string
	for i := range gateRefusedValuesMax + 1 {
		v := strconv.Itoa(481500 + i)
		text = append(text, v)
		many = append(many, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: v}}})
	}
	s6, w6, p6 := gateSecrets(many)
	assert.Empty(t, gateRefusedFields([]byte(strings.Join(text, " ")), many, s6, w6, p6, nil))
	// One name in two cases, in two fields: both are named.
	cased := append(events, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "tallbrook"}}})
	s4, w4, p4 := gateSecrets(cased)
	assert.Equal(t, "message.text, open.who.name", gateRefusedFields([]byte(`{"operator":"ard-tallbrook"}`), cased, s4, w4, p4, nil))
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
	assert.EqualError(t, err, "Not written: the shared copy would show a private value, recorded at open.who.name.")
	assert.True(t, isPrivateValueRefusal(err))
	assert.Equal(t, "Not written: the shared copy would show private values, recorded at message.text, open.who.name and others.",
		gateRefusedSentence("message.text, open.who.name and others"))
}

// The refusal never holds the value itself: not an ordinary one, not a short
// one, and not one that a field name repeats.
func TestARefusalNeverHoldsTheValue(t *testing.T) {
	for _, value := range []string{"Tallbrook", "Zoey", "Open", "Name", "Recorded", "Value"} {
		events := []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: value}}}}}
		err := dealPageGate([]byte(`{"a":"`+value+`"}`), events)
		require.Error(t, err, value)
		assert.True(t, isPrivateValueRefusal(err), value)
		// The words every refusal of this kind uses are not the value's.
		said := strings.ToLower(err.Error())
		if value != "Value" {
			assert.NotContains(t, said, strings.ToLower(value))
		} else {
			assert.NotContains(t, said, "open.who")
		}
	}
}
