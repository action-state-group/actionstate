package deal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// cadence.pad_bucket pads the ticks of a store from before the migration to a
// log of book facts; on a migrated store every tick is a stamp, which does not
// pad (actionstate#4027). The person is told once, not on every tick.

const (
	padNoticeFile  = "pad-bucket-noted"
	padNoticeWords = "cadence.pad_bucket in this profile has no effect on this record and may be removed."
)

// padNoticeOut is where the notice goes; a test reads it.
var padNoticeOut io.Writer = os.Stderr

// noteUnusedPadBucket says, once per deal database, that a pad bucket above 1
// does nothing on this store. It is a notice only: nothing about it fails the
// command, and what cannot be recorded is said again another time.
func noteUnusedPadBucket(ctx context.Context, c *evidencebook.Cadence, database string, bucket uint64) {
	if bucket <= 1 || database == "" {
		return
	}
	if migrated, err := c.Migrated(ctx); err != nil || !migrated {
		return
	}
	mark := database + "." + padNoticeFile // beside its database, which may share a directory
	if _, err := os.Stat(mark); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	_ = os.WriteFile(mark, nil, 0o600)
	_, _ = fmt.Fprintln(padNoticeOut, padNoticeWords)
}
