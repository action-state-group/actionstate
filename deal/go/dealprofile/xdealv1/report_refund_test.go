package xdealv1

import (
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// refundDeal is a bundle deal where each side has recorded a refund of the
// payment (the seller paying it back, the buyer receiving it) and the seller
// two remedy payments (actionstate#3473).
type refundDeal struct {
	bundleDeal
	paid, received, got, remedy, second []byte
}

func digestOfPair(t *testing.T, pair []byte) string {
	t.Helper()
	read, err := VerifyBook(pair)
	require.NoError(t, err)
	return read.Digest
}

func idOfPair(t *testing.T, pair []byte) string {
	t.Helper()
	read, err := VerifyBook(pair)
	require.NoError(t, err)
	return read.RecordID
}

func newRefundDeal(t *testing.T) refundDeal {
	t.Helper()
	d := refundDeal{bundleDeal: newBundleDeal(t)}
	back := func(to []byte, leg string) *SettleBody {
		return &SettleBody{Leg: leg, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, to)))}
	}
	d.paid = d.leg(t, false, back(d.payee, LegPayer), d.payerMember("settled", "6000"))
	remedy := func(c byte) *SettleBody {
		return &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref(c), RemedyFor: &RemedyFor{Row: "paid_as_agreed"}}
	}
	d.remedy = d.leg(t, false, remedy('3'), d.payerMember("settled", "100"))
	d.second = d.leg(t, false, remedy('4'), d.payerMember("settled", "200"))
	for _, pair := range [][]byte{d.paid, d.remedy, d.second} {
		d.buyer.receive(pair, nil)
	}
	d.got = d.leg(t, true, back(d.payer, LegPayee), d.payeeMember("settled", "6000"))
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	return d
}

// reliedIDs is the record ids the paid row relies on.
func reliedIDs(r Report) []string {
	var ids []string
	for _, row := range r.Rows {
		if row.ID == "paid_as_agreed" {
			for _, s := range row.ReliedOn {
				ids = append(ids, s.Record)
			}
		}
	}
	return ids
}

// Every copy's payment row relies on the refunds and remedy payments of both
// sides, the check unchanged, and verifies.
func TestACopyCarriesBothSidesRefundsAndRemedies(t *testing.T) {
	d := newRefundDeal(t)
	for _, audience := range []string{dealprofile.AudienceKeep, dealprofile.AudienceCounterparty, dealprofile.AudienceAudit, dealprofile.AudienceAdjudicator} {
		c := keepCopy(d.at)
		c.Audience = audience
		if audience == dealprofile.AudienceAdjudicator {
			c.Referee = "Lamp Court"
		}
		r, pair, x := d.bundle(t, c)
		if audience == dealprofile.AudienceAudit {
			x.Book.Offer = nil
		}
		_, err := VerifyReportBundle(pair, extJSON(t, x))
		require.NoError(t, err, audience)
		for name, leg := range map[string][]byte{"the seller's refund": d.paid, "the buyer's receipt of it": d.got,
			"a remedy": d.remedy, "a second remedy": d.second} {
			assert.Contains(t, x.Book.ReliedOn, idOfPair(t, leg), "%s: %s", audience, name)
		}
		if audience != dealprofile.AudienceAdjudicator {
			assert.Subset(t, reliedIDs(r), []string{idOfPair(t, d.paid), idOfPair(t, d.got), idOfPair(t, d.remedy), idOfPair(t, d.second)}, audience)
			for _, row := range r.Rows {
				if row.ID == "paid_as_agreed" {
					assert.Equal(t, CheckPassed, row.Check, "no refund changes the check")
				}
			}
		}
	}
}

// A refund that reverses no payment of this deal is listed nowhere.
func TestARefundThatReversesNothingPaidIsNotCarried(t *testing.T) {
	d := newBundleDeal(t)
	stray := d.leg(t, false, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(hex.EncodeToString(make([]byte, 32))))},
		d.payerMember("settled", "6000"))
	d.buyer.receive(stray, nil)
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	r, pair, x := d.bundle(t, keepCopy(d.at))
	assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, stray))
	assert.NotContains(t, reliedIDs(r), idOfPair(t, stray))
	_, err = VerifyReportBundle(pair, extJSON(t, x))
	require.NoError(t, err)
}

