// SPDX-License-Identifier: Apache-2.0

package xdealv1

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
func TestOwnRecordErrNamesOnlyADamagedRecord(t *testing.T) {
	var own *OwnRecordError
	for _, err := range []error{evidencebook.ErrCorrupt, artifact.ErrCorrupt, artifact.ErrDigestMismatch} {
		got := ownRecordErr("ab", fmt.Errorf("record 1: %w", err))
		assert.ErrorAs(t, got, &own)
		assert.Equal(t, "ab", own.ID)
		assert.ErrorIs(t, got, err)
	}
	for _, err := range []error{errors.New("disk I/O error"), evidencebook.ErrBusy, evidencebook.ErrNotFound} {
		assert.Equal(t, err, ownRecordErr("ab", err))
	}
}
