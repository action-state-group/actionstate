package guard

import "testing"

func TestConstraintBlocking(t *testing.T) {
	for _, r := range []Result{Pass, Fail, NotApplicable} {
		if !(Constraint{ID: "caps", Result: r}).Blocking() {
			t.Errorf("caps %v: not blocking", r)
		}
		if (Constraint{ID: effortCheck, Result: r}).Blocking() {
			t.Errorf("%s %v: blocking", effortCheck, r)
		}
	}
}