// A refund of the other side's leg, or one signed by no party, is refused.
func TestARefundOfTheOtherSidesLegIsRefused(t *testing.T) {
	d := newBundleDeal(t)
	theirs := d.leg(t, false, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, d.payer)))},
		d.payerMember("settled", "6000"))
	d.buyer.receive(theirs, nil)
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	r, pair, x := d.bundle(t, keepCopy(d.at))
	assert.NotContains(t, reliedIDs(r), idOfPair(t, theirs), "the producer lists it nowhere")
	_, err = VerifyReportBundle(pair, extJSON(t, x))
	require.NoError(t, err)

	// A report listing it all the same, sealed again.
	bad := r
	bad.Rows = slices.Clone(r.Rows)
	for i := range bad.Rows {
		if bad.Rows[i].ID == "paid_as_agreed" {
			srcs := slices.Clone(bad.Rows[i].ReliedOn)
			bad.Rows[i].ReliedOn = append(srcs, ReportSource{Record: idOfPair(t, theirs), Side: RoleSeller})
		}
	}
	payload, err := ReportPayload(bad)
	require.NoError(t, err)
	p := sealReport(t, "buyer", payload, "")
	sealed, err := VerifyReport(p, x.Book.Agreement)
	require.NoError(t, err)
	bx := x
	bx.SealedReport = sealed.CapsuleID
	bx.Book.ReliedOn = maps.Clone(x.Book.ReliedOn)
	bx.Book.ReliedOn[idOfPair(t, theirs)] = theirs
	_, err = VerifyReportBundle(p, extJSON(t, bx))
	require.ErrorContains(t, err, "as a payment leg of the same side")

	stranger := newParty(t, "stranger")
	_, forged := stranger.seal(d.sellerLog, d.sellerAg)
	bx.Book.ReliedOn[idOfPair(t, forged)] = forged
	_, err = VerifyReportBundle(p, extJSON(t, bx))
	require.ErrorContains(t, err, "signed by no party")
}

// refundBundleCases are the shared vectors of the refunds and remedies.
func refundBundleCases(t *testing.T) []bundleCase {
	t.Helper()
	d := newRefundDeal(t)
	r, pair, x := d.bundle(t, keepCopy(d.at))
	read, err := VerifyReportBundle(pair, extJSON(t, x))
	require.NoError(t, err)
	ok := bundleCase{Name: "refunds-and-remedies-of-both-sides", Report: hex.EncodeToString(pair), Extension: extJSON(t, x)}
	ok.Want.KeyID = read.KeyID
	cases := []bundleCase{ok}

	// The report listing, and the copy carrying, a refund without the
	// payment it reverses.
	without := r
	without.Rows = slices.Clone(r.Rows)
	gone := idOfPair(t, d.payee)
	for i := range without.Rows {
		without.Rows[i].ReliedOn = slices.DeleteFunc(slices.Clone(without.Rows[i].ReliedOn), func(s ReportSource) bool { return s.Record == gone })
	}
	payload, err := ReportPayload(without)
	require.NoError(t, err)
	p := sealReport(t, "buyer", payload, "")
	sealed, err := VerifyReport(p, x.Book.Agreement)
	require.NoError(t, err)
	bx := x
	bx.SealedReport = sealed.CapsuleID
	bx.Book.ReliedOn = map[string]json.RawMessage{}
	for id, v := range x.Book.ReliedOn {
		if id != gone {
			bx.Book.ReliedOn[id] = v
		}
	}
	const want = "which this copy does not carry as a payment leg of the same side"
	_, err = VerifyReportBundle(p, extJSON(t, bx))
	require.ErrorContains(t, err, want)
	var se *StageError
	require.ErrorAs(t, err, &se)
	bad := bundleCase{Name: "a-refund-without-the-payment-it-reverses", Report: hex.EncodeToString(p), Extension: extJSON(t, bx)}
	bad.Want.Stage, bad.Want.Error = se.Stage, want
	return append(append(append(cases, bad), earlierRefundCopies(t)...), laterMarkedRefundCase(t), otherTermsRefundCase(t), secondRemedyRefundCase(t))
}

