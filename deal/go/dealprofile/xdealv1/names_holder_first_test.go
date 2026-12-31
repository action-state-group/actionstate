package xdealv1

import (
	"encoding/hex"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The first agreement received decides whether the other side's names the
// holder: a later one, in another book or forked into the same one, changes
// nothing.
func TestTheFirstAgreementReceivedDecidesWhoIsNamed(t *testing.T) {
	another := newParty(t, "another").key()
	for name, first := range map[string]bool{"first names the holder": true, "first names another": false} {
		t.Run(name, func(t *testing.T) {
			key := func(names bool) func(*AgreeBody) {
				return func(a *AgreeBody) {
					if !names {
						a.CounterpartyKey = Some(another)
					}
				}
			}
			h := newHandshake(t, key(first))
			gateBook(t, h, true)
			h.buyer.receive(h.agreementPair, &h.proof)

			second := h.agreement
			ab, ok := asAgree(second.Body)
			require.True(t, ok)
			ab.CounterpartyKey = Some(another)
			if !first {
				ab.CounterpartyKey = Some(h.buyer.key())
			}
			second.Body = &ab
			log := "deal/" + hex.EncodeToString(seed("second seller log")[:16])
			id, pair := h.seller.seal(log, second)
			proof := h.seller.stamp(id)
			h.buyer.tick()                   // received later: two receipts never share a time
			h.buyer.receiveRaw(pair, &proof) //nolint:errcheck // kept and not counted

			can := func(id string) bool {
				ok, err := (&ReceiveProfile{Shelf: h.buyer.shelf}).CanAct(t.Context(), CanActInput{DealID: h.offer.Block.DealID, CounterpartAgreement: id})
				require.NoError(t, err)
				return ok
			}
			assert.Equal(t, first, can(h.agreementID))
			if !first {
				assert.False(t, can(id), "a later agreement that names the holder")
			}

			// The same two as a fork of one book.
			now := time.Now()
			held := func(log string, at time.Time, rec []byte) evidencebook.HeldRecord {
				var r evidencebook.HeldRecord
				r.SenderKey, r.LogID, r.Position, r.ReceivedAt, r.Record = h.seller.key(), log, 1, at, rec
				return r
			}
			_, why := namingHolder([]evidencebook.HeldRecord{held(h.sellerLog, now.Add(time.Second), pair), held(h.sellerLog, now, h.agreementPair)},
				h.seller.key(), h.buyer.key(), nil, nil)
			assert.Equal(t, first, why == "", why)
		})
	}
}
