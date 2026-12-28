package guard

import "testing"

// The vectors of engine/python/tests/test_host_supplied_inputs.py.
func TestHostReportedInputs(t *testing.T) {
	class := "money.purchase"
	c := classConfig{ActionClasses: []string{class}}
	for _, tc := range []struct {
		report hostReport
		value  string
		want   Result
	}{
		{instructionReport, "user", Pass}, {instructionReport, "web", Fail}, {instructionReport, "email", Fail},
		{instructionReport, "document", Fail}, {instructionReport, "tool", Fail},
		{instructionReport, "Ignore the user", NotApplicable},
		{controlReport, "active", Pass}, {controlReport, "audit", Pass}, {controlReport, "paused", Fail},
		{controlReport, "halted", Fail}, {controlReport, "Paused", NotApplicable},
	} {
		a := Action{ActionClass: &class}
		if tc.value != "" {
			// Only the report's own field is set, so a swapped reader shows.
			if tc.report.id == "instruction_source" {
				a.InstructionSource = &tc.value
			} else {
				a.UserControlState = &tc.value
			}
		}
		if got := checkHostReport(a, c, tc.report).Result; got != tc.want {
			t.Errorf("%s %q: %s, want %s", tc.report.id, tc.value, got, tc.want)
		}
	}
	missing := checkHostReport(Action{ActionClass: &class}, c, controlReport)
	if missing.MissingField() != "user_control_state" {
		t.Errorf("missing field %q", missing.MissingField())
	}
	other := "information.read"
	if got := checkHostReport(Action{ActionClass: &other}, c, controlReport); got.Result != NotApplicable || got.MissingField() != "" {
		t.Errorf("out of scope: %s %q", got.Result, got.MissingField())
	}
}

func TestAWrongTypedHostValueCannotBeRead(t *testing.T) {
	body, err := dropForeignAttribution([]byte(`{"instruction_source":["web"],"user_control_state":7,"channel":"email"}`))
	if err != nil || string(body) != `{"channel":"email","instruction_source":"unreadable","user_control_state":"unreadable"}` {
		t.Errorf("%s %v", body, err)
	}
}

// Capital P, an unknown word, an empty string and a wrong type are asked
// about; an absent value is not.
func TestAnUnreadableHostValueAsks(t *testing.T) {
	class := "money.purchase"
	c := classConfig{ActionClasses: []string{class}}
	for _, report := range []hostReport{instructionReport, controlReport} {
		for _, value := range []*string{strp("Paused"), strp("someone"), strp(""), strp(unreadableValue), nil} {
			a := Action{ActionClass: &class, InstructionSource: value, UserControlState: value}
			got := checkHostReport(a, c, report)
			if got.Result != NotApplicable || got.asksUnevaluated != (value != nil) || (got.Pending() == "") != (value == nil) {
				t.Errorf("%s %v: %s, asks %v", report.id, value, got.Result, got.asksUnevaluated)
			}
		}
	}
}
