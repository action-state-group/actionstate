package xdealv1

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// earlierForm is the bundle with its checkpoint signed again by the same key
// with the claims in the earlier form of draft -01, as a book written before
// the current form holds it; damaged flips a bit of the new signature.
func earlierForm(t *testing.T, bundle []byte, p *party, damaged bool) []byte {
	t.Helper()
	var b, cp map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(bundle, &b))
	require.NoError(t, json.Unmarshal(b["checkpoint"], &cp))
	var text string
	require.NoError(t, json.Unmarshal(cp["cose"], &text))
	statement, err := base64.RawURLEncoding.DecodeString(text)
	require.NoError(t, err)
	record, err := checkpoint.ParseRecord(statement)
	require.NoError(t, err)
	require.False(t, record.EarlierForm())
	payload, err := record.Payload().CanonicalJSON()
	require.NoError(t, err)
	signer, err := checkpoint.NewEd25519Signer(p.cfg.CheckpointKey)
	require.NoError(t, err)
	earlier, err := signer.SignCheckpointLegacy(context.Background(), payload, record.NewPeaks, record.PrevPeaks, record.ConsistencyProof)
	require.NoError(t, err)
	again, err := checkpoint.ParseRecord(earlier)
	require.NoError(t, err)
	require.True(t, again.EarlierForm())
	if damaged {
		earlier[len(earlier)-1] ^= 1
	}
	cp["cose"], err = json.Marshal(base64.RawURLEncoding.EncodeToString(earlier))
	require.NoError(t, err)
	b["checkpoint"], err = json.Marshal(cp)
	require.NoError(t, err)
	out, err := json.Marshal(b)
	require.NoError(t, err)
	return out
}

// A deal copy whose checkpoint is in the earlier form gives the entry the same
// copy gives in the current one, before the ruling is entered and after. One
// whose signature does not verify is refused.
func TestEntryOfEarlierForm(t *testing.T) {
	early := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	h, adjudicator, rulingPair, ruling := entryCase(t, nil, early)
	same := func(want string) {
		t.Helper()
		bundle := copyBundle(t, h.buyer, caseBuyerLog, dealprofile.AudienceAdjudicator)
		in := EntryInput{Bundle: bundle, Ruling: ruling, RulingAt: early.Format(time.RFC3339), AdjudicatorKey: adjudicator.key()}
		current, err := EntryOf(in)
		require.NoError(t, err)
		assert.Equal(t, want, current.State)
		in.Bundle = earlierForm(t, bundle, h.buyer, false)
		older, err := EntryOf(in)
		require.NoError(t, err)
		assert.Equal(t, current, older)
		in.Bundle = earlierForm(t, bundle, h.buyer, true)
		_, err = EntryOf(in)
		assert.ErrorContains(t, err, "checkpoint")
	}
	same(EntryNotEntered)
	h.buyer.receive(rulingPair, nil)
	_, err := h.buyer.recStampTick()
	require.NoError(t, err)
	same(EntryUnwitnessed)
}
