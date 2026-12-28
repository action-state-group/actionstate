package dealprofile

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// actionstate#3827: a fingerprinted account passes the personal-data scan and
// a full one does not, on the vectors Python and Rust also read.
func TestAccountFormVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/deal-account-form.json")
	require.NoError(t, err)
	var v struct{ Passes, Refused []string }
	require.NoError(t, json.Unmarshal(raw, &v))
	require.NotEmpty(t, v.Passes)
	require.NotEmpty(t, v.Refused)
	scan := func(account string) error {
		return stagePersonalData(map[string]any{"terms": map[string]any{"conditions": map[string]any{"bank_account": account}}}, nil)
	}
	for _, account := range v.Passes {
		assert.NoError(t, scan(account), account)
	}
	for _, account := range v.Refused {
		assert.ErrorContains(t, scan(account), "raw phone number", account)
	}
}
