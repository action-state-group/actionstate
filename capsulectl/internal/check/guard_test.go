// SPDX-License-Identifier: Apache-2.0

package check

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// OneLine escapes what capsule-engine's command escapes, so a member name the
// input chose cannot rewrite the line it is printed on.
func TestOneLineIsOneLineWithNoControlCharacters(t *testing.T) {
	assert.Equal(t, "a; b; c", OneLine("a\nb\r\nc"))
	assert.Equal(t, `x\u000dy\u001bz\u007f\u009b\u2028\u2029`, OneLine("x\ry\x1bz\x7f\u009b\u2028\u2029"))
}