// An earlier release relies on a refund that is a row's first remedy, that
// states the row, or that carries a named mark, without the payment it
// reverses (here one the check excluded): such a copy still passes.
func TestACopyOfAnEarlierReleaseWithARefundStillPasses(t *testing.T) {
	earlierRefundCopies(t)
}

// earlierRefundCopies are those copies, as shared vectors.
func earlierRefundCopies(t *testing.T) []bundleCase {
	t.Helper()
	var cases []bundleCase
	for _, c := range []struct {
		name string
		edit func(*SettleBody)
		mark string
	}{
		{"a-first-remedy-refund", func(b *SettleBody) { b.RemedyFor = &RemedyFor{Row: "as_described"} }, ""},
		{"a-refund-that-states-a-row", func(b *SettleBody) { b.Statements = statements(item("as_described", ValueNotMet)) }, ""},
		{"a-refund-with-a-named-mark", func(*SettleBody) {}, "paid"},
	} {
		d := newBundleDeal(t)
		body := &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, d.excluded)))}
		c.edit(body)
		var pair []byte
		if c.mark == "" {
			pair = d.leg(t, false, body, d.payerMember("settled", "6000"))
		} else {
			// The named record is the buyer's: the buyer's refund received.
			body.Leg = LegPayee
			pair = d.markedLeg(t, c.mark, body, d.payeeMember("settled", "6000"))
		}
		if c.mark == "" {
			d.buyer.receive(pair, nil)
		}
		_, err := d.buyer.recStampTick()
		require.NoError(t, err)
		_, report, x := d.bundle(t, keepCopy(d.at))
		require.Contains(t, x.Book.ReliedOn, idOfPair(t, pair), c.name)
		require.NotContains(t, x.Book.ReliedOn, idOfPair(t, d.excluded), c.name)
		read, err := VerifyReportBundle(report, extJSON(t, x))
		require.NoError(t, err, c.name)
		bc := bundleCase{Name: c.name + "-without-the-leg-it-reverses", Report: hex.EncodeToString(report), Extension: extJSON(t, x)}
		bc.Want.KeyID = read.KeyID
		cases = append(cases, bc)
	}
	return cases
}

// A later refund carrying a named record's mark is no named record: without
// the payment it reverses it is refused.
func TestALaterRefundWithANamedMarkIsRefused(t *testing.T) {
	laterMarkedRefundCase(t)
}

// laterMarkedRefundCase is that copy, as a shared vector.
func laterMarkedRefundCase(t *testing.T) bundleCase {
	t.Helper()
	d := newBundleDeal(t)
	back := func() *SettleBody {
		return &SettleBody{Leg: LegPayee, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, d.excluded)))}
	}
	named := d.markedLeg(t, "paid", back(), d.payeeMember("settled", "6000"))
	later := d.markedLeg(t, "paid", back(), d.payeeMember("settled", "100"))
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	r, _, x := d.bundle(t, keepCopy(d.at))
	require.Contains(t, x.Book.ReliedOn, idOfPair(t, named))
	require.NotContains(t, x.Book.ReliedOn, idOfPair(t, later))
	bad := r
	bad.Rows = slices.Clone(r.Rows)
	for i := range bad.Rows {
		bad.Rows[i].ReliedOn = append(slices.Clone(bad.Rows[i].ReliedOn), ReportSource{Record: idOfPair(t, later), Side: RoleBuyer})
	}
	payload, err := ReportPayload(bad)
	require.NoError(t, err)
	report := sealReport(t, "buyer", payload, "")
	sealed, err := VerifyReport(report, x.Book.Agreement)
	require.NoError(t, err)
	bx := x
	bx.SealedReport = sealed.CapsuleID
	bx.Book.ReliedOn = maps.Clone(x.Book.ReliedOn)
	bx.Book.ReliedOn[idOfPair(t, later)] = later
	const want = "as a payment leg of the same side"
	_, err = VerifyReportBundle(report, extJSON(t, bx))
	require.ErrorContains(t, err, want)
	var se *StageError
	require.ErrorAs(t, err, &se)
	c := bundleCase{Name: "a-later-refund-with-a-named-mark-is-no-named-record", Report: hex.EncodeToString(report), Extension: extJSON(t, bx)}
	c.Want.Stage, c.Want.Error = se.Stage, want
	return c
}

