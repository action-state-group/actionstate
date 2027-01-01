// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
	"github.com/stretchr/testify/assert"
)

func TestNamedWereHeldReachesTheProvider(t *testing.T) {
	p := &StatusProvider{}
	unmatched.NamedWereHeld(p)
	assert.True(t, p.namedWereHeld)
	assert.Panics(t, func() { unmatched.NamedWereHeld(StatusProvider{}) }, "never passed over")
}
