package guard

import (
	"testing"
	"time"
)

// dedupe/1.1.0: a repeated payment asks. Python twin:
// engine/python/tests/test_dedupe_v1_1.py.
func TestARepeatedPaymentAsks(t *testing.T) {
	at := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	class := "money.transfer"
	e := &Engine{dedupeWindowDays: 30, repeats: &repeatConfig{ActionClasses: []string{class},
		PeriodDays: map[string]int{"weekly": 7, "monthly": 28}, EarlyDays: 3}}
	action := Action{Operator: "op", Developer: "dev", ActionType: "decide", ActionClass: &class,
		Target: ptr("utility/acct-1"), AmountMinor: ptr(int64(4200)), Currency: ptr("USD")}
	earlier := func(daysAgo int, recurrence string) Record {
		r := Record{CapsuleID: "earlier", Operator: "op", Developer: "dev", ActionType: "decide", ActionClass: &class,
			Target: action.Target, AmountMinor: action.AmountMinor, Currency: action.Currency,
			Timestamp: at.AddDate(0, 0, -daysAgo).Format(time.RFC3339)}
		if recurrence != "" {
			r.Recurrence = &recurrence
		}
		return r
	}
	judge := func(a Action, records ...Record) (Result, bool) {
		c, err := e.checkDedupe(a, &historyReader{h: MemoryHistory(records)}, at)
		if err != nil {
			t.Fatal(err)
		}
		return c.Result, c.asksApprover
	}
	keyed := action
	keyed.EquivalenceKey = ptr("k1")
	sealed, err := sealedEquivalenceKey("k1")
	if err != nil {
		t.Fatal(err)
	}
	offsetless := earlier(3, "")
	offsetless.Timestamp = at.AddDate(0, 0, -3).Format("2006-01-02 15:04:05")
	sameKey := earlier(3, "")
	sameKey.EquivalenceKeyDigest = &sealed
	other := action
	other.AmountMinor = ptr(int64(4300))
	for _, tc := range []struct {
		name    string
		action  Action
		records []Record
		want    Result
		asks    bool
	}{
		{"another amount", other, []Record{earlier(3, "")}, Pass, false},
		{"the same payment", action, []Record{earlier(3, "")}, Fail, true},
		{"a time with no offset is UTC", action, []Record{offsetless}, Fail, true},
		{"a new key", keyed, []Record{earlier(3, "")}, Fail, true},
		{"the same key", keyed, []Record{sameKey}, Fail, false},
		{"weekly, due", action, []Record{earlier(4, "weekly")}, Pass, false},
		{"weekly, early", action, []Record{earlier(3, "weekly")}, Fail, true},
		{"monthly, due", action, []Record{earlier(25, "monthly")}, Pass, false},
		{"monthly, early", action, []Record{earlier(24, "monthly")}, Fail, true},
		{"yearly", action, []Record{earlier(29, "yearly")}, Fail, true},
		{"the latest decides", action, []Record{earlier(29, "monthly"), earlier(2, "")}, Fail, true},
	} {
		if got, asks := judge(tc.action, tc.records...); got != tc.want || asks != tc.asks {
			t.Errorf("%s: %s asks %v, want %s asks %v", tc.name, got, asks, tc.want, tc.asks)
		}
	}
}

// A class the repeat rule does not cover is judged as 1.0.0 judges it, but
// 1.1.0 reads a time with no offset.
func TestAnotherClassUnderTheRepeatRuleReadsOffsetlessTimes(t *testing.T) {
	at := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	key := "k1"
	sealed, err := sealedEquivalenceKey(key)
	if err != nil {
		t.Fatal(err)
	}
	a := Action{Operator: "op", Developer: "dev", ActionType: "commit", EquivalenceKey: &key}
	h := &historyReader{h: MemoryHistory{{CapsuleID: "earlier", ActionType: "commit", Operator: "op", Developer: "dev",
		Timestamp: "2026-10-31T11:00:00", EquivalenceKeyDigest: &sealed}}}
	for _, tc := range []struct {
		repeats *repeatConfig
		want    Result
	}{{nil, Pass}, {&repeatConfig{ActionClasses: []string{"money.transfer"}}, Fail}} {
		c, err := (&Engine{dedupeWindowDays: 30, repeats: tc.repeats}).checkDedupe(a, h, at)
		if err != nil || c.Result != tc.want {
			t.Errorf("repeats %v: %s %v, want %s", tc.repeats != nil, c.Result, err, tc.want)
		}
	}
}