// A refund under the terms that reverses a payment under other terms is
// refused, though the signer's payment under the terms is carried.
func TestARefundOfAPaymentUnderOtherTermsIsRefused(t *testing.T) {
	otherTermsRefundCase(t)
}

// otherTermsRefundCase is that copy, as a shared vector.
func otherTermsRefundCase(t *testing.T) bundleCase {
	t.Helper()
	d := newBundleDeal(t)
	other := d.payerMember("settled", "100")
	other["terms_ref"] = hex.EncodeToString(make([]byte, 32))
	paid := d.leg(t, true, payerBody(), other)
	refund := d.leg(t, true, &SettleBody{Leg: LegPayee, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, paid)))},
		d.payeeMember("settled", "100"))
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	r, _, x := d.bundle(t, keepCopy(d.at))
	bad := r
	bad.Rows = slices.Clone(r.Rows)
	for i := range bad.Rows {
		if bad.Rows[i].ID == "paid_as_agreed" {
			bad.Rows[i].ReliedOn = append(slices.Clone(bad.Rows[i].ReliedOn),
				ReportSource{Record: idOfPair(t, paid), Side: RoleBuyer}, ReportSource{Record: idOfPair(t, refund), Side: RoleBuyer})
		}
	}
	payload, err := ReportPayload(bad)
	require.NoError(t, err)
	report := sealReport(t, "buyer", payload, "")
	sealed, err := VerifyReport(report, x.Book.Agreement)
	require.NoError(t, err)
	bx := x
	bx.SealedReport = sealed.CapsuleID
	bx.Book.ReliedOn = maps.Clone(x.Book.ReliedOn)
	bx.Book.ReliedOn[idOfPair(t, paid)] = paid
	bx.Book.ReliedOn[idOfPair(t, refund)] = refund
	const want = "as a payment leg of the same side"
	_, err = VerifyReportBundle(report, extJSON(t, bx))
	require.ErrorContains(t, err, want)
	var se *StageError
	require.ErrorAs(t, err, &se)
	c := bundleCase{Name: "a-refund-of-a-payment-under-other-terms", Report: hex.EncodeToString(report), Extension: extJSON(t, bx)}
	c.Want.Stage, c.Want.Error = se.Stage, want
	return c
}

// A row lists only its first remedy: a second remedy refund is held to the
// payment it reverses.
func TestASecondRemedyRefundWithoutItsPaymentIsRefused(t *testing.T) {
	secondRemedyRefundCase(t)
}

// secondRemedyRefundCase is that copy, as a shared vector.
func secondRemedyRefundCase(t *testing.T) bundleCase {
	t.Helper()
	d := newBundleDeal(t)
	back := func(value string) []byte {
		return d.leg(t, false, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, d.excluded))),
			RemedyFor: &RemedyFor{Row: "as_described"}}, d.payerMember("settled", value))
	}
	first, second := back("6000"), back("100")
	d.buyer.receive(first, nil)
	d.buyer.receive(second, nil)
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	r, _, x := d.bundle(t, keepCopy(d.at))
	require.Contains(t, x.Book.ReliedOn, idOfPair(t, first))
	require.NotContains(t, x.Book.ReliedOn, idOfPair(t, second))
	bad := r
	bad.Rows = slices.Clone(r.Rows)
	for i := range bad.Rows {
		if bad.Rows[i].ID == "as_described" {
			bad.Rows[i].ReliedOn = append(slices.Clone(bad.Rows[i].ReliedOn), ReportSource{Record: idOfPair(t, second), Side: RoleSeller})
		}
	}
	payload, err := ReportPayload(bad)
	require.NoError(t, err)
	report := sealReport(t, "buyer", payload, "")
	sealed, err := VerifyReport(report, x.Book.Agreement)
	require.NoError(t, err)
	bx := x
	bx.SealedReport = sealed.CapsuleID
	bx.Book.ReliedOn = maps.Clone(x.Book.ReliedOn)
	bx.Book.ReliedOn[idOfPair(t, second)] = second
	const want = "as a payment leg of the same side"
	_, err = VerifyReportBundle(report, extJSON(t, bx))
	require.ErrorContains(t, err, want)
	var se *StageError
	require.ErrorAs(t, err, &se)
	c := bundleCase{Name: "a-second-remedy-refund-without-the-leg-it-reverses", Report: hex.EncodeToString(report), Extension: extJSON(t, bx)}
	c.Want.Stage, c.Want.Error = se.Stage, want
	return c
}

