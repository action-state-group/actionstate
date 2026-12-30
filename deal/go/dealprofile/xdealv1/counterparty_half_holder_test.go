package xdealv1

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The half counts only for the holder their agreement names, whichever side
// holds it.
func TestCounterpartyHalfNamesTheHolder(t *testing.T) {
	for _, holderRole := range []string{RoleBuyer, RoleSeller} {
		t.Run(holderRole, func(t *testing.T) {
			theirRole := RoleSeller
			if holderRole == RoleSeller {
				theirRole = RoleBuyer
			}
			h := newHandshake(t, func(a *AgreeBody) { a.Role = theirRole })
			_, _, holder := gateBook(t, h, true)
			mine, err := VerifyBook(holder)
			require.NoError(t, err)
			body, ok := asAgree(mine.Record.Body)
			require.True(t, ok)
			body.Role = holderRole
			mine.Record.Body = &body
			_, own := h.buyer.seal("deal/c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1", mine.Record)
			half := halfOf(t, h)
			_, err = VerifyCounterpartyHalf(own, half)
			require.NoError(t, err)

			// The same deal and offer, the agreement sealed under another key.
			_, another := newParty(t, "another holder").seal("deal/c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2", mine.Record)
			_, err = VerifyCounterpartyHalf(another, half)
			require.ErrorContains(t, err, "their agreement names another "+holderRole)
		})
	}
}

// An agreement that names nobody with records of their own is no half.
func TestCounterpartyHalfNamesNobody(t *testing.T) {
	h := newHandshake(t, func(a *AgreeBody) {
		no := false
		a.CounterpartyLayer, a.CounterpartyKey = &no, NullOf[string]()
	})
	_, _, holder := gateBook(t, h, true)
	ext, err := MakeCounterpartyHalf(context.Background(), [][]byte{h.agreementPair}, h.proof)
	require.NoError(t, err)
	_, err = VerifyCounterpartyHalf(holder, ext)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "names no buyer with records of their own")
}

// A holder whose held agreement does not name them writes their copy without a
// half, never fails to write it.
func TestHeldCounterpartyHalfNamesTheHolder(t *testing.T) {
	ctx := context.Background()
	d := newBundleDeal(t)
	_, book, err := d.buyer.status.ReportWithBook(ctx, d.buyerLog, copyAt(d.at, "keep"))
	require.NoError(t, err)
	half, err := HeldCounterpartyHalf(ctx, d.buyer.shelf, book.Agreement)
	require.NoError(t, err)
	require.NotNil(t, half)

	mine, err := VerifyBook(book.Agreement)
	require.NoError(t, err)
	_, another := newParty(t, "another holder").seal("deal/c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3", mine.Record)
	half, err = HeldCounterpartyHalf(ctx, d.buyer.shelf, another)
	require.NoError(t, err)
	assert.Nil(t, half)
}
