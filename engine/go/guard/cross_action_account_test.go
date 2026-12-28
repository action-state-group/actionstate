package guard

import "testing"

// counterparty_identity_change/1.1.0 (asg/everyday/0.3.13) finds an account
// that changed since a record of another action type; 1.0.0 does not. Python
// twin: engine/python/tests/test_everyday_0313_defects.py.
func TestAChangedAccountAcrossActionTypes(t *testing.T) {
	ledger := MemoryHistory{{ActionType: "commit", Target: ptr("utility/acct-1"),
		CounterpartyAccountRef: ptr("acct-ref-A"), Decision: ptr("accept")}}
	class := "money.transfer"
	a := Action{ActionType: "decide", ActionClass: &class, Target: ptr("utility/acct-1"),
		CounterpartyAccountRef: ptr("acct-ref-B")}
	for any, want := range map[bool]Result{false: NotApplicable, true: Fail} {
		c := checkCounterpartyIdentityChange(a, &historyReader{h: ledger},
			counterpartyConfig{ActionClasses: []string{class}, AnyActionType: any})
		if c.Result != want {
			t.Errorf("any_action_type %v: %s, want %s", any, c.Result, want)
		}
	}
}