const otherTermsVector = "../../../../testdata/deal-v1/report/other-terms.json"

// acrossTerms is a chain the other side built by hand: a refund under the
// terms reversing a record under other terms that a leg under them supersedes.
func acrossTerms(t *testing.T, d *paymentDeal) (old, replaced, refund []byte) {
	t.Helper()
	other := d.payerMember("settled", "100")
	other["terms_ref"] = hex.EncodeToString(make([]byte, 32))
	old = d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: statements()}, other)
	replaced = d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: statements(), Supersedes: ptr(RefTo(digestOfPair(t, old)))},
		d.payeeMember("settled", "6000"))
	refund = d.leg(t, false, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, old)))},
		d.payerMember("settled", "100"))
	for _, pair := range [][]byte{old, replaced, refund} {
		d.buyer.receive(pair, nil)
	}
	return old, replaced, refund
}

// The refund of such a chain is listed as not checked and goes on no copy,
// which verifies (actionstate#3473).
func TestAHandBuiltChainAcrossTermsLeavesTheCopyReadable(t *testing.T) {
	d := newBundleDeal(t)
	old, replaced, refund := acrossTerms(t, d.paymentDeal)
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)

	legs := [][]byte{d.payer, d.payee, old, replaced, refund}
	hexes := make([]string, len(legs))
	for i, l := range legs {
		hexes[i] = hex.EncodeToString(l)
	}
	writeOrCompare(t, otherTermsVector, map[string]any{
		"description": "The pairs of a deal with a hand-built chain across terms legs (actionstate#3473), and the settles that do not answer the offer's terms leg (StatusBooks.OtherTerms). Written by dealprofile/xdealv1's TestAHandBuiltChainAcrossTermsLeavesTheCopyReadable (EB_WRITE_DEAL_V1_VECTORS=1).",
		"offer":       hex.EncodeToString(d.offerPair), "agreement": hex.EncodeToString(d.buyerAgPair),
		"legs": hexes, "other_terms": []string{digestOfPair(t, old)},
	})
	res := d.check(t, legs...)
	assert.Contains(t, res.NotChecked, digestOfPair(t, refund))
	assert.Contains(t, res.CheckedOver, digestOfPair(t, replaced))

	_, pair, x := d.bundle(t, keepCopy(d.at))
	assert.Contains(t, x.Book.ReliedOn, idOfPair(t, replaced))
	assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, refund))
	assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, old))
	_, err = VerifyReportBundle(pair, extJSON(t, x))
	require.NoError(t, err)
}

// The same chain read from a shelf, for the transcript the Python and Rust
// providers replay: a provider that does not fill StatusBooks.OtherTerms
// lists the refund in its report and differs.
func testStatusProviderReportAcrossTerms(t *testing.T) {
	d := newPaymentDeal(t, func(o *ProposeBody) { o.Witnesses = []Witness{} }, true)
	d.leg(t, true, payerBody(), d.payerMember("settled", "6000"))
	d.buyer.recUseStatus(map[string][]byte{d.offerDigest: d.offerPair})
	proof := d.seller.stamp(d.sellerAgID)
	d.buyer.receive(d.sellerAgPair, &proof)
	old, replaced, refund := acrossTerms(t, d)
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	r, err := d.buyer.recReport(d.buyerLog, keepCopy(d.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)))
	require.NoError(t, err)
	listed := map[string]bool{}
	for _, row := range r.Rows {
		for _, src := range row.ReliedOn {
			listed[src.Record] = true
		}
	}
	assert.True(t, listed[idOfPair(t, replaced)])
	assert.False(t, listed[idOfPair(t, refund)])
	assert.False(t, listed[idOfPair(t, old)])
}

