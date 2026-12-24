package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	shopAddress  = "0x1111111111111111111111111111111111111111"
	otherAddress = "0x2222222222222222222222222222222222222222"
	mixedAddress = "0xAbCdEfabcdefABCDEFabcdefabcdefABCDEFabcd"
)

func x402Check(address string, paid ...string) dealCheckResult {
	m := &dealCounterpartyMemory{}
	for _, a := range paid {
		m.received = append(m.received, siteAddress{site: "stickers.example", address: a})
	}
	who := dealWho{Name: "Sticker Shop", Domain: "stickers.example"}
	s := dealState{who: who, legFirst: who, memory: m}
	return evaluateDeal(s, dealSnapshot{Action: "pay", Who: &dealWho{Name: who.Name, Domain: who.Domain, Payee: address}})
}

func changedWho(r dealCheckResult) []string {
	var out []string
	for _, d := range r.Differences {
		if d.Rule == "payee_or_contact_changed" {
			out = append(out, d.Text)
		}
	}
	return out
}

// The address is not compared with the shop's name; a first one is marked,
// a paid one in any case passes, and another one pauses naming the latest.
func TestAReceivingAddressIsNotTheShopsName(t *testing.T) {
	first := x402Check(shopAddress)
	assert.Empty(t, changedWho(first))
	assert.True(t, first.Receiving.FirstTime)

	again := x402Check("0xABCDEFabcdefABCDEFabcdefabcdefABCDEFABCD", mixedAddress)
	assert.Empty(t, changedWho(again))
	assert.False(t, again.Receiving.FirstTime)
	assert.Empty(t, again.Receiving.Was)

	changed := x402Check(otherAddress, mixedAddress, shopAddress)
	assert.Equal(t, []string{"Sticker Shop's receiving address changed: it was " + shopAddress + " and is now " + otherAddress +
		". Before paying, check it with the shop using contact details you already had."}, changedWho(changed))
	assert.Equal(t, "pause", changed.Verdict)
}

// Any other payee is compared as before.
func TestANamedPayeeStillPauses(t *testing.T) {
	r := x402Check("M. Torres")
	assert.Nil(t, r.Receiving)
	assert.Len(t, changedWho(r), 1)
}

// A shop paid under its name is the same shop when the check names its receiving address.
func TestAShopKeepsOneProfileValueWithAReceivingAddress(t *testing.T) {
	s := &dealSession{secret: []byte("0123456789abcdef0123456789abcdef")}
	byName, err := s.counterpartyProfileStep(dealSnapshot{Who: &dealWho{Payee: "Sticker Shop"}}, "")
	require.NoError(t, err)
	byAddress, err := s.counterpartyProfileStep(dealSnapshot{Who: &dealWho{Payee: shopAddress}}, "Sticker Shop")
	require.NoError(t, err)
	assert.Equal(t, byName, byAddress)
}
