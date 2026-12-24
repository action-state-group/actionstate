package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/receipt"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// selfVerifyBinary is the program whose `verify --bundle` the v1 page carries:
// this binary itself, so the page shows the one Go verifier's own report of
// the copy (capsule-viewer#405, route 1). Tests point it at a built plugin.
var selfVerifyBinary = os.Executable

// v1PageVerifyTimeout bounds the page's one `verify --bundle` run.
const v1PageVerifyTimeout = 2 * time.Minute

// v1ReportPage is the receipt page of an x-deal-v1 deal's own copy: the
// bundle `deal report --bundle` writes, drawn by capsule-viewer's x-deal-v1
// receipt module, with this binary's own `verify --bundle` report of that
// bundle carried beside it (`verifierReport`). No page can run the x-deal-v1
// report rule itself, so the page shows what capsulectl reported and says so
// ("capsulectl verify reported its signature check as: pass. This page did
// not check the signature itself."); a report that fails refuses the copy on
// the page, and the page draws nothing capsulectl did not report.
//
// With proof and dirPath (deal report's --witness-directory, else the profile's
// pinned witness, v1PageWitness), verify also gets the stamp proof and the
// directory, and its x-deal-v1 entry reports the
// book's witness time (witnessed); the proof stays beside the copy, never in
// it or on the page (Sherlock2).
//
// With countersigned (v1CountersignedCopy), the page also carries the stored
// countersigned copy behind the report's countersign rung and the directory
// rows that named its signers; the page fills its COUNTERSIGNED stamp only
// from its own check of that copy (capsule-viewer#456, evidencebook#1015).
//
// With guestRun (deal report --guest-run), the page is told it shows a guest
// run, which takes no dispute, so the receipt offers and announces none
// (capsule-viewer#1110, evidencebook-skills#990). The bundle is the same.
//
// With own (your own copy), the page also carries youChose, one "you chose
// <label>" line for each answer the person gave (v1YouChose), as the array
// `you_chose` and the option `youChose` (capsule-viewer#1438, evidencebook#1682).
// The array is present, and empty when there is no human choice to show, only
// for an own copy: a shared copy carries neither the key nor the option
// (Sherlock2). An empty array does not say no act is sealed (a standing
// intent seals an act with no choice); the page reads that from the bundle.
//
// With own (your own copy), each check this run made carries by and at in the
// embedded report (stampOwnChecks), so the page can say "checked by your
// capsulectl at <time>"; a copy for someone else carries neither.
func v1ReportPage(ctx context.Context, bundle []byte, verifyCommand string, proof *entryProof, dirPath string, countersigned *v1PageCountersignedCopy, guestRun, own bool, youChose []string, youSaidNo bool, approvalNotes []string, verified ...[]byte) ([]byte, error) {
	return v1ReportPageJudged(ctx, nil, nil, bundle, verifyCommand, proof, dirPath, countersigned, guestRun, own, youChose, youSaidNo, approvalNotes, verified...)
}

