package deal

import (
	"bytes"
	"path/filepath"
	"testing"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A pad bucket does nothing on a migrated store and is said so once per
// database; on a store not yet migrated it pads, and nothing is said.
func TestAPadBucketWithoutEffectIsSaidOnce(t *testing.T) {
	h, _ := adjudicatedDeal(t)
	bucket := func(n uint64) {
		p, err := evidencecli.LoadProfile("deal")
		require.NoError(t, err)
		p.Cadence.PadBucket = n
		require.NoError(t, evidencecli.SaveProfile(p, true))
	}
	mark := func() string {
		p, err := evidencecli.LoadProfile("deal")
		require.NoError(t, err)
		return p.Connection.Database + "." + padNoticeFile
	}

	h.buyer.act(t)
	bucket(1)
	dealRun(t, "tick", "--now")
	assert.NoFileExists(t, mark(), "no padding asked for")
	bucket(4)
	dealRun(t, "tick", "--now")
	assert.FileExists(t, mark(), "the command said it")

	// Another database in the same directory has not been told.
	withSession(t, func(s *dealSession) {
		c, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		yes, err := c.Migrated(t.Context())
		require.NoError(t, err)
		require.True(t, yes)
		other := filepath.Join(filepath.Dir(mark()), "other.db")
		var out bytes.Buffer
		noteUnusedPadBucket(t.Context(), &out, c, other, 1)
		assert.Empty(t, out.String(), "no padding asked for")
		noteUnusedPadBucket(t.Context(), &out, c, other, 4)
		noteUnusedPadBucket(t.Context(), &out, c, other, 4)
		assert.Equal(t, padNoticeWords+"\n", out.String(), "once")
	})
}

func TestAPadBucketOnAStoreNotYetMigratedIsNotSpokenOf(t *testing.T) {
	dealFixture(t)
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
	assert.NoFileExists(t, p.Connection.Database+"."+padNoticeFile)
}
