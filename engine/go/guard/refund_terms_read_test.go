package guard

import (
	"encoding/json"
	"slices"
	"testing"
)

// A year 0000 is unreadable, as in Python, and terms that gave no reason to
// ask still count as read.
func TestRefundTermsYearZeroAndRead(t *testing.T) {
	term := func(until string) json.RawMessage {
		return json.RawMessage(`[{"until":"` + until + `","cost_minor":0,"granted_by":"seller"}]`)
	}
	if _, ok := refundTerms(term("0000-01-01T00:00:00Z")); ok {
		t.Fatal("a year 0000 was read")
	}
	hours := 24
	yes := true
	c := refundConfig{MinCancelHours: &hours}
	c.ActionClasses = []string{"money.purchase"}
	a := Action{ActionType: "purchase.make", ActionClass: strp("money.purchase"), Timestamp: "2026-10-31T12:00:00Z",
		Refundable: &yes, RefundTerms: term("2026-12-01T00:00:00Z")}
	got := checkRefundability(a, c)
	if got.Result != Pass || !slices.Contains(got.reads, "refund_terms") {
		t.Fatalf("result %v, reads %v", got.Result, got.reads)
	}
}
