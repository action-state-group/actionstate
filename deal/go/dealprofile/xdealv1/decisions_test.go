package xdealv1

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The first decision on a challenge takes it, timed or not and whatever it
// says; a "replaced" one is never among the decided.
func TestDecisionsIn(t *testing.T) {
	decision := func(ruling, challenge, outcome string, untimed bool) caseEntry {
		return caseEntry{untimed: untimed, rec: Record{Body: &ChallengeDecisionBody{Ruling: RefTo(ruling), Challenge: RefTo(challenge), Outcome: outcome}}}
	}
	got := decisionsIn([]caseEntry{
		decision("a", "c1", OutcomeReplaced, false), decision("a", "c1", OutcomeUpheld, false),
		decision("a", "c2", OutcomeUpheld, true), decision("a", "c2", OutcomeUpheld, false),
		decision("a", "c3", OutcomeNotTaken, false), decision("a", "c4", OutcomeReplaced, true),
		decision("x", "c5", OutcomeUpheld, false),
	}, map[string]string{"c5": "a"})
	assert.Equal(t, map[string]int{"c3": 4}, got.decided)
	assert.Equal(t, map[string]int{"a": 0}, got.replaced)
}
