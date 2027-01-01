// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Admission counts no ruling of a deal whose agreement names a backup
// adjudicator, final or adverse (actionstate#4452).
func TestAdmissionCountsNoRulingWithABackupNamed(t *testing.T) {
	raw, err := os.ReadFile("../../../../testdata/deal-v1/report-verify/backup.json")
	require.NoError(t, err)
	var f struct {
		Cases []struct{ Name, First string } `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &f))
	against := xdealv1.RoleSeller
	rows := []xdealv1.ReportRow{{ID: "r", Ruling: &xdealv1.ReportRuling{Record: "ruling", Against: &against, Final: true}}}
	for _, c := range f.Cases {
		first, err := hex.DecodeString(c.First)
		require.NoError(t, err)
		// The relied-on record stands in for the ruling: only its time and
		// signer are read.
		book := xdealv1.ReportBook{Agreement: first, ReliedOn: map[string]json.RawMessage{"ruling": first}}
		got, err := reportVerdicts(rows, book, book.ReliedOn, xdealv1.RoleSeller)
		require.NoError(t, err, c.Name)
		switch c.Name {
		case "backup-final-mark-not-counted":
			assert.Empty(t, got)
		case "no-backup-final-on-a-row-not-ruled":
			require.Len(t, got, 1)
			assert.True(t, got[0].Adverse)
			assert.True(t, got[0].Final)
		}
	}
}
