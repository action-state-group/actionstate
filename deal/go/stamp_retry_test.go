package deal

import (
	"errors"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func retryFixture(t *testing.T, retries int) {
	t.Helper()
	oldN, oldWait := StampRetries, StampRetryWait
	StampRetries, StampRetryWait = retries, 0
	t.Cleanup(func() { StampRetries, StampRetryWait = oldN, oldWait })
}

// A stamp is taken again while a book is unstated, at most StampRetries more times, and the last result is returned.
func TestStampRetryingStopsWhenNothingIsLeftAndNeverPastTheBound(t *testing.T) {
	retryFixture(t, 3)
	calls := 0
	res, retries, err := StampRetrying(t.Context(), time.Now, "", func(time.Time) (evidencebook.TickResult, error) {
		calls++
		r := evidencebook.TickResult{Ticked: true}
		if calls < 3 {
			r.Unstated = map[string]string{"log-a": "busy"}
		}
		return r, nil
	})
	require.NoError(t, err)
	assert.Equal(t, 3, calls)
	assert.Equal(t, 2, retries)
	assert.Empty(t, res.Unstated)

	calls = 0
	_, retries, err = StampRetrying(t.Context(), time.Now, "", func(time.Time) (evidencebook.TickResult, error) {
		calls++
		return evidencebook.TickResult{Ticked: true, Unstated: map[string]string{"log-a": "busy"}}, nil
	})
	require.NoError(t, err)
	assert.Equal(t, 4, calls, "one stamp and three retries")
	assert.Equal(t, 3, retries)
}

// With a log named, only that book's missing fact is retried: another book that stays busy costs the verb nothing.
func TestStampRetryingOnlyRetriesTheBookItNeeds(t *testing.T) {
	retryFixture(t, 3)
	calls := 0
	_, retries, err := StampRetrying(t.Context(), time.Now, "log-mine", func(time.Time) (evidencebook.TickResult, error) {
		calls++
		return evidencebook.TickResult{Ticked: true, Unstated: map[string]string{"log-other": "busy"}}, nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
	assert.Zero(t, retries)
}

// A stamp that did not tick and a failed stamp are returned at once, with no retry.
func TestStampRetryingNeverRetriesAStampThatDidNotTickOrFailed(t *testing.T) {
	retryFixture(t, 3)
	calls := 0
	_, _, err := StampRetrying(t.Context(), time.Now, "", func(time.Time) (evidencebook.TickResult, error) {
		calls++
		return evidencebook.TickResult{}, errors.New("boom")
	})
	require.Error(t, err)
	assert.Equal(t, 1, calls)
	calls = 0
	_, _, err = StampRetrying(t.Context(), time.Now, "", func(time.Time) (evidencebook.TickResult, error) {
		calls++
		return evidencebook.TickResult{Unstated: map[string]string{"x": "busy"}}, nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
}
