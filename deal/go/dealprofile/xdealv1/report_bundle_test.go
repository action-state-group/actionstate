// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bundleDeal is a buyer's shelf holding its payer leg and the seller's payee
// leg, which states nothing, so only the payment check puts it in the
// payment row's relied_on (Steven's ruling on #588), stamped, so a report
// can be made from it.
type bundleDeal struct {
	*paymentDeal
	payer           []byte
	payee, excluded []byte
	at              string
}

func newBundleDeal(t *testing.T) bundleDeal {
	t.Helper()
	return newBundleDealWith(t, nil)
}

// newBundleDealWith is newBundleDeal with edit applied to its offer too.
func newBundleDealWith(t *testing.T, edit func(*ProposeBody)) bundleDeal {
	t.Helper()
	return newBundleDealCiting(t, edit, nil)
}

// newBundleDealCiting is newBundleDealWith whose buyer's agreement cites the
// intent record intent gives (newPaymentDealCiting).
func newBundleDealCiting(t *testing.T, edit func(*ProposeBody), intent func(sellerKey string) Record) bundleDeal {
	t.Helper()
	return newBundleDealPaying(t, edit, intent, func(map[string]any) {})
}

// newBundleDealPaying is newBundleDealCiting with pays applied to the
// settlement member of both legs.
func newBundleDealPaying(t *testing.T, edit func(*ProposeBody), intent func(sellerKey string) Record, pays func(map[string]any)) bundleDeal {
	t.Helper()
	d := newPaymentDealCiting(t, func(o *ProposeBody) {
		o.Witnesses = []Witness{}
		if edit != nil {
			edit(o)
		}
	}, true, intent)
	paid, got := d.payerMember("settled", "6000"), d.payeeMember("settled", "6000")
	pays(paid)
	pays(got)
	payer := d.leg(t, true, payerBody(), paid)
	payee := d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: statements()}, got)
	// A payee leg whose member names the payer's role: the check excludes
	// it, so no row relies on it.
	excluded := d.leg(t, false, &SettleBody{Leg: LegPayee, Statements: statements()}, d.payerMember("settled", "6000"))
	d.buyer.recUseStatus(map[string][]byte{d.offerDigest: d.offerPair})
	proof := d.seller.stamp(d.sellerAgID)
	d.buyer.receive(d.sellerAgPair, &proof)
	d.buyer.receive(payee, nil)
	d.buyer.receive(excluded, nil)
	_, err := d.buyer.recStampTick()
	require.NoError(t, err)
	return bundleDeal{paymentDeal: d, payer: payer, payee: payee, excluded: excluded, at: d.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)}
}

// bundle is one copy's report pair, sealed by the buyer, and its extension.
func (d bundleDeal) bundle(t *testing.T, c ReportCopy) (Report, []byte, ReportBundle) {
	t.Helper()
	r, book, err := d.buyer.status.ReportWithBook(context.Background(), d.buyerLog, c)
	require.NoError(t, err)
	payload, err := ReportPayload(r)
	require.NoError(t, err)
	pair := sealReport(t, "buyer", payload, "")
	read, err := VerifyReport(pair, book.Agreement)
	require.NoError(t, err)
	return r, pair, ReportBundle{SealedReport: read.CapsuleID, Book: book}
}

func extJSON(t *testing.T, x any) []byte {
	t.Helper()
	raw, err := json.Marshal(x)
	require.NoError(t, err)
	return raw
}

// From a shelf, every copy's extension carries the agreement and the same
// relied_on records, the payee leg the check read among them, and each
// verifies with its report.
func TestReportWithBook(t *testing.T) {
	d := newBundleDeal(t)
	payee, err := VerifyBook(d.payee)
	require.NoError(t, err)

	keep, keepPair, keepX := d.bundle(t, keepCopy(d.at))
	cc := keepCopy(d.at)
	cc.Audience = dealprofile.AudienceCounterparty
	_, ccPair, ccX := d.bundle(t, cc)
	ac := keepCopy(d.at)
	ac.Audience, ac.Referee = dealprofile.AudienceAdjudicator, "Lamp Court"
	adj, adjPair, adjX := d.bundle(t, ac)

	require.Equal(t, RowsListed, keep.RowsState)
	row := rowByID(t, keep, "paid_as_agreed")
	assert.Equal(t, CheckPassed, row.Check)
	assert.Contains(t, row.ReliedOn, ReportSource{Record: payee.RecordID, Side: RoleSeller, Time: row.ReliedOn[len(row.ReliedOn)-1].Time,
		Witnessed: row.ReliedOn[len(row.ReliedOn)-1].Witnessed}, "the payee leg, through the check")
	assert.Equal(t, payee.RecordID, row.ReliedOn[len(row.ReliedOn)-1].Record)
	assert.Contains(t, keepX.Book.ReliedOn, payee.RecordID)
	excluded, err := VerifyBook(d.excluded)
	require.NoError(t, err)
	assert.NotContains(t, keepX.Book.ReliedOn, excluded.RecordID, "a leg the check excluded is relied on by no row")
	assert.JSONEq(t, string(d.buyerAgPair), string(keepX.Book.Agreement))

	assert.Equal(t, RowsWithheld, adj.RowsState)
	assert.Empty(t, adj.Rows)
	keys := func(x ReportBundle) []string { return slices.Sorted(maps.Keys(x.Book.ReliedOn)) }
	assert.Equal(t, keys(keepX), keys(ccX), "the counterparty's copy carries the keep copy's records")
	assert.Equal(t, keys(keepX), keys(adjX), "so does the adjudicator's, whose rows are withheld")
	assert.Equal(t, string(d.offerPair), string(keepX.Book.Offer), "the keep copy carries the offer's sent pair as held (u561)")
	assert.Equal(t, string(d.offerPair), string(ccX.Book.Offer), "so does the counterparty's copy (u499, u561)")
	assert.Nil(t, adjX.Book.Offer, "the producer leaves the offer off an adjudicator's copy (unruled)")

	for name, c := range map[string]struct {
		pair []byte
		x    ReportBundle
	}{"keep": {keepPair, keepX}, "counterparty": {ccPair, ccX}, "adjudicator": {adjPair, adjX}} {
		read, err := VerifyReportBundle(c.pair, extJSON(t, c.x))
		require.NoError(t, err, name)
		assert.Equal(t, d.buyer.key(), read.KeyID, name)
	}
}

