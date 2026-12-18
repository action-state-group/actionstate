// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// evidencebook#1128: the file `deal offer` writes is a sent pair {record,
// agent_input}, which the core's `verify --capsule` does not read. On a deal
// profile the plugin's verify reads it as `deal receive` does.
func TestVerifyCapsuleReadsTheSentPairAnOfferWrites(t *testing.T) {
	freshProfile(t)
	file := filepath.Join(t.TempDir(), "o.json")
	offer := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", file)

	out, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", file)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"verified":true`)
	assert.Contains(t, out, `"deal_id":"`+offer["deal_id"].(string)+`"`)
	assert.Contains(t, out, `"record_type":"propose"`)
	assert.Contains(t, out, `"sent":"offer"`)
}

// A sent pair whose record was changed after it was signed does not verify,
// and the verdict is the failing exit, not a clean report.
func TestVerifyCapsuleRefusesATamperedSentPair(t *testing.T) {
	freshProfile(t)
	file := filepath.Join(t.TempDir(), "o.json")
	dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", file)
	raw := string(mustRead(t, file))
	require.Contains(t, raw, `"item":"lamp"`)
	tampered := writeFile(t, "tampered.json", []byte(strings.Replace(raw, `"item":"lamp"`, `"item":"lamps"`, 1)))

	_, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", tampered)
	require.Error(t, err)
	assert.ErrorIs(t, err, errSentFileInvalid)
	assert.ErrorContains(t, err, "agent_input is not the record the Capsule commits")
	assert.Equal(t, 1, cli.ExitCode(err), "a file that does not verify is exit 1, the verdict")
}

// On a deal profile the core's store check has nothing to read: the cadence
// log holds no artifact records (each deal is its own log). verify with no
// input says what to run, instead of failing each cadence entry.
func TestVerifyWithNoInputOnADealProfileSaysWhatToRun(t *testing.T) {
	freshProfile(t)
	file := filepath.Join(t.TempDir(), "o.json")
	dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", file)

	out, err := invoke(t, "", "--profile", "deal", "verify")
	require.Error(t, err, out)
	assert.NotContains(t, out+err.Error(), "holds no record")
	assert.ErrorContains(t, err, "deal verify --capsule FILE")
	assert.ErrorContains(t, err, "deal report --deal ID --bundle FILE")
	assert.ErrorContains(t, err, "deal verify --bundle FILE")
}

// The sent-pair check takes the same flag checks as the core's inputs: a
// bundle-only flag beside --capsule is the input error, never a verdict that
// ignores it.
func TestVerifyCapsuleRefusesBundleOnlyFlagsBesideASentPair(t *testing.T) {
	freshProfile(t)
	file := filepath.Join(t.TempDir(), "o.json")
	dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", file)
	for _, flag := range [][]string{{"--stamp-proof", file}, {"--countersign-directory", file}, {"--producer-key", strings.Repeat("a", 64)}} {
		out, err := invoke(t, "", append([]string{"--profile", "deal", "verify", "--capsule", file}, flag...)...)
		require.Error(t, err, out)
		assert.ErrorContains(t, err, "with --bundle", flag[0])
	}
}

// A decline is an agree record of kind decline: the output names what the
// file is, so a person who sent a decline does not read "agree" as an
// agreement.
func TestVerifyCapsuleNamesTheKindOfADecline(t *testing.T) {
	h := offeredTo(t, offerTo)
	file := filepath.Join(t.TempDir(), "decline.json")
	dealRun(t, "offer", "decline", h.offer, "--reason", "not_selected", "--out", file)
	out, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", file)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"sent":"decline"`)
}
