// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	lowLog  = "deal/00000000000000000000000000000000"
	highLog = "deal/ffffffffffffffffffffffffffffffff"
)

// twoAgreements has the seller seal its agreement in two deal books, the
// log ids chosen so that log id order and receipt order can disagree, and the
// buyer receive them in the order given (first, then second, a minute apart
// unless tied).
func twoAgreements(t *testing.T, firstLog, secondLog string, tied bool) (h *handshake, firstID, secondID string) {
	t.Helper()
	h = newHandshake(t, nil)
	var firstPair, secondPair []byte
	firstID, firstPair = h.seller.seal(firstLog, h.agreement)
	secondID, secondPair = h.seller.seal(secondLog, h.agreement)
	require.True(t, h.buyer.receive(firstPair, nil).Record.Stored)
	if !tied {
		h.buyer.tick()
	}
	require.True(t, h.buyer.receive(secondPair, nil).Record.Stored)
	return h, firstID, secondID
}

func chosenLog(t *testing.T, h *handshake, ownSeen []string) (string, []string) {
	t.Helper()
	held, err := h.buyer.shelf.HeldByDeal(context.Background(), fxDealID)
	require.NoError(t, err)
	return counterpartyAgreementLog(held, h.seller.key(), ownSeen)
}

// The other side's book is the log whose agreement arrived first, not the one
// whose log id sorts first: a second agreement, with any log id, never
// replaces it.
func TestCounterpartyLogChoice(t *testing.T) {
	for name, c := range map[string]struct{ first, second string }{
		"the later log sorts first": {highLog, lowLog},
		"the later log sorts last":  {lowLog, highLog},
	} {
		t.Run(name, func(t *testing.T) {
			h, _, _ := twoAgreements(t, c.first, c.second, false)
			got, others := chosenLog(t, h, nil)
			assert.Equal(t, c.first, got)
			assert.Equal(t, []string{c.second}, others, "the second agreement is reported")
		})
	}
}

// A record the holder's own records name in seen settles the book, whatever
// the order of receipt.
func TestCounterpartyLogIsTheOneSeenNames(t *testing.T) {
	h, _, secondID := twoAgreements(t, highLog, lowLog, false)
	got, others := chosenLog(t, h, []string{secondID})
	assert.Equal(t, lowLog, got)
	assert.Equal(t, []string{highLog}, others)
	got, _ = chosenLog(t, h, []string{"no such record"})
	assert.Equal(t, highLog, got, "a seen naming no held record decides nothing")
}

// Stamps equal to the nanosecond fall to the lower log id, the same every
// time.
func TestCounterpartyLogTieIsTheLowerLogID(t *testing.T) {
	h, _, _ := twoAgreements(t, highLog, lowLog, true)
	got, _ := chosenLog(t, h, nil)
	assert.Equal(t, lowLog, got)
}

func TestCounterpartyLogOfOneAgreementHasNoOthers(t *testing.T) {
	h := newHandshake(t, nil)
	_, none := chosenLog(t, h, nil)
	assert.Empty(t, none)
	h.buyer.receive(h.agreementPair, nil)
	got, others := chosenLog(t, h, nil)
	assert.Equal(t, h.sellerLog, got)
	assert.Empty(t, others)
}

// The copy's counterparty half is the first agreement's even when a second
// one with an earlier log id arrives, and the holder's seen reads the same
// book as the report.
func TestHeldCounterpartyHalfFollowsTheChoice(t *testing.T) {
	ctx := context.Background()
	h := newHandshake(t, nil)
	h.buyer.receive(h.agreementPair, &h.proof)
	_, _, holder := gateBook(t, h, true)
	want, err := HeldCounterpartyHalf(ctx, h.buyer.shelf, holder)
	require.NoError(t, err)
	require.NotNil(t, want)

	_, secondPair := h.seller.seal(lowLog, h.agreement)
	h.buyer.tick()
	require.True(t, h.buyer.receive(secondPair, nil).Record.Stored)
	got, err := HeldCounterpartyHalf(ctx, h.buyer.shelf, holder)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	got, err = HeldCounterpartyHalfSeen(ctx, h.buyer.shelf, holder, []string{h.agreementID})
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

// The offerer holds the acceptor's agreement the same way: a second
// agreement of the buyer's, in a log whose id sorts first, never replaces the
// book the seller first received.
func TestCounterpartyLogChoiceOfferer(t *testing.T) {
	h := newHandshake(t, nil)
	r, _, _ := gateBook(t, h, true)
	_, firstPair := h.buyer.seal(highLog, r)
	_, secondPair := h.buyer.seal(lowLog, r)
	require.True(t, h.seller.receive(firstPair, nil).Record.Stored)
	h.seller.tick()
	require.True(t, h.seller.receive(secondPair, nil).Record.Stored)
	held, err := h.seller.shelf.HeldByDeal(context.Background(), fxDealID)
	require.NoError(t, err)
	got, others := counterpartyAgreementLog(held, h.buyer.key(), nil)
	assert.Equal(t, highLog, got)
	assert.Equal(t, []string{lowLog}, others)
}