const reportBundleVectors = "../../../../testdata/deal-v1/report-bundle/vectors.json"

// bundleCase is one VerifyReportBundle vector: a report pair (hex) and the
// x-deal-v1 extension carrying it, and what VerifyReportBundle gives (the
// key, or the stage and a fragment of its error).
type bundleCase struct {
	Name      string          `json:"name"`
	Report    string          `json:"report"`
	Extension json.RawMessage `json:"extension"`
	Want      struct {
		KeyID string `json:"key_id,omitempty"`
		Stage string `json:"stage,omitempty"`
		Error string `json:"error,omitempty"`
	} `json:"want"`
}

// The VerifyReportBundle vectors: each copy's bundle from a shelf, which
// verifies, and extensions that do not match their report or carry a record
// the deal's parties did not sign where the report says, which are refused.
func TestReportBundleVectors(t *testing.T) {
	d := newBundleDeal(t)
	keep, pair, x := d.bundle(t, keepCopy(d.at))
	payee, err := VerifyBook(d.payee)
	require.NoError(t, err)
	var cases []bundleCase
	for _, audience := range []string{dealprofile.AudienceKeep, dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		c := keepCopy(d.at)
		c.Audience = audience
		if audience == dealprofile.AudienceAdjudicator {
			c.Referee = "Lamp Court"
		}
		_, p, bx := d.bundle(t, c)
		bc := bundleCase{Name: audience + "-copy", Report: hex.EncodeToString(p), Extension: extJSON(t, bx)}
		read, err := VerifyReportBundle(p, bc.Extension)
		require.NoError(t, err, audience)
		bc.Want.KeyID = read.KeyID
		cases = append(cases, bc)
	}
	clone := func() ReportBundle {
		c := x
		c.Book.ReliedOn = maps.Clone(x.Book.ReliedOn)
		return c
	}
	refuse := func(name string, ext []byte, report []byte, want string) {
		t.Helper()
		if report == nil {
			report = pair
		}
		_, err := VerifyReportBundle(report, ext)
		require.ErrorContains(t, err, want, name)
		var se *StageError
		require.ErrorAs(t, err, &se, name)
		bc := bundleCase{Name: name, Report: hex.EncodeToString(report), Extension: ext}
		bc.Want.Stage, bc.Want.Error = se.Stage, want
		cases = append(cases, bc)
	}
	// resealed is x naming report as its sealed report, for a report
	// changed from keep and sealed again.
	resealed := func(r Report) ([]byte, []byte) {
		t.Helper()
		payload, err := ReportPayload(r)
		require.NoError(t, err)
		p := sealReport(t, "buyer", payload, "")
		// The Capsule's own id, read without VerifyReport, which refuses
		// some of the reports sealed here (an audit copy's).
		var sealed struct {
			Record struct {
				CapsuleID string `json:"capsule_id"`
			} `json:"record"`
		}
		require.NoError(t, json.Unmarshal(p, &sealed))
		require.NotEmpty(t, sealed.Record.CapsuleID)
		c := x
		c.SealedReport = sealed.Record.CapsuleID
		return p, extJSON(t, c)
	}

	c := clone()
	c.SealedReport = "ffff"
	refuse("wrong sealed_report", extJSON(t, c), nil, "is not the report Capsule's id")

	c = clone()
	delete(c.Book.ReliedOn, payee.RecordID)
	refuse("a relied-on record missing", extJSON(t, c), nil, "which relied_on does not carry")

	c = clone()
	c.Book.ReliedOn[d.sellerAgID] = d.sellerAgPair
	refuse("a record no row relies on", extJSON(t, c), nil, "on which no row relies")

	c = clone()
	c.Book.ReliedOn["0000"] = d.payee
	delete(c.Book.ReliedOn, payee.RecordID)
	refuse("a key that is not its pair's id", extJSON(t, c), nil, "holds the record")

	c = clone()
	c.Book.Agreement = d.sellerAgPair
	refuse("the counterparty's agreement as the first record", extJSON(t, c), nil, "first record")

	// A record of the deal signed by a key that is no party's.
	stranger := newParty(t, "stranger")
	_, strangerPair := stranger.seal(d.sellerLog, d.sellerAg)
	strangerRead, err := VerifyBook(strangerPair)
	require.NoError(t, err)
	c = clone()
	c.Book.ReliedOn[strangerRead.RecordID] = strangerPair
	refuse("signed by no party", extJSON(t, c), nil, "signed by no party of the agreement")

	// A record the seller signed in another deal.
	otherDeal := d.sellerAg
	otherDeal.Block.DealID = "deal-0123456789abcdef"
	otherID, otherPair := d.seller.seal("deal/"+strings.Repeat("7", 32), otherDeal)
	c = clone()
	c.Book.ReliedOn[otherID] = otherPair
	refuse("a record of another deal", extJSON(t, c), nil, "not the report's")

	// The holder's own record outside the book the report rests on: the
	// report's rests_on.own claims a shorter book than the record's seq.
	short := keep
	short.RestsOn.Own.Size = 1
	rp, rx := resealed(short)
	refuse("the holder's record past rests_on.own.size", rx, rp, "not in the holder's book")

	// The counterparty's record past the prefix the report counted.
	short = keep
	cp := *keep.RestsOn.Counterparty
	cp.Counted = 1
	short.RestsOn.Counterparty = &cp
	rp, rx = resealed(short)
	refuse("the counterparty's record past counted", rx, rp, "not in the counterparty's prefix")

	// A row naming a record as the other side's.
	wrongSide := keep
	wrongSide.Rows = slices.Clone(keep.Rows)
	for i := range wrongSide.Rows {
		if wrongSide.Rows[i].ID == "paid_as_agreed" {
			srcs := slices.Clone(wrongSide.Rows[i].ReliedOn)
			srcs[len(srcs)-1].Side = RoleBuyer
			wrongSide.Rows[i].ReliedOn = srcs
		}
	}
	rp, rx = resealed(wrongSide)
	refuse("a row naming the wrong side", rx, rp, "and it is signed by the seller")

	// An adjudicator's copy that lists rows.
	listedAdj := keep
	listedAdj.Audience, listedAdj.Referee = dealprofile.AudienceAdjudicator, "Lamp Court"
	rp, rx = resealed(listedAdj)
	refuse("an adjudicator's copy listing rows", rx, rp, "only it, is withheld")

	// A keep copy that is withheld.
	withheld := keep
	withheld.RowsState, withheld.Rows = RowsWithheld, []ReportRow{}
	rp, rx = resealed(withheld)
	refuse("a keep copy withheld", rx, rp, "only it, is withheld")

	// The extension's form.
	refuse("an unknown member", []byte(`{"sealed_report":"`+x.SealedReport+`","book":{"agreement":`+string(x.Book.Agreement)+`,"relied_on":{}},"extra":1}`), nil, "unknown field")
	refuse("a null relied_on", []byte(`{"sealed_report":"`+x.SealedReport+`","book":{"agreement":`+string(x.Book.Agreement)+`,"relied_on":null}}`), nil, "a relied_on object")
	refuse("no book", []byte(`{"sealed_report":"`+x.SealedReport+`"}`), nil, "a relied_on object")

	// The offer the copy carries (book.offer): the sent pair of the offer the
	// agreement cites, signed by the offerer. The producer leaves it off an
	// adjudicator's copy (unruled), and a verifier refuses no copy for it.
	require.NotNil(t, x.Book.Offer, "the keep copy carries the offer")
	c = clone()
	c.Book.Offer = nil
	_, err = VerifyReportBundle(pair, extJSON(t, c))
	require.NoError(t, err, "a copy whose holder holds no offer pair carries none, and verifies")
	otherOffer := d.offer
	otherBody := *d.offer.Body.(*ProposeBody)
	otherBody.AgreeBy = "2026-11-02T09:30:00Z"
	otherOffer.Body = &otherBody
	c = clone()
	c.Book.Offer = d.buyer.sendOffer(otherOffer)
	refuse("an offer the agreement does not cite", extJSON(t, c), nil, "is not the offer")
	elsewhereOffer := d.offer
	elsewhereBlock := d.offer.Block
	elsewhereBlock.DealID = "deal-0123456789abcdef"
	elsewhereOffer.Block = elsewhereBlock
	c = clone()
	c.Book.Offer = d.buyer.sendOffer(elsewhereOffer)
	refuse("an offer of another deal", extJSON(t, c), nil, "not the report's")
	c = clone()
	c.Book.Offer = d.seller.sendOffer(d.offer)
	refuse("the offer signed by the acceptor", extJSON(t, c), nil, "not signed by the deal's offerer")
	c = clone()
	c.Book.Offer = d.seller.sendOfferWith(Record{Block: journalBlock(TypeAgree, "2026-11-01T09:40:00Z", true),
		Body: &AgreeBody{Kind: KindDecline, Offer: RefTo(d.offerDigest), Reason: ReasonOther}}, nil)
	refuse("a decline as the offer", extJSON(t, c), nil, "not a propose")
	var tampered map[string]any
	require.NoError(t, json.Unmarshal(d.offerPair, &tampered))
	tampered["agent_input"].(map[string]any)["body"].(map[string]any)["agree_by"] = "2026-11-03T09:30:00Z"
	c = clone()
	c.Book.Offer = extJSON(t, tampered)
	refuse("an offer whose record is not the one its Capsule sealed", extJSON(t, c), nil, "the offer:")
	tampered["agent_input"].(map[string]any)["body"].(map[string]any)["agree_by"] = 1.5
	c = clone()
	c.Book.Offer = extJSON(t, tampered)
	refuse("an offer whose record holds a number JCS does not take", extJSON(t, c), nil, "the offer:")
	ac := keepCopy(d.at)
	ac.Audience, ac.Referee = dealprofile.AudienceAdjudicator, "Lamp Court"
	_, adjPair, adjOffer := d.bundle(t, ac)
	adjOffer.Book.Offer = d.offerPair
	adjCase := bundleCase{Name: "adjudicator-copy-carrying-the-offer", Report: hex.EncodeToString(adjPair), Extension: extJSON(t, adjOffer)}
	adjRead, err := VerifyReportBundle(adjPair, adjCase.Extension)
	require.NoError(t, err, "an adjudicator's copy carrying the offer is not refused: no ruling says it may not")
	adjCase.Want.KeyID = adjRead.KeyID
	cases = append(cases, adjCase)

	// Copies with a case book record a row relies on, and copies of a deal
	// not started, which carry their computed rows' records.
	valid := func(name string, p *party, signer, logID string, c ReportCopy) (Report, []byte, ReportBundle) {
		t.Helper()
		r, rp, rx := holderBundle(t, p, signer, logID, c)
		bc := bundleCase{Name: name, Report: hex.EncodeToString(rp), Extension: extJSON(t, rx)}
		read, err := VerifyReportBundle(rp, bc.Extension)
		require.NoError(t, err, name)
		bc.Want.KeyID = read.KeyID
		cases = append(cases, bc)
		return r, rp, rx
	}
	h, buyerLog, _ := rulingHolder(t)
	hat := h.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)
	valid("ruling-keep-copy", h.buyer, "buyer", buyerLog, copyAt(hat, dealprofile.AudienceKeep))
	valid("ruling-adjudicator-copy", h.buyer, "buyer", buyerLog, copyAt(hat, dealprofile.AudienceAdjudicator))
	ns, _ := notStartedHolder(t)
	nat := ns.seller.now.UTC().Truncate(time.Second).Format(time.RFC3339)
	nsKeep, _, nsX := valid("not-started-keep-copy", ns.seller, "seller", ns.sellerLog, copyAt(nat, dealprofile.AudienceKeep))
	assert.Equal(t, string(ns.offerPair), string(nsX.Book.Offer), "the acceptor's copy carries the offer it received, signed by the offerer")
	valid("not-started-adjudicator-copy", ns.seller, "seller", ns.sellerLog, copyAt(nat, dealprofile.AudienceAdjudicator))

	// The not-started rules, on the not-started keep copy sealed again.
	nsResealed := func(r Report) ([]byte, []byte) {
		t.Helper()
		payload, err := ReportPayload(r)
		require.NoError(t, err)
		p := sealReport(t, "seller", payload, "")
		read, err := VerifyReport(p, nsX.Book.Agreement)
		require.NoError(t, err)
		c := nsX
		c.SealedReport = read.CapsuleID
		return p, extJSON(t, c)
	}
	listedNotStarted := nsKeep
	listedNotStarted.RowsState = RowsListed
	rp, rx = nsResealed(listedNotStarted)
	refuse("listed while not started", rx, rp, "listed exactly when its deal has started")
	rowsNotStarted := nsKeep
	rowsNotStarted.Rows = keep.Rows
	rp, rx = nsResealed(rowsNotStarted)
	refuse("a not_started copy listing rows", rx, rp, "copy lists no rows")
	unknownState := nsKeep
	unknownState.RowsState = "partial"
	rp, rx = nsResealed(unknownState)
	refuse("an unknown rows_state", rx, rp, "is not one of listed, not_started, withheld")

	// An adjudicator's copy naming no referee.
	noReferee := keep
	noReferee.Audience, noReferee.RowsState, noReferee.Rows = dealprofile.AudienceAdjudicator, RowsWithheld, []ReportRow{}
	rp, rx = resealed(noReferee)
	refuse("an adjudicator's copy naming no referee", rx, rp, "names a referee")

	// A keep copy that counted none of the counterparty's book carries a
	// counterparty record.
	noPrefix := keep
	noPrefix.RestsOn.Counterparty = nil
	rp, rx = resealed(noPrefix)
	refuse("a counterparty record with no counted prefix", rx, rp, "counted none of its book")

	// An adjudicator's copy, its rows withheld, relying on a record its report
	// lists as not counted.
	unfit := keep
	unfit.Audience, unfit.Referee, unfit.RowsState, unfit.Rows = dealprofile.AudienceAdjudicator, "Lamp Court", RowsWithheld, []ReportRow{}
	unfit.RestsOn.Witnesses, unfit.Disputes = nil, nil
	unfit.NotCounted = []ReportNotCounted{{RecordID: payee.RecordID, Why: NotCountedPrev}}
	listedUnfit := clone()
	listedUnfit.Book.Offer = nil
	unfitPayload, err := ReportPayload(unfit)
	require.NoError(t, err)
	up := sealReport(t, "buyer", unfitPayload, "")
	uread, err := VerifyReport(up, x.Book.Agreement)
	require.NoError(t, err)
	listedUnfit.SealedReport = uread.CapsuleID
	refuse("an adjudicator's copy relying on a record not counted", extJSON(t, listedUnfit), up, "is in not_counted")

	// An adjudicator's copy whose counterparty records sit in two logs.
	adjCopy := keep
	adjCopy.Audience, adjCopy.Referee, adjCopy.RowsState, adjCopy.Rows = dealprofile.AudienceAdjudicator, "Lamp Court", RowsWithheld, []ReportRow{}
	adjCopy.RestsOn.Counterparty, adjCopy.RestsOn.Witnesses, adjCopy.Disputes = nil, nil, nil
	twoLogs := clone()
	twoLogs.Book.Offer = nil
	elsewhere := d.sellerAg
	elsewhereID, elsewherePair := d.seller.seal("deal/"+strings.Repeat("8", 32), elsewhere)
	twoLogs.Book.ReliedOn[elsewhereID] = elsewherePair
	payload, err := ReportPayload(adjCopy)
	require.NoError(t, err)
	ap := sealReport(t, "buyer", payload, "")
	aread, err := VerifyReport(ap, x.Book.Agreement)
	require.NoError(t, err)
	twoLogs.SealedReport = aread.CapsuleID
	refuse("an adjudicator's copy with counterparty records in two logs", extJSON(t, twoLogs), ap, "in another counterparty book")

	// An audit copy (evidencebook#1058): the rows listed as a counterparty's,
	// with no witness evidence.
	auditCopy, _, _ := valid("ruling-audit-copy", h.buyer, "buyer", buyerLog, copyAt(hat, dealprofile.AudienceAudit))
	assert.Empty(t, auditCopy.RestsOn.Witnesses, "an audit copy names no witnesses")
	for _, row := range auditCopy.Rows {
		for _, src := range row.ReliedOn {
			assert.Nil(t, src.Time, "an audit copy gives no witnessed time")
		}
	}
	// The refusals, on the keep copy's rows cut as an audit copy and sealed
	// again.
	auditKeep := keep
	auditKeep.Audience, auditKeep.RestsOn.Witnesses = dealprofile.AudienceAudit, nil
	auditKeep.Rows = slices.Clone(keep.Rows)
	for i := range auditKeep.Rows {
		auditKeep.Rows[i].ReliedOn = slices.Clone(keep.Rows[i].ReliedOn)
		for j := range auditKeep.Rows[i].ReliedOn {
			auditKeep.Rows[i].ReliedOn[j].Time, auditKeep.Rows[i].ReliedOn[j].Witnessed = nil, false
		}
	}
	// An audit copy of this deal carries no offer: its offer names an ask.
	auditResealed := func(r Report) ([]byte, []byte) {
		t.Helper()
		p, ext := resealed(r)
		var c ReportBundle
		require.NoError(t, json.Unmarshal(ext, &c))
		c.Book.Offer = nil
		return p, extJSON(t, c)
	}
	rp, rx = auditResealed(auditKeep)
	_, err = VerifyReportBundle(rp, rx)
	require.NoError(t, err, "the keep copy's rows cut as an audit copy verify")
	witnessed := auditKeep
	witnessed.RestsOn.Witnesses = []Witness{{KeyID: strings.Repeat("c", 64), URL: "https://witness.example"}}
	rp, rx = auditResealed(witnessed)
	refuse("an audit copy naming a witness", rx, rp, "an audit copy names no witnesses")
	timed := auditKeep
	require.NotEmpty(t, timed.Rows)
	require.NotEmpty(t, timed.Rows[0].ReliedOn)
	timed.Rows = slices.Clone(auditKeep.Rows)
	timed.Rows[0].ReliedOn = slices.Clone(auditKeep.Rows[0].ReliedOn)
	at := keep.AsOf
	timed.Rows[0].ReliedOn[0].Time, timed.Rows[0].ReliedOn[0].Witnessed = &at, true
	rp, rx = auditResealed(timed)
	refuse("an audit copy giving a witnessed time", rx, rp, "an audit copy gives no witnessed time")
	// The counterparty's copy's offer, which names an ask, put into an audit
	// copy (evidencebook#1058).
	require.NotNil(t, x.Book.Offer)
	auditPayload, err := ReportPayload(auditKeep)
	require.NoError(t, err)
	auditPair := sealReport(t, "buyer", auditPayload, "")
	auditRead, err := VerifyReport(auditPair, x.Book.Agreement)
	require.NoError(t, err)
	withOffer := clone()
	withOffer.SealedReport = auditRead.CapsuleID
	refuse("an audit copy carrying an offer that names an ask", extJSON(t, withOffer), auditPair, "an audit copy carries no offer that names an ask")
	refereed := auditKeep
	refereed.Referee = "Lamp Court"
	rp, rx = auditResealed(refereed)
	refuse("an audit copy naming a referee", rx, rp, "an audit copy names no referee")

	cases = append(cases, refundBundleCases(t)...)

	// The opening member (evidencebook#1174): a keep copy of a buyer whose
	// agreement cites an intent that names the seller carries the intent and
	// the openings of its commitments, and no other copy does.
	cases = append(cases, openingBundleCases(t)...)

	writeOrCompare(t, reportBundleVectors, map[string]any{
		"description": "x-deal-v1 bundle extension (evidencebook#588, docs/design/461-deal-profile.md §9, PROFILE §10): VerifyReportBundle(report, extension) gives want: the report's signing key, or a refusal at stage with error in its text. report is the report pair's hex; extension is the x-deal-v1 extension as a bundle carries it. Written by dealprofile/xdealv1's TestReportBundleVectors (EB_WRITE_DEAL_V1_VECTORS=1).",
		"cases":       cases,
	})
}

