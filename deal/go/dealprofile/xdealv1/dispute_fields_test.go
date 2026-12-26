// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/records/dispute-fields.json: the members a dispute needs
// (PROFILE.md section 3.3, evidencebook#3406), each present, absent (the
// other vectors) and altered. Rust and Python read the same file. A record
// that passes also reads into the Go types with no member lost.
func TestDisputeFieldRecords(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/deal-v1/records/dispute-fields.json")
	require.NoError(t, err)
	var v struct {
		Cases []struct {
			Name   string          `json:"name"`
			Record json.RawMessage `json:"record"`
			Valid  bool            `json:"valid"`
			Stage  string          `json:"stage"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &v))
	require.NotEmpty(t, v.Cases)
	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			err := Check(c.Record)
			if !c.Valid {
				var se *StageError
				require.True(t, errors.As(err, &se), "%v", err)
				assert.Equal(t, c.Stage, se.Stage)
				return
			}
			require.NoError(t, err)
			rec, err := Decode(c.Record)
			require.NoError(t, err)
			again, _, err := Encode(rec)
			require.NoError(t, err)
			assert.JSONEq(t, string(c.Record), string(again))
		})
	}
}
