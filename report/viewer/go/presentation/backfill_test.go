// SPDX-License-Identifier: BSD-3-Clause

package presentation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The shared cases (vectors/backfill-only/cases.json) are answered alike by
// the viewer's TypeScript backfillOnly (ts/test/backfill-only-vectors.test.ts).
func TestBackfillOnlySharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "vectors", "backfill-only", "cases.json"))
	require.NoError(t, err)
	var cases []struct {
		Name     string          `json:"name"`
		Result   json.RawMessage `json:"result"`
		Imported bool            `json:"imported"`
	}
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)
	for _, c := range cases {
		require.Equal(t, c.Imported, BackfillOnly(c.Result), c.Name)
	}
}

func TestBackfillOnlyRefusesInvalidJSON(t *testing.T) {
	for _, in := range []string{"", "{", "not json", "null"} {
		require.False(t, BackfillOnly([]byte(in)), in)
	}
	genuine := `{"coverage_report":{"requirements":[{"sources":[{"record_count":1,"contemporaneous_count":0,"backfilled_count":1}]}]}}`
	require.True(t, BackfillOnly([]byte(genuine)))
	// Text after the value is invalid JSON, which JSON.parse refuses.
	for _, tail := range []string{"]", "}", " x", "{}"} {
		require.False(t, BackfillOnly([]byte(genuine+tail)), tail)
	}
	require.True(t, BackfillOnly([]byte(" \n"+genuine+"\n ")))
}
