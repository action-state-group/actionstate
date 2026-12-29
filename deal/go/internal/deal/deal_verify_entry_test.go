// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"errors"
	"fmt"
	"testing"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAReportWithAnUnknownValueIsNotShownRatherThanFailed(t *testing.T) {
	unknown := &xdealv1.UnknownValueError{Field: "rows_state", Value: "partly", Refusal: errors.New("rows_state is not one of them")}
	note, is := unknownReportNote(fmt.Errorf("xdealv1: %w", unknown))
	require.True(t, is)
	assert.Equal(t, `this copy's report holds a value this version does not know (rows_state: "partly"), so this version cannot check the report; it has neither passed nor failed. `+
		"It was probably made with a newer version: update capsulectl and its plugins, then verify again.", note)

	err := dealReportUnknownRefusal([]string{DealReportFormUnknown}, note)
	require.ErrorIs(t, err, cli.ErrPartial)
	require.NotErrorIs(t, err, cli.ErrBundleInvalid)
	assert.ErrorContains(t, err, note)
}

func TestABrokenReportIsNotReadAsAnUnknownForm(t *testing.T) {
	note, is := unknownReportNote(errors.New("a signature does not verify"))
	assert.False(t, is)
	assert.Empty(t, note)
	assert.NoError(t, dealReportUnknownRefusal([]string{DealV1ReportRuleFailed}, "the rule failed"))
}

// The whole verify of a real copy whose report rule meets an unknown value
// reads INCOMPLETE, and the same copy with a second fault reads INVALID.
func TestVerifyOfACopyWithAnUnknownValue(t *testing.T) {
	h := copyDeal(t)
	raw := mustRead(t, readersCopy(t, h, "counterparty"))
	value, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)
	verdict, _, _, err := dealAssess(value)
	require.NoError(t, err)
	require.Equal(t, "VALID", verdict)

	//nolint:antislop // dealV1ReportVerifier is the seam the report rule keeps for tests; a signed copy with an unknown value cannot be made here
	t.Cleanup(func() { dealV1ReportVerifier = verifyV1Report })
	//nolint:antislop // the same seam
	dealV1ReportVerifier = func([]byte, []byte) error {
		return &xdealv1.UnknownValueError{Field: "rows_state", Value: "partly", Refusal: errors.New("not one of them")}
	}
	entry := DealReportEntry(value, aacbundle.VerificationResult{})
	require.Equal(t, "incomplete", entry["status"], entry)
	assert.Equal(t, "standalone", entry["report"])
	require.ErrorIs(t, CheckDealStandaloneReport(value), cli.ErrPartial)
	verdict, _, _, err = dealAssess(value)
	require.NoError(t, err)
	assert.Equal(t, "INCOMPLETE", verdict)

	// A second fault: a counterparty half on a copy that may carry none.
	value["extensions"].(map[string]interface{})[xdealv1.CounterpartyHalfExtension] = map[string]interface{}{}
	entry = DealReportEntry(value, aacbundle.VerificationResult{})
	require.Equal(t, "fail", entry["status"], entry)
	assert.NotContains(t, entry["note"], "newer version")
	require.ErrorIs(t, CheckDealStandaloneReport(value), cli.ErrBundleInvalid)
	verdict, _, _, err = dealAssess(value)
	require.NoError(t, err)
	assert.Equal(t, "INVALID", verdict)
}
