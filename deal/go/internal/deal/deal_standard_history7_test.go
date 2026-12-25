// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A /7 card reads each dispute's finality as of T from its ruling's
// challenge_by and the challenges made to it (SH §16.1; evidencebook#2189).
// The seller holds the card; the buyer's dispute of row r is ruled final at
// otRuling (2026-11-12) with challenge_by 2026-11-19; the rulings are in the
// status value's order, and challenges are times only.

const f7By = "2026-11-19T00:00:00Z"

// f7Deal is otDeal's ruled deal with the given rulings' challenge data.
func f7Deal(rulings ...xdealv1.StatusRuling) xdealv1.StatusValue {
	v := otDeal(xdealv1.StatusRowInput{
		Disputes: []xdealv1.StatusRowDispute{{Side: "buyer", Time: xdealv1.KnownTime(otDispute)}},
		Rulings:  rulings,
	}, otStr("seller"), otBuyerDispute(xdealv1.OutcomeForClaimant))
	v.V = xdealv1.StatusVersion
	return v
}

func f7Final(by string, challenges ...xdealv1.StatusTime) xdealv1.StatusRuling {
	return xdealv1.StatusRuling{Final: true, Value: "not_met", Time: xdealv1.KnownTime(otRuling), ChallengeBy: by, Challenges: challenges}
}

func f7At(t *testing.T, v xdealv1.StatusValue, at string, stamps map[uint64]string) standardhistory.Dispute {
	t.Helper()
	_, disputes, err := rowsAndDisputes(v, at, stamps, true, true)
	require.NoError(t, err)
	require.Len(t, disputes, 1)
	return disputes[0]
}

func TestTheV7CardReadsAnUnchallengedRulingsFinality(t *testing.T) {
	for name, c := range map[string]struct {
		ruling xdealv1.StatusRuling
		at     string
		want   string
	}{
		"before challenge_by":       {f7Final(f7By), "2026-11-15T00:00:00Z", "provisional"},
		"at challenge_by":           {f7Final(f7By), f7By, "provisional"},
		"after challenge_by":        {f7Final(f7By), "2026-11-19T00:00:01Z", "final"},
		"no challenge_by":           {f7Final(""), otRuling, "final"},
		"the ruling's own instant":  {f7Final(f7By), otRuling, "provisional"},
		"a challenge before T only": {f7Final(f7By, xdealv1.KnownTime("2026-11-14T00:00:00Z")), "2026-11-13T00:00:00Z", "provisional"},
	} {
		t.Run(name, func(t *testing.T) {
			d := f7At(t, f7Deal(c.ruling), c.at, nil)
			assert.Equal(t, c.want, d.Finality)
			assert.Equal(t, "against", d.Outcome)
		})
	}
}

// A challenge made in time and not decided keeps the ruling provisional after
// challenge_by; none is decided here (x-deal-v1 has no decision record,
// evidencebook#2441). A challenge after challenge_by, one with no time and
// one whose stamp has no time do not.
func TestTheV7CardReadsChallengesAsOfItsAnchor(t *testing.T) {
	after := "2026-11-25T00:00:00Z"
	for name, c := range map[string]struct {
		challenges []xdealv1.StatusTime
		stamps     map[uint64]string
		at         string
		want       string
	}{
		"made in time, undecided":     {[]xdealv1.StatusTime{xdealv1.KnownTime("2026-11-18T00:00:00Z")}, nil, after, "provisional"},
		"made at challenge_by":        {[]xdealv1.StatusTime{xdealv1.KnownTime(f7By)}, nil, after, "provisional"},
		"made after challenge_by":     {[]xdealv1.StatusTime{xdealv1.KnownTime("2026-11-20T00:00:00Z")}, nil, after, "final"},
		"made after T":                {[]xdealv1.StatusTime{xdealv1.KnownTime("2026-11-18T00:00:00Z")}, nil, "2026-11-19T12:00:00Z", "provisional"},
		"made in time, T before it":   {[]xdealv1.StatusTime{xdealv1.KnownTime("2026-11-26T00:00:00Z")}, nil, after, "final"},
		"no time":                     {[]xdealv1.StatusTime{xdealv1.NoTime}, nil, after, "final"},
		"a stamp with no time":        {[]xdealv1.StatusTime{xdealv1.StampTime(4)}, nil, after, "final"},
		"a stamp in time":             {[]xdealv1.StatusTime{xdealv1.StampTime(4)}, map[uint64]string{4: "2026-11-17T00:00:00Z"}, after, "provisional"},
		"a stamp after challenge_by":  {[]xdealv1.StatusTime{xdealv1.StampTime(4)}, map[uint64]string{4: "2026-11-21T00:00:00Z"}, after, "final"},
		"one of several in time":      {[]xdealv1.StatusTime{xdealv1.NoTime, xdealv1.KnownTime("2026-11-16T00:00:00Z")}, nil, after, "provisional"},
		"challenged with no deadline": {nil, nil, after, "final"},
	} {
		t.Run(name, func(t *testing.T) {
			d := f7At(t, f7Deal(f7Final(f7By, c.challenges...)), c.at, c.stamps)
			assert.Equal(t, c.want, d.Finality)
		})
	}
}

