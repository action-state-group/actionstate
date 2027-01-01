package guard

// A record saying decision "accept" beside verdict_class "blocked" or
// "denied" was a refused call (actionstate#4624).

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func disposed(decision, class string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"decision":%q,"verdict_class":%q}`, decision, class))
}

func TestARefusedCallWrittenAsAcceptedIsRefused(t *testing.T) {
	raw := realFyiAct(t)
	for _, class := range []string{"blocked", "denied"} {
		_, err := DecodeHistoryAct(withMember(t, raw, "disposition", disposed("accept", class)))
		if err == nil || !strings.Contains(err.Error(), "disposition.decision") || !strings.Contains(err.Error(), "disposition.verdict_class") {
			t.Errorf("accept with %s: %v; want a refusal naming both members", class, err)
		}
	}
	r, err := DecodeHistoryAct(withMember(t, raw, "disposition", disposed("accept", "executed")))
	if err != nil || !r.accepted() {
		t.Errorf("accept with executed: %+v, %v; want it read as accepted", r.Decision, err)
	}
}

// The window's own records do not pass through DecodeHistoryAct.
func TestARefusedCallAddsNothingToTheSpendWindow(t *testing.T) {
	e := refundVectorEngine(t, 1000)
	for _, class := range []string{"blocked", "denied"} {
		r, err := DecodeCapsule([]byte(`{"capsule_id":"1","action_id":"deal-1/6","action_type":"fyi",
			"operator":"household-a","developer":"d","timestamp":"2026-10-01T10:00:00Z",
			"disposition":{"decision":"accept","verdict_class":"` + class + `"},
			"asg_payload":{"amount_minor":500,"spend_minor":500,"action_class":"money.purchase","direction":"out"}}`))
		if err != nil {
			t.Fatal(err)
		}
		for name, history := range map[string][]Record{"alone": {r}, "beside an accepted purchase": {r, func() Record {
			accept := "accept"
			return Record{CapsuleID: "2", ActionID: "deal-2/6", Operator: "household-a", Developer: "d", Timestamp: "2026-10-01T10:00:00Z",
				Decision: &accept, AmountMinor: new(int64(300)), ActionClass: new("money.purchase")}
		}()}} {
			_, f := capsWindow(t, e, history)
			want := int64(0)
			if len(history) == 2 {
				want = 300
			}
			if f.WeeklySpendMinor != want || f.ExecutedInWindow != nil || f.UncheckedInWindow != nil {
				t.Errorf("%s, %s: weekly %d executed %+v unchecked %+v; want %d and nothing else", class, name,
					f.WeeklySpendMinor, f.ExecutedInWindow, f.UncheckedInWindow, want)
			}
		}
	}
}

// A refused refund takes nothing back: the charge it cites counts whole.
func TestARefusedRefundFreesNothing(t *testing.T) {
	e := refundVectorEngine(t, 1000)
	accept := "accept"
	charge := Record{CapsuleID: "c", ActionID: "deal-1/6", Operator: "household-a", Developer: "d", Timestamp: "2026-10-01T10:00:00Z",
		Decision: &accept, AmountMinor: new(int64(900)), SpendMinor: new(int64(300)), ActionClass: new("money.purchase")}
	for class, want := range map[string]int64{"executed": 300, "blocked": 900, "denied": 900} {
		refund, err := DecodeCapsule([]byte(`{"capsule_id":"r","action_id":"deal-1/7","action_type":"fyi",
			"operator":"household-a","developer":"d","timestamp":"2026-10-01T12:00:00Z",
			"disposition":{"decision":"accept","verdict_class":"` + class + `"},
			"chain":{"parent_capsule_id":"c","relation":"supersedes"},
			"asg_payload":{"amount_minor":600,"action_class":"money.refund"}}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, f := capsWindow(t, e, []Record{charge, refund}); f.WeeklySpendMinor != want {
			t.Errorf("%s refund: weekly %d, want %d", class, f.WeeklySpendMinor, want)
		}
	}
}
