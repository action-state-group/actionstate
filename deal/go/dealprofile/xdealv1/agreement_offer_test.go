package xdealv1

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// offerDifferences are the ways an agreement can differ from its offer.
var offerDifferences = []struct {
	name string
	edit func(*AgreeBody)
}{
	{"rows", func(a *AgreeBody) { a.RowsDigest = hex.EncodeToString(seed("other rows")[:32]) }},
	{"witnesses", func(a *AgreeBody) {
		w := fxWitness
		w.KeyID = hex.EncodeToString(seed("another witness")[:32])
		a.Witnesses = []Witness{w}
	}},
	{"adjudicator", func(a *AgreeBody) {
		adj := fxAdjudicator
		adj.KeyID = hex.EncodeToString(seed("another adjudicator")[:32])
		a.Adjudicator = Some(adj)
	}},
	{"adjudicator and its rules", func(a *AgreeBody) {
		a.Adjudicator = Some(Adjudicator{KeyID: hex.EncodeToString(seed("replaced")[:32]),
			RulesDigest: hex.EncodeToString(seed("replaced rules")[:32]), RulesURL: "https://other.example/rules"})
	}},
	{"forums", func(a *AgreeBody) { a.Forums = []string{"external:court"} }},
}

const (
	buyerDealLog = "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"
	shopDiffers  = "The shop's agreement doesn't match the offer, so it doesn't count. Ask the shop for a new offer and start again."
)

// An agreement of the other side that is not the offer's opens no gate, with
// or without our own agreement, and the buyer's first payment says why.
func testAgreementThatDiffersFromTheOffer(t *testing.T) {
	for _, c := range offerDifferences {
		h := newHandshake(t, c.edit)
		h.buyer.receive(h.agreementPair, &h.proof)
		in := CanActInput{DealID: fxDealID, CounterpartAgreement: h.agreementID}
		ok, err := h.buyer.recCanAct(in)
		require.NoError(t, err)
		assert.False(t, ok, "%s: with only our offer", c.name)

		own, _, _ := gateBook(t, h, true)
		ok, err = h.buyer.recCanAct(in)
		require.NoError(t, err)
		assert.False(t, ok, "%s: with our agreement", c.name)
		g := gate(t, h, []Record{own}, gateAct(2, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('1')}))
		assert.False(t, g.Allowed, c.name)
		assert.Equal(t, RefusedDiffersFromOffer, g.Reason, c.name)
		assert.Equal(t, shopDiffers, g.Refusal(fxDealID), c.name)
	}
}

// The seller's first delivery is held the same way on a buyer's agreement
// that is not the offer's.
func testBuyersAgreementThatDiffersHoldsTheDelivery(t *testing.T) {
	for _, c := range offerDifferences {
		h := newHandshake(t, nil)
		od, err := Digest(h.offer)
		require.NoError(t, err)
		ab := fxAgreement(&Ref{Type: RecordRef, DigestAlg: DigestAlg, Digest: od}, ref('e'), ref('f'), SideOfferer, RoleBuyer, h.seller.key())
		ab.CheckpointKey, ab.ShelfLogID = h.buyer.checkpointKey(), testCadenceLog
		c.edit(ab)
		b := journalBlock(TypeAgree, "2026-11-01T10:00:00Z", true)
		b.Seq, b.Seen = 1, Some(h.agreementID)
		theirs := Record{Block: b, Body: ab}
		require.NoError(t, Check(theirs), c.name)
		id, pair := h.buyer.seal(buyerDealLog, theirs)
		proof := h.buyer.stamp(id)
		h.seller.receive(pair, &proof)
		g, err := h.seller.recGateAct(ActGateInput{Own: []Record{h.agreement}, Act: gateAct(2, &PerformBody{Act: "ship", Statements: statements(), Check: ref('1')}), CounterpartAgreement: id})
		require.NoError(t, err)
		assert.False(t, g.Allowed, c.name)
		assert.Equal(t, RefusedDiffersFromOffer, g.Reason, c.name)
	}
}