func TestReportBundleVectorsReplay(t *testing.T) {
	raw, err := os.ReadFile(reportBundleVectors)
	require.NoError(t, err)
	var f struct {
		Cases []bundleCase `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &f))
	require.NotEmpty(t, f.Cases)
	for _, c := range f.Cases {
		report, err := hex.DecodeString(c.Report)
		require.NoError(t, err, c.Name)
		read, err := VerifyReportBundle(report, c.Extension)
		if c.Want.KeyID != "" {
			require.NoError(t, err, c.Name)
			assert.Equal(t, c.Want.KeyID, read.KeyID, c.Name)
			continue
		}
		var se *StageError
		require.ErrorAs(t, err, &se, c.Name)
		assert.Equal(t, c.Want.Stage, se.Stage, c.Name)
		assert.ErrorContains(t, err, c.Want.Error, c.Name)
	}
}

// rulingHolder is the buyer of a handshake whose agreements name an
// adjudicator: it holds its agreement, the seller's, and the adjudicator's
// final ruling against the seller, which the receive call names; stamped.
// Its report is started, and the as_described row relies on the ruling, a
// case book record.
func rulingHolder(t *testing.T) (*handshake, string, BookRead) {
	t.Helper()
	h, adjudicator, ruling, caseLog := rulingCase(t)
	od, err := Digest(h.offer)
	require.NoError(t, err)
	ab := fxAgreement(&Ref{Type: RecordRef, DigestAlg: DigestAlg, Digest: od}, ref('e'), ref('f'), SideOfferer, RoleBuyer, h.seller.key())
	ab.CheckpointKey, ab.ShelfLogID = h.buyer.checkpointKey(), testCadenceLog
	adj := fxAdjudicator
	adj.KeyID = adjudicator.key()
	ab.Adjudicator = Some(adj)
	bb := journalBlock(TypeAgree, "2026-11-01T10:00:00Z", true)
	bb.Seq, bb.Seen = 1, Some(h.agreementID)
	buyerLog := "deal/b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"
	h.buyer.seal(buyerLog, Record{Block: bb, Body: ab})
	h.buyer.recUseStatus(map[string][]byte{od: h.offerPair})
	h.buyer.receive(h.agreementPair, &h.proof)
	_, pair := adjudicator.seal(caseLog, ruling)
	h.buyer.receive(pair, nil)
	_, err = h.buyer.recStampTick()
	require.NoError(t, err)
	read, err := VerifyBook(pair)
	require.NoError(t, err)
	return h, buyerLog, read
}

// notStartedHolder is the seller of a handshake holding its own agreement
// and the adjudicator's ruling against it, which the receive call names,
// and not the buyer's agreement: its deal has not started, so its copies
// list no rows, and their book still carries the ruling a row relies on.
func notStartedHolder(t *testing.T) (*handshake, BookRead) {
	t.Helper()
	h, adjudicator, ruling, caseLog := rulingCase(t)
	od, err := Digest(h.offer)
	require.NoError(t, err)
	h.seller.recUseStatus(map[string][]byte{od: h.offerPair})
	_, pair := adjudicator.seal(caseLog, ruling)
	h.seller.receive(pair, nil)
	_, err = h.seller.recStampTick()
	require.NoError(t, err)
	read, err := VerifyBook(pair)
	require.NoError(t, err)
	return h, read
}

// holderBundle is one copy of p's report of logID, sealed under name's
// record key, and its extension.
func holderBundle(t *testing.T, p *party, name, logID string, c ReportCopy) (Report, []byte, ReportBundle) {
	t.Helper()
	r, book, err := p.status.ReportWithBook(context.Background(), logID, c)
	require.NoError(t, err)
	payload, err := ReportPayload(r)
	require.NoError(t, err)
	pair := sealReport(t, name, payload, "")
	read, err := VerifyReport(pair, book.Agreement)
	require.NoError(t, err)
	return r, pair, ReportBundle{SealedReport: read.CapsuleID, Book: book}
}

func copyAt(at, audience string) ReportCopy {
	c := keepCopy(at)
	c.Audience = audience
	if audience == dealprofile.AudienceAdjudicator {
		c.Referee = "Lamp Court"
	}
	return c
}

// A case book record a row relies on travels in every copy's book, signed
// by the agreement's adjudicator; and a deal not started carries the
// records its computed rows rely on though its copies list none.
func TestReportWithBookRulingAndNotStarted(t *testing.T) {
	h, buyerLog, ruling := rulingHolder(t)
	at := h.buyer.now.UTC().Truncate(time.Second).Format(time.RFC3339)
	for _, audience := range []string{dealprofile.AudienceKeep, dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		r, pair, x := holderBundle(t, h.buyer, "buyer", buyerLog, copyAt(at, audience))
		assert.Contains(t, x.Book.ReliedOn, ruling.RecordID, audience)
		if audience != dealprofile.AudienceAdjudicator {
			require.Equal(t, RowsListed, r.RowsState, audience)
			var sides []string
			for _, src := range rowByID(t, r, "as_described").ReliedOn {
				sides = append(sides, src.Record+"/"+src.Side)
			}
			assert.Contains(t, sides, ruling.RecordID+"/"+SideAdjudicator, audience)
		}
		_, err := VerifyReportBundle(pair, extJSON(t, x))
		require.NoError(t, err, audience)
	}

	s, sRuling := notStartedHolder(t)
	at = s.seller.now.UTC().Truncate(time.Second).Format(time.RFC3339)
	for _, audience := range []string{dealprofile.AudienceKeep, dealprofile.AudienceAdjudicator} {
		r, pair, x := holderBundle(t, s.seller, "seller", s.sellerLog, copyAt(at, audience))
		assert.Empty(t, r.Rows, audience)
		if audience == dealprofile.AudienceKeep {
			assert.Equal(t, RowsNotStarted, r.RowsState)
		}
		assert.Contains(t, x.Book.ReliedOn, sRuling.RecordID, audience)
		_, err := VerifyReportBundle(pair, extJSON(t, x))
		require.NoError(t, err, audience)
	}
}

const (
	openingName   = "Alder Goods"
	openingDomain = "alder.example"
)

// openingIntent is a buyer's opening intent naming the seller, with the
// name's and, when domain is true, the domain's commitment under fixed nonces.
func openingIntent(t *testing.T, sellerKey string, domain bool) Record {
	t.Helper()
	return openingIntentNamed(t, sellerKey, openingName, domain)
}

// openingIntentNamed is openingIntent for the seller name given.
func openingIntentNamed(t *testing.T, sellerKey, name string, domain bool) Record {
	t.Helper()
	nameCommit, err := dealprofile.CommitText(hx('1'), name)
	require.NoError(t, err)
	seller := &Seller{Key: Some(sellerKey), NameCommitment: nameCommit}
	if domain {
		seller.DomainCommitment, err = dealprofile.CommitText(hx('2'), openingDomain)
		require.NoError(t, err)
	}
	max := int64(6000)
	r := Record{Block: journalBlock(TypeIntent, "2026-11-01T09:00:00Z", false), Body: &IntentBody{
		IntentBody: dealprofile.IntentBody{VerbatimCommitment: label("opening verbatim"), PartyRole: RoleBuyer, MaxTotalMinor: &max, Allowed: []string{"pay"}},
		Seller:     seller,
	}}
	require.NoError(t, Check(r))
	return r
}

// openingOf is the opening member for intent, with the domain's opening
// when withDomain.
func openingOf(t *testing.T, intent Record, withDomain bool) *ReportOpening {
	t.Helper()
	op := &ReportOpening{Intent: extJSON(t, intent), Seller: OpeningTexts{Name: Opened{Nonce: hx('1'), Text: openingName}}}
	if withDomain {
		op.Seller.Domain = &Opened{Nonce: hx('2'), Text: openingDomain}
	}
	return op
}

// openingBundleCases are the vectors of the opening member: the keep copies
// that carry it verify; a copy for another reader that carries it, an
// opening that does not open its commitment, an intent the agreement does
// not cite, a seller the agreement does not bind and an agreement that is
// not the buyer's are refused.
func openingBundleCases(t *testing.T) []bundleCase {
	t.Helper()
	var cases []bundleCase
	check := func(name string, report []byte, x ReportBundle, want string) {
		t.Helper()
		ext := extJSON(t, x)
		_, err := VerifyReportBundle(report, ext)
		bc := bundleCase{Name: name, Report: hex.EncodeToString(report), Extension: ext}
		if want == "" {
			require.NoError(t, err, name)
			read, _ := VerifyReportBundle(report, ext)
			bc.Want.KeyID = read.KeyID
		} else {
			require.ErrorContains(t, err, want, name)
			var se *StageError
			require.ErrorAs(t, err, &se, name)
			bc.Want.Stage, bc.Want.Error = se.Stage, want
		}
		cases = append(cases, bc)
	}
	for _, withDomain := range []bool{false, true} {
		var intent Record
		d := newBundleDealCiting(t, nil, func(sellerKey string) Record {
			intent = openingIntent(t, sellerKey, withDomain)
			return intent
		})
		_, pair, x := d.bundle(t, keepCopy(d.at))
		name := "keep-copy-opening"
		if withDomain {
			name += "-with-domain"
		}
		without := x
		x.Book.Opening = openingOf(t, intent, withDomain)
		check(name, pair, x, "")
		if !withDomain {
			check("keep-copy-citing-an-intent-without-opening", pair, without, "")
		}

		mutate := func(label string, edit func(op *ReportOpening), want string) {
			t.Helper()
			m := x
			op := *x.Book.Opening
			edit(&op)
			m.Book.Opening = &op
			check(label, pair, m, want)
		}
		if withDomain {
			mutate("an opening whose domain text is wrong", func(op *ReportOpening) {
				op.Seller.Domain = &Opened{Nonce: hx('2'), Text: "other.example"}
			}, "the domain opening does not open the intent's domain commitment")
			mutate("an opening with the name's nonce on the domain", func(op *ReportOpening) {
				op.Seller.Domain = &Opened{Nonce: hx('1'), Text: openingDomain}
			}, "the domain opening does not open")
			continue
		}
		mutate("an opening whose name text is wrong", func(op *ReportOpening) {
			op.Seller.Name.Text = "Other Goods"
		}, "the name opening does not open the intent's name commitment")
		mutate("an opening whose nonce is not 64 hex", func(op *ReportOpening) {
			op.Seller.Name.Nonce = "AA"
		}, "nonce is not 64 lowercase hex")
		mutate("a domain opening the intent has no commitment for", func(op *ReportOpening) {
			op.Seller.Domain = &Opened{Nonce: hx('2'), Text: openingDomain}
		}, "the intent commits to no domain")
		other := openingIntent(t, d.seller.key(), true)
		mutate("an intent the agreement does not cite", func(op *ReportOpening) {
			op.Intent = extJSON(t, other)
			op.Seller.Domain = &Opened{Nonce: hx('2'), Text: openingDomain}
		}, "is not the intent the agreement cites")
		mutate("an intent that is no record", func(op *ReportOpening) {
			op.Intent = json.RawMessage(`{"x-deal-v1":{}}`)
		}, "the opening's intent")

		// A copy for another reader never carries the member.
		for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
			c := keepCopy(d.at)
			c.Audience = audience
			if audience == dealprofile.AudienceAdjudicator {
				c.Referee = "Lamp Court"
			}
			_, p, bx := d.bundle(t, c)
			bx.Book.Opening = openingOf(t, intent, false)
			check("a "+audience+" copy carrying an opening", p, bx, "the opening is carried on a keep copy only")
		}
		// An unknown member of the opening is refused.
		raw := extJSON(t, x)
		var generic map[string]any
		require.NoError(t, json.Unmarshal(raw, &generic))
		generic["book"].(map[string]any)["opening"].(map[string]any)["extra"] = true
		ext, err := json.Marshal(generic)
		require.NoError(t, err)
		_, err = VerifyReportBundle(pair, ext)
		require.Error(t, err)
		var se *StageError
		require.ErrorAs(t, err, &se)
		bc := bundleCase{Name: "an unknown member of the opening", Report: hex.EncodeToString(pair), Extension: ext}
		bc.Want.Stage, bc.Want.Error = se.Stage, "unknown field"
		require.ErrorContains(t, err, "unknown field")
		cases = append(cases, bc)
	}
	// Shapes a reader of another language could read otherwise: a member of
	// the wrong JSON type is refused by every reader, and a left-out or null
	// string is the empty string, which opens a commitment of "".
	dm := newBundleDealCiting(t, nil, func(sellerKey string) Record { return openingIntentNamed(t, sellerKey, "", false) })
	_, pm, xm := dm.bundle(t, keepCopy(dm.at))
	xm.Book.Opening = &ReportOpening{Intent: extJSON(t, dm.intent), Seller: OpeningTexts{Name: Opened{Nonce: hx('1'), Text: ""}}}
	check("keep-copy-opening-of-an-empty-name", pm, xm, "")
	shaped := func(name string, edit func(op map[string]any), want string) {
		t.Helper()
		var generic map[string]any
		require.NoError(t, json.Unmarshal(extJSON(t, xm), &generic))
		edit(generic["book"].(map[string]any)["opening"].(map[string]any))
		ext, err := json.Marshal(generic)
		require.NoError(t, err)
		_, err = VerifyReportBundle(pm, ext)
		var se *StageError
		if want == "" {
			require.NoError(t, err, name)
			read, _ := VerifyReportBundle(pm, ext)
			bc := bundleCase{Name: name, Report: hex.EncodeToString(pm), Extension: ext}
			bc.Want.KeyID = read.KeyID
			cases = append(cases, bc)
			return
		}
		require.ErrorContains(t, err, want, name)
		require.ErrorAs(t, err, &se, name)
		bc := bundleCase{Name: name, Report: hex.EncodeToString(pm), Extension: ext}
		bc.Want.Stage, bc.Want.Error = se.Stage, want
		cases = append(cases, bc)
	}
	name := func(op map[string]any) map[string]any { return op["seller"].(map[string]any)["name"].(map[string]any) }
	shaped("an opening whose text is left out reads as empty", func(op map[string]any) { delete(name(op), "text") }, "")
	shaped("an opening whose text is null reads as empty", func(op map[string]any) { name(op)["text"] = nil }, "")
	shaped("an opening whose seller is a list", func(op map[string]any) { op["seller"] = []any{hx('1'), ""} }, "cannot unmarshal")
	shaped("an opening whose name is a list", func(op map[string]any) { op["seller"].(map[string]any)["name"] = []any{hx('1'), ""} }, "cannot unmarshal")
	shaped("an opening whose nonce is a number", func(op map[string]any) { name(op)["nonce"] = 1 }, "cannot unmarshal")
	shaped("an opening whose text is a number", func(op map[string]any) { name(op)["text"] = 1 }, "cannot unmarshal")
	shaped("an opening whose nonce is spelled in another case", func(op map[string]any) {
		n := name(op)
		n["Nonce"] = n["nonce"]
		delete(n, "nonce")
	}, "spelled otherwise")
	shaped("an opening that is a string", func(op map[string]any) { op["seller"] = "x" }, "cannot unmarshal")

	// An agreement that cites an intent naming another seller key than its
	// counterparty is not one deal.Store.Agree would seal; a reader still
	// refuses the copy.
	var wrong Record
	dw := newBundleDealCiting(t, nil, func(string) Record {
		wrong = openingIntent(t, hx('9'), false)
		return wrong
	})
	_, pw, xw := dw.bundle(t, keepCopy(dw.at))
	xw.Book.Opening = openingOf(t, wrong, false)
	check("an intent naming another seller than the agreement's counterparty", pw, xw, "another key than the agreement's counterparty")
	return cases
}

// The case book is not a party's to disclose: a dispute copy that carries a
// record of it is refused (PROFILE §10, rule 2). The bundle is a vector the
// Rust and Python readers refuse too.
func TestDisputeCopyRefusesACaseBookRecord(t *testing.T) {
	adjudicator := newParty(t, "adjudicator")
	// The deal's agreement names a referee whose key the test holds.
	saved := fxAdjudicator
	fxAdjudicator.KeyID = adjudicator.key()
	defer func() { fxAdjudicator = saved }()
	// A ruling is a case book record whatever log it says it is in.
	for name, logID := range map[string]string{
		"dispute-case-book.json":             CaseLogID(strings.Repeat("a", 64), adjudicator.key()),
		"dispute-case-record-other-log.json": "other-book",
	} {
		bundle := disputeCopy(t, func(c *disputeCase) {
			rb := journalBlock(TypeRuling, "2026-11-13T10:00:00Z", true)
			rb.DealID, rb.Seq = c.report.DealID, 1
			ruling := Record{Block: rb, Body: &RulingBody{Row: "as_described",
				Keys:    RulingKeys{Buyer: adjudicator.key(), Seller: adjudicator.key()},
				Against: Some(RoleSeller), Value: ValueNotMet, Read: RulingRead{Buyer: NullOf[string](), Seller: NullOf[string]()},
				Forum: fxForum, RulesDigest: fxAdjudicator.RulesDigest, Final: true}}
			require.NoError(t, Check(ruling))
			id, pair := adjudicator.seal(logID, ruling)
			// Carried as payerLeg carries a record: a row relies on it, the yes
			// names it and a readiness row has it as evidence.
			read, err := VerifyBook(pair)
			require.NoError(t, err)
			c.book.ReliedOn = map[string]json.RawMessage{id: pair}
			c.report.Rows[0].ReliedOn = append(c.report.Rows[0].ReliedOn, ReportSource{Side: SideAdjudicator, Record: id})
			c.yes["manifest"] = append(c.yes["manifest"].([]any), map[string]any{"digest": read.Digest})
			row := &c.report.Readiness.Rows[2]
			row.Records = append(row.Records, read.Digest)
		}, nil)

		vector := "../../../../testdata/deal-v1/report-bundle/" + name
		if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") != "" {
			require.NoError(t, os.WriteFile(vector, append(bundle, '\n'), 0o644))
		}
		for _, b := range [][]byte{bundle, vectorBytes(t, vector)} {
			_, err := VerifyDisputeCopy(b, disputeDefinition(t))
			require.ErrorContains(t, err, "is a case book record", name)
		}
	}
}

func vectorBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return b
}
