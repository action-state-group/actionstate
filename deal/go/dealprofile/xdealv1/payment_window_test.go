// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A row whose payment check waits for the window (actionstate#713) fails it
// once at is after window_end, and not before: the shared cases Rust and
// Python run too.
func TestAPendingPaymentFailsAfterTheWindow(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/deal-v1/payment-window/cases.json")
	require.NoError(t, err)
	var file struct {
		Cases []struct {
			Name   string    `json:"name"`
			Row    StatusRow `json:"row"`
			At     string    `json:"at"`
			Check  string    `json:"check"`
			Status string    `json:"status"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Cases)
	for _, c := range file.Cases {
		in, err := ResolveRow(c.Row, c.At, nil)
		require.NoError(t, err, c.Name)
		assert.Equal(t, c.Check, in.Check, c.Name)
		res, err := rowstatus.Compute(in)
		require.NoError(t, err, c.Name)
		assert.Equal(t, c.Status, res.Status, c.Name)
	}
}
