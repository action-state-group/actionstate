package guard

import (
	"fmt"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// A value the check refuses is the caller's own text: it is in none of what
// the check records. Python twin: engine/python/tests/test_refused_text.py.
func TestRefusedTextIsNotRecorded(t *testing.T) {
	text := "Jane Roe, 12 Oak Street"
	class := "communication.send"
	disclosing := Action{ActionClass: &class, RecipientRole: &text}
	moved := Action{ActionClass: &class, Channel: &text, FirstContactChannel: new(string)}
	*moved.FirstContactChannel = "email"
	for name, c := range map[string]Constraint{
		"recipient_role": checkRecipientRole(disclosing, roleConfig{ActionClasses: []string{class}, Roles: []string{"self"}, AllowedRoles: []string{"self"}, ClosedValues: true}),
		"channel_change": checkChannelChange(moved, channelConfig{ActionClasses: []string{class}, SeededChannels: []string{"email"}, ClosedValues: true}),
	} {
		if c.Result != Fail {
			t.Errorf("%s: %s, want fail", name, c.Result)
		}
		if got := fmt.Sprintf("%+v %+v %+v %s", c, c.read, c.recorded, evidenceText(t, c)); strings.Contains(got, "Jane") {
			t.Errorf("%s recorded the text: %s", name, got)
		}
	}
}

func evidenceText(t *testing.T, c Constraint) string {
	t.Helper()
	b, err := canon.JCS(c.evidence)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
