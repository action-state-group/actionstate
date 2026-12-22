// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/evidencebook/deal/go/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A /8 card reads each dispute's answer as of T from the times of the valid
// answers the status value carries, and the response window of 72 hours
// (SH §17.1). The buyer's dispute of row r is at otDispute (2026-11-06),
// so its window ends 2026-11-09T00:00:00Z.

const f8Window = "2026-11-09T00:00:00Z"

// f8Deal is a seller's deal with one buyer dispute at otDispute, the given
// answers to it, and the given withdrawals of it.
func f8Deal(outcome string, answers []xdealv1.StatusTime, withdrawals ...xdealv1.StatusSideTime) xdealv1.StatusValue {
	v := otDeal(xdealv1.StatusRowInput{
		Disputes:    []xdealv1.StatusRowDispute{{Side: "buyer", Time: xdealv1.KnownTime(otDispute), Answers: answers}},
		Withdrawals: withdrawals,
	}, nil, otBuyerDispute(outcome))
	v.V = xdealv1.StatusVersion
	return v
}

func f8At(t *testing.T, v xdealv1.StatusValue, at string, stamps map[uint64]string) standardhistory.Dispute {
	t.Helper()
	_, disputes, err := rowsAndDisputesFor(v, at, stamps, true, true, true)
	require.NoError(t, err)
	require.Len(t, disputes, 1)
	return disputes[0]
}

func TestTheV8CardReadsADisputesAnswerAsOfItsWindow(t *testing.T) {
	late := xdealv1.KnownTime("2026-11-10T00:00:00Z")
	inWindow := xdealv1.KnownTime("2026-11-07T00:00:00Z")
	for name, c := range map[string]struct {
		answers []xdealv1.StatusTime
		stamps  map[uint64]string
		at      string
		want    string
	}{
		"no answer, just inside the window":    {nil, nil, "2026-11-08T23:59:59Z", "waiting"},
		"no answer, exactly at the window end": {nil, nil, f8Window, "unanswered"},
		"no answer, just past the window":      {nil, nil, "2026-11-09T00:00:01Z", "unanswered"},
		"answered in the window":               {[]xdealv1.StatusTime{inWindow}, nil, "2026-11-08T00:00:00Z", "answered"},
		"a late answer is an answer":           {[]xdealv1.StatusTime{late}, nil, "2026-11-11T00:00:00Z", "answered"},
		"an answer after T does not exist yet": {[]xdealv1.StatusTime{late}, nil, "2026-11-09T12:00:00Z", "unanswered"},
		"an answer after T, window open":       {[]xdealv1.StatusTime{inWindow}, nil, "2026-11-06T12:00:00Z", "waiting"},
		"an untimed answer exists":             {[]xdealv1.StatusTime{xdealv1.NoTime}, nil, "2026-11-20T00:00:00Z", "answered"},
		"a stamp with no time exists":          {[]xdealv1.StatusTime{xdealv1.StampTime(4)}, nil, "2026-11-20T00:00:00Z", "answered"},
		"a stamp resolved after T":             {[]xdealv1.StatusTime{xdealv1.StampTime(4)}, map[uint64]string{4: "2026-11-21T00:00:00Z"}, "2026-11-20T00:00:00Z", "unanswered"},
		"a stamp resolved before T":            {[]xdealv1.StatusTime{xdealv1.StampTime(4)}, map[uint64]string{4: "2026-11-07T00:00:00Z"}, "2026-11-20T00:00:00Z", "answered"},
		"one of several answers held":          {[]xdealv1.StatusTime{late, inWindow}, nil, "2026-11-08T00:00:00Z", "answered"},
	} {
		t.Run(name, func(t *testing.T) {
			d := f8At(t, f8Deal(xdealv1.OutcomeOpen, c.answers), c.at, c.stamps)
			assert.Equal(t, c.want, d.Answer)
			assert.Equal(t, "open", d.Outcome)
		})
	}
}

