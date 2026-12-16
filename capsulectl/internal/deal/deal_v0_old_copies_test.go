// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// v0OldCopies holds x-deal-v0 copies written before u225 (evidencebook#958),
// when a copy still carried its witnessed cadence chain as
// parent-log-witness/v1, with the witness directory that checks them. They
// were written once, by the code before that change, and are never
// regenerated: they stand for copies already in people's hands, which must
// keep verifying.
const v0OldCopies = "testdata/v0-old-copies"

var v0OldCopyFiles = map[string]string{
	"report-whole.json": "a deal report whose chain covers every step",
	"report-part.json":  "a deal report whose chain covers an earlier checkpoint only",
	"sale.json":         "a sale bundle",
}

func TestV0OldCopiesStillVerify(t *testing.T) {
	dealFixture(t)
	directory := filepath.Join(v0OldCopies, "witnesses.json")
	for name, what := range v0OldCopyFiles {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(v0OldCopies, name)
			b := readBundle(t, path)
			require.Contains(t, b["extensions"], DealParentWitnessExtension, what)
			result, err := verifyWithDirectory(t, path, directory)
			require.NoError(t, err, what)
			assert.Equal(t, "VALID", result["verdict"], what)
			assert.Equal(t, "pass", result["reader_witnesses"].(map[string]any)["status"], what)

			b["extensions"].(map[string]any)[DealParentWitnessExtension].(map[string]any)["salt"] = "0000"
			result, _ = verifyWithDirectory(t, writeBundle(t, b), directory)
			assert.NotEqual(t, "VALID", result["verdict"], what)
		})
	}
}

// withHolderChain writes a copy of the bundle at path with the holder's own
// witnessed chain for its checkpoint added as parent-log-witness/v1, as a
// copy carried it before u225: the chain's proof machinery is still the
// holder's own witness check and still verifies old copies, so tests of the
// chain itself run on it. It fails the test when the holder holds no
// witnessed chain for the checkpoint.
func withHolderChain(t *testing.T, p cli.Profile, dealID, path string) string {
	t.Helper()
	b := readBundle(t, path)
	statement, err := base64.RawURLEncoding.DecodeString(b["checkpoint"].(map[string]any)["cose"].(string))
	require.NoError(t, err)
	var chain map[string]interface{}
	withProfileSession(t, p, func(s *dealSession) {
		chain, err = s.dealWitnessState(t.Context(), dealID, statement)
		require.NoError(t, err)
	})
	name, block, ok := cadenceExtensionEntry(chain)
	require.True(t, ok, "the holder holds a witnessed chain: %v", chain["state"])
	raw, err := json.Marshal(block)
	require.NoError(t, err)
	var decoded any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	b["extensions"].(map[string]any)[name] = decoded
	return writeBundle(t, b)
}

func withProfileSession(t *testing.T, p cli.Profile, fn func(s *dealSession)) {
	t.Helper()
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	fn(s)
}
