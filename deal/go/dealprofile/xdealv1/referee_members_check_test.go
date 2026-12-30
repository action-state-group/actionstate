// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// A new place that reads another's agreement or offer pairs it with
// sameAgreedDeal or sameReferees. Every bare comparison of an offer digest in
// the three languages is one of those below; a new one fails here until its
// author says which it is.
func TestOfferDigestsAreComparedInKnownPlaces(t *testing.T) {
	compare := regexp.MustCompile(`(Offer\.Digest|offer\.digest|\["offer"\]\["digest"\])\s*(==|!=)|(==|!=)\s*&?\(?\w+(\.ag)?(\.Offer\.Digest|\.offer\.digest|\["offer"\]\["digest"\])`)
	got := map[string]int{}
	for _, glob := range []string{"*.go", "../../*.go", "../../internal/deal/*.go", "../../../python/actionstate_deal/v1/*.py", "../../../rust/src/v1/*.rs"} {
		files, err := filepath.Glob(glob)
		require.NoError(t, err)
		require.NotEmpty(t, files, glob)
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			require.NoError(t, err)
			for _, line := range strings.Split(string(src), "\n") {
				if compare.MatchString(line) {
					got[filepath.Base(f)]++
				}
			}
		}
	}
	assert.Equal(t, map[string]int{
		// The one function itself.
		"check.go": 1, "check.py": 1, "check.rs": 1,
		// An agreement against its offer, with sameReferees beside it.
		"report_bundle.go": 1, "report_bundle.py": 1, "report_bundle.rs": 1,
		"start_books.go": 1, "start.py": 1, "start.rs": 1,
		// The other side's agreement in a dispute copy, with sameAgreedDeal beside it.
		"dispute_copy.go": 1,
		// The refusal that names a different offer, ahead of sameAgreedDeal.
		"case_check.go": 1, "case.py": 1, "counterparty_half.go": 1,
		// Whether an offer was answered at all: not a pairing.
		"receive.go": 2, "holder.py": 2, "holder.rs": 2,
		// The offer of the holder's own copy, which verifying the copy paired.
		"deal_v1_report.go": 1,
		// Whether an agreement cites any offer at all: not a pairing.
		"rules_checker.go": 1, "open.go": 1,
		// The buyer's keys for their history card, from their agreement of
		// this offer: the terms are not paired with anything here.
		"deal_admission.go": 1,
	}, got)
}
