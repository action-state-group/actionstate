// SPDX-License-Identifier: Apache-2.0

package standardhistory_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/internal/plugin/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every case of vectors/standard-history-reader, the input handling the
// Python and TypeScript checks share. A case that expects an error passes
// when Go refuses it either while decoding the inputs into its types or in
// CheckAs; the boundary is recorded per case in the test output.

type readerCase struct {
	ID     string `json:"id"`
	Inputs struct {
		Card       json.RawMessage `json:"card"`
		CardText   *string         `json:"card_text"`
		Policy     json.RawMessage `json:"policy"`
		AsOf       json.RawMessage `json:"as_of"`
		Deals      json.RawMessage `json:"deals"`
		Derivation *string         `json:"derivation"`
	} `json:"inputs"`
	Expected struct {
		Properties map[string]string `json:"properties"`
		Standard   bool              `json:"standard"`
		Fails      []string          `json:"fails"`
		Error      bool              `json:"error"`
	} `json:"expected"`
}

// check decodes the case's inputs as the Go API takes them and runs CheckAs.
func (tc readerCase) check() (map[string]string, error) {
	var policy *standardhistory.Policy
	var asOf *standardhistory.AsOf
	var deals []standardhistory.Deal
	for _, in := range []struct {
		raw json.RawMessage
		dst any
	}{{tc.Inputs.Policy, &policy}, {tc.Inputs.AsOf, &asOf}, {tc.Inputs.Deals, &deals}} {
		if len(in.raw) == 0 {
			continue
		}
		if err := json.Unmarshal(in.raw, in.dst); err != nil {
			return nil, err
		}
	}
	card := []byte(tc.Inputs.Card)
	if tc.Inputs.CardText != nil {
		card = []byte(*tc.Inputs.CardText)
	}
	return standardhistory.CheckAs(*tc.Inputs.Derivation, card, policy, asOf, deals)
}

func TestReaderVectors(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "standard-history-reader", "vectors.json"))
	require.NoError(t, err)
	var c struct {
		Spec       string       `json:"spec"`
		Properties []string     `json:"properties"`
		Count      int          `json:"count"`
		Cases      []readerCase `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(data, &c))
	require.Len(t, c.Cases, c.Count)
	assert.Equal(t, "spec/standard-history-v0.md", c.Spec)
	assert.Equal(t, standardhistory.Properties, c.Properties)
	for _, tc := range c.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			require.NotNil(t, tc.Inputs.Derivation, "every reader case names its token")
			got, err := tc.check()
			if tc.Expected.Error {
				require.Error(t, err)
				t.Logf("refused: %v", err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.Expected.Properties, got)
			assert.Equal(t, tc.Expected.Standard, standardhistory.IsStandard(got))
			fails := []string{}
			for _, k := range standardhistory.Properties {
				if got[k] == standardhistory.Fail {
					fails = append(fails, k)
				}
			}
			assert.Equal(t, tc.Expected.Fails, fails)
		})
	}
}
