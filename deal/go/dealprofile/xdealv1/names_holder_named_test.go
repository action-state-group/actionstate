package xdealv1

import (
	"encoding/hex"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// The first agreement received and the one the holder's own records name must
// both name the holder; where either does not, nothing of the other side's
// counts and no half is carried.
func TestTheReceivedAndTheNamedAgreementMustBothNameTheHolder(t *testing.T) {
	another := newParty(t, "another").key()
	for name, tc := range map[string]struct {
		firstWrong, secondWrong, namesSecond, refused bool
	}{
		"wrong first, records name the right one": {firstWrong: true, namesSecond: true, refused: true},
		"right first, records name the wrong one": {secondWrong: true, namesSecond: true, refused: true},
		"right first, records name a right later": {namesSecond: true},
		"right first, wrong later, none named":    {secondWrong: true},
	} {
		t.Run(name, func(t *testing.T) {
			key := func(h *handshake, wrong bool) string {
				if wrong {
					return another
				}
				return h.buyer.key()
			}
			h := newHandshake(t, func(a *AgreeBody) {
				if tc.firstWrong {
					a.CounterpartyKey = Some(another)
				}
			})
			second := h.agreement
			ab, ok := asAgree(second.Body)
			require.True(t, ok)
			ab.CounterpartyKey = Some(key(h, tc.secondWrong))
			second.Body = &ab
			log := "deal/" + hex.EncodeToString(seed("second seller log")[:16])
			id, pair := h.seller.seal(log, second)

			od, err := Digest(h.offer)
			require.NoError(t, err)
			mine := fxAgreement(&Ref{Type: RecordRef, DigestAlg: DigestAlg, Digest: od}, ref('e'), ref('f'), SideOfferer, RoleBuyer, h.seller.key())
			mine.CheckpointKey, mine.ShelfLogID = h.buyer.checkpointKey(), testCadenceLog
			b := journalBlock(TypeAgree, "2026-11-01T10:00:00Z", true)
			b.Seq, b.Seen = 1, Some(h.agreementID)
			if tc.namesSecond {
				b.Seen = Some(id)
			}
			own := Record{Block: b, Body: mine}
			require.NoError(t, Check(own))

			h.buyer.recUseStatus(nil)
			h.buyer.receive(h.agreementPair, &h.proof)
			h.buyer.tick() // received later: two receipts never share a time
			proof := h.seller.stamp(id)
			h.buyer.receiveRaw(pair, &proof) //nolint:errcheck // kept
			h.buyer.sendOffer(h.offer)
			const ownLog = "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"
			h.buyer.seal(ownLog, own)
			_, err = h.buyer.recStampTick()
			require.NoError(t, err)

			r, book, err := h.buyer.status.ReportWithBook(t.Context(), ownLog, copyAt("2026-11-01T11:00:00Z", dealprofile.AudienceKeep))
			require.NoError(t, err)
			assert.Equal(t, tc.refused, r.RestsOn.CounterpartyRefused == RefusedNamesAnother, r.RestsOn.CounterpartyRefused)
			assert.Equal(t, !tc.refused, r.RestsOn.Counterparty != nil, "their book is taken")
			assert.Equal(t, !tc.refused, r.Start.State == StateStarted, "started: %s", r.Start.State)
			half, err := HeldCounterpartyHalfSeen(t.Context(), h.buyer.shelf, book.Agreement, []string{*b.Seen.V})
			require.NoError(t, err)
			assert.Equal(t, !tc.refused, half != nil, "the half")
			why, err := CounterpartyRefusal(t.Context(), h.buyer.shelf, h.offer.Block.DealID, h.seller.key(), h.buyer.key())
			require.NoError(t, err)
			assert.Equal(t, tc.refused, why != "", why)
		})
	}
}

// A record the holder's own book names is traced to the first record of its
// branch, and that agreement is the one the records name.
func TestTheNamedRecordIsTracedToItsBranch(t *testing.T) {
	another := newParty(t, "another").key()
	h := newHandshake(t, nil)
	agreement := func(counterparty string) Record {
		r := h.agreement
		ab, ok := asAgree(r.Body)
		require.True(t, ok)
		ab.CounterpartyKey = Some(counterparty)
		r.Body = &ab
		return r
	}
	heldAs := func(log string, position uint64, id string, at int, pair []byte) evidencebook.HeldRecord {
		var r evidencebook.HeldRecord
		r.SenderKey, r.LogID, r.Position, r.Digest, r.Record = h.seller.key(), log, position, id, pair
		r.ReceivedAt = time.Date(2026, 11, 1, 10, at, 0, 0, time.UTC)
		return r
	}
	right := heldAs(h.sellerLog, 1, h.agreementID, 0, h.agreementPair)

	wrongLog := "deal/" + hex.EncodeToString(seed("wrong branch")[:16])
	rootID, root := h.seller.seal(wrongLog, agreement(another))
	next := gateAct(2, &StatementBody{Statements: []StatementItem{}, CancelRequest: true})
	d, err := Digest(agreement(another))
	require.NoError(t, err)
	prev, agreed := RefTo(d), RefTo(d)
	next.Block.Prev, next.Block.AgreementRef, next.Block.Seen = &prev, &agreed, NullOf[string]()
	nextID, pair := h.seller.seal(wrongLog, next)
	fork := []evidencebook.HeldRecord{right, heldAs(h.sellerLog, 1, rootID, 1, root), heldAs(h.sellerLog, 2, nextID, 2, pair)}
	_, why := namingHolder(fork, h.seller.key(), h.buyer.key(), nil, nil)
	assert.Empty(t, why, "a later fork no record names")
	_, why = namingHolder(fork, h.seller.key(), h.buyer.key(), []string{nextID}, nil)
	assert.Equal(t, RefusedNamesAnother, why, "the records name the fork's second record")

	// A named record that does not follow the one it cites is set aside, and
	// the agreement it cites still settles which it is.
	looseLog := "deal/" + hex.EncodeToString(seed("loose log")[:16])
	looseRoot, loose := h.seller.seal(looseLog, agreement(another))
	bad := next
	wrongPrev := RefTo(ref('a').Digest)
	bad.Block.Prev = &wrongPrev
	looseID, loosePair := h.seller.seal(looseLog, bad)
	unlinked := []evidencebook.HeldRecord{right, heldAs(looseLog, 1, looseRoot, 1, loose), heldAs(looseLog, 2, looseID, 2, loosePair)}
	_, why = namingHolder(unlinked, h.seller.key(), h.buyer.key(), []string{looseID}, nil)
	assert.Equal(t, RefusedNamesAnother, why, "an unlinked record still cites its agreement")

	// The named record is not followed back: the agreement it cites settles it
	// where that first record is held, and nothing else does.
	for name, tc := range map[string]struct {
		cites string // whose first record the named record cites
		want  string
	}{
		"a held one naming us":      {h.buyer.key(), ""},
		"a held one naming another": {another, RefusedNamesAnother},
		"one not held":              {"", RefusedNotTraced},
	} {
		log := "deal/" + hex.EncodeToString(seed(name)[:16])
		rootUs, rootThem := agreement(h.buyer.key()), agreement(another)
		lost := agreement(another)
		lost.Block.At = "2026-11-01T09:47:00Z" // a second beginning, not held here
		idUs, pairUs := h.seller.seal(log+"00", rootUs)
		idThem, pairThem := h.seller.seal(log+"01", rootThem)
		cited := map[string]Record{h.buyer.key(): rootUs, another: rootThem, "": lost}[tc.cites]
		d, err := Digest(cited)
		require.NoError(t, err)
		after := next
		gap, ref := RefTo(ref('a').Digest), RefTo(d)
		after.Block.Prev, after.Block.AgreementRef = &gap, &ref
		after.Block.Seq = 3
		h.seller.seal(log+"00", next) // the record between, not held here
		afterID, afterPair := h.seller.seal(log+"00", after)
		held := []evidencebook.HeldRecord{right, heldAs(log, 1, idUs, 3, pairUs), heldAs(log, 1, idThem, 4, pairThem), heldAs(log, 3, afterID, 5, afterPair)}
		_, why = namingHolder(held, h.seller.key(), h.buyer.key(), []string{afterID}, nil)
		assert.Equal(t, tc.want, why, name)
		if tc.cites == "" {
			// The same with one beginning held: the named record may be of the
			// lost one, so it is not read by the one here.
			one := []evidencebook.HeldRecord{right, heldAs(log, 1, idUs, 3, pairUs), heldAs(log, 3, afterID, 5, afterPair)}
			_, why = namingHolder(one, h.seller.key(), h.buyer.key(), []string{afterID}, nil)
			assert.Equal(t, RefusedNotTraced, why, "one beginning held")
		}
	}
	assert.Contains(t, RefusedSentence(RoleBuyer, RefusedNotTraced), "is missing here")

	// A second book whose first received branch is wrong and whose named
	// branch is right.
	secondLog := "deal/" + hex.EncodeToString(seed("second seller log")[:16])
	badID, badPair := h.seller.seal(secondLog, agreement(another))
	otherLog := "deal/" + hex.EncodeToString(seed("third seller log")[:16])
	goodID, good := h.seller.seal(otherLog, h.agreement)
	second := []evidencebook.HeldRecord{right, heldAs(secondLog, 1, badID, 1, badPair), heldAs(secondLog, 1, goodID, 2, good)}
	_, why = namingHolder(second, h.seller.key(), h.buyer.key(), []string{goodID}, nil)
	assert.Empty(t, why)
}
