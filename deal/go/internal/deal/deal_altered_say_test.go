// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A refusal nothing can repair also says what to check before money goes again.
// Any other error is left to the core.
func TestARefusalNothingCanRepairSaysWhatToCheck(t *testing.T) {
	said := func(err error) map[string]any {
		var buf bytes.Buffer
		c := &cobra.Command{Use: "check"}
		c.SetOut(&buf)
		assert.Equal(t, err, sayAlteredRefusal(c, cli.Profile{}, err))
		if buf.Len() == 0 {
			return nil
		}
		var out map[string]any
		require.NoError(t, json.Unmarshal(buf.Bytes(), &out))
		return out
	}
	for seller, last := range map[bool]string{
		false: "Check your bank or card before you pay this seller again.",
		true:  "Check your bank or card before you send this buyer money again.",
	} {
		err := sentAltered("deal-0123456789abcdef", "record")
		var r *alteredRefusal
		require.True(t, errors.As(err, &r))
		r.fact.HeldBySeller = seller
		out := said(err)
		assert.Equal(t, "I couldn't record that step, so I held off on paying or sharing anything.\nIt clashes with what is already recorded.\n"+last, out["say"])
		assert.Equal(t, "conflict", out["error_class"])
		assert.Equal(t, true, out["hold"])
	}
	// A clash that is not a payment record's keeps the core's words alone: an
	// order's or an offer's, and another changed record's.
	assert.Nil(t, said(cli.Hint(cli.ErrConflict, "this offer clashes with what is already recorded")))
	assert.Nil(t, said(altered("deal-0123456789abcdef", "record", "offer")))
	assert.Nil(t, said(cli.InputError("x")))
}

// The question a payment asks when the total is unknown, word for word.
func TestTheTotalUnknownQuestion(t *testing.T) {
	assert.Equal(t, "Your spending total can't be worked out, because a payment record of another deal doesn't match. This lasts until 1 February. Check your bank or card before you say yes.",
		totalUnknownLine(cli.BuiltinWording(), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)))
}