// v1ReportPageJudged is v1ReportPage with the judged section of your own page
// (judgedSection; nil for none).
func v1ReportPageJudged(ctx context.Context, judged map[string]interface{}, ownOrderChecks *orderChecks, bundle []byte, verifyCommand string, proof *entryProof, dirPath string, countersigned *v1PageCountersignedCopy, guestRun, own bool, youChose []string, youSaidNo bool, approvalNotes []string, verified ...[]byte) ([]byte, error) {
	// The page draws no held order, so it carries none (evidencebook#2107). It is
	// taken out before anything reads the bundle, so the report and the page
	// speak of the same bytes (#2844); a report already made over a bundle that
	// held one is of other bytes, and is made again. What held each order goes to
	// your own page as data beside the bundle (evidencebook#2395): it holds the
	// host's free text, which the bootstrap escapes.
	heldOrders, err := heldOrdersOf(bundle)
	if err != nil {
		return nil, err
	}
	bundle, held, err := withoutHeldOrders(bundle)
	if err != nil {
		return nil, err
	}
	if held {
		verified = nil
	}
	decoded, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return nil, err
	}
	if err := refuseMLDSAPage(ctx, decoded); err != nil {
		return nil, err
	}
	ranAt := time.Now()
	// A caller that has already verified this bundle, to admit it, gives that
	// report, so the page says what admitted it.
	var report []byte
	if len(verified) > 0 {
		report = verified[0]
	} else if report, err = selfVerifyReport(ctx, bundle, proof, dirPath, nil); err != nil {
		return nil, err
	}
	// Your own copy names this binary as the checker of the checks it ran
	// (evidencebook#1617); a shared copy's report stays as verify printed it.
	if own {
		if report, err = stampOwnChecks(report, ranAt); err != nil {
			return nil, err
		}
	}
	// Numbers stay json.Number: the emitter canonicalizes the bundle (JCS).
	var b map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(bundle))
	dec.UseNumber()
	if err := dec.Decode(&b); err != nil {
		return nil, err
	}
	module, err := receipt.Module(receipt.Deal)
	if err != nil {
		return nil, err
	}
	boot := map[string]any{"verifier_report": json.RawMessage(report), "verify_command": verifyCommand}
	if countersigned != nil {
		boot["countersigned_copy"] = countersigned
	}
	// Added only for your own copy, so a shared page never names the choice.
	youChoseOption := ""
	if own {
		if youChose == nil {
			youChose = []string{}
		}
		boot["you_chose"], youChoseOption = youChose, ", youChose: capsulectlDealPage.you_chose"
		// The person's latest answer is a no and nothing is sealed: the page says "You said no"
		// (the viewer's youSaidNo option); omitted otherwise, and on a copy for someone else.
		if youSaidNo {
			boot["you_said_no"] = true
			youChoseOption += ", youSaidNo: capsulectlDealPage.you_said_no"
		}
	}
	// The held orders, their reasons and figures and your answer (the viewer's heldOrders
	// option): private terms, so your own copy only, and only when one was held.
	if own && heldOrders != nil {
		boot["held_orders"] = heldOrders
		youChoseOption += ", heldOrders: capsulectlDealPage.held_orders"
	}
	// How the rules were approved and how the order was admitted, as whole sentences this side worded
	// (the viewer draws each as text and chooses nothing); added only when there is one, so every other
	// page is written as before. A shared copy is given its own words by the caller.
	approvalOption := ""
	if len(approvalNotes) > 0 {
		boot["approval_notes"], approvalOption = approvalNotes, ", approvalNotes: capsulectlDealPage.approval_notes"
	}
	// The judged rows, on your own page only; labelled judged by the viewer.
	judgedOption := ""
	if own && judged != nil {
		boot["judged"], judgedOption = judged, ", judged: capsulectlDealPage.judged"
	}
	// The holder's order checks, on your own page only (actionstate#3185).
	orderOption := ""
	if own && ownOrderChecks != nil {
		boot["order_checks"], orderOption = ownOrderChecks, ", orderChecks: capsulectlDealPage.order_checks"
	}
	// Added only for a guest run, so every other page is written as before.
	guestOption := ""
	if guestRun {
		boot["guest_run"], guestOption = true, ", guestRun: capsulectlDealPage.guest_run"
	}
	keys, err := pageKeys(ctx)
	if err != nil {
		return nil, err
	}
	keys = pageRecordKeys(keys, decoded)
	keyOption := ""
	if len(keys) > 0 {
		list := make([]map[string]any, len(keys))
		for i, k := range keys {
			pub := make([]int, len(k.Pub))
			for j, b := range k.Pub {
				pub[j] = int(b)
			}
			list[i] = map[string]any{"kty": k.Kty, "alg": k.Alg, "crv": k.Crv, "pub": pub}
		}
		boot["candidate_keys"], keyOption = list, `, candidateKeys: capsulectlDealPage.candidate_keys, candidateKeysSource: "page"`
	}
	// A page that is not your own is a copy made for someone else, so it says so
	// (the viewer's trust.copy): its times then print in UTC, as the sender saw
	// them, not in the reader's zone (evidencebook#3208).
	trustOption := ""
	if !own {
		trustOption = `, trust: { copy: "shared" }`
	}
	// json.Marshal escapes <, > and &, so the data cannot close its element.
	data, err := json.Marshal(boot)
	if err != nil {
		return nil, err
	}
	// The emitter refuses a bootstrap that holds one of its placeholders
	// (__TITLE_SLOT__ and the rest), and a host's label for an option is free
	// text. Underscores occur only inside JSON strings, so escaping every "__"
	// keeps the decoded value and breaks every placeholder.
	data = bytes.ReplaceAll(data, []byte("__"), []byte(`\u005f\u005f`))
	bootstrap := `globalThis.capsulectlDealPage = Object.freeze(` + string(data) + `);
renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, { verifierReport: capsulectlDealPage.verifier_report, verifyCommand: capsulectlDealPage.verify_command, verifierHint: capsulectlDealPage.verify_command, countersignedCopy: capsulectlDealPage.countersigned_copy` + youChoseOption + approvalOption + judgedOption + orderOption + guestOption + keyOption + trustOption + ` });`
	page, err := emitter.EmitEvidenceGraphHTMLWithOptions(b, pageruntime.IIFE, emitter.Options{
		Title:             "Deal report",
		CoreRuntimeSHA256: pageruntime.SHA256,
		Modules:           []emitter.Module{module},
		Bootstrap:         bootstrap,
	})
	if err != nil {
		return nil, err
	}
	return []byte(page), nil
}

