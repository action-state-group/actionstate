// SPDX-License-Identifier: Apache-2.0

package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// The shipped checker, at the engine this module pins, refuses a second buyer
// for one item reference with no task authority, and not the sale of another
// item (evidencebook#2716). The inputs are the engine's own cases.
func TestOneAcceptedCommitmentPerItemRef(t *testing.T) {
	answer := func(name string) cli.CheckAnswer {
		payload, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "engine", "go", "guard", "testdata", "single-commitment-item-ref", name+".json"))
		assert.NoError(t, err)
		a := Answer(input(payload), Config{PackID: "asg/seller/0.1.6"})
		conforming(t, a)
		return a
	}
	second := answer("second-buyer-refused")
	assert.Equal(t, cli.DecisionRefuse, second.Decision)
	assert.Contains(t, codes(second), "s11-one-commitment-per-sale")
	other := answer("another-item-passes")
	assert.Equal(t, cli.DecisionAskHuman, other.Decision)
	assert.NotContains(t, codes(other), "s11-one-commitment-per-sale")
}
