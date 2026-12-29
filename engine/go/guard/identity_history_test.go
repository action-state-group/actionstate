package guard

import "testing"

// No act read from a live history, and no checked record of one, brings a
// counterparty_account_ref, so counterparty_identity_change has nothing to
// compare there (actionstate#4090). Python twin:
// engine/python/tests/test_identity_history.py.
func TestALiveHistoryBringsNoCounterpartyAccount(t *testing.T) {
	raw := readFile(t, liveHistoryVectors, "engine-0ab20965", "check-inputs", "a-commit-again-1900.json")
	a, h, err := DecodeCheckInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if a.CounterpartyAccountRef != nil {
		t.Errorf("the checked record brings %q", *a.CounterpartyAccountRef)
	}
	records := h.records()
	undisposed := 0
	for _, r := range records {
		if r.CounterpartyAccountRef != nil {
			t.Errorf("act %s brings %q", r.CapsuleID, *r.CounterpartyAccountRef)
		}
		if r.live == liveNoDisposition {
			undisposed++
			if r.accepted() {
				t.Errorf("act %s with no disposition reads as accepted", r.CapsuleID)
			}
		}
	}
	if undisposed == 0 {
		t.Fatalf("no act without a disposition among %d records", len(records))
	}
}
