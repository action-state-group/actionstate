// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// `capsulectl check` runs the one plugin that declares the verb: this one.
// deal/go/cmd holds that the deal plugin declares none.
func TestActionstateDeclaresTheCheckVerb(t *testing.T) {
	assert.Equal(t, []string{"check"}, Metadata().Verbs)
}
