package deal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

// The rc47 goldens (evidencebook#735, PR 1). capsule-cli#609 deletes the
// core's deal verify code and adds a seam (cli.AssessBundle with an
// extension reader); the plugin then checks deal copies itself. Before that
// lands, these files fix what capsule-cli v0.1.0-rc47's `verify --bundle`
// says of each deal copy: testdata/deal-verify holds the copies (committed
// bytes, so no clock or key is regenerated) and, beside each, rc47's result.
// PR 2 (on capsule-cli rc50, whose core reads no deal format) compares the
// plugin's reader with these goldens, unchanged, with one expected
// difference (dealVerifyExpectedDifference).
//
// The goldens were written by EB_WRITE_DEAL_VERIFY_GOLDENS=1 on capsule-cli
// rc47 with the plugin's v1 report rule registered (the builder,
// buildDealVerifyCopies, is in the history of #738). That live rc47 oracle
// went with the pin bump: the goldens are now fixed, and writing them again
// is refused.

const dealVerifyDir = "testdata/deal-verify"

// dealVerifyResult is what a golden records of one copy: the verdict, the
// page gate, the extension entries of the kinds the plugin will read or
// recurse through (composed/v1 included, with each member's own report), and
// the witness entry. PageGateNoDirectory is cli.PageGate's result, which
// takes no witness directory: a copy can read INVALID under its directory
// and still pass it. rc47 exports no page verdict string, so the gate's
// result is what stands for it (now dealCopyPageGate, the core's gate with
// the plugin's reader).
type dealVerifyResult struct {
	Verdict             string           `json:"verdict"`
	PageGateNoDirectory string           `json:"page_gate_no_directory"`
	Extensions          []map[string]any `json:"extensions"`
	Witnesses           map[string]any   `json:"witnesses"`
}

// dealVerifyKinds are the extension kinds the plugin will read.
var dealVerifyKinds = map[string]bool{
	dealprofile.Profile: true, "x-deal-v1": true, DealSaleExtension: true, HistorySelectionExtension: true,
	dealprofile.ReportExtension: true, DealParentWitnessExtension: true, DealCadenceExtension: true, "composed/v1": true,
}

// readerResult is the plugin's `capsulectl deal verify --bundle` result for
// the copy at path (the core's verify with the deal reader), with the witness
// directory at dir when one is given, and its page gate, in the goldens'
// form: what the seam adds beside rc47's output (read_by and claims on an
// entry the reader supplied, reader_claims, and the reader's witness claim
// reported as reader_witnesses beside the core's) is folded back the way
// rc47 reported it (readerAsRC47).
func readerResult(t *testing.T, path, dir string) dealVerifyResult {
	t.Helper()
	report, _ := verifyWithDirectory(t, path, dir)
	report = readerAsRC47(report).(map[string]any)
	verdict, _ := report["verdict"].(string)
	r := dealVerifyResult{Verdict: verdict, PageGateNoDirectory: "pass", Extensions: []map[string]any{}}
	value, err := cli.DecodeBundleJSON(mustRead(t, path))
	require.NoError(t, err)
	if err := dealCopyPageGate(value); err != nil {
		r.PageGateNoDirectory = "refused: " + err.Error()
	}
	exts, _ := report["extensions"].([]any)
	for _, raw := range exts {
		e, _ := raw.(map[string]any)
		if kind, _ := e["kind"].(string); dealVerifyKinds[kind] {
			r.Extensions = append(r.Extensions, e)
		}
	}
	sort.SliceStable(r.Extensions, func(i, j int) bool { return r.Extensions[i]["kind"].(string) < r.Extensions[j]["kind"].(string) })
	r.Witnesses, _ = report["witnesses"].(map[string]any)
	return r
}

// rc47SignatureProfiles names each carried signature form by the id rc47
// gave it: capsule-cli#428 (#672) renamed them to the neutral ids
// agent-action-capsule#676 registers, and what each form signs is unchanged.
var rc47SignatureProfiles = map[string]string{
	cli.ThreeMemberRefusalProfile:  "evidencebook-refusal",
	cli.DigestBoundResponseProfile: "evidencebook-artifact-response",
	cli.WholeRefusalProfile:        "ed25519-jcs",
}

