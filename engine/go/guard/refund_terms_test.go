package guard

import (
	"encoding/json"
	"testing"
)

// refundability/1.2.0 and checkout_domain/1.0.0. Python twins:
// engine/python/tests/test_refundability_v1_2.py, test_checkout_domain.py.
func TestTheNewRefundTerms(t *testing.T) {
	hours := 24
	c := refundConfig{ActionClasses: []string{"money.purchase", "money.transfer"}, MinCancelHours: &hours,
		Large: &largeConfig{ActionClasses: []string{"money.purchase"}, Minor: 20000, Currency: "USD"}}
	base := func(change func(*Action)) Result {
		class := "money.purchase"
		a := Action{ActionClass: &class, Timestamp: "2026-10-31T12:00:00Z", AmountMinor: ptr(int64(1000)),
			Currency: ptr("USD"), Refundable: ptr(true)}
		change(&a)
		return checkRefundability(a, c).Result
	}
	for name, tc := range map[string]struct {
		change func(*Action)
		want   Result
	}{
		"none":  {func(*Action) {}, Pass},
		"empty": {func(a *Action) { a.RefundTerms = json.RawMessage(`[]`) }, Pass},
		"free and open": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":0,"granted_by":"seller"}]`)
		}, Pass},
		"a cost": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":500,"granted_by":"seller"}]`)
		}, Fail},
		"under a day": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-11-01T11:59:59Z","cost_minor":0,"granted_by":"seller"}]`)
		}, Fail},
		"a day": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-11-01T12:00:00Z","cost_minor":0,"granted_by":"seller"}]`)
		}, Pass},
		"passed": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-10-30T00:00:00Z","cost_minor":0,"granted_by":"seller"}]`)
		}, Fail},
		"free now, dearer later": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":0,"granted_by":"seller"},{"until":"2027-01-01T00:00:00Z","cost_minor":900,"granted_by":"seller"}]`)
		}, Pass},
		"first passed, then dear": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-10-30T00:00:00Z","cost_minor":0,"granted_by":"seller"},{"until":"2026-12-01T00:00:00Z","cost_minor":900,"granted_by":"seller"}]`)
		}, Fail},
		"two ending together": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":0,"granted_by":"seller"},{"until":"2026-12-01T00:00:00Z","cost_minor":900,"granted_by":"seller"}]`)
		}, Fail},
		"law free beside a cost": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":900,"granted_by":"seller"},{"until":"2026-12-01T00:00:00Z","cost_minor":0,"granted_by":"law_as_stated"}]`)
		}, Fail},
		"law with a cost": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":0,"granted_by":"seller"},{"until":"2026-12-01T00:00:00Z","cost_minor":1,"granted_by":"law_as_stated"}]`)
		}, Fail},
		"not a list": {func(a *Action) { a.RefundTerms = json.RawMessage(`"14 days"`) }, Fail},
		"no time": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"next week","cost_minor":0,"granted_by":"seller"}]`)
		}, Fail},
		"offset of 24h": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-11-04T12:00:00+24:00","cost_minor":0,"granted_by":"seller"}]`)
		}, Fail},
		"a space, no T": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-02 12:00:00+00:00","cost_minor":0,"granted_by":"seller"}]`)
		}, Fail},
		"a fraction": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":1.0,"granted_by":"seller"}]`)
		}, Fail},
		"below zero": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":-1,"granted_by":"seller"}]`)
		}, Fail},
		"another owner": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":0,"granted_by":"the agent"}]`)
		}, Fail},
		"a fourth member": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":0,"granted_by":"seller","note":"call Jane"}]`)
		}, Fail},
		"minus zero": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00Z","cost_minor":-0,"granted_by":"seller"}]`)
		}, Pass},
		"finer than micro": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-11-01T11:59:59.999999999Z","cost_minor":0,"granted_by":"seller"}]`)
		}, Fail},
		"a fine action time": {func(a *Action) {
			a.Timestamp = "2026-10-31T12:00:00.000000001Z"
			a.RefundTerms = json.RawMessage(`[{"until":"2026-11-01T12:00:00Z","cost_minor":0,"granted_by":"seller"}]`)
		}, Fail},
		"a long fraction": {func(a *Action) {
			a.RefundTerms = json.RawMessage(`[{"until":"2026-12-01T00:00:00.0000000000Z","cost_minor":0,"granted_by":"seller"}]`)
		}, Pass},
		"large":             {func(a *Action) { a.AmountMinor = ptr(int64(20000)) }, Fail},
		"large authorised":  {func(a *Action) { a.SpendAuthorizedMinor = ptr(int64(25000)) }, Fail},
		"other currency":    {func(a *Action) { a.AmountMinor, a.Currency = ptr(int64(90000)), ptr("EUR") }, Pass},
		"unstated, nothing": {func(a *Action) { a.Refundable = nil }, NotApplicable},
	} {
		if got := base(tc.change); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestCheckoutDomain(t *testing.T) {
	class := "money.purchase"
	c := classConfig{ActionClasses: []string{class}}
	a := Action{ActionClass: &class, Timestamp: "2026-10-31T12:00:00Z", ShopDomain: ptr("lamp.example"),
		CheckoutDomain: ptr("pay.example")}
	seen := func(decision string) MemoryHistory {
		return MemoryHistory{{CapsuleID: "earlier", Decision: &decision, Timestamp: "2026-10-01T12:00:00Z", ShopDomain: ptr("lamp.example"),
			CheckoutDomain: ptr("Pay.Example.")}}
	}
	offsetless := seen("accept")
	offsetless[0].Timestamp = "2026-10-01 12:00:00"
	later := seen("accept")
	later[0].Timestamp = "2026-11-01T12:00:00Z"
	for name, tc := range map[string]struct {
		ledger MemoryHistory
		want   Result
	}{"first": {nil, Fail}, "accepted": {seen("accept"), Pass}, "only asked": {seen("escalate"), Fail},
		"accepted later":   {later, Fail},
		"no offset is UTC": {offsetless, Pass}} {
		if got := checkCheckoutDomain(a, &historyReader{h: tc.ledger}, c).Result; got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

// The record a decision leaves keeps what a later decision reads, and no
// free text.
func TestRecordForKeepsTheNewFields(t *testing.T) {
	r := RecordFor(Action{Recurrence: ptr("weekly"), ShopDomain: ptr("Lamp.example."),
		CheckoutDomain: ptr("https://pay.example/c?token=abc")}, Decision{Outcome: Allow})
	if stated(r.Recurrence) != "weekly" || stated(r.ShopDomain) != "lamp.example" || r.CheckoutDomain != nil {
		t.Errorf("record %q %q %v", stated(r.Recurrence), stated(r.ShopDomain), r.CheckoutDomain)
	}
}
