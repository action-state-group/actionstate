// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"errors"
	"fmt"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAReportWithAnUnknownValueIsNotShownRatherThanFailed(t *testing.T) {
	unknown := &xdealv1.UnknownValueError{Field: "rows_state", Value: "partly", Refusal: errors.New("rows_state is not one of them")}
	entry := dealReportUnknownEntry(DealProfileV1, fmt.Errorf("xdealv1: %w", unknown))
	require.NotNil(t, entry)
	assert.Equal(t, "incomplete", entry["status"])
	assert.Equal(t, []string{DealReportFormUnknown}, entry["findings"])
	assert.Equal(t, `this copy's report holds a value this version does not know (rows_state: "partly"), so this version cannot check the report; it has neither passed nor failed. `+
		"It was probably made with a newer version: update capsulectl and its plugins, then verify again.", entry["note"])

	err := dealReportUnknownRefusal(entry)
	require.ErrorIs(t, err, cli.ErrPartial)
	require.NotErrorIs(t, err, cli.ErrBundleInvalid)
	assert.ErrorContains(t, err, entry["note"].(string))
}

func TestABrokenReportIsNotReadAsAnUnknownForm(t *testing.T) {
	assert.Nil(t, dealReportUnknownEntry(DealProfileV1, errors.New("a signature does not verify")))
	assert.NoError(t, dealReportUnknownRefusal(map[string]any{"status": "fail", "findings": []string{DealV1ReportRuleFailed}}))
}