// v1PageCountersignedCopy is what a v1 receipt page carries for its own
// check of the deal's countersign rung: the stored countersigned bundle, as
// stored, and the countersigner rows ({name, key_ids, independent_of}, the
// shape of capsule-cli's directory rows; {name, key_ids} is
// agent-action-capsule's CountersignerSource) that named its signers.
type v1PageCountersignedCopy struct {
	Bundle         json.RawMessage          `json:"bundle"`
	Countersigners []v1PageCountersignerRow `json:"countersigners"`
}

// IndependentOf is the row's independent_of list as the directory states
// it. The page, not capsulectl, decides from it whether the row lists the
// signer as independent of both parties (capsule-viewer#457, u649), and
// says so when it does not (evidencebook#1019).
type v1PageCountersignerRow struct {
	Name          string   `json:"name"`
	KeyIDs        []string `json:"key_ids"`
	IndependentOf []string `json:"independent_of,omitempty"`
}

// v1CountersignedCopy is the copy a page carries for stamp, or nil when it
// has no rung: the stored bundle of the entry that decides the rung
// (storedCountersignOf), with a row for each signer resolved on that bundle,
// named as the profile's countersigner directory names it and with that
// row's independent_of. Two directory rows that share a name but state
// different lists stay two page rows, so each key keeps its own row's list.
func v1CountersignedCopy(stamp dealGradeCountersign) *v1PageCountersignedCopy {
	if stamp.Rung == "" || stamp.copy == nil {
		return nil
	}
	var rows []v1PageCountersignerRow
	at := map[string]int{}
	for _, e := range stamp.Entries {
		if e.State != "resolved" || e.BundleDigest != stamp.copyDigest {
			continue
		}
		// JSON keys the row by its name and its list unambiguously; a string
		// and a string slice always encode, so the error is never set.
		id, _ := json.Marshal([]any{e.Signer, e.independentOf})
		i, ok := at[string(id)]
		if !ok {
			i = len(rows)
			at[string(id)] = i
			rows = append(rows, v1PageCountersignerRow{Name: e.Signer, IndependentOf: e.independentOf})
		}
		if !slices.Contains(rows[i].KeyIDs, e.KeyID) {
			rows[i].KeyIDs = append(rows[i].KeyIDs, e.KeyID)
		}
	}
	return &v1PageCountersignedCopy{Bundle: stamp.copy, Countersigners: rows}
}

