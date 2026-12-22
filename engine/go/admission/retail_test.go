package admission

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// admission-retail@1 (evidencebook#1715): the decision cases of
// docs/design/retail-rules-pack.md section 10, which the Rust port decides
// the same (tests/admission.rs retail_fixtures).
func TestRetailFixtures(t *testing.T) {
	checkPackFixtures(t, vectorDir+"/admission-retail-1.0.0")
}

func retailCase(t *testing.T, name string) (*Pack, Inputs) {
	t.Helper()
	dir := filepath.Join(vectorDir, "admission-retail-1.0.0")
	src, err := os.ReadFile(filepath.Join(dir, "pack-definition.json"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(src)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Cases []vectorCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	for _, c := range set.Cases {
		if c.Case == name {
			return p, decodeInput(t, c.Input)
		}
	}
	t.Fatalf("no case %s", name)
	return nil, Inputs{}
}

// Under a pack with an on_unread no_card row the decision records whether a
// card was received, and a card row recorded for no card lowers no tier;
// under any other pack the block carries no card_received.
func TestRetailCardReceived(t *testing.T) {
	for _, c := range []struct {
		name     string
		received bool
	}{
		{"card-40-within-limit-no-card-goes", false},
		{"card-refused-goes", false},
		{"card-unanswered-goes", false},
		{"card-verifies-goes", true},
		{"card-fails-verification-40-is-not-admitted", true},
		{"free-deal-goes-at-t0", true},
	} {
		p, in := retailCase(t, c.name)
		d := Evaluate(p, in)
		if d.CardReceived == nil || *d.CardReceived != c.received {
			t.Errorf("%s: card_received %v, want %v", c.name, d.CardReceived, c.received)
		}
		block, err := canon.JCS(d.Block())
		if err != nil {
			t.Fatal(err)
		}
		if want := `"card_received":` + map[bool]string{true: "true", false: "false"}[c.received]; !strings.Contains(block, want) {
			t.Errorf("%s: the block lacks %s: %s", c.name, want, block)
		}
	}
	p, in := retailCase(t, "card-40-within-limit-no-card-goes")
	// A card state the evaluator does not know counts as received: the card
	// rows limit, never recorded as no card.
	in.Card.State = "invalid"
	if d := Evaluate(p, in); d.Verdict != LIMIT || d.Tier != "T0" || d.CardReceived == nil || !*d.CardReceived {
		t.Errorf("an unknown card state: %s at %s, card_received %v; want LIMIT at T0, true", d.Verdict, d.Tier, d.CardReceived)
	}
	in.Card.State = ""
	d := Evaluate(p, in)
	for _, r := range d.Rows {
		if r.Row == "card-verified" || r.Row == "card-fresh" || r.Row == "disputes-against" {
			if r.Result != NotRead || r.Effect != "none" {
				t.Errorf("%s: %s with effect %s, want not_read with none", r.Row, r.Result, r.Effect)
			}
		}
	}

	base := loadPacks(t, []string{"packs/ladder.json"})[0]
	d = Evaluate(base, Inputs{Amount: "500", Currency: "sat"})
	if d.CardReceived != nil {
		t.Errorf("a pack with no no_card row: card_received %v", *d.CardReceived)
	}
	if block, _ := canon.JCS(d.Block()); strings.Contains(block, "card_received") {
		t.Errorf("a pack with no no_card row writes card_received: %s", block)
	}
}

// Under the retail pack only GO admits a priced deal: no LIMIT tier there
// holds one (above_tier included), so an x-deal-v1 agreement cites only a
// GO's admit. A free deal sits in T0, where a LIMIT also admits it.
func TestRetailAdmitsDeal(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(vectorDir, "admission-retail-1.0.0", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Cases []vectorCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	for _, c := range set.Cases {
		p, in := retailCase(t, c.Case)
		if in.Amount == "0" {
			continue
		}
		if d := Evaluate(p, in); d.AdmitsDeal != (c.Expected.Verdict == GO) {
			t.Errorf("%s: %s admits %v", c.Case, d.Verdict, d.AdmitsDeal)
		}
	}
}

func TestRefundableCard(t *testing.T) {
	s := func(v string) *string { return &v }
	b := func(v bool) *bool { return &v }
	for _, c := range []struct {
		pay        Payment
		card, read bool
	}{
		{Payment{Rail: s("card"), Refundable: b(true)}, true, true},
		{Payment{Rail: s("card"), Refundable: b(false)}, false, true},
		{Payment{Rail: s("lightning"), Refundable: b(true)}, false, true},
		{Payment{Rail: s("lightning")}, false, true},
		{Payment{Refundable: b(false)}, false, true},
		{Payment{Rail: s("card")}, false, false},
		{Payment{Refundable: b(true)}, false, false},
		{Payment{}, false, false},
		// A rail token is compared exactly: no case folding or prefix.
		{Payment{Rail: s("Card"), Refundable: b(true)}, false, true},
		{Payment{Rail: s("card.visa"), Refundable: b(true)}, false, true},
	} {
		if card, read := refundableCard(c.pay); card != c.card || read != c.read {
			t.Errorf("%+v: got (%v, %v), want (%v, %v)", c.pay, card, read, c.card, c.read)
		}
	}
}

func TestWithinBuyerLimit(t *testing.T) {
	accept := map[string]Unit{"USD": {Band: "USD"}, "EUR": {Band: "EUR"}, "BTC": {Band: "sat", Scale: 8}}
	for _, c := range []struct {
		amount, currency string
		limit            *BuyerLimit
		within, read     bool
	}{
		{"40", "USD", &BuyerLimit{"50", "USD"}, true, true},
		{"40", "USD", &BuyerLimit{"40.00", "USD"}, true, true},
		{"40.01", "USD", &BuyerLimit{"40", "USD"}, false, true},
		{"0.00009999", "BTC", &BuyerLimit{"0.0001", "BTC"}, true, true},
		// Never converted: another currency is not within, whatever its amount.
		{"40", "USD", &BuyerLimit{"5000", "EUR"}, false, true},
		{"40", "USD", nil, false, false},
		// A limit or amount that does not read is not read, never a pass.
		{"40", "USD", &BuyerLimit{"5e3", "USD"}, false, false},
		{"", "USD", &BuyerLimit{"50", "USD"}, false, false},
		{"40", "XAU", &BuyerLimit{"50", "XAU"}, false, false},
	} {
		in := Inputs{Amount: c.amount, Currency: c.currency, BuyerLimit: c.limit}
		if within, read := withinBuyerLimit(in, accept); within != c.within || read != c.read {
			t.Errorf("%s %s under %+v: got (%v, %v), want (%v, %v)", c.amount, c.currency, c.limit, within, read, c.within, c.read)
		}
	}
}

func TestDecodeInputsDeal(t *testing.T) {
	in, err := DecodeInputs([]byte(`{"payment":{"rail":"card","refundable":true},"buyer_limit":{"amount":"50","currency":"USD"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if in.Payment.Rail == nil || *in.Payment.Rail != "card" || in.Payment.Refundable == nil || !*in.Payment.Refundable {
		t.Errorf("payment %+v", in.Payment)
	}
	if in.BuyerLimit == nil || *in.BuyerLimit != (BuyerLimit{"50", "USD"}) {
		t.Errorf("buyer_limit %+v", in.BuyerLimit)
	}
	for _, raw := range []string{`{}`, `{"payment":{},"buyer_limit":null}`} {
		in, err := DecodeInputs([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if in.Payment.Rail != nil || in.Payment.Refundable != nil || in.BuyerLimit != nil {
			t.Errorf("%s: %+v %+v", raw, in.Payment, in.BuyerLimit)
		}
	}
	// A misspelt member is refused, never read as not recorded.
	for _, raw := range []string{`{"payment":{"refundible":true}}`, `{"buyer_limit":{"amount":"5","cur":"USD"}}`} {
		if _, err := DecodeInputs([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", raw)
		}
	}
}
