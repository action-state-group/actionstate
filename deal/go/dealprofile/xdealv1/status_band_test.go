// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The shared value_band cases (actionstate#4384).
func TestValueBandCases(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/deal-v1/value-band/cases.json")
	require.NoError(t, err)
	var file struct {
		Cases []struct {
			Name  string     `json:"name"`
			Terms Terms      `json:"terms"`
			Rows  []Row      `json:"rows"`
			Band  *ValueBand `json:"value_band"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Cases)
	for _, c := range file.Cases {
		assert.Equal(t, c.Band, valueBand(c.Terms, c.Rows), c.Name)
	}
}
