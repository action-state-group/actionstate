// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

func runNeverArrived(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := cli.NewCommandWith(DealGroup())
	var out strings.Builder
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"deal", "sample", "never-arrived"}, args...))
	err := root.Execute()
	return out.String(), err
}

func TestDealSampleNeverArrived(t *testing.T) {
	builtSampleChecker(t)
	home, keep := t.TempDir(), filepath.Join(t.TempDir(), "keep")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	before := tree(t, home)
	text, err := runNeverArrived(t, "--out", keep)
	if err != nil {
		t.Fatalf("never-arrived: %v\n%s", err, text)
	}
	for _, want := range []string{
		"the money is simulated", "the shop says nothing", "the shop refunds", "No money moved", "It is not recorded as sent",
		"no dispute can be opened", "Silence is not recorded as a refusal", "nothing shows the shop named that payment",
		"not your payment, not a refund", "not a bank's or card issuer's copy", "not all of it",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the text does not say %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "3 Paid") != 2 {
		t.Errorf("both endings pay:\n%s", text)
	}
	if after := tree(t, home); len(after) != len(before) {
		t.Errorf("the sample left %d files in the home folder", len(after)-len(before))
	}
	for _, ending := range []string{endingSilence, endingRefund} {
		var bundle struct {
			Extensions map[string]struct {
				Input struct {
					Rows []struct {
						ID, Status, Value, Due string
						WindowEnd              string `json:"window_end"`
					} `json:"rows"`
				} `json:"agent_input"`
			} `json:"extensions"`
		}
		data, err := os.ReadFile(filepath.Join(keep, arrivedFile(ending)))
		if err != nil {
			t.Fatal(err)
		}
		// Other extensions have another shape; only the report's is read.
		var raw struct {
			Extensions map[string]json.RawMessage `json:"extensions"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		report, ok := raw.Extensions["x-deal-report/v0"]
		if !ok {
			t.Fatalf("%s: the copy holds no report", ending)
		}
		if err := json.Unmarshal([]byte(`{"extensions":{"x":`+string(report)+`}}`), &bundle); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, r := range bundle.Extensions["x"].Input.Rows {
			if r.ID == arrivedRow {
				found = true
				if r.Value != "not_met" || r.Status != "waiting" || r.Due >= r.WindowEnd {
					t.Errorf("%s: the delivery row is %+v", ending, r)
				}
			}
		}
		if !found {
			t.Errorf("%s: no delivery row", ending)
		}
		if _, err := os.Stat(filepath.Join(keep, arrivedClaim(ending))); err != nil {
			t.Error(err)
		}
	}
}

func TestDealSampleNeverArrivedKeepsNothingUnasked(t *testing.T) {
	builtSampleChecker(t)
	text, err := runNeverArrived(t, "--ending", endingSilence)
	if err != nil {
		t.Fatalf("never-arrived: %v\n%s", err, text)
	}
	if !strings.Contains(text, "Nothing is kept") || strings.Contains(text, "the shop refunds") {
		t.Errorf("one ending, nothing kept:\n%s", text)
	}
}

func TestDealSampleNeverArrivedRefusals(t *testing.T) {
	if _, err := runNeverArrived(t, "--ending", "bank"); err == nil {
		t.Error("an unknown ending is refused")
	}
	keep := t.TempDir()
	mine := filepath.Join(keep, arrivedClaim(endingRefund))
	if err := os.WriteFile(mine, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runNeverArrived(t, "--out", keep); err == nil {
		t.Error("an existing file is not written over")
	}
	if data, _ := os.ReadFile(mine); string(data) != "mine" {
		t.Errorf("the file was changed: %q", data)
	}
}
