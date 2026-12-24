// SPDX-License-Identifier: Apache-2.0

package negotiation

import (
	"maps"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// sparrow is the laptop seller's pack, tallbrook the dock seller's, each as
// canonical bytes, with members replaced by change.
const sparrow = `{"format":"negotiation-pack/0","pack_id":"t/sparrow","pack_version":"1.0.0","salt":"00112233445566778899aabbccddeeff","seller":"sparrow",
"reads_from_buyer_card":["deals","bought","disputes_lost"],
"per_buyer":{"no_record":{"return_days":14,"restocking_fee_pct":10},"clean_record":{"return_days":30},"any_dispute_lost":{"return_days":14,"restocking_fee_pct":10}},
"bounds":{"laptop":{"price_msat":8000,"warranty_days":90,"battery_min_pct":89}},"counter_at":{"laptop":{"battery_min_pct":88}},
"max_rounds":3,"confirm_with_owner":"always","beyond_bounds":"counter","never_changes":["currency","rail","adjudicator"]}`

const tallbrook = `{"format":"negotiation-pack/0","pack_id":"t/tallbrook","pack_version":"1.0.0","salt":"ffeeddccbbaa99887766554433221100","seller":"tallbrook",
"reads_from_buyer_card":["deals","bought","disputes_lost","used_returns"],
"per_buyer":{"no_record":{"return_days":14},"clean_record":{"return_days":30},"any_dispute_lost":{"return_days":14}},
"bounds":{"dock":{"delivery_days":2,"price_msat":1500}},"max_rounds":2,"auto_agree":{"bought_min":5,"disputes_lost_max":0},
"used_returns_rule":{"min":2,"months":3,"return_days":14},"confirm_with_owner":"never","beyond_bounds":"decline","never_changes":["currency","rail","adjudicator"]}`

func packBytes(t *testing.T, doc string) []byte {
	t.Helper()
	v, err := canon.FromJSON([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	s, err := canon.JCS(v)
	if err != nil {
		t.Fatal(err)
	}
	return []byte(s)
}

func load(t *testing.T, doc string) *Pack {
	t.Helper()
	p, err := Load(packBytes(t, doc))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var laptop = map[string]int64{"price_msat": 8490, "warranty_days": 30, "battery_min_pct": 85}
var clean = Card{State: "verified", Deals: 12, Bought: 12}

func ask(p *Pack, product string, standing, asked map[string]int64) Decision {
	return p.Counter(Input{Product: product, Standing: standing, Asked: asked, Card: clean, MandateOK: true, SealedDigest: p.Digest})
}

func TestCounterNeverStatesABound(t *testing.T) {
	p := load(t, sparrow)
	for name, c := range map[string]struct {
		asked   map[string]int64
		action  string
		counter bool
		terms   map[string]int64
	}{
		"inside":               {map[string]int64{"warranty_days": 60}, "ask_owner", false, map[string]int64{"price_msat": 8490, "warranty_days": 60, "battery_min_pct": 85}},
		"past with counter_at": {map[string]int64{"warranty_days": 90, "battery_min_pct": 100}, "ask_owner", true, map[string]int64{"price_msat": 8490, "warranty_days": 90, "battery_min_pct": 88}},
		"price past":           {map[string]int64{"price_msat": 1}, "decline", false, laptop},
		"warranty past":        {map[string]int64{"warranty_days": 3650}, "decline", false, laptop},
		"one past without":     {map[string]int64{"battery_min_pct": 100, "price_msat": 1}, "decline", false, laptop},
		"unbounded term":       {map[string]int64{"delivery_days": 1}, "decline", false, laptop},
		"unknown term":         {map[string]int64{"currency": 1}, "decline", false, laptop},
		"nothing asked":        {map[string]int64{}, "decline", false, laptop},
	} {
		got := ask(p, "laptop", laptop, c.asked)
		if got.Action != c.action || got.Counter != c.counter || !maps.Equal(got.Terms, c.terms) {
			t.Error(name, got)
		}
		for _, bound := range []string{"8000", "89"} {
			if strings.Contains(got.Reason, bound) {
				t.Error(name, got.Reason)
			}
		}
	}
	if got := ask(p, "dock", laptop, map[string]int64{"warranty_days": 60}); got.Action != "decline" {
		t.Error(got)
	}
}

func TestChangingALimitChangesTheDecision(t *testing.T) {
	asked := map[string]int64{"warranty_days": 120}
	if got := ask(load(t, sparrow), "laptop", laptop, asked); got.Action != "decline" {
		t.Fatal(got)
	}
	if got := ask(load(t, strings.Replace(sparrow, `"warranty_days":90`, `"warranty_days":120`, 1)), "laptop", laptop, asked); got.Action != "ask_owner" {
		t.Fatal(got)
	}
}

func TestCounterIsNeverWorseThanTheStandingOffer(t *testing.T) {
	p := load(t, strings.Replace(sparrow, `"counter_at":{"laptop":{"battery_min_pct":88}}`, `"counter_at":{"laptop":{"battery_min_pct":80,"price_msat":9000}}`, 1))
	if got := ask(p, "laptop", laptop, map[string]int64{"battery_min_pct": 100, "warranty_days": 10}); got.Action != "decline" {
		t.Error(got)
	}
	fee := maps.Clone(laptop)
	fee["restocking_fee_pct"] = 10
	got := ask(p, "laptop", fee, map[string]int64{"price_msat": 1, "warranty_days": 60})
	if got.Action != "ask_owner" || got.Terms["price_msat"] != 8490 || got.Terms["restocking_fee_pct"] != 10 || got.Terms["warranty_days"] != 60 {
		t.Error(got)
	}
}

func TestStandingApproval(t *testing.T) {
	p := load(t, tallbrook)
	dock := map[string]int64{"price_msat": 1500, "delivery_days": 3}
	in := Input{Product: "dock", Standing: dock, Asked: map[string]int64{"delivery_days": 2}, Card: clean, MandateOK: true, SealedDigest: p.Digest}
	if got := p.Counter(in); got.Action != "agree" || got.Cites != p.Digest || got.Terms["delivery_days"] != 2 {
		t.Fatal(got)
	}
	for name, change := range map[string]func(*Input){
		"not sealed":        func(i *Input) { i.SealedDigest = "" },
		"another digest":    func(i *Input) { i.SealedDigest = strings.Repeat("0", 64) },
		"no mandate":        func(i *Input) { i.MandateOK = false },
		"too few purchases": func(i *Input) { i.Card.Bought = 4 },
		"a lost dispute":    func(i *Input) { i.Card.DisputesLost = 1 },
		"card not verified": func(i *Input) { i.Card.State = "invalid" },
		"rounds used up":    func(i *Input) { i.Rounds = 2 },
		"past the bound":    func(i *Input) { i.Asked = map[string]int64{"delivery_days": 1} },
	} {
		i := in
		change(&i)
		if got := p.Counter(i); got.Action != "decline" || !maps.Equal(got.Terms, dock) || got.Cites != "" {
			t.Error(name, got)
		}
	}
}

func TestAStandingOfferPastABoundIsNotAgreedAgain(t *testing.T) {
	p := load(t, tallbrook)
	got := ask(p, "dock", map[string]int64{"price_msat": 1000, "delivery_days": 3}, map[string]int64{"delivery_days": 2})
	if got.Action != "decline" || strings.Contains(got.Reason, "1500") {
		t.Fatal(got)
	}
}

func TestAStandingTermTheBuyerAsksToImproveNeverPassesABound(t *testing.T) {
	p := load(t, sparrow)
	standing := map[string]int64{"price_msat": 8490, "warranty_days": 30, "battery_min_pct": 90}
	if got := ask(p, "laptop", standing, map[string]int64{"battery_min_pct": 95, "warranty_days": 60}); got.Action != "decline" {
		t.Fatal(got)
	}
}

func TestPerBuyerTerms(t *testing.T) {
	p := load(t, tallbrook)
	in := Input{Kind: "offer", Card: Card{State: "verified", Deals: 7, Bought: 7, UsedReturns: 2, Months: 3}, MandateOK: true, SealedDigest: p.Digest}
	if got := p.PerBuyer(in); got.PerBuyer["return_days"] != 14 || !got.UsedReturns || got.NeedsOwner || got.Cites != p.Digest {
		t.Error(got)
	}
	in.Card.Months = 12
	if got := p.PerBuyer(in); got.PerBuyer["return_days"] != 30 || got.UsedReturns {
		t.Error(got)
	}
	in.Card = Card{State: "unavailable"}
	if got := p.PerBuyer(in); got.PerBuyer["return_days"] != 14 {
		t.Error(got)
	}
	in.MandateOK = false
	if got := p.PerBuyer(in); got.PerBuyer != nil || got.Cites != "" {
		t.Error(got)
	}
	if got := load(t, sparrow).PerBuyer(in); !got.NeedsOwner {
		t.Error(got)
	}
}

func TestLoadRefusesWhatItCannotHoldTo(t *testing.T) {
	for name, c := range map[string][2]string{
		"counter_at at the bound":    {`"battery_min_pct":88`, `"battery_min_pct":89`},
		"counter_at past it":         {`"battery_min_pct":88`, `"battery_min_pct":90`},
		"counter_at with no bound":   {`"battery_min_pct":88`, `"delivery_days":3`},
		"no salt":                    {`"salt":"00112233445566778899aabbccddeeff",`, ``},
		"a short salt":               {`00112233445566778899aabbccddeeff`, `00`},
		"an unknown member":          {`"max_rounds":3`, `"max_rounds":3,"surprise":1`},
		"a folded member name":       {`"max_rounds":3`, `"Max_rounds":3`},
		"a null":                     {`"max_rounds":3`, `"max_rounds":3,"auto_agree":null`},
		"no rounds":                  {`"max_rounds":3`, `"max_rounds":0`},
		"a missing record kind":      {`"clean_record":{"return_days":30},`, ``},
		"a bound on no term":         {`"price_msat":8000`, `"colour":8000`},
		"another format":             {`negotiation-pack/0`, `negotiation-pack/1`},
		"a fixed term left open":     {`["currency","rail","adjudicator"]`, `["currency","rail"]`},
		"a row no card has":          {`"deals","bought"`, `"returns","bought"`},
		"owner sometimes":            {`"confirm_with_owner":"always"`, `"confirm_with_owner":"sometimes"`},
		"beyond bounds haggle":       {`"beyond_bounds":"counter"`, `"beyond_bounds":"haggle"`},
		"approval with no rows read": {`"max_rounds":3`, `"max_rounds":3,"used_returns_rule":{"min":2,"months":3,"return_days":14}`},
	} {
		if !strings.Contains(sparrow, c[0]) {
			t.Fatal(name, "replaces nothing")
		}
		if _, err := Load(packBytes(t, strings.Replace(sparrow, c[0], c[1], 1))); err == nil {
			t.Error(name, "was loaded")
		}
	}
	if _, err := Load([]byte(sparrow)); err == nil {
		t.Error("bytes that are not canonical were loaded")
	}
}

func TestParseInput(t *testing.T) {
	p := load(t, sparrow)
	if _, err := p.ParseInput([]byte(`{"kind":"counter","card":{"state":"verified","deals":0,"bought":0,"disputes_lost":0},"mandate_ok":true}`)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{``, `{"kind":"offer","card":{"state":"verified","deals":1,"bought":5,"disputes_lost":null}}`,
		`{"kind":"offer","card":{"state":"verified","deals":1,"bought":5}}`, `{"kind":"offer","card":{"state":"verified","deals":1,"deals":2,"bought":1,"disputes_lost":0}}`, `{"kind":"haggle","card":{"state":"verified"}}`, `{"kind":"offer","card":{"state":"seen"}}`,
		`{"kind":"counter","asked":{"price_msat":-1},"card":{"state":"verified"}}`, `{"kind":"counter","asked":{"price_msat":1.5},"card":{"state":"verified"}}`} {
		if _, err := p.ParseInput([]byte(bad)); err == nil {
			t.Error(bad, "was read")
		}
	}
}

func TestAUsedReturnsRuleNeedsItsCounts(t *testing.T) {
	p := load(t, tallbrook)
	for _, bad := range []string{`"months":12`, `"used_returns":0`} {
		src := `{"kind":"offer","card":{"state":"verified","deals":1,"bought":5,"disputes_lost":0,` + bad + `},"mandate_ok":true}`
		if _, err := p.ParseInput([]byte(src)); err == nil {
			t.Error(src, "was read")
		}
	}
	if _, err := p.ParseInput([]byte(`{"kind":"offer","card":{"state":"verified","deals":1,"bought":5,"disputes_lost":0,"used_returns":2,"months":12},"mandate_ok":true}`)); err != nil {
		t.Fatal(err)
	}
}
