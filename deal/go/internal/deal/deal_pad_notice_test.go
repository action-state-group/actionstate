package deal

import (
	"bytes"
	"path/filepath"
	"testing"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A pad bucket does nothing on a migrated store and is said so once; on a
// store not yet migrated it pads, and nothing is said.
func TestAPadBucketWithoutEffectIsSaidOnce(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	var out bytes.Buffer
	was := padNoticeOut
	padNoticeOut = &out
	t.Cleanup(func() { padNoticeOut = was })
	bucket := func(n uint64) {
		p, err := evidencecli.LoadProfile("deal")
		require.NoError(t, err)
		p.Cadence.PadBucket = n
		require.NoError(t, evidencecli.SaveProfile(p, true))
	}
	migrated := func() (yes bool) {
		withSession(t, func(s *dealSession) {
			c, _, err := s.cadenceOf(t.Context())
			require.NoError(t, err)
			yes, err = c.Migrated(t.Context())
			require.NoError(t, err)
		})
		return yes
	}

	h.buyer.act(t)
	require.True(t, migrated())
	bucket(1)
	migrated()
	assert.Empty(t, out.String(), "no padding asked for")
	bucket(4)
	dealRun(t, "tick", "--now")
	dealRun(t, "tick", "--now")
	migrated()
	assert.Equal(t, padNoticeWords+"\n", out.String(), "once")

	// Another database in the same directory has not been told.
	withSession(t, func(s *dealSession) {
		c, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		p, err := evidencecli.LoadProfile("deal")
		require.NoError(t, err)
		out.Reset()
		other := filepath.Join(filepath.Dir(p.Connection.Database), "other.db")
		noteUnusedPadBucket(t.Context(), c, other, 4)
		noteUnusedPadBucket(t.Context(), c, other, 4)
		assert.Equal(t, padNoticeWords+"\n", out.String())
	})
}

func TestAPadBucketOnAStoreNotYetMigratedIsNotSpokenOf(t *testing.T) {
	dealFixture(t)
	var out bytes.Buffer
	was := padNoticeOut
	padNoticeOut = &out
	t.Cleanup(func() { padNoticeOut = was })
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Cadence.PadBucket = 4
	require.NoError(t, evidencecli.SaveProfile(p, true))
	withSession(t, func(s *dealSession) {
		c, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		yes, err := c.Migrated(t.Context())
		require.NoError(t, err)
		require.False(t, yes)
	})
	assert.Empty(t, out.String())
}