// A dispute withdrawn within its window before any answer is withdrawn; one
// withdrawn after the window, or with no time to show it was in time, is
// unanswered, never waiting (a withdrawn outcome with a waiting answer fails
// the card's own check); one answered, before or after the withdrawal, is
// answered.
func TestTheV8CardReadsAWithdrawnDisputesAnswer(t *testing.T) {
	wd := func(t xdealv1.StatusTime) []xdealv1.StatusSideTime {
		return []xdealv1.StatusSideTime{{Side: "buyer", Time: t}}
	}
	for name, c := range map[string]struct {
		answers     []xdealv1.StatusTime
		withdrawals []xdealv1.StatusSideTime
		at          string
		want        string
	}{
		"within the window":                  {nil, wd(xdealv1.KnownTime("2026-11-07T00:00:00Z")), "2026-11-26T00:00:00Z", "withdrawn"},
		"within the window, T inside it":     {nil, wd(xdealv1.KnownTime("2026-11-07T00:00:00Z")), "2026-11-08T00:00:00Z", "withdrawn"},
		"at the window end":                  {nil, wd(xdealv1.KnownTime(f8Window)), "2026-11-26T00:00:00Z", "withdrawn"},
		"after the window":                   {nil, wd(xdealv1.KnownTime("2026-11-09T00:00:01Z")), "2026-11-26T00:00:00Z", "unanswered"},
		"untimed, window open":               {nil, wd(xdealv1.NoTime), "2026-11-07T00:00:00Z", "unanswered"},
		"untimed, window passed":             {nil, wd(xdealv1.NoTime), "2026-11-26T00:00:00Z", "unanswered"},
		"answered, then withdrawn":           {[]xdealv1.StatusTime{xdealv1.KnownTime("2026-11-07T00:00:00Z")}, wd(xdealv1.KnownTime("2026-11-08T00:00:00Z")), "2026-11-26T00:00:00Z", "answered"},
		"withdrawn, answered later":          {[]xdealv1.StatusTime{xdealv1.KnownTime("2026-11-08T00:00:00Z")}, wd(xdealv1.KnownTime("2026-11-07T00:00:00Z")), "2026-11-26T00:00:00Z", "answered"},
		"withdrawn, answer after T":          {[]xdealv1.StatusTime{xdealv1.KnownTime("2026-11-30T00:00:00Z")}, wd(xdealv1.KnownTime("2026-11-07T00:00:00Z")), "2026-11-26T00:00:00Z", "withdrawn"},
		"the withdrawal is after T":          {nil, wd(xdealv1.KnownTime("2026-11-08T00:00:00Z")), "2026-11-07T00:00:00Z", "waiting"},
		"the other side's withdrawal":        {nil, []xdealv1.StatusSideTime{{Side: "seller", Time: xdealv1.KnownTime("2026-11-07T00:00:00Z")}}, "2026-11-26T00:00:00Z", "unanswered"},
		"a withdrawal before the dispute":    {nil, wd(xdealv1.KnownTime("2026-11-05T00:00:00Z")), "2026-11-26T00:00:00Z", "unanswered"},
		"a withdrawal, T before the window":  {nil, wd(xdealv1.KnownTime("2026-11-07T00:00:00Z")), "2026-11-07T12:00:00Z", "withdrawn"},
		"a withdrawal, never in the window":  {nil, wd(xdealv1.KnownTime("2026-12-01T00:00:00Z")), "2026-12-02T00:00:00Z", "unanswered"},
		"two withdrawals, one in the window": {nil, append(wd(xdealv1.KnownTime("2026-11-20T00:00:00Z")), wd(xdealv1.KnownTime("2026-11-08T00:00:00Z"))...), "2026-11-26T00:00:00Z", "withdrawn"},
	} {
		t.Run(name, func(t *testing.T) {
			v := f8Deal(xdealv1.OutcomeOpen, c.answers, c.withdrawals...)
			d := f8At(t, v, c.at, nil)
			if d.Outcome == "withdrawn" || c.want == "withdrawn" {
				assert.Equal(t, "withdrawn", d.Outcome)
			}
			assert.Equal(t, c.want, d.Answer)
		})
	}
}

// A dispute with no time gives no start to measure the window from: it is
// unanswered until an answer is held, so a missing witness never hides it.
func TestTheV8CardCountsAnUntimedDisputeUnanswered(t *testing.T) {
	v := f8Deal(xdealv1.OutcomeOpen, nil)
	v.Rows[0].Input.Disputes[0].Time = xdealv1.NoTime
	assert.Equal(t, "unanswered", f8At(t, v, "2026-11-07T00:00:00Z", nil).Answer)
	v.Rows[0].Input.Disputes[0].Answers = []xdealv1.StatusTime{xdealv1.NoTime}
	assert.Equal(t, "answered", f8At(t, v, "2026-11-07T00:00:00Z", nil).Answer)
}

// A /7 card carries no answer; /8 keeps /7's finality, row kind and the rest.
func TestTheV8CardKeepsEverythingV7Reads(t *testing.T) {
	v := f7Deal(f7Final(f7By))
	_, d7, err := rowsAndDisputesFor(v, "2026-11-25T00:00:00Z", nil, true, true, false)
	require.NoError(t, err)
	_, d8, err := rowsAndDisputesFor(v, "2026-11-25T00:00:00Z", nil, true, true, true)
	require.NoError(t, err)
	assert.Empty(t, d7[0].Answer)
	assert.Equal(t, "unanswered", d8[0].Answer)
	d8[0].Answer = ""
	assert.Equal(t, d7, d8)
	assert.Equal(t, "final", d8[0].Finality)
}

// The answer times a /8 card resolves are those of every row's disputes.
func TestAnswerTimesAreEveryDisputesAnswers(t *testing.T) {
	v := f8Deal(xdealv1.OutcomeOpen, []xdealv1.StatusTime{xdealv1.StampTime(2), xdealv1.NoTime})
	assert.Equal(t, []xdealv1.StatusTime{xdealv1.StampTime(2), xdealv1.NoTime}, answerTimes(v))
	assert.Empty(t, answerTimes(otDeal(xdealv1.StatusRowInput{}, nil)))
}

// The window's end can fall in a later year than the dispute's: it is
// compared as an instant, never as text (9999-12-30 plus 72 hours is year
// 10000).
func TestTheV8CardMeasuresTheWindowAcrossTheYearTextRange(t *testing.T) {
	v := f8Deal(xdealv1.OutcomeOpen, nil)
	v.Rows[0].Input.Disputes[0].Time = xdealv1.KnownTime("9999-12-30T00:00:00Z")
	assert.Equal(t, "waiting", f8At(t, v, "9999-12-30T12:00:00Z", nil).Answer)
}

// A /8 request over a deal sealed before version 3 is a coverage the holder
// cannot satisfy, answered with a signed refusal, never a command error.
func TestAV8RequestOverAnOlderStatusValueIsRefusedSigned(t *testing.T) {
	err := checkStatusVersion("book", 2, standardhistory.Derivation8)
	reason, ok := v1CardRefusal(err)
	require.True(t, ok)
	assert.Equal(t, evidencebook.ReasonCoverageUnsatisfiable, reason)
}
