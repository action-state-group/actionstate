// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stated() *RefereeStatement {
	return &RefereeStatement{Operator: "o", Ties: "none", FeePayer: "buyer", RecordURL: "u"}
}

// Two agreements of one deal state the same backup and statements; their own
// ties are their own (actionstate#668).
func TestTheTwoAgreementsStateTheSameRefereeMembers(t *testing.T) {
	a := &AgreeBody{AdjudicatorStatement: stated(), OwnTies: &OwnTies{Adjudicator: "none"}}
	b := &AgreeBody{AdjudicatorStatement: stated(), OwnTies: &OwnTies{Adjudicator: "a tie"}}
	assert.True(t, sameRefereeMembers(a, b))
	for name, edit := range map[string]func(*AgreeBody){
		"no statement":     func(x *AgreeBody) { x.AdjudicatorStatement = nil },
		"another fee":      func(x *AgreeBody) { x.AdjudicatorStatement.FeePayer = "seller" },
		"a backup":         func(x *AgreeBody) { x.BackupAdjudicator = Some(Adjudicator{KeyID: "k"}) },
		"a backup's words": func(x *AgreeBody) { x.BackupAdjudicatorStatement = stated() },
	} {
		other := &AgreeBody{AdjudicatorStatement: stated()}
		edit(other)
		assert.False(t, sameRefereeMembers(a, other), name)
	}
}

// Books whose agreements state different referee members are not one deal's
// start.
func TestStartDoesNotCountAgreementsThatDifferInTheReferee(t *testing.T) {
	d := newBookDeal(t, []Witness{fxWitness}, true, "")
	books := StartBooks{At: "2026-11-01T12:00:00Z", Offer: d.offer, Own: d.seller, Counterpart: d.buyer}
	in, _, err := StartFromBooks(books)
	require.NoError(t, err)
	require.True(t, *in.SameOfferAndRows)
	d.buyer[0].Record.Body.(*AgreeBody).AdjudicatorStatement = stated()
	in, _, err = StartFromBooks(books)
	require.NoError(t, err)
	assert.False(t, *in.SameOfferAndRows)
}

// A holder's agreement that drops the offer's statement starts nothing.
func TestStartRefusesAHolderWhoDropsTheOfferStatement(t *testing.T) {
	d := newBookDeal(t, []Witness{fxWitness}, true, "")
	d.offer.Body.(*ProposeBody).AdjudicatorStatement = stated()
	od, err := Digest(d.offer)
	require.NoError(t, err)
	d.seller[0].Record.Body.(*AgreeBody).Offer.Digest = od
	_, _, err = StartFromBooks(StartBooks{At: "2026-11-01T12:00:00Z", Offer: d.offer, Own: d.seller, Counterpart: d.buyer})
	assert.ErrorContains(t, err, "referee")
}

// A statement holds its adjudicator: another one under it is not the same.
func TestAStatementHoldsItsAdjudicator(t *testing.T) {
	a := &AgreeBody{AdjudicatorStatement: stated(), Adjudicator: Some(Adjudicator{KeyID: "one"})}
	b := &AgreeBody{AdjudicatorStatement: stated(), Adjudicator: Some(Adjudicator{KeyID: "two"})}
	assert.False(t, sameRefereeMembers(a, b))
}
