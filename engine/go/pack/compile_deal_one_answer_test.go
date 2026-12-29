package pack

import (
	"strings"
	"testing"
)

// A side with alternative answers gets one required row; a side without gets
// none (actionstate#3465).
func TestDisputeSidesWithAnswersGetOneRequiredRow(t *testing.T) {
	row := func(reason, answer string) any {
		r := newMap("reason", reason, "side", "merchant")
		if answer != "" {
			r.set("answer", answer)
		}
		return r
	}
	got := oneAnswerRequirements(readDeal(newMap("rulebook_edition", "test edition",
		"rows", []any{row("13.6", ""), row("13.1", "refunded"), row("13.1", "received"), row("13.1", "received")})))
	if len(got) != 1 {
		t.Fatalf("got %d requirements, want 1", len(got))
	}
	r := got[0].(*pyMap)
	for key, want := range map[string]string{"id": "r13_1_merchant_one_answer", "tier": "must_have",
		"statement": "One whole answer is held: refunded, or received"} {
		if text(r, key) != want {
			t.Errorf("%s = %q, want %q", key, text(r, key), want)
		}
	}
}

func TestARowCannotTakeARequiredRowsID(t *testing.T) {
	row := newMap("id", "r13_1_merchant_one_answer")
	for _, issue := range dealRowIssues(0, row, map[string]bool{}, true) {
		if strings.Contains(issue, "must not end in _one_answer") {
			return
		}
	}
	t.Error("the reserved id was accepted")
}
