package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const shopSignatureVectors = "../../../../testdata/deal-v1/dispute-copy/shop-signature/"

// readDispute runs the dispute reader of `deal verify` on a file.
func readDispute(t *testing.T, raw []byte, keys ...string) (string, otherSide, error) {
	t.Helper()
	c := &cobra.Command{}
	c.Flags().StringArray(theirKeyFlag, keys, "")
	var out bytes.Buffer
	c.SetOut(&out)
	err := verifyDisputeBundle(c, raw)
	var got struct {
		Verdict string    `json:"verdict"`
		Other   otherSide `json:"other_side_signature"`
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	return got.Verdict, got.Other, err
}

func TestVerifyReadsTheOtherSidesSignature(t *testing.T) {
	with, err := os.ReadFile(shopSignatureVectors + "with.json")
	require.NoError(t, err)
	without, err := os.ReadFile(shopSignatureVectors + "without.json")
	require.NoError(t, err)
	assert.True(t, disputeAudienceOf(with))

	verdict, other, err := readDispute(t, with)
	require.NoError(t, err)
	assert.Equal(t, "VALID", verdict)
	assert.Equal(t, "key_not_checked", other.Status)
	require.Len(t, other.Say, 2)
	assert.Equal(t, otherSideUnchecked, other.Say[0])
	assert.Contains(t, other.Say[1], "/.well-known/ucp")
	assert.Contains(t, other.Say[1], other.Key)

	_, matched, err := readDispute(t, with, other.Key)
	require.NoError(t, err)
	assert.Equal(t, "key_matched", matched.Status)

	_, not, err := readDispute(t, with, "00")
	require.NoError(t, err)
	assert.Equal(t, "key_not_confirmed", not.Status)
	assert.Contains(t, not.Say, otherSideNoMatch)

	_, absent, err := readDispute(t, without)
	require.NoError(t, err)
	assert.Equal(t, otherSide{Status: "not_in_copy", Say: []string{otherSideAbsent}}, absent)

	verdict, _, err = readDispute(t, bytes.Replace(with, []byte("Card issuer"), []byte("Card issuer 2"), 1))
	require.ErrorIs(t, err, errDisputeCopyInvalid)
	assert.Equal(t, "INVALID", verdict)
}