// A challenge to the earlier, non-final ruling is carried on that ruling, so
// it never makes the later final ruling provisional; the host chooses the
// row's first final ruling held as of T (rowstatus rule 1).
func TestTheV7CardChoosesTheFirstFinalRuling(t *testing.T) {
	early := xdealv1.StatusRuling{Final: false, Value: "not_met", Time: xdealv1.KnownTime("2026-11-08T00:00:00Z"),
		ChallengeBy: f7By, Challenges: []xdealv1.StatusTime{xdealv1.KnownTime("2026-11-10T00:00:00Z")}}
	v := f7Deal(early, f7Final(f7By))
	assert.Equal(t, "final", f7At(t, v, "2026-11-25T00:00:00Z", nil).Finality)
	assert.Equal(t, "provisional", f7At(t, v, "2026-11-13T00:00:00Z", nil).Finality)

	// A challenge to the final ruling, with a non-final one before it.
	v = f7Deal(early, f7Final(f7By, xdealv1.KnownTime("2026-11-15T00:00:00Z")))
	assert.Equal(t, "provisional", f7At(t, v, "2026-11-25T00:00:00Z", nil).Finality)

	// A non-final ruling alone resolves nothing: the dispute stays open and
	// its finality is none.
	open := otDeal(xdealv1.StatusRowInput{
		Disputes: []xdealv1.StatusRowDispute{{Side: "buyer", Time: xdealv1.KnownTime(otDispute)}},
		Rulings:  []xdealv1.StatusRuling{early},
	}, nil, otBuyerDispute(xdealv1.OutcomeOpen))
	open.V = xdealv1.StatusVersion
	d := f7At(t, open, "2026-11-25T00:00:00Z", nil)
	assert.Equal(t, "open", d.Outcome)
	assert.Equal(t, "none", d.Finality)
}

// An open dispute, a withdrawn one and a ruling after T have finality none;
// a forked case book leaves the dispute open.
func TestTheV7CardGivesNoFinalityToAnUnruledDispute(t *testing.T) {
	v := f7Deal(f7Final(f7By))
	d := f7At(t, v, "2026-11-11T00:00:00Z", nil)
	assert.Equal(t, standardhistory.Dispute{Side: "received", Outcome: "open", Forum: "auto", RowKind: "not_stated", Finality: "none"}, d, "a ruling after T")

	v.Rows[0].Input.Withdrawals = []xdealv1.StatusSideTime{{Side: "buyer", Time: xdealv1.KnownTime("2026-11-07T00:00:00Z")}}
	d = f7At(t, v, "2026-11-25T00:00:00Z", nil)
	assert.Equal(t, "withdrawn", d.Outcome)
	assert.Equal(t, "none", d.Finality)

	v = f7Deal(f7Final(f7By))
	v.Rows[0].Input.ConflictingFinalRulings = true
	d = f7At(t, v, "2026-11-25T00:00:00Z", nil)
	assert.Equal(t, "open", d.Outcome)
	assert.Equal(t, "none", d.Finality)
}

// /1 to /6 do not read finality: the entry carries none, and a version 1
// status value still gives its /6 card.
func TestEarlierCardsCarryNoFinality(t *testing.T) {
	v := f7Deal(f7Final(f7By))
	_, disputes, err := rowsAndDisputes(v, "2026-11-25T00:00:00Z", nil, true, false)
	require.NoError(t, err)
	assert.Equal(t, "", disputes[0].Finality)
}

// A /7 card over a deal sealed under status value version 1, which carries no
// challenge times, is refused: a final is never guessed.
func TestTheV7CardRefusesAVersionOneStatusValue(t *testing.T) {
	v := f7Deal(f7Final(f7By))
	v.V = 1
	_, _, err := (&dealSession{}).dealEntry3(t.Context(), "book", v, "2026-11-25T00:00:00Z", standardhistory.Derivation7)
	require.ErrorIs(t, err, errStatusVersion)
	reason, ok := v1CardRefusal(err)
	assert.True(t, ok)
	assert.NotEmpty(t, reason)
}

// A malformed challenge_by is an error, never read as none.
func TestTheV7CardRefusesAMalformedChallengeBy(t *testing.T) {
	_, _, err := rowsAndDisputes(f7Deal(f7Final("soon")), "2026-11-25T00:00:00Z", nil, true, true)
	require.Error(t, err)
}

