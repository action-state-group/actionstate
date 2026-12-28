package guard

import (
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

// r20: a purchase that records no rail is asked about (missing_fact: ask).
func TestAPurchaseWithNoRailAsks(t *testing.T) {
	p, err := pack.LoadEveryday040()
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEngine(p)
	if err != nil {
		t.Fatal(err)
	}
	a, err := DecodeAction(strings.NewReader(`{"operator":"op","developer":"dev","action_type":"purchase.make","action_class":"money.purchase","action_id":"a/1",
		"verb":"pay","timestamp":"2026-10-31T12:00:00Z","amount_minor":1000,"currency":"USD","target":"shop/acme"}`))
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.Check(a, MemoryHistory{})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range e.Report(a, d).Rules {
		if r.Rule == "r20-payment-method-or-destination-changed" {
			if r.Disposition != "ask" {
				t.Fatalf("%+v", r)
			}
			return
		}
	}
	t.Fatal("no r20 rule")
}
