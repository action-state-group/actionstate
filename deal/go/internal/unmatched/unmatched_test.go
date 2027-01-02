// SPDX-License-Identifier: Apache-2.0

package unmatched

import (
	"errors"
	"fmt"
	"testing"

	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
)

// Only an error that says the stored bytes are not the sealed ones names a
// record; one of the read itself passes as it is.
func TestOwnNamesOnlyADamagedRecord(t *testing.T) {
	var own *OwnError
	for _, err := range []error{evidencebook.ErrCorrupt, artifact.ErrCorrupt, artifact.ErrDigestMismatch} {
		got := Own("ab", fmt.Errorf("record 1: %w", err))
		assert.ErrorAs(t, got, &own)
		assert.Equal(t, "ab", own.ID)
		assert.ErrorIs(t, got, err)
	}
	for _, err := range []error{errors.New("disk I/O error"), evidencebook.ErrBusy, evidencebook.ErrNotFound} {
		assert.Equal(t, err, Own("ab", err))
	}
}