// A deal paid on such an agreement still reports: the report reads awaiting
// agreement, takes nothing of the other side's book, and keeps the payment.
func testADealAlreadyPaidOnADifferingAgreement(t *testing.T) {
	for _, c := range offerDifferences {
		// A leg with no settlement member, so every replay seals it too.
		d := newPaymentDealAnswered(t, nil, true, nil, c.edit)
		d.buyer.recUseStatus(map[string][]byte{d.offerDigest: d.offerPair})
		proof := d.seller.stamp(d.sellerAgID)
		d.buyer.receive(d.sellerAgPair, &proof)
		leg := d.leg(t, true, payerBody(), nil)
		_, err := d.buyer.recStampTick()
		require.NoError(t, err, c.name)
		r, err := d.buyer.recReport(d.buyerLog, keepCopy("2026-11-01T11:00:00Z"))
		require.NoError(t, err, c.name)
		assert.Equal(t, StateAwaitingAgreement, r.Start.State, c.name)
		assert.Nil(t, r.RestsOn.Counterparty, c.name)
		assert.Equal(t, RefusedDiffersFromOffer, r.RestsOn.CounterpartyRefused, c.name)
		assert.Equal(t, idOfPair(t, leg), r.RestsOn.Own.Last, "%s: the payment is in the report's book", c.name)
	}
}

// Both agreements that decide, the first received and the one the holder's
// records name, must match the offer; a naming reason is said first.
func TestBothDecidingAgreementsMatchTheOffer(t *testing.T) {
	h := newHandshake(t, nil)
	offers := shelfOffers(t.Context(), h.buyer.shelf, nil)
	h.buyer.receive(h.agreementPair, &h.proof)
	another := newParty(t, "another").key()
	held := func(log string, at int, edit func(*AgreeBody)) (evidencebook.HeldRecord, string) {
		r := h.agreement
		ab, ok := asAgree(r.Body)
		require.True(t, ok)
		edit(&ab)
		r.Body = &ab
		id, pair := h.seller.seal(log, r)
		var out evidencebook.HeldRecord
		out.SenderKey, out.LogID, out.Position, out.Digest, out.Record = h.seller.key(), log, 1, id, pair
		out.ReceivedAt = time.Date(2026, 11, 1, 10, at, 0, 0, time.UTC)
		return out, id
	}
	differs := func(a *AgreeBody) { a.Forums = []string{"external:court"} }
	names := func(a *AgreeBody) { a.CounterpartyKey = Some(another) }
	logOf := func(s string) string { return "deal/" + hex.EncodeToString(seed(s)[:16]) }
	for name, c := range map[string]struct {
		first, second func(*AgreeBody)
		want          string
	}{
		"both match":                  {func(*AgreeBody) {}, func(*AgreeBody) {}, ""},
		"the first differs":           {differs, func(*AgreeBody) {}, RefusedDiffersFromOffer},
		"the named one differs":       {func(*AgreeBody) {}, differs, RefusedDiffersFromOffer},
		"differs, then names another": {differs, names, RefusedNamesAnother},
	} {
		first, _ := held(logOf(name+" first"), 0, c.first)
		second, id := held(logOf(name+" second"), 1, c.second)
		rest, why := namingHolder([]evidencebook.HeldRecord{first, second}, h.seller.key(), h.buyer.key(), []string{id}, offers)
		assert.Equal(t, c.want, why, name)
		assert.Equal(t, c.want == "", len(rest) == 2, name)
	}
	require.NoError(t, offers.err)
}

// The agreement the holder's records name must match the offer too, though the
// first received does; one that names another is said before one that differs.
func testTheNamedAgreementMustMatchTheOffer(t *testing.T) {
	another := newParty(t, "another").key()
	for _, c := range []struct {
		first, second func(*AgreeBody)
		want          string
	}{
		{func(*AgreeBody) {}, offerDifferences[4].edit, RefusedDiffersFromOffer},
		{offerDifferences[4].edit, func(a *AgreeBody) { a.CounterpartyKey = Some(another) }, RefusedNamesAnother},
	} {
		h := newHandshake(t, c.first)
		h.buyer.receive(h.agreementPair, &h.proof)
		_, err := h.buyer.recStampTick() // the second is received later, on a clock a replay advances too
		require.NoError(t, err)
		second := h.agreement
		body := *h.agreement.Body.(*AgreeBody)
		c.second(&body)
		second.Body = &body
		id, pair := h.seller.seal("deal/"+hex.EncodeToString(seed("seller second log")[:16]), second)
		proof := h.seller.stamp(id)
		h.buyer.receive(pair, &proof)

		od, err := Digest(h.offer)
		require.NoError(t, err)
		mine := fxAgreement(&Ref{Type: RecordRef, DigestAlg: DigestAlg, Digest: od}, ref('e'), ref('f'), SideOfferer, RoleBuyer, h.seller.key())
		mine.CheckpointKey, mine.ShelfLogID = h.buyer.checkpointKey(), testCadenceLog
		b := journalBlock(TypeAgree, "2026-11-01T10:00:00Z", true)
		b.Seq, b.Seen = 1, Some(id)
		own := Record{Block: b, Body: mine}
		h.buyer.seal(buyerDealLog, own)
		for _, theirs := range []string{h.agreementID, id} {
			ok, err := h.buyer.recCanAct(CanActInput{DealID: fxDealID, CounterpartAgreement: theirs})
			require.NoError(t, err)
			assert.False(t, ok, c.want)
		}
		g, err := h.buyer.recGateAct(ActGateInput{Own: []Record{own}, Act: gateAct(2, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('1')}), CounterpartAgreement: id})
		require.NoError(t, err)
		assert.Equal(t, c.want, g.Reason)
	}
}

