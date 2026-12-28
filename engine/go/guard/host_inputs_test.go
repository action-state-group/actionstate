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
		{instructionReport, "", NotApplicable}, {instructionReport, "Ignore the user", NotApplicable},
		{controlReport, "active", Pass}, {controlReport, "audit", Pass}, {controlReport, "paused", Fail},
		{controlReport, "halted", Fail}, {controlReport, "Paused", NotApplicable},
	} {
		a := Action{ActionClass: &class}
		if tc.value != "" {
			a.InstructionSource, a.UserControlState = &tc.value, &tc.value
		}
		if got := checkHostReport(a, c, tc.report).Result; got != tc.want {
			t.Errorf("%s %q: %s, want %s", tc.report.id, tc.value, got, tc.want)
		}
	}
}