// heldOrdersOf is the bundle's held orders, nil when it has none.
func heldOrdersOf(bundle []byte) (any, error) {
	var b struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	if err := json.Unmarshal(bundle, &b); err != nil {
		return nil, err
	}
	var member struct {
		HeldOrders json.RawMessage `json:"held_orders"`
	}
	if raw, ok := b.Extensions[v1HeldOrdersExtension]; !ok {
		return nil, nil
	} else if err := json.Unmarshal(raw, &member); err != nil || member.HeldOrders == nil {
		return nil, err
	}
	return member.HeldOrders, nil
}

// withoutHeldOrders returns bundle without the holder's held orders, and
// whether it had any. The member holds the host's free text, which the emitter
// refuses when it spells one of its placeholders.
func withoutHeldOrders(bundle []byte) ([]byte, bool, error) {
	var b map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(bundle))
	dec.UseNumber()
	if err := dec.Decode(&b); err != nil {
		return nil, false, err
	}
	exts, _ := b["extensions"].(map[string]interface{})
	if _, ok := exts[v1HeldOrdersExtension]; !ok {
		return bundle, false, nil
	}
	delete(exts, v1HeldOrdersExtension)
	out, err := json.Marshal(b)
	return out, true, err
}

// selfVerifyReport runs this binary's `verify --bundle` on bundle and returns
// its JSON report (capsule-cli-result/v1). verify exits non-zero for a
// verdict other than VALID; that report is still the one to carry, so only
// output that is not such a report is an error. extra are further verify
// flags (an x-deal-v0 page's --countersign-directory and --producer-key).
func selfVerifyReport(ctx context.Context, bundle []byte, proof *entryProof, dirPath string, extra []string) ([]byte, error) {
	exe, err := selfVerifyBinary()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "capsulectl-deal-page-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "bundle.json")
	if err := os.WriteFile(path, bundle, 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, v1PageVerifyTimeout)
	defer cancel()
	args := []string{"verify", "--bundle", path}
	if proof != nil && dirPath != "" {
		raw, err := json.Marshal(proof)
		if err != nil {
			return nil, err
		}
		proofPath := filepath.Join(dir, "proof.json")
		if err := os.WriteFile(proofPath, raw, 0o600); err != nil {
			return nil, err
		}
		args = append(args, "--"+stampProofFlag, proofPath, "--witness-directory", dirPath)
	}
	args = append(args, extra...)
	for _, key := range pageKeyHex(ctx) {
		args = append(args, "--trusted-cose-key", key)
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("verify --bundle for the page: %w", ctx.Err())
	}
	// A report has a verdict and the bundle's digest; capsulectl's error
	// envelope shares the spec_version but has neither, and is no report.
	var probe struct {
		SpecVersion  string          `json:"spec_version"`
		Verdict      string          `json:"verdict"`
		BundleDigest string          `json:"bundle_digest"`
		Error        json.RawMessage `json:"error"`
	}
	if json.Unmarshal(stdout.Bytes(), &probe) != nil || probe.SpecVersion != "capsule-cli-result/v1" ||
		probe.Verdict == "" || probe.BundleDigest == "" || probe.Error != nil {
		var exitErr *exec.ExitError
		if runErr != nil && !errors.As(runErr, &exitErr) {
			return nil, fmt.Errorf("verify --bundle for the page: %w", runErr)
		}
		return nil, fmt.Errorf("verify --bundle for the page gave no report: %s", bytes.TrimSpace(stderr.Bytes()))
	}
	return bytes.TrimSpace(stdout.Bytes()), nil
}
