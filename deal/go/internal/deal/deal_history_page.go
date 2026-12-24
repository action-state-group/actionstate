package deal

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/historyselection"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// historyPageHTML draws a sent History (x-history-selection/v0) as a page
// with capsule-viewer's history-selection module (one-viewer row 9b,
// evidencebook#1143): the page's rows, refusal and seal are the module's, its
// verification section and "For checkers" are the core's. The core names no
// command of its own, so the host passes verifyCommand as the page's
// verifierHint (capsule-viewer#532); the report is `verify --bundle` run on the
// bundle, as the deal pages' is (selfVerifyReport).
func historyPageHTML(ctx context.Context, b map[string]interface{}, verifyCommand string) (string, error) {
	bundle, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	// The emitter canonicalizes the bundle as the verifier decodes it, so the
	// page embeds the value the file's digest is computed over.
	value, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return "", err
	}
	if err := refuseMLDSAPage(ctx, value); err != nil {
		return "", err
	}
	report, err := selfVerifyReport(ctx, bundle, nil, "", nil)
	if err != nil {
		return "", err
	}
	module, err := historyselection.Module()
	if err != nil {
		return "", err
	}
	// A History is sent to someone else, so the page says it is a shared copy
	// (`trust.copy`): times print in UTC, as the sender saw them (evidencebook#1156).
	keys, err := pageKeys(ctx)
	if err != nil {
		return "", err
	}
	page, err := emitter.BuildOfflineHTML(value, pageruntime.IIFE, emitter.OfflineOptions{
		Audience:          "*",
		Title:             "History sent to someone deciding whether to deal",
		ThemeCSS:          dealThemeCSS,
		CoreRuntimeSHA256: pageruntime.SHA256,
		Modules:           []emitter.Module{module},
		VerifierReport:    string(report),
		CandidateKeys:     pageRecordKeys(keys, value),
		VerifierHint:      verifyCommand,
		TrustCopy:         "shared",
	})
	if err != nil {
		return "", fmt.Errorf("drawing the History page: %w", err)
	}
	return page, nil
}