// readerAsRC47 folds a report the seam wrote back to rc47's form, at every
// depth (a composed member's, a sale thread's and a History deal's report
// too): an entry's read_by and claims and a report's reader_claims are
// dropped, a report's reader_witnesses, less its read_by, takes the place
// of its witnesses, as rc47's cadence claim replaced the direct one, and a
// carried signature's profile takes its rc47 id (rc47SignatureProfiles).
func readerAsRC47(v any) any {
	switch x := v.(type) {
	case map[string]any:
		// rc47 listed the report's kind uninterpreted; the reader now says
		// how the deal section's check of it went (actionstate#4131).
		if x["kind"] == DealReportExtension && x["read_by"] != nil {
			return map[string]any{"kind": DealReportExtension, "status": "uninterpreted"}
		}
		out := map[string]any{}
		for k, val := range x {
			switch k {
			case "read_by", "reader_claims", "reader_witnesses":
				continue
			case "claims":
				if _, isEntry := x["kind"]; isEntry {
					continue
				}
			case "refusal_signature", "response_signature":
				if sig, ok := val.(map[string]any); ok {
					if old, renamed := rc47SignatureProfiles[fmt.Sprint(sig["profile"])]; renamed {
						folded := readerAsRC47(sig).(map[string]any)
						folded["profile"] = old
						out[k] = folded
						continue
					}
				}
			}
			out[k] = readerAsRC47(val)
		}
		if w, ok := x["reader_witnesses"].(map[string]any); ok {
			folded := readerAsRC47(w).(map[string]any)
			out["witnesses"] = folded
		}
		restoreNotRead(x, out)
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = readerAsRC47(val)
		}
		return out
	}
	return v
}

// gateOutcome is a page gate's result less its reason: "pass", or "refused:
// <verdict>". rc47's refusal gave a fixed reason in parentheses; rc50's names
// the failing claim there (capsule-cli's wording, not a verdict).
func gateOutcome(s string) string {
	if s == "pass" {
		return s
	}
	for _, v := range []string{"INVALID", "INCOMPLETE"} {
		if strings.Contains(s, "calls this bundle "+v) {
			return "refused: " + v
		}
	}
	return s
}

// dealVerifyExpectedDifference is the one copy whose result differs from
// rc47's, by the seam's design (a reader adds and never weakens; plan
// revision 2 on evidencebook#735, accepted by Sherlock2): a valid cadence
// chain beside a failing direct receipt. rc47 let the cadence claim replace
// the direct one and read VALID; the core now keeps its own failing claim
// beside the reader's, so the copy reads INVALID and its page is refused.
const dealVerifyExpectedDifference = "v0-cadence-with-failing-direct-receipt"

// The draft a report's bundle_draft names: rc47 checked against -01, capsule-cli v0.1.15 against -03 (its changelog). The
// goldens stay rc47's; the comparison reads the reader's draft name as rc47's, so only that one renaming is allowed.
const (
	dealVerifyBundleDraftRC47 = "draft-mih-zhang-agent-disclosure-bundle-01"
	dealVerifyBundleDraftNow  = "draft-mih-zhang-agent-disclosure-bundle-03"
)

// earlierFormClaims is how many claims of a golden rest on a checkpoint in the
// earlier form: each names the form once.
var earlierFormClaims = map[string]int{
	"composed": 6, "composed-member-binding-broken": 6, "history": 7, "history-one-deal-dropped": 3,
	"v0-adjudicator": 1, "v0-cadence-with-failing-direct-receipt": 1, "v0-counterparty": 1, "v0-no-report-carrier": 1,
	"v0-no-section": 1, "v0-own": 1, "v0-with-a-v1-section-too": 1,
}

// dropEarlierForm removes the finding that names the earlier checkpoint form
// from the claims under v that can rest on a checkpoint, once from each, and
// returns how many had it. Anywhere else it stays, and the comparison with the
// golden fails.
func dropEarlierForm(v any) (claims int) {
	switch v := v.(type) {
	case []map[string]any:
		for _, item := range v {
			claims += dropEarlierForm(item)
		}
	case []any:
		for _, item := range v {
			claims += dropEarlierForm(item)
		}
	case map[string]any:
		for _, name := range []string{"checkpoint", "interval_coverage", "per_record_membership", "witnesses", "reader_witnesses"} {
			claim, _ := v[name].(map[string]any)
			findings, _ := claim["findings"].([]any)
			if i := slices.Index(findings, any(checkpointEarlierForm)); i >= 0 {
				claim["findings"] = slices.Delete(findings, i, i+1)
				claims++
			}
		}
		for _, item := range v {
			claims += dropEarlierForm(item)
		}
	}
	return claims
}

// rc47SignatureNotes are the goldens' copies the x-deal-v1 entry now says
// something of the signatures on (actionstate#4284): a buyer's copies for
// others, which do not carry the seller's agreement.
var rc47SignatureNotes = map[string]string{"v1-adjudicator": notFromSellerNote, "v1-counterparty": notFromSellerNote}

// restoreNotRead puts the report's kind back into not_read, where rc47's
// uninterpreted entry would have had it (actionstate#4131). dropNotRead then
// checks the member against the entries. from is the report as written.
func restoreNotRead(from, out map[string]any) {
	listed, has := out["not_read"].([]any)
	extensions, _ := from["extensions"].([]any)
	var all []any
	for _, raw := range extensions {
		e, _ := raw.(map[string]any)
		switch {
		case e["kind"] == DealReportExtension && e["read_by"] != nil:
			all = append(all, map[string]any{"kind": DealReportExtension})
		case e["status"] == "uninterpreted" && len(listed) > 0:
			all, listed = append(all, listed[0]), listed[1:]
		}
	}
	if all = append(all, listed...); has || len(all) > 0 && from["spec_version"] != nil {
		out["not_read"] = all
	}
}

