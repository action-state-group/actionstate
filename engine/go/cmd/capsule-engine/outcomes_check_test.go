package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestOutcomesCheck(t *testing.T) {
	var out, errs bytes.Buffer
	request := `{"clause":{"id":"policy_compliance.within_fare_rules"},"agent_interaction":{"messages":[{"role":"user","content":"hi"}]}}`
	if code := run([]string{"outcomes", "check"}, strings.NewReader(request), &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if !strings.HasPrefix(out.String(), `{"verdict":"out_of_scope",`) {
		t.Fatalf("got %s", out.String())
	}
}

func TestOutcomesCheckRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		args  []string
		stdin string
	}{
		"another clause": {[]string{"outcomes", "check"}, `{"clause":{"id":"x"}}`},
		"not JSON":       {[]string{"outcomes", "check"}, `no`},
		"an argument":    {[]string{"outcomes", "check", "x"}, `{}`},
	} {
		var out, errs bytes.Buffer
		if code := run(tc.args, strings.NewReader(tc.stdin), &out, &errs); code != exitUnusable || out.String() != inputFailure {
			t.Errorf("%s: exit %d, stdout %q", name, code, out.String())
		}
	}
}
