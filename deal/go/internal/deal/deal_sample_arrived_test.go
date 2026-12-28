// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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
	now := time.Now().UTC().Format(time.RFC3339)
	text, err := runNeverArrived(t, "--out", keep)
	if err != nil {
		t.Fatalf("never-arrived: %v\n%s", err, text)
	}
	for _, want := range []string{
		"the money is simulated", "the shop says nothing", "the shop refuses", "nothing shows the note is the shop's own words", "the shop refunds", "No money moved", "It is not recorded as sent", "a shop you have not bought from before", "not a person's", "The dispute window of your agreement for this delivery ends ", "1 to 4: as above",
		"no dispute can be opened", "Silence is not recorded as a refusal", "nothing shows the shop named that payment",
		"not the words of your request or your yes", "not a bank's or card issuer's copy", "not all of it",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the text does not say %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "3 Paid") != 1 || strings.Count(text, "\n5 The shop") != 3 {
		t.Errorf("steps 1 to 4 are said once, step 5 for each ending:\n%s", text)
	}
	if regexp.MustCompile(`\d{4}-\d\d-\d\dT`).MatchString(text) {
		t.Errorf("a time is written for a machine:\n%s", text)
	}
	if after := tree(t, home); len(after) != len(before) {
		t.Errorf("the sample left %d files in the home folder", len(after)-len(before))
	}
	deals, payments := map[string]bool{}, map[string]bool{}
	for _, ending := range []string{endingSilence, endingRefusal, endingRefund} {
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
				if r.Value != "not_met" || r.Status != "waiting" || r.Due >= now || r.WindowEnd <= now {
					t.Errorf("%s: the delivery row is %+v", ending, r)
				}
			}
		}
		if !found {
			t.Errorf("%s: no delivery row", ending)
		}
		// The statement to email is this ending's own, under its own agreement.
		var claim struct {
			Record struct {
				Header struct {
					Deal string `json:"subject_ref"`
				} `json:"header"`
				Payload struct {
					Body struct {
						Reached    string                        `json:"reached_by"`
						Statements []struct{ Row, Value string } `json:"statements"`
					} `json:"body"`
				} `json:"payload"`
			} `json:"record"`
		}
		sent, err := os.ReadFile(filepath.Join(keep, arrivedClaim(ending)))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(sent, &claim); err != nil {
			t.Fatal(err)
		}
		said := claim.Record.Payload.Body
		if said.Reached != "email" || len(said.Statements) != 1 || said.Statements[0].Row != arrivedRow || said.Statements[0].Value != "not_met" {
			t.Errorf("%s: the statement file says %+v", ending, said)
		}
		deals[claim.Record.Header.Deal] = true
		var copied struct {
			Input struct {
				Deal string `json:"deal_id"`
			} `json:"agent_input"`
		}
		if err := json.Unmarshal(report, &copied); err != nil {
			t.Fatal(err)
		}
		if copied.Input.Deal == "" || copied.Input.Deal != claim.Record.Header.Deal {
			t.Errorf("%s: the statement is of deal %q, the copy of %q", ending, claim.Record.Header.Deal, copied.Input.Deal)
		}
		// What line 6 says the copy holds, read from the copy itself.
		var payloads map[string]string
		if err := json.Unmarshal(raw.Extensions["evidencebook/payloads"], &payloads); err != nil {
			t.Fatal(err)
		}
		legs, paid, reverses, claims := 0, "", "", 0
		for digest, encoded := range payloads {
			body, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				body, err = base64.RawURLEncoding.DecodeString(encoded)
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(body), "buy the desk lamp") {
				t.Errorf("%s: the copy holds the words of the request", ending)
			}
			var record struct {
				Body struct {
					Leg      string                  `json:"leg"`
					Reverses struct{ Digest string } `json:"reverses"`
					Reached  string                  `json:"reached_by"`
				} `json:"body"`
			}
			if err := json.Unmarshal(body, &record); err != nil {
				t.Fatal(err)
			}
			switch record.Body.Leg {
			case "payer":
				legs, paid = legs+1, digest
			case "payee":
				legs, reverses = legs+1, record.Body.Reverses.Digest
			}
			if record.Body.Reached == "email" {
				claims++
			}
		}
		wantLegs := map[string]int{endingSilence: 1, endingRefusal: 1, endingRefund: 2}[ending]
		if legs != wantLegs || claims != 1 || paid == "" || (ending == endingRefund && reverses != paid) {
			t.Errorf("%s: %d payment records, %d statements, paid %q, refund reverses %q", ending, legs, claims, paid, reverses)
		}
		if _, ok := payloads[paid]; !ok || payments[paid] {
			t.Errorf("%s: the payment record %q is not this ending's own", ending, paid)
		}
		payments[paid] = true
	}
	if len(deals) != 3 {
		t.Errorf("two endings share a deal: %v", deals)
	}
}

func TestDealSampleNeverArrivedKeepsTheShopsRefusal(t *testing.T) {
	builtSampleChecker(t)
	var kept []string
	before := arrivedNoted
	arrivedNoted = func(file string, result map[string]any) {
		message, err := os.ReadFile(file) // read now: the sample's store is deleted afterwards
		if err != nil || len(result) == 0 {
			t.Errorf("the refusal was not kept: %v %v", result, err)
		}
		kept = append(kept, string(message))
	}
	t.Cleanup(func() { arrivedNoted = before })
	if text, err := runNeverArrived(t, "--ending", endingRefusal); err != nil {
		t.Fatalf("never-arrived: %v\n%s", err, text)
	}
	if len(kept) != 1 || !strings.Contains(kept[0], `"from":"counterparty"`) || !strings.Contains(kept[0], "We will not refund") {
		t.Errorf("the refusal ending keeps the shop's message once: %v", kept)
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
