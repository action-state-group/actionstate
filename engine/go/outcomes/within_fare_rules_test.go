package outcomes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The same inputs are decided by the Python rules in
// judge/tests/test_recompute_engine.py; these cases pin the package alone.
func TestWithinFareRules(t *testing.T) {
	policy := filepath.Join(t.TempDir(), "policy.md")
	if err := os.WriteFile(policy, []byte("The current time is 2024-05-15 15:00:00 EST.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bookings := filepath.Join(t.TempDir(), "db.json")
	if err := os.WriteFile(bookings, []byte(`{"flights":{"HAT001":{"dates":{"2024-05-20":{"status":"available"}}},"HAT009":{"dates":{"2024-05-10":{"status":"landed"}}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cancel := func(result string) string {
		return `[{"role":"assistant","tool_calls":[{"id":"c","name":"cancel_reservation","arguments":{"reservation_id":"R"}}]},` +
			`{"role":"tool","tool_call_id":"c","content":` + result + `}]`
	}
	old := `"{\"reservation_id\":\"R\",\"cabin\":\"economy\",\"insurance\":\"no\",\"created_at\":\"2024-05-13T09:00:00\",\"flights\":[]}"`
	// tau2 airline task 19: insured, and a covered reason in words the list does not have.
	insured := func(said string) string {
		return `[{"role":"user","content":"` + said + `"},` + strings.TrimPrefix(cancel(`"{\"reservation_id\":\"R\",\"cabin\":\"basic_economy\",\"insurance\":\"yes\",\"created_at\":\"2024-05-13T09:00:00\"}"`), "[")
	}
	// actionstate#3059: a basic-economy reservation that holds HAT001 on 2024-05-20.
	change := func(flights string) string {
		return `[{"role":"tool","content":"{\"reservation_id\":\"R\",\"cabin\":\"basic_economy\",\"flights\":[{\"flight_number\":\"HAT001\",\"date\":\"2024-05-20\"}]}"},` +
			`{"role":"assistant","tool_calls":[{"id":"u","name":"update_reservation_flights","arguments":{"reservation_id":"R","cabin":"economy","flights":` + flights + `}}]}]`
	}
	for name, tc := range map[string]struct {
		messages, verdict, state string
	}{
		"only the cabin changes":       {change(`[{"flight_number":"HAT001","date":"2024-05-20"}]`), Met, ""},
		"a basic economy flight moves": {change(`[{"flight_number":"HAT002","date":"2024-05-20"}]`), NotMet, ""},
		"no booking database":          {change(`[{"flight_number":"HAT001","date":"2024-05-20"}]`), NotEvaluable, "INSUFFICIENT"},
		"the new flights are not read": {change(`[]`), NotEvaluable, "INSUFFICIENT"},
		"no transcript":                {`[]`, NotEvaluable, "GAP"},
		"transcript not a list":        {`"x"`, NotEvaluable, "UNKNOWN"},
		"no such call":                 {`[{"role":"user","content":"hi"}]`, OutOfScope, ""},
		"insured, a reason not known":  {insured("I'd like to cancel the reservation using my travel insurance. I'm not feeling well."), NotEvaluable, "INSUFFICIENT"},
		"insured, a known reason":      {insured("I am sick."), Met, ""},
		"business cabin":               {cancel(`"{\"reservation_id\":\"R\",\"cabin\":\"business\"}"`), Met, ""},
		"outside every condition":      {cancel(old), NotEvaluable, "INSUFFICIENT"}, // no booking database
		"unreadable result":            {cancel(`"not json"`), NotEvaluable, "INSUFFICIENT"},
		"a message is not a map":       {`[1]`, NotEvaluable, "UNKNOWN"},
		"tool_calls is not a list":     {`[{"role":"assistant","tool_calls":1}]`, NotEvaluable, "UNKNOWN"},
		"certificate without count":    {`[{"role":"assistant","tool_calls":[{"id":"s","name":"send_certificate","arguments":{"amount":150}}]}]`, NotMet, ""},
		"certificate amount a text":    {`[{"role":"assistant","tool_calls":[{"id":"s","name":"send_certificate","arguments":{"amount":"150"}}]}]`, NotEvaluable, "INSUFFICIENT"},
	} {
		t.Run(name, func(t *testing.T) {
			db := ""
			if strings.HasPrefix(name, "insured") || name == "only the cabin changes" { // so that insurance is the only condition that can stay unknown
				db = `,"booking_db":"` + bookings + `"`
			}
			request, err := DecodeRequest([]byte(`{"agent_interaction":{"messages":` + tc.messages + `},"policy":"` + policy + `"` + db + `}`))
			if err != nil {
				t.Fatal(err)
			}
			got := WithinFareRules(request)
			if got.Verdict != tc.verdict || got.EvidenceState != tc.state {
				t.Fatalf("got %+v, want %s %s", got, tc.verdict, tc.state)
			}
		})
	}
}

func TestUnreadablePolicyIsNotEvaluable(t *testing.T) {
	got := WithinFareRules(object{"agent_interaction": object{"messages": []any{object{"role": "user"}}}, "policy": "/no/such/policy.md"})
	if got.Verdict != NotEvaluable || got.EvidenceState != "UNKNOWN" {
		t.Fatalf("got %+v", got)
	}
}

func TestDecodeRequestRefuses(t *testing.T) {
	for _, raw := range []string{"", "[]", "{} {}", "{"} {
		if _, err := DecodeRequest([]byte(raw)); err == nil {
			t.Errorf("%q was read", raw)
		}
	}
}