// dropNotRead checks and removes the one member capsulectl 0.1.29 added to a
// verify report, which the rc47 goldens predate: not_read names exactly the
// report's uninterpreted extensions, in order. Nested reports are walked.
func dropNotRead(t *testing.T, v any) {
	t.Helper()
	switch v := v.(type) {
	case []any:
		for _, item := range v {
			dropNotRead(t, item)
		}
	case map[string]any:
		// The core sets it on a report it wrote as a whole bundle's, not on a
		// composed member's.
		if got, ok := v["not_read"]; ok {
			var want []any
			extensions, _ := v["extensions"].([]any)
			for _, e := range extensions {
				if entry := e.(map[string]any); entry["status"] == "uninterpreted" {
					want = append(want, map[string]any{"kind": entry["kind"]})
				}
			}
			require.Equal(t, want, got, "not_read names the uninterpreted extensions")
			delete(v, "not_read")
		}
		for _, item := range v {
			dropNotRead(t, item)
		}
	}
}

// The plugin's reader gives rc47's results for the goldens' copies, but for
// the one expected difference.
func TestDealVerifyReaderMatchesRC47Goldens(t *testing.T) {
	require.NotEqual(t, "1", os.Getenv("EB_WRITE_DEAL_VERIFY_GOLDENS"), "the goldens are capsule-cli rc47's; its live oracle went with the pin bump (evidencebook#735), so they are not written again")
	matches, err := filepath.Glob(filepath.Join(dealVerifyDir, "*.rc47.json"))
	require.NoError(t, err)
	require.NotEmpty(t, matches)
	for _, golden := range matches {
		name := strings.TrimSuffix(filepath.Base(golden), ".rc47.json")
		t.Run(name, func(t *testing.T) {
			var want dealVerifyResult
			// The goldens' receipts predate cll-continuity, so their chains are
			// now registered only, not witnessed (#2894); verdicts are unchanged.
			recorded := bytes.ReplaceAll(mustRead(t, golden), []byte("(the producer's time); witnessed"), []byte("(the producer's time); "+registeredOnlyText))
			require.NoError(t, json.Unmarshal(recorded, &want))
			dir := filepath.Join(dealVerifyDir, name+".witnesses.json")
			if _, err := os.Stat(dir); err != nil {
				dir = ""
			}
			got := readerResult(t, filepath.Join(dealVerifyDir, name+".json"), dir)
			b, err := json.Marshal(got)
			require.NoError(t, err)
			// capsule-cli v0.1.15 checks a bundle against draft -03; the frozen rc47 goldens say -01.
			b = bytes.ReplaceAll(b, []byte(dealVerifyBundleDraftNow), []byte(dealVerifyBundleDraftRC47))
			var norm dealVerifyResult
			require.NoError(t, json.Unmarshal(b, &norm))
			// The goldens' checkpoints are in the earlier claims form, which the
			// core now names in a finding (#3902); verdicts are unchanged.
			require.Equal(t, earlierFormClaims[name], dropEarlierForm(norm.Extensions)+dropEarlierForm(map[string]any{"witnesses": norm.Witnesses}), "claims that name the earlier form")
			said := ""
			for _, extension := range norm.Extensions {
				dropNotRead(t, extension)
				if note, ok := extension["signature_note"].(string); ok {
					said += note
					delete(extension, "signature_note")
				}
			}
			require.Equal(t, rc47SignatureNotes[name], said, "what is said of the signatures")
			if name == dealVerifyExpectedDifference {
				require.Equal(t, "VALID", want.Verdict, "rc47 read it VALID")
				require.Equal(t, "INVALID", norm.Verdict, "the failing direct receipt stays visible")
				report, _ := verifyWithDirectory(t, filepath.Join(dealVerifyDir, name+".json"), dir)
				require.Equal(t, "fail", report["witnesses"].(map[string]any)["status"], "the core's own claim is the failing direct receipt")
				require.Equal(t, "pass", report["reader_witnesses"].(map[string]any)["status"], "the cadence chain still passes")
				norm.Verdict = want.Verdict
			}
			// rc50's page gate names the failing claim where rc47's gave a
			// fixed reason; the gate's outcome and verdict are compared.
			want.PageGateNoDirectory, norm.PageGateNoDirectory = gateOutcome(want.PageGateNoDirectory), gateOutcome(norm.PageGateNoDirectory)
			require.Equal(t, want, norm)
		})
	}
}