// A row that is not recomputed has no payment check, and every copy still
// relies on a refund the holder has received and the payment it reverses
// (actionstate#3852).
func TestACopyCarriesARefundOfARowThatIsNotRecomputed(t *testing.T) {
	d := newPaymentDeal(t, func(o *ProposeBody) {
		o.Witnesses = []Witness{}
		o.TermsRows.Rows[0].Recomputed = false
	}, false)
	payer := d.leg(t, true, payerBody(), d.payerMember("settled", "6000"))
	payee := d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: statements()}, d.payeeMember("settled", "6000"))
	d.buyer.recUseStatus(map[string][]byte{d.offerDigest: d.offerPair})
	proof := d.seller.stamp(d.sellerAgID)
	d.buyer.receive(d.sellerAgPair, &proof)
	d.buyer.receive(payee, nil)
	back := &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, payee)))}
	sent := d.leg(t, false, back, d.payerMember("sent", "6000"))
	settledBody := *back
	settledBody.Supersedes = ptr(RefTo(digestOfPair(t, sent)))
	settled := d.leg(t, false, &settledBody, d.payerMember("settled", "6000"))
	other := d.payerMember("settled", "100")
	other["terms_ref"] = hex.EncodeToString(make([]byte, 32))
	elsewhere := d.leg(t, false, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('3'), Reverses: ptr(RefTo(digestOfPair(t, payee)))}, other)
	noStatus := d.payeeMember("settled", "6000")
	delete(noStatus, "status")
	unshown := d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: statements()}, noStatus)
	ofUnshown := d.leg(t, false, &SettleBody{Leg: LegPayer, Statements: statements(), Check: ref('4'), Reverses: ptr(RefTo(digestOfPair(t, unshown)))},
		d.payerMember("settled", "6000"))
	for _, pair := range [][]byte{sent, settled, elsewhere, unshown, ofUnshown} {
		d.buyer.receive(pair, nil)
	}
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	// The settles the other providers must leave out too: under other terms,
	// or with no status. Rust and Python read this vector.
	var hexes []string
	for _, l := range [][]byte{payer, payee, sent, settled, elsewhere, unshown, ofUnshown} {
		hexes = append(hexes, hex.EncodeToString(l))
	}
	left := []string{digestOfPair(t, elsewhere), digestOfPair(t, unshown)}
	slices.Sort(left)
	writeOrCompare(t, "../../../../testdata/deal-v1/report/unrecomputed-legs.json", map[string]any{
		"description": "A deal whose offer has no payment row (actionstate#3852): its offer pair, its settles, and those a report reads as not under the offer's terms (StatusBooks.OtherTerms). Written by dealprofile/xdealv1's TestACopyCarriesARefundOfARowThatIsNotRecomputed (EB_WRITE_DEAL_V1_VECTORS=1).",
		"offer":       hex.EncodeToString(d.offerPair), "legs": hexes, "other_terms": left,
	})

	bd := bundleDeal{paymentDeal: d, payer: payer, payee: payee, at: d.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)}

	// Without the offer's pair no leg's terms can be read, so no refund is
	// listed and the copy still verifies.
	held := d.buyer.status.OfferPair
	d.buyer.status.OfferPair = nil
	_, pair, x := bd.bundle(t, keepCopy(bd.at))
	assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, settled))
	x.Book.Offer = nil
	_, err = VerifyReportBundle(pair, extJSON(t, x))
	require.NoError(t, err)
	d.buyer.status.OfferPair = held

	for _, audience := range []string{dealprofile.AudienceKeep, dealprofile.AudienceCounterparty, dealprofile.AudienceAudit, dealprofile.AudienceAdjudicator} {
		c := keepCopy(bd.at)
		c.Audience = audience
		if audience == dealprofile.AudienceAdjudicator {
			c.Referee = "Lamp Court"
		}
		r, pair, x := bd.bundle(t, c)
		if audience == dealprofile.AudienceAudit {
			x.Book.Offer = nil
		}
		_, err := VerifyReportBundle(pair, extJSON(t, x))
		require.NoError(t, err, audience)
		assert.Contains(t, x.Book.ReliedOn, idOfPair(t, payee), audience)
		assert.Contains(t, x.Book.ReliedOn, idOfPair(t, settled), audience)
		assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, sent), "%s: replaced", audience)
		assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, elsewhere), "%s: other terms", audience)
		assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, unshown), "%s: no status", audience)
		assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, ofUnshown), "%s: refunds a leg with no status", audience)
		if audience != dealprofile.AudienceAdjudicator {
			assert.Equal(t, []string{idOfPair(t, payer), idOfPair(t, payee), idOfPair(t, settled)}, reliedIDs(r), audience)
			for _, row := range r.Rows {
				if row.ID == "paid_as_agreed" {
					assert.Equal(t, CheckNotRecomputed, row.Check)
				}
			}
		}
	}
}