// A status value of a version this reader does not know is refused for every
// card, never read as one it is not.
func TestAStatusValueOfAnUnknownVersionIsRefused(t *testing.T) {
	v := f7Deal(f7Final(f7By))
	for _, derivation := range []string{standardhistory.Derivation3, standardhistory.Derivation6, standardhistory.Derivation7, standardhistory.Derivation8} {
		v.V = 5
		_, _, err := (&dealSession{}).dealEntry3(t.Context(), "book", v, "2026-11-25T00:00:00Z", derivation)
		require.ErrorIs(t, err, evidencebook.ErrCorrupt, derivation)
		assert.Contains(t, err.Error(), "version 5", derivation)
	}
}

// A status value sealed before version 2 (v 1) is still read by /1 to /6 and
// refused by /7 and /8; version 2 is read by /1 to /7 and refused by /8;
// versions 3 and 4 are read by all. The versions are the fixed ones, never the
// constant a later version moves.
func TestStatusVersionsAgainstEveryCard(t *testing.T) {
	for _, d := range []string{standardhistory.Derivation3, standardhistory.Derivation5, standardhistory.Derivation6} {
		for _, v := range []int{1, 2, 3, 4} {
			require.NoError(t, checkStatusVersion("book", v, d), d)
		}
	}
	for _, v := range []int{2, 3, 4} {
		require.NoError(t, checkStatusVersion("book", v, standardhistory.Derivation7))
	}
	require.ErrorIs(t, checkStatusVersion("book", 1, standardhistory.Derivation7), errStatusVersion)
	for _, v := range []int{3, 4} {
		require.NoError(t, checkStatusVersion("book", v, standardhistory.Derivation8))
	}
	require.ErrorIs(t, checkStatusVersion("book", 2, standardhistory.Derivation8), errStatusVersionAnswers)
	require.ErrorIs(t, checkStatusVersion("book", 1, standardhistory.Derivation8), errStatusVersionAnswers)
	assert.Equal(t, 4, xdealv1.StatusVersion)
	assert.False(t, xdealv1.StatusVersionKnown(0))
	assert.False(t, xdealv1.StatusVersionKnown(5))
}

// A /7 card counts challenge decisions as of its anchor (SH §16.1;
// evidencebook#2441): a ruling challenged in time is final once every such
// challenge is decided and challenge_by has passed.
func TestTheV7CardCountsChallengeDecisions(t *testing.T) {
	made := xdealv1.KnownTime("2026-11-14T00:00:00Z")
	known := xdealv1.KnownTime
	after := "2026-11-25T00:00:00Z"
	for name, c := range map[string]struct {
		decided []xdealv1.StatusTime
		at      string
		want    string
	}{
		"decided":                 {[]xdealv1.StatusTime{known("2026-11-16T00:00:00Z")}, after, "final"},
		"decided, window open":    {[]xdealv1.StatusTime{known("2026-11-16T00:00:00Z")}, "2026-11-17T00:00:00Z", "provisional"},
		"decision after the card": {[]xdealv1.StatusTime{known("2026-11-27T00:00:00Z")}, after, "provisional"},
		"one of two decided":      {[]xdealv1.StatusTime{known("2026-11-16T00:00:00Z"), xdealv1.NoTime}, after, "provisional"},
		"both decided":            {[]xdealv1.StatusTime{known("2026-11-16T00:00:00Z"), known("2026-11-17T00:00:00Z")}, after, "final"},
	} {
		t.Run(name, func(t *testing.T) {
			r := f7Final(f7By)
			for range c.decided {
				r.Challenges = append(r.Challenges, made)
			}
			r.ChallengesDecided = c.decided
			assert.Equal(t, c.want, f7At(t, f7Deal(r), c.at, nil).Finality)
		})
	}
}

// A decision with only a stamp is not made for a /7 card, even when the
// report has the stamp's time; a replacement with one leaves the first ruling
// standing.
func TestTheV7CardDoesNotResolveADecisionsStamp(t *testing.T) {
	stamps := map[uint64]string{3: "2026-11-16T00:00:00Z"}
	r := f7Final(f7By, xdealv1.KnownTime("2026-11-14T00:00:00Z"))
	r.ChallengesDecided = []xdealv1.StatusTime{xdealv1.StampTime(3)}
	assert.Equal(t, "provisional", f7At(t, f7Deal(r), "2026-11-25T00:00:00Z", stamps).Finality)

	stamped := xdealv1.StampTime(3)
	old := f7Final(f7By)
	old.ReplacedAt = &stamped
	next := f7Final("")
	next.Value, next.EffectiveFrom = "met", &stamped
	got := standingRulings([]xdealv1.StatusRuling{old, next}, "2026-11-25T00:00:00Z")
	require.Len(t, got, 1)
	assert.Equal(t, "not_met", got[0].Value)
	known := xdealv1.KnownTime("2026-11-16T00:00:00Z")
	old.ReplacedAt, next.EffectiveFrom = &known, &known
	got = standingRulings([]xdealv1.StatusRuling{old, next}, "2026-11-25T00:00:00Z")
	require.Len(t, got, 1)
	assert.Equal(t, "met", got[0].Value)
}
