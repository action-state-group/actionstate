package dealprofile

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The vectors Go, Python and Rust read (actionstate#4158).
func TestPersonalDataVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/personal-data/scan.json")
	require.NoError(t, err)
	var cases []struct {
		Name        string         `json:"name"`
		Record      map[string]any `json:"record"`
		LocalValues []string       `json:"local_values"`
		Refused     *string        `json:"refused"`
	}
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)
	for _, c := range cases {
		err := stagePersonalData(c.Record, c.LocalValues)
		if c.Refused == nil {
			assert.NoError(t, err, c.Name)
			continue
		}
		assert.ErrorContains(t, err, *c.Refused, c.Name)
	}
}
