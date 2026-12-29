package guard

import "testing"

// A record with no decision is compared when no accepted one names an account
// for the target, and never replaces an accepted one (actionstate#4166).
// Python twin: engine/python/tests/test_identity_undecided.py.
func TestAnUndecidedRecordIsComparedOnlyWithoutAnAcceptedOne(t *testing.T) {
	record := func(account string, decision *string) Record {
		return Record{ActionType: "commit", Target: ptr("utility/acct-1"), CounterpartyAccountRef: ptr(account), Decision: decision}
	}
	accept, reject := ptr("accept"), ptr("reject")
	for _, tc := range []struct {
		name   string
		ledger MemoryHistory
		pay    string
		want   Result
	}{
		{"undecided A, then B", MemoryHistory{record("A", nil)}, "B", Fail},
		{"undecided A, then A", MemoryHistory{record("A", nil)}, "A", Pass},
		{"accepted A, undecided B, then B", MemoryHistory{record("A", accept), record("B", nil)}, "B", Fail},
		{"accepted A, undecided B, then A", MemoryHistory{record("A", accept), record("B", nil)}, "A", Pass},
		{"undecided A and B, then B", MemoryHistory{record("A", nil), record("B", nil)}, "B", Fail},
		{"undecided A and B, then A", MemoryHistory{record("A", nil), record("B", nil)}, "A", Fail},
		{"rejected A, then B", MemoryHistory{record("A", reject)}, "B", NotApplicable},
	} {
		a := Action{ActionType: "commit", ActionClass: ptr("money.transfer"), Target: ptr("utility/acct-1"),
			CounterpartyAccountRef: ptr(tc.pay)}
		c := checkCounterpartyIdentityChange(a, &historyReader{h: tc.ledger},
			counterpartyConfig{ActionClasses: []string{"money.transfer"}})
		if c.Result != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, c.Result, tc.want)
		}
	}
}
