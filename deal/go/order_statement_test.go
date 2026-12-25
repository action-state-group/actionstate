// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The right file with the right nonce matches; a changed file or a wrong
// nonce does not (actionstate#3185).
func TestOrderCommitmentMatchesOnlyItsFileAndNonce(t *testing.T) {
	digest := func(file string) string {
		sum := sha256.Sum256([]byte(file))
		return hex.EncodeToString(sum[:])
	}
	nonce, other := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	sealed, err := OrderCommitment(nonce, digest("order"))
	require.NoError(t, err)
	commit := func(n, file string) string {
		c, err := OrderCommitment(n, digest(file))
		require.NoError(t, err)
		return c
	}
	for _, bad := range []string{"", "a1", strings.Repeat("A1", 32)} {
		_, err := OrderCommitment(bad, digest("order"))
		assert.ErrorContains(t, err, "nonce", bad)
	}
	assert.Equal(t, sealed, commit(nonce, "order"))
	assert.NotEqual(t, sealed, commit(nonce, "order "))
	assert.NotEqual(t, sealed, commit(other, "order"))
	assert.NotContains(t, sealed, digest("order"))
	_, err = OrderCommitment(nonce, "not a digest")
	assert.Error(t, err)
}

// On a deal that names an adjudicator, each order the buyer received is one
// statement in its deal book; the same one again adds none
// (actionstate#3185).
func TestTheOrderStatementIsSealedInTheBuyersBook(t *testing.T) {
	buyer, seller, dealID := agreedFull(t)
	ctx := t.Context()
	first, second := strings.Repeat("c", 64), strings.Repeat("d", 64)
	orders := func() (out []string) {
		_, book, err := buyer.store.agreedDeal(ctx, dealID)
		require.NoError(t, err)
		for _, r := range book {
			if b, ok := r.Body.(*xdealv1.StatementBody); ok && b.Order != nil {
				out = append(out, b.Order.Commitment)
			}
		}
		return out
	}
	for _, c := range []string{first, first, second} {
		_, sealed, err := buyer.store.OrderStatement(ctx, dealID, "ucp", c)
		require.NoError(t, err)
		assert.True(t, sealed)
	}
	assert.Equal(t, []string{first, second}, orders())
	_, _, err := seller.store.OrderStatement(ctx, dealID, "ucp", first)
	assert.ErrorContains(t, err, "not one you buy in")
	// The one writer of records holds the same rule.
	body := xdealv1.StatementBody{Statements: []xdealv1.StatementItem{}, Order: &xdealv1.StatementOrder{Protocol: "ucp", Commitment: first}}
	_, err = seller.store.SealInBook(ctx, dealID, BookRecord{Body: body})
	assert.ErrorContains(t, err, "not one you buy in")
	// Nor does a body its caller fills in while it is being sealed.
	late := &xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}}
	_, err = seller.store.SealInBook(ctx, dealID, BookRecord{Body: late, Validate: func(xdealv1.Record) error {
		late.Statements, late.Order = []xdealv1.StatementItem{}, body.Order
		return nil
	}})
	assert.ErrorContains(t, err, "not one you buy in")
	// Nor does one that encodes as an order only the second time it is asked.
	_, err = seller.store.SealInBook(ctx, dealID, BookRecord{Body: &twoFaced{then: body}})
	assert.ErrorContains(t, err, "not one you buy in")
}

// twoFaced encodes as a statement of a row first and as then afterwards.
type twoFaced struct {
	calls int
	then  xdealv1.StatementBody
}

func (*twoFaced) RecordType() string { return xdealv1.TypeStatement }

func (b *twoFaced) MarshalJSON() ([]byte, error) {
	b.calls++
	if b.calls < 3 {
		return json.Marshal(xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}})
	}
	return json.Marshal(b.then)
}
