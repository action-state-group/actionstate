package xdealv1

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const shopSignatureDir = "../../../../testdata/deal-v1/dispute-copy/shop-signature/"

// withOtherSide puts the seller's agreement in the copy and names it in the yes.
func withOtherSide(c *disputeCase) {
	theirs, err := VerifyBook(c.theirs)
	if err != nil {
		panic(err)
	}
	c.book.CounterpartyAgreement = c.theirs
	c.yes["manifest"] = append(c.yes["manifest"].([]any), map[string]any{"digest": theirs.Digest})
}

func TestDisputeCopyCarriesTheOtherSidesSignature(t *testing.T) {
	file := disputeCopy(t, withOtherSide, nil)
	got, err := VerifyDisputeCopy(file, disputeDefinition(t))
	require.NoError(t, err)
	assert.NotEmpty(t, got.OtherSideKey)
	assert.Equal(t, RoleBuyer, got.Role)

	without := disputeCopy(t, nil, nil)
	got, err = VerifyDisputeCopy(without, disputeDefinition(t))
	require.NoError(t, err)
	assert.Empty(t, got.OtherSideKey)

	// The two files a reader round reads.
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.MkdirAll(shopSignatureDir, 0o755))
		require.NoError(t, os.WriteFile(shopSignatureDir+"with.json", file, 0o644))
		require.NoError(t, os.WriteFile(shopSignatureDir+"without.json", without, 0o644))
	}
}

func TestDisputeCopyOtherSideRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*disputeCase)
		want string
	}{
		"the yes does not name it": {func(c *disputeCase) { c.book.CounterpartyAgreement = c.theirs }, "which the yes does not name"},
		"named and not carried": {func(c *disputeCase) {
			withOtherSide(c)
			c.book.CounterpartyAgreement = nil
		}, "which the copy does not carry"},
		// The holder signs "the shop's" agreement with their own key.
		"signed by another key": {func(c *disputeCase) { c.book.CounterpartyAgreement = c.book.Agreement }, "not signed by the counterparty key"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := VerifyDisputeCopy(disputeCopy(t, tc.edit, nil), disputeDefinition(t))
			require.ErrorContains(t, err, tc.want)
		})
	}
}
