package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A presented checkpoint's cose is strict base64url: no line break, padding or
// stray trailing bits (#2643).
func TestDecodeCheckpointCOSEIsStrict(t *testing.T) {
	good := base64.RawURLEncoding.EncodeToString([]byte("checkpoint"))
	got, err := decodeCheckpointCOSE(good)
	require.NoError(t, err)
	assert.Equal(t, []byte("checkpoint"), got)

	for name, bad := range map[string]string{
		"wrapped":       good[:4] + "\n" + good[4:],
		"carriage":      good + "\r",
		"padded":        good + "==",
		"trailing bits": "QR",
	} {
		_, err := decodeCheckpointCOSE(bad)
		assert.Error(t, err, name)
	}
}

// The verifier reads both of a chain's checkpoints that way: a line break in
// either is its malformed finding, on copies whose chains otherwise verify.
func TestAWitnessedChainWithAWrappedCheckpointIsMalformed(t *testing.T) {
	for _, c := range []struct{ name, file, finding string }{
		{"the cadence checkpoint", "report-whole.json", "cadence_checkpoint_malformed"},
		{"the earlier checkpoint", "report-part.json", "cadence_earlier_checkpoint_malformed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/v0-old-copies/" + c.file)
			require.NoError(t, err)
			var value map[string]interface{}
			d := json.NewDecoder(bytes.NewReader(raw))
			d.UseNumber()
			require.NoError(t, d.Decode(&value))
			own, _ := value["checkpoint"].(map[string]interface{})
			statement, err := base64.RawURLEncoding.DecodeString(own["cose"].(string))
			require.NoError(t, err)
			chain := CadenceChainOf(value)
			_, _, finding := cadenceChainChecked(chain, statement)
			require.Empty(t, finding)

			holder := chain["cadence"]
			if chain["extent"] == "part" {
				holder = chain["earlier"]
			}
			cp := holder.(map[string]interface{})["checkpoint"].(map[string]interface{})
			cose := cp["cose"].(string)
			cp["cose"] = cose[:4] + "\n" + cose[4:]
			_, _, finding = cadenceChainChecked(chain, statement)
			assert.Equal(t, c.finding, finding)
		})
	}
}
