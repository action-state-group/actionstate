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
		named   func(*testing.T) string
		want    string
		refused string
	}{
		"names the holder":  {func(t *testing.T) string { return newParty(t, "buyer").key() }, ProofHeld, ""},
		"names another key": {func(t *testing.T) string { return newParty(t, "another").key() }, ProofNotYet, RefusedNamesAnother},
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
			r, book, err := h.buyer.status.ReportWithBook(t.Context(), "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0", copyAt("2026-11-01T11:00:00Z", dealprofile.AudienceKeep))
			require.NoError(t, err)
			assert.Equal(t, tc.want, r.RestsOn.CounterpartyProof)
			assert.Equal(t, tc.refused, r.RestsOn.CounterpartyRefused)
			taken := tc.refused == ""
			assert.Equal(t, taken, r.RestsOn.Counterparty != nil, "their book is taken")
			assert.Equal(t, taken, r.Start.State == StateStarted, "started: %s", r.Start.State)
			half, err := HeldCounterpartyHalf(t.Context(), h.buyer.shelf, book.Agreement)
			require.NoError(t, err)
			assert.Equal(t, taken, half != nil)

			// What the card asks of a value stored before.
			now, err := CounterpartyRefusedNow(t.Context(), h.buyer.shelf, "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0")
			require.NoError(t, err)
			assert.Equal(t, !taken, now)

			// The holder's own copy of it still verifies.
			payload, err := ReportPayload(r)
			require.NoError(t, err)
			read, err := VerifyReport(sealReport(t, "buyer", payload, ""), book.Agreement)
			require.NoError(t, err)
			_, err = VerifyReportBundle(sealReport(t, "buyer", payload, ""), extJSON(t, ReportBundle{SealedReport: read.CapsuleID, Book: book}))
			require.NoError(t, err)
		})
	}
}
