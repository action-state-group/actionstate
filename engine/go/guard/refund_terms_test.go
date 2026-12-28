package guard

import (
	"testing"
)

// refundability/1.2.0 and checkout_domain/1.0.0. Python twins:
// engine/python/tests/test_refundability_v1_2.py, test_checkout_domain.py.
func TestTheNewRefundTerms(t *testing.T) {
	hours := 24
	c := refundConfig{ActionClasses: []string{"money.purchase", "money.transfer"}, NoticeHours: &hours,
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
		"open":              {func(*Action) {}, Pass},
		"fee":               {func(a *Action) { a.RefundFeeMinor = ptr(int64(500)) }, Fail},
		"under a day":       {func(a *Action) { a.CancelBy = ptr("2026-11-01T11:59:59Z") }, Fail},
		"a day":             {func(a *Action) { a.CancelBy = ptr("2026-11-01T12:00:00Z") }, Pass},
		"unreadable":        {func(a *Action) { a.CancelBy = ptr("next week") }, Fail},
		"an offset of 24h":  {func(a *Action) { a.CancelBy = ptr("2026-11-04T12:00:00+24:00") }, Fail},
		"a space, no T":     {func(a *Action) { a.CancelBy = ptr("2026-11-02 12:00:00+00:00") }, Fail},
		"large":             {func(a *Action) { a.AmountMinor = ptr(int64(20000)) }, Fail},
		"large authorised":  {func(a *Action) { a.SpendAuthorizedMinor = ptr(int64(25000)) }, Fail},
		"other currency":    {func(a *Action) { a.AmountMinor, a.Currency = ptr(int64(90000)), ptr("EUR") }, Pass},
		"fee, unstated":     {func(a *Action) { a.Refundable, a.RefundFeeMinor = nil, ptr(int64(5)) }, Fail},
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