// With two amount rows one side owes and no payment check reading a leg for
// them, because neither is recomputed or both are, its refund stands under
// every such row and under none the other side owes; a copy without the offer
// verifies with the legs as listed (actionstate#3852).
func TestARefundStandsUnderEveryAmountRowItsSideOwes(t *testing.T) {
	for name, recomputed := range map[string]bool{"no row recomputed": false, "two payment rows": true} {
		t.Run(name, func(t *testing.T) {
			d := newPaymentDeal(t, func(o *ProposeBody) {
				o.Witnesses = []Witness{}
				o.TermsRows.Rows[0].Recomputed = recomputed
				shipping, theirs := o.TermsRows.Rows[0], o.TermsRows.Rows[0]
				shipping.ID, theirs.ID = "shipping", "seller_deposit"
				theirs.OwedBy, theirs.Recomputed = RoleSeller, false
				o.TermsRows.Rows = append(o.TermsRows.Rows, shipping, theirs)
			}, false)
			payee := d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: []StatementItem{}}, d.payeeMember("settled", "6000"))
			refund := d.leg(t, false, &SettleBody{Leg: LegPayer, Statements: []StatementItem{}, Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, payee)))},
				d.payerMember("settled", "6000"))
			d.buyer.recUseStatus(map[string][]byte{d.offerDigest: d.offerPair})
			proof := d.seller.stamp(d.sellerAgID)
			d.buyer.receive(d.sellerAgPair, &proof)
			d.buyer.receive(payee, nil)
			d.buyer.receive(refund, nil)
			_, err := d.buyer.recStampTick()
			require.NoError(t, err)
			bd := bundleDeal{paymentDeal: d, at: d.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)}
			for _, audience := range []string{dealprofile.AudienceKeep, dealprofile.AudienceCounterparty, dealprofile.AudienceAudit, dealprofile.AudienceAdjudicator} {
				c := keepCopy(bd.at)
				c.Audience = audience
				if audience == dealprofile.AudienceAdjudicator {
					c.Referee = "Lamp Court"
				}
				r, pair, x := bd.bundle(t, c)
				assert.Contains(t, x.Book.ReliedOn, idOfPair(t, refund), audience)
				for _, offered := range []bool{true, false} {
					book := x.Book
					if !offered {
						book.Offer = nil
					}
					_, err := VerifyReportBundle(pair, extJSON(t, ReportBundle{SealedReport: x.SealedReport, Book: book}))
					require.NoError(t, err, "%s, offer carried: %v", audience, offered)
				}
				if audience == dealprofile.AudienceAdjudicator {
					continue
				}
				// Two rows list the one refund. A reader that adds up refunds
				// goes by record: the rows name one, and the book holds it once.
				listed, refunds := 0, map[string]bool{}
				for _, row := range r.Rows {
					var ids []string
					for _, src := range row.ReliedOn {
						ids = append(ids, src.Record)
						if src.Record == idOfPair(t, refund) {
							listed, refunds[src.Record] = listed+1, true
						}
					}
					switch row.ID {
					case "paid_as_agreed", "shipping":
						assert.Subset(t, ids, []string{idOfPair(t, payee), idOfPair(t, refund)}, "%s %s", audience, row.ID)
					case "seller_deposit":
						assert.NotContains(t, ids, idOfPair(t, refund), audience)
					}
				}
				assert.Equal(t, 2, listed, audience)
				assert.Len(t, refunds, 1, audience)
			}
		})
	}
}

