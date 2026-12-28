package dealprofile

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinDealprofileSchemaLeaves(t *testing.T) {
	// Record with valid canonicalization/personal_data/wording but multiple
	// schema violations to pin schemaLeaves depth-first leaf extraction and
	// English localized wording.
	raw := []byte(`{"x-deal-v0":{"canonicalization":"jcs","profile":"x-deal-v0","record_type":"offer","version":"0"}}`)
	err := Check(raw, nil)
	require.Error(t, err)
	var se *StageError
	require.True(t, errors.As(err, &se))
	assert.Equal(t, StageSchema, se.Stage)
	require.NotEmpty(t, se.Causes)
	assert.Equal(t, se.Causes[0], se.Detail)
	for _, cause := range se.Causes {
		assert.True(t, len(cause) > 0 && cause[0] == '/', "cause must start with JSON Pointer slash: %q", cause)
		assert.Contains(t, cause, ": ")
	}
}