// With the offer withheld there is nothing to match the other side's agreement
// with: it opens no gate.
func testWithheldOfferOpensNoGate(t *testing.T) {
	h := newHandshake(t, offerDifferences[0].edit)
	journal, err := h.buyer.shelf.Journal(t.Context())
	require.NoError(t, err)
	offers, err := journal.Query(t.Context(), evidencebook.Filter{})
	require.NoError(t, err)
	require.NotEmpty(t, offers)
	offerSeq := offers[len(offers)-1].Header.Seq
	h.buyer.receive(h.agreementPair, &h.proof)
	gateBook(t, h, true)
	h.buyer.recRetention(offerSeq, evidencebook.Withheld)
	ok, err := h.buyer.recCanAct(CanActInput{DealID: fxDealID, CounterpartAgreement: h.agreementID})
	require.NoError(t, err)
	assert.False(t, ok)
}

// A half asked for by log carries no agreement that differs from the offer,
// also where that log is not one that decides.
func TestNoHalfOfADifferingAgreementsLog(t *testing.T) {
	h := newHandshake(t, nil)
	h.buyer.receive(h.agreementPair, &h.proof)
	_, _, mine := gateBook(t, h, true)
	h.buyer.tick()
	second := h.agreement
	body := *h.agreement.Body.(*AgreeBody)
	offerDifferences[0].edit(&body)
	second.Body = &body
	log := "deal/" + hex.EncodeToString(seed("seller second log")[:16])
	id, pair := h.seller.seal(log, second)
	proof := h.seller.stamp(id)
	h.buyer.receive(pair, &proof)

	half, err := HeldCounterpartyHalfLog(t.Context(), h.buyer.shelf, mine, h.sellerLog)
	require.NoError(t, err)
	assert.NotNil(t, half, "the one that counts")
	half, err = HeldCounterpartyHalfLog(t.Context(), h.buyer.shelf, mine, log)
	require.NoError(t, err)
	assert.Nil(t, half)
}

// Receipt times are compared to the microsecond: of two that read as equal,
// one that does not match the offer refuses, whatever its log id.
func TestReceiptsThatReadAsEqualBothMatchTheOffer(t *testing.T) {
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	for _, apart := range []time.Duration{0, time.Nanosecond} {
		h := newHandshake(t, nil) // each case seals into books of its own
		h.buyer.receive(h.agreementPair, &h.proof)
		offers := shelfOffers(t.Context(), h.buyer.shelf, nil)
		var held []evidencebook.HeldRecord
		for _, c := range []struct {
			log   string
			after time.Duration
			edit  func(*AgreeBody)
		}{
			{"deal/" + strings.Repeat("a", 32), 0, func(*AgreeBody) {}},
			{"deal/" + strings.Repeat("b", 32), apart, offerDifferences[0].edit},
		} {
			r := h.agreement
			ab, ok := asAgree(r.Body)
			require.True(t, ok)
			c.edit(&ab)
			r.Body = &ab
			id, pair := h.seller.seal(c.log, r)
			var x evidencebook.HeldRecord
			x.SenderKey, x.LogID, x.Position, x.Digest, x.Record, x.ReceivedAt = h.seller.key(), c.log, 1, id, pair, at.Add(c.after)
			held = append(held, x)
		}
		_, why := namingHolder(held, h.seller.key(), h.buyer.key(), nil, offers)
		assert.Equal(t, RefusedDiffersFromOffer, why, apart)
		require.NoError(t, offers.err)
	}
}
