package xdealv1_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// The shared nesting vectors (testdata/x-deal-v1-nesting), as Rust and Python
// read them: 128 levels pass, 129 are refused (actionstate#4303).
func TestNestingVectors(t *testing.T) {
	read := func(depth int) []byte {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "x-deal-v1-nesting", fmt.Sprintf("nesting-%d.json", depth)))
		require.NoError(t, err)
		var f struct {
			RecordText string `json:"record_text"`
		}
		require.NoError(t, json.Unmarshal(raw, &f))
		return []byte(f.RecordText)
	}
	require.NoError(t, xdealv1.Check(read(128)))
	_, err := xdealv1.Decode(read(128))
	require.NoError(t, err)
	var stage *xdealv1.StageError
	require.ErrorAs(t, xdealv1.Check(read(129)), &stage)
	assert.Equal(t, xdealv1.StageCanonicalization, stage.Stage)
}
