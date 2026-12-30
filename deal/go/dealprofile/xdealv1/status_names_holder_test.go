package xdealv1

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// The other side's stamped agreement reads as held by both only when it names
// the holder.
func TestStatusProofNamesTheHolder(t *testing.T) {
	for name, tc := range map[string]struct {
		named func(*testing.T) string
		want  string
	}{
		"names the holder":  {func(t *testing.T) string { return newParty(t, "buyer").key() }, ProofHeld},
		"names another key": {func(t *testing.T) string { return newParty(t, "another").key() }, ProofNotYet},
	} {
		t.Run(name, func(t *testing.T) {
			key := tc.named(t)
			h := newHandshake(t, func(a *AgreeBody) { a.CounterpartyKey = Some(key) })
			h.buyer.recUseStatus(nil)
			res := h.buyer.receive(h.agreementPair, &h.proof)
			require.True(t, res.Record.Stored)
			_, _, _ = gateBook(t, h, true)
			_, err := h.buyer.recStampTick()
			require.NoError(t, err)
			r, _, err := h.buyer.status.ReportWithBook(t.Context(), "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0", copyAt("2026-11-01T11:00:00Z", dealprofile.AudienceKeep))
			require.NoError(t, err)
			assert.Equal(t, tc.want, r.RestsOn.CounterpartyProof)
		})
	}
}
