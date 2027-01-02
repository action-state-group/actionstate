// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

const (
	anotherTool  = "the tool that defines them"
	unknownState = `his copy's report holds a value this version does not know (rows_state: "partly"), so this version cannot check the report; it has neither passed nor failed. It was probably made with a newer version: update capsulectl and its plugins, then verify again.`
)

// unknownToThisVersion has the report rule meet a value of a later version.
func unknownToThisVersion(t *testing.T) {
	t.Helper()
	//nolint:antislop // dealV1ReportVerifier is the seam the report rule keeps for tests; this version signs no copy with an unknown value
	t.Cleanup(func() { dealV1ReportVerifier = verifyV1Report })
	//nolint:antislop // the same seam
	dealV1ReportVerifier = func([]byte, []byte) error {
		return &xdealv1.UnknownValueError{Field: "rows_state", Value: "partly", Refusal: errors.New("not one of them")}
	}
}

// verifySays is the verdict and the say of `deal verify --bundle`.
func verifySays(t *testing.T, file string) (verdict, say string, err error) {
	t.Helper()
	out, err := invokeShipped(t, "verify", "--bundle", file)
	var read struct{ Verdict, Say string }
	require.NoError(t, json.Unmarshal([]byte(out), &read), out)
	return read.Verdict, read.Say, err
}

// A copy with a value this version doesn't know says so to the person, with
// the step that helps, and names no other tool: this is the tool that reads it
// (actionstate#4629).
func TestACopyWithAnUnknownValueSaysWhatHelps(t *testing.T) {
	h := copyDeal(t)
	shared := readersCopy(t, h, "counterparty")
	own := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	require.Contains(t, string(mustRead(t, own)), xdealv1.CounterpartyHalfExtension)
	// What the holder's own checks answered is read by no verifier, so the line
	// names it, as on every own copy; here it would hide what is tested.
	own = rewriteBundle(t, own, func(exts map[string]interface{}) { delete(exts, v1CodeChecksExtension) })
	foreign := rewriteBundle(t, shared, func(exts map[string]interface{}) { exts["x-someone-else/v0"] = map[string]interface{}{} })
	value := exactBundle(t, string(mustRead(t, own)))
	read := func(kind string) (map[string]any, []aacbundle.ClaimResult, bool) { //nolint:antislop // what cli.ExtensionReader.Read returns
		return newDealReader().Read(&cli.ExtensionContext{Value: value}, kind)
	}
	unknownToThisVersion(t)
	// One claim for the three parts, the deal entry's.
	deal, claims, entered := read(DealProfileV1)
	require.True(t, entered)
	assert.Equal(t, []aacbundle.ClaimResult{{Status: "not_shown", Findings: []string{DealReportFormUnknown}}}, claims)
	report, claims, entered := read(DealReportExtension)
	assert.True(t, entered)
	assert.Empty(t, claims)
	assert.Equal(t, map[string]any{"kind": DealReportExtension, "status": "incomplete", "report": "standalone", "note": deal["note"]}, report)
	half, claims, entered := read(xdealv1.CounterpartyHalfExtension)
	assert.True(t, entered)
	assert.Empty(t, claims)
	assert.Equal(t, map[string]any{"kind": xdealv1.CounterpartyHalfExtension, "status": "pass"}, half)
	for name, file := range map[string]string{"shared": shared, "own, with the other side's half": own} {
		verdict, say, err := verifySays(t, file)
		require.ErrorIs(t, err, cli.ErrPartial, name)
		assert.Equal(t, "INCOMPLETE", verdict, name)
		assert.Equal(t, "I couldn't check this file here. T"+unknownState, say, name)
	}
	// Another extension this tool doesn't read keeps its sentence, alone.
	verdict, say, err := verifySays(t, foreign)
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.Equal(t, "INCOMPLETE", verdict)
	assert.Contains(t, say, "Not checked here: x-someone-else/v0, which this tool does not interpret")
	assert.NotContains(t, say, DealReportExtension)
	assert.Equal(t, 1, strings.Count(say, unknownState), say)
	// A failure comes first.
	broken := rewriteBundle(t, own, func(exts map[string]interface{}) {
		proof := exts[xdealv1.CounterpartyHalfExtension].(map[string]interface{})["stamp_proof"].(map[string]interface{})
		proof["book_checkpoint"] = proof["shelf_checkpoint"]
	})
	verdict, say, err = verifySays(t, broken)
	require.ErrorIs(t, err, cli.ErrBundleInvalid)
	assert.Equal(t, "INVALID", verdict)
	assert.NotContains(t, say, unknownState)
}

// A person's own copy that passes doesn't say that the other side's half wasn't
// checked: it was (actionstate#4638). What nobody read is still named.
func TestAPassingOwnCopyDoesNotSendTheHalfToAnotherTool(t *testing.T) {
	h := copyDeal(t)
	own := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	require.Contains(t, string(mustRead(t, own)), xdealv1.CounterpartyHalfExtension)
	verdict, say, err := verifySays(t, own)
	require.NoError(t, err)
	assert.Equal(t, "VALID", verdict)
	assert.NotContains(t, say, xdealv1.CounterpartyHalfExtension)
	assert.Contains(t, say, "Not checked here: "+v1CodeChecksExtension+", which this tool does not interpret")
	verdict, say, err = verifySays(t, rewriteBundle(t, own, func(exts map[string]interface{}) { delete(exts, v1CodeChecksExtension) }))
	require.NoError(t, err)
	assert.Equal(t, "VALID", verdict)
	assert.NotContains(t, say, "Not checked here")
	// A half without the deal section it is checked with was read by nothing.
	_, say, _ = verifySays(t, rewriteBundle(t, own, func(exts map[string]interface{}) { delete(exts, DealProfileV1) }))
	assert.Contains(t, say, xdealv1.CounterpartyHalfExtension)
}

// A purchase's copy with a selling-rules entry says that, and no update.
func TestAPurchaseWithASellingRulesEntrySaysSo(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json"))
	tickCovering(t)
	file := filepath.Join(t.TempDir(), "copy.json")
	require.NoError(t, os.WriteFile(file, copyThatSays(t, dealID, map[string]any{"selling_rules": noRulesRun}), 0o600))
	verdict, say, err := verifySays(t, file)
	require.ErrorIs(t, err, cli.ErrPartial)
	assert.Equal(t, "INCOMPLETE", verdict)
	assert.Equal(t, "I couldn't check this file here. "+rulesOnAPurchase, say)
}

// A file made of several copies says it of a member, once for two of them.
func TestAMemberWithAnUnknownValueIsSaidOfAMember(t *testing.T) {
	h := copyDeal(t)
	bundle := func(audience string) map[string]any {
		return exactBundle(t, string(mustRead(t, readersCopy(t, h, audience))))
	}
	one, two := bundle("counterparty"), bundle("audit")
	container := bundle("counterparty")
	delete(container, "extensions")
	file := filepath.Join(t.TempDir(), "composed.json")
	raw, err := json.Marshal(composeCopies(t, container, one, two))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file, raw, 0o600))
	_, say, _ := verifySays(t, file)
	require.NotContains(t, say, anotherTool, "the file as it is")
	unknownToThisVersion(t)
	verdict, say, err := verifySays(t, file)
	require.Error(t, err)
	assert.Equal(t, "INCOMPLETE", verdict, say)
	assert.Equal(t, 1, strings.Count(say, "One of the copies in this file: t"+unknownState), say)
	assert.Equal(t, 1, strings.Count(say, unknownState), say)
	assert.NotContains(t, say, anotherTool)
}