// A row lists the refunds and remedy payments the holder counts: a record kept
// and not counted, and each after it, is named in not_counted and no row or
// copy carries it.
func TestARowListsOnlyTheRefundsCounted(t *testing.T) {
	t.Run("another prev", testRefundsOfCountedRecords)
	t.Run("another agreement", func(t *testing.T) {
		refundsOfCountedRecords(t, func(d *paymentDeal, b *Block) {
			other := RefTo(d.offerDigest)
			b.AgreementRef = &other
		}, NotCountedAgreement)
	})
}

func testRefundsOfCountedRecords(t *testing.T) {
	refundsOfCountedRecords(t, func(d *paymentDeal, b *Block) {
		other := RefTo(d.offerDigest)
		b.Prev = &other
	}, NotCountedPrev)
}

func refundsOfCountedRecords(t *testing.T, edit func(*paymentDeal, *Block), why string) {
	t.Helper()
	d := newPaymentDeal(t, func(o *ProposeBody) {
		o.Witnesses = []Witness{}
		o.TermsRows.Rows[0].Recomputed = false
	}, false)
	payee := d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: []StatementItem{}}, d.payeeMember("settled", "6000"))
	back := func() *SettleBody {
		return &SettleBody{Leg: LegPayer, Statements: []StatementItem{}, Check: ref('2'), Reverses: ptr(RefTo(digestOfPair(t, payee)))}
	}
	counted := d.leg(t, false, back(), d.payerMember("settled", "2000"))

	// The next refund's block does not fit the book, and one more follows it.
	seal := func(change func(*paymentDeal, *Block), body *SettleBody, member map[string]any) []byte {
		d.sellerSeq++
		b := journalBlock(TypeSettle, "2026-11-01T10:20:00Z", true)
		pr, ar := RefTo(mustDigest(t, d.sellerLast)), RefTo(mustDigest(t, d.sellerAg))
		b.Seq, b.Prev, b.AgreementRef, b.Seen = d.sellerSeq, &pr, &ar, Some(d.buyerAgID)
		if change != nil {
			change(d, &b)
		}
		r := Record{Block: b, Body: body}
		require.NoError(t, Check(r))
		raw, err := json.Marshal(member)
		require.NoError(t, err)
		_, pair := d.seller.sealWith(d.sellerLog, r, map[string]json.RawMessage{SettlementMember: raw})
		d.sellerLast = r
		return pair
	}
	unfit := seal(edit, back(), d.payerMember("settled", "1000"))
	// A remedy payment that follows it, naming a row, is not counted either.
	after := seal(nil, &SettleBody{Leg: LegPayer, Statements: []StatementItem{}, Check: ref('2'),
		RemedyFor: &RemedyFor{Row: "paid_as_agreed"}}, d.payerMember("settled", "500"))

	d.buyer.recUseStatus(map[string][]byte{d.offerDigest: d.offerPair})
	proof := d.seller.stamp(d.sellerAgID)
	d.buyer.receive(d.sellerAgPair, &proof)
	for _, pair := range [][]byte{payee, counted, unfit, after} {
		assert.True(t, d.buyer.receive(pair, nil).Record.Stored)
	}
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	at := d.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)
	r, err := d.buyer.recReport(d.buyerLog, keepCopy(at))
	require.NoError(t, err)

	assert.ElementsMatch(t, []ReportNotCounted{
		{RecordID: idOfPair(t, unfit), Why: why},
		{RecordID: idOfPair(t, after), Why: NotCountedAfter},
	}, r.NotCounted)
	var listed []string
	for _, row := range r.Rows {
		for _, src := range row.ReliedOn {
			listed = append(listed, src.Record)
		}
	}
	assert.Contains(t, listed, idOfPair(t, counted))
	assert.NotContains(t, listed, idOfPair(t, unfit))
	assert.NotContains(t, listed, idOfPair(t, after))

	bd := bundleDeal{paymentDeal: d, at: at}
	_, pair, x := bd.bundle(t, keepCopy(at))
	assert.Contains(t, x.Book.ReliedOn, idOfPair(t, counted))
	assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, unfit))
	assert.NotContains(t, x.Book.ReliedOn, idOfPair(t, after))
	_, err = VerifyReportBundle(pair, extJSON(t, ReportBundle{SealedReport: x.SealedReport, Book: x.Book}))
	require.NoError(t, err)
}
