package guard

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// A record with no decision is compared when no accepted one names an account
// for the target, and never replaces an accepted one (actionstate#4166).
// Python twin: engine/python/tests/test_identity_undecided.py.
func TestAnUndecidedRecordIsComparedOnlyWithoutAnAcceptedOne(t *testing.T) {
	record := func(account string, decision *string) Record {
		return Record{CapsuleID: account, ActionType: "commit", Target: ptr("utility/acct-1"), CounterpartyAccountRef: ptr(account), Decision: decision}
	}
	accept, reject := ptr("accept"), ptr("reject")
	for _, tc := range []struct {
		name   string
		ledger MemoryHistory
		pay    string
		want   Result
		prior  string
	}{
		{"undecided A, then B", MemoryHistory{record("A", nil)}, "B", Fail, "A"},
		{"undecided A, then A", MemoryHistory{record("A", nil)}, "A", Pass, "A"},
		{"accepted A, undecided B, then B", MemoryHistory{record("A", accept), record("B", nil)}, "B", Fail, "A"},
		{"accepted A, undecided B, then A", MemoryHistory{record("A", accept), record("B", nil)}, "A", Pass, "A"},
		{"undecided A and B, then B", MemoryHistory{record("A", nil), record("B", nil)}, "B", Fail, "A"},
		{"undecided A and B, then A", MemoryHistory{record("A", nil), record("B", nil)}, "A", Fail, "B"},
		{"undecided A and B, then C", MemoryHistory{record("A", nil), record("B", nil)}, "C", Fail, "B"},
		{"undecided A and B, accepted A, then A", MemoryHistory{record("A", nil), record("B", nil), record("A", accept)}, "A", Pass, "A"},
		{"undecided A and B, accepted A, then B", MemoryHistory{record("A", nil), record("B", nil), record("A", accept)}, "B", Fail, "A"},
		{"rejected A, then B", MemoryHistory{record("A", reject)}, "B", NotApplicable, ""},
	} {
		a := Action{ActionType: "commit", ActionClass: ptr("money.transfer"), Target: ptr("utility/acct-1"),
			CounterpartyAccountRef: ptr(tc.pay)}
		c := checkCounterpartyIdentityChange(a, &historyReader{h: tc.ledger},
			counterpartyConfig{ActionClasses: []string{"money.transfer"}, CompareUndecided: true})
		if c.Result != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, c.Result, tc.want)
		}
		if got := priorID(t, c); got != tc.prior {
			t.Errorf("%s: compared with %q, want %q", tc.name, got, tc.prior)
		}
		unaccepted := tc.want == Fail && !strings.Contains(tc.name, "accepted")
		if strings.Contains(c.failNote, "without a decision") != unaccepted {
			t.Errorf("%s: note %q", tc.name, c.failNote)
		}
	}
}

// priorID is the capsule_id the check's evidence names, "" with no evidence.
func priorID(t *testing.T, c Constraint) string {
	t.Helper()
	if c.Result == NotApplicable {
		return ""
	}
	b, err := canon.JCS(c.evidence)
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		Prior string `json:"prior_capsule_id"`
	}
	if err := json.Unmarshal([]byte(b), &e); err != nil {
		t.Fatal(err)
	}
	return e.Prior
}

// 1.2.0 and older do not set compare_undecided and keep their meaning.
func TestWithoutCompareUndecidedAnUndecidedRecordIsNotRead(t *testing.T) {
	ledger := MemoryHistory{{ActionType: "commit", Target: ptr("utility/acct-1"), CounterpartyAccountRef: ptr("A")}}
	a := Action{ActionType: "commit", ActionClass: ptr("money.transfer"), Target: ptr("utility/acct-1"),
		CounterpartyAccountRef: ptr("B")}
	c := checkCounterpartyIdentityChange(a, &historyReader{h: ledger},
		counterpartyConfig{ActionClasses: []string{"money.transfer"}})
	if c.Result != NotApplicable {
		t.Errorf("%s, want %s", c.Result, NotApplicable)
	}
}
