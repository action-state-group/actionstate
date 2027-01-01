// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const replacedVectors = "../../../../testdata/deal-v1/replaced/vectors.json"

// replacement is a replacement offer of by's side of d's deal in a new deal
// dealID, and both sides' agreements to it.
type replacement struct {
	HeldReplacement
	offerDigest string
	agreements  [2]string // the acceptor's and the offerer's record ids
}

func newReplacement(t *testing.T, d bundleDeal, proposer *party, dealID string) replacement {
	t.Helper()
	return newReplacementWith(t, d, proposer, dealID, nil, nil)
}

// newReplacementWith is newReplacement with the old agreement's pair another
// one (nil keeps the deal's) and edit applied to each new agreement.
func newReplacementWith(t *testing.T, d bundleDeal, proposer *party, dealID string, oldPair []byte, edit func(*Record, *AgreeBody)) replacement {
	t.Helper()
	to, target := d.seller, d.buyerAgPair
	role, toRole := RoleBuyer, RoleSeller
	if proposer == d.seller {
		to, target, role, toRole = d.buyer, d.sellerAgPair, RoleSeller, RoleBuyer
	}
	if oldPair != nil {
		target = oldPair
	}
	old, err := VerifyBook(target)
	require.NoError(t, err)

	offer := d.offer
	offer.Block.DealID = dealID
	body := *d.offer.Body.(*ProposeBody)
	ref, toKey := RefTo(old.Digest), to.key()
	body.Replaces, body.Role, body.To = &ref, role, Some(toKey)
	body.AgreeBy = "2026-12-02T09:30:00Z"
	offer.Body = &body
	x := replacement{HeldReplacement: HeldReplacement{ReportReplacementBook: ReportReplacementBook{Offer: proposer.sendOffer(offer)}}}
	if proposer == d.seller {
		x.Replaced = target
	}
	sent, err := VerifySent(x.Offer, nil)
	require.NoError(t, err)
	x.offerDigest = sent.Digest

	agreement := func(p *party, side, partyRole string, other *party, seen *string, log string) (string, []byte) {
		r := d.buyerAg
		r.Block.DealID = dealID
		r.Block.Seen = Null[string]{Present: true, V: seen}
		a := *d.buyerAg.Body.(*AgreeBody)
		a.Offer, a.Side, a.Role = RefTo(sent.Digest), side, partyRole
		a.CounterpartyKey = Some(other.key())
		a.Witnesses, a.Adjudicator, a.Forums = body.Witnesses, body.Adjudicator, body.Forums
		rows, err := RowsDigest(body.TermsRows)
		require.NoError(t, err)
		a.RowsDigest = rows
		if edit != nil {
			edit(&r, &a)
		}
		r.Body = &a
		return p.seal(log+dealID[len("deal-"):]+"000000000000", r)
	}
	acceptorID, acceptorPair := agreement(to, SideAcceptor, toRole, proposer, nil, "deal/aaaa")
	offererID, offererPair := agreement(proposer, SideOfferer, role, to, &acceptorID, "deal/bbbb")
	x.agreements = [2]string{acceptorID, offererID}
	x.Agreements = []json.RawMessage{acceptorPair, offererPair}
	return x
}

// replacedReport is the report of d's deal as audience reads it when the holder holds
// held, with its sealed pair and extension.
func replacedReport(t *testing.T, d bundleDeal, audience string, held ...HeldReplacement) (Report, []byte, ReportBundle) {
	t.Helper()
	d.buyer.status.Replacements = func(context.Context, string) ([]HeldReplacement, error) { return held, nil }
	defer func() { d.buyer.status.Replacements = nil }()
	c := keepCopy(d.at)
	c.Audience = audience
	if audience == dealprofile.AudienceAdjudicator {
		c.Referee = "Lamp Court"
	}
	return d.bundle(t, c)
}

func TestReportReplacement(t *testing.T) {
	d := newBundleDeal(t)
	mine := newReplacement(t, d, d.buyer, "deal-1111111111111111")
	theirs := newReplacement(t, d, d.seller, "deal-2222222222222222")
	again := newReplacement(t, d, d.buyer, "deal-3333333333333333")

	var cases []bundleCase
	accept := func(name string, pair []byte, x ReportBundle) {
		t.Helper()
		bc := bundleCase{Name: name, Report: hex.EncodeToString(pair), Extension: extJSON(t, x)}
		read, err := VerifyReportBundle(pair, bc.Extension)
		require.NoError(t, err, name)
		bc.Want.KeyID = read.KeyID
		cases = append(cases, bc)
	}

	// Without one, the report has no such member and is what it was.
	plain, plainPair, plainX := replacedReport(t, d, dealprofile.AudienceKeep)
	assert.Nil(t, plain.Replacement)
	assert.Nil(t, plainX.Book.Replacement)
	payload, err := ReportPayload(plain)
	require.NoError(t, err)
	assert.NotContains(t, string(payload), "replacement")

	r, pair, x := replacedReport(t, d, dealprofile.AudienceKeep, mine.HeldReplacement)
	require.NotNil(t, r.Replacement)
	assert.Equal(t, ReplacementReplaced, r.Replacement.State)
	assert.Equal(t, RoleBuyer, r.Replacement.By)
	assert.Equal(t, mine.offerDigest, r.Replacement.Offer)
	assert.Equal(t, slices.Sorted(slices.Values(mine.agreements[:])), r.Replacement.Agreements)
	last, err := VerifyBook(mine.Agreements[1])
	require.NoError(t, err)
	assert.Equal(t, last.Record.Block.At, r.Replacement.At, "the later agreement's time")
	accept("replaced, the holder's offer", pair, x)

	r, cpPair, cpX := replacedReport(t, d, dealprofile.AudienceCounterparty, theirs.HeldReplacement)
	require.NotNil(t, r.Replacement)
	assert.Equal(t, RoleSeller, r.Replacement.By)
	accept("replaced, the other side's offer", cpPair, cpX)

	// The acceptor's agreement alone is not agreed, and the offer alone too.
	half := mine.HeldReplacement
	half.Agreements = half.Agreements[:1]
	r, halfPair, halfX := replacedReport(t, d, dealprofile.AudienceKeep, half)
	require.NotNil(t, r.Replacement)
	assert.Equal(t, ReplacementNotAgreed, r.Replacement.State)
	assert.Empty(t, r.Replacement.Agreements)
	assert.Nil(t, halfX.Book.Replacement.Agreements)
	offer, err := VerifySent(mine.Offer, nil)
	require.NoError(t, err)
	assert.Equal(t, offer.Record.Block.At, r.Replacement.At)
	accept("not agreed", halfPair, halfX)

	// Two open offers, or two agreed, count neither; an agreed one is not
	// undone by another offer; a declined one reads as not agreed.
	open := func(x replacement) HeldReplacement {
		h := x.HeldReplacement
		h.Agreements = nil
		return h
	}
	closed := open(again)
	closed.Closed = true
	for name, c := range map[string]struct {
		held []HeldReplacement
		want string
	}{
		"two open":             {[]HeldReplacement{open(mine), open(again)}, ""},
		"two agreed":           {[]HeldReplacement{mine.HeldReplacement, again.HeldReplacement}, ""},
		"agreed and open":      {[]HeldReplacement{open(again), mine.HeldReplacement}, ReplacementReplaced},
		"the same offer twice": {[]HeldReplacement{open(mine), open(mine)}, ReplacementNotAgreed},
		"declined":             {[]HeldReplacement{closed}, ReplacementNotAgreed},
		"declined and open":    {[]HeldReplacement{closed, open(mine)}, ReplacementNotAgreed},
	} {
		r, _, _ := replacedReport(t, d, dealprofile.AudienceKeep, c.held...)
		if c.want == "" {
			assert.Nil(t, r.Replacement, name)
			continue
		}
		require.NotNil(t, r.Replacement, name)
		assert.Equal(t, c.want, r.Replacement.State, name)
	}

	// The offerer's agreement names the acceptor's in seen, whatever it says of
	// a counterparty layer.
	unseen := newReplacementWith(t, d, d.buyer, "deal-4444444444444444", nil, func(r *Record, a *AgreeBody) {
		if a.Side == SideOfferer {
			a.CounterpartyLayer, a.CounterpartyKey = new(bool), Null[string]{Present: true}
			r.Block.Seen = Null[string]{Present: true}
		}
	})
	r, _, _ = replacedReport(t, d, dealprofile.AudienceKeep, unseen.HeldReplacement)
	require.NotNil(t, r.Replacement)
	assert.Equal(t, ReplacementNotAgreed, r.Replacement.State, "the offerer's agreement names no acceptor's")
	unseenX := *x.Book.Replacement
	unseenX.Offer, unseenX.Agreements = unseen.Offer, unseen.Agreements

	// One offer held twice reads as the fuller of the two, in either order.
	for name, held := range map[string][]HeldReplacement{
		"half first": {half, mine.HeldReplacement},
		"full first": {mine.HeldReplacement, half},
	} {
		r, _, _ = replacedReport(t, d, dealprofile.AudienceKeep, held...)
		require.NotNil(t, r.Replacement, name)
		assert.Equal(t, ReplacementReplaced, r.Replacement.State, name)
	}

	// The other side's old agreement is one with the holder, to the same rows.
	stranger := newParty(t, "stranger")
	var wrongTarget []ReportReplacementBook
	for _, c := range []struct {
		name, log string
		change    func(*AgreeBody)
	}{
		{"names a third key", "9", func(a *AgreeBody) { a.CounterpartyKey = Some(stranger.key()) }},
		{"takes the holder's role", "a", func(a *AgreeBody) { a.Role = RoleBuyer }},
		{"states other rows", "c", func(a *AgreeBody) { a.RowsDigest = strings.Repeat("0", 64) }},
	} {
		old := d.sellerAg
		a := *d.sellerAg.Body.(*AgreeBody)
		c.change(&a)
		old.Body = &a
		_, oldPair := d.seller.seal("deal/"+strings.Repeat(c.log, 32), old)
		wrong := newReplacementWith(t, d, d.seller, "deal-5555555555555555", oldPair, nil)
		r, _, _ = replacedReport(t, d, dealprofile.AudienceCounterparty, wrong.HeldReplacement)
		assert.Nil(t, r.Replacement, c.name)
		wrongTarget = append(wrongTarget, wrong.ReportReplacementBook)
	}

	// The new records carry the new terms: no other copy states or carries it.
	for _, audience := range []string{dealprofile.AudienceAdjudicator, dealprofile.AudienceAudit} {
		r, _, x := replacedReport(t, d, audience, mine.HeldReplacement)
		assert.Nil(t, r.Replacement, audience)
		assert.Nil(t, x.Book.Replacement, audience)
	}

	refuse := func(name string, report []byte, x ReportBundle, want string) {
		t.Helper()
		ext := extJSON(t, x)
		_, err := VerifyReportBundle(report, ext)
		require.ErrorContains(t, err, want, name)
		var se *StageError
		require.ErrorAs(t, err, &se, name)
		bc := bundleCase{Name: name, Report: hex.EncodeToString(report), Extension: ext}
		bc.Want.Stage, bc.Want.Error = se.Stage, want
		cases = append(cases, bc)
	}
	with := func(edit func(*ReportReplacementBook)) ReportBundle {
		c, b := x, *x.Book.Replacement
		b.Agreements = slices.Clone(b.Agreements)
		edit(&b)
		c.Book.Replacement = &b
		return c
	}
	c := x
	c.Book.Replacement = nil
	refuse("the member without its records", pair, c, "carried exactly when")
	c = plainX
	c.Book.Replacement = x.Book.Replacement
	refuse("records without the member", plainPair, c, "carried exactly when")
	refuse("one agreement only", pair, with(func(b *ReportReplacementBook) { b.Agreements = b.Agreements[:1] }), "both sides' agreements")
	refuse("one side's agreement twice", pair, with(func(b *ReportReplacementBook) { b.Agreements[1] = b.Agreements[0] }), "not the offerer's and the acceptor's")
	refuse("agreements to another offer", pair, with(func(b *ReportReplacementBook) { b.Agreements = again.Agreements }), "does not cite this offer")
	refuse("an offer that replaces nothing", pair, with(func(b *ReportReplacementBook) { b.Offer = d.offerPair }), "not a propose that replaces")
	refuse("another offer than the report names", pair, with(func(b *ReportReplacementBook) { *b = again.ReportReplacementBook }), "not what its records show")
	refuse("replaced on the holder's own offer", pair, with(func(b *ReportReplacementBook) { b.Replaced = d.sellerAgPair }), "replaced is not carried")
	c = cpX
	b := *cpX.Book.Replacement
	b.Replaced = nil
	c.Book.Replacement = &b
	refuse("the other side's offer without its old agreement", cpPair, c, "which is not carried")

	c = x
	c.Book.Replacement = &unseenX
	refuse("an offerer's agreement that names no acceptor's", pair, c, "names the acceptor's agreement it holds in seen")
	for i, name := range []string{"an old agreement that names a third key", "an old agreement that takes the holder's role", "an old agreement to other rows"} {
		c = cpX
		c.Book.Replacement = &wrongTarget[i]
		refuse(name, cpPair, c, "not the other side's agreement of this deal")
	}

	// Each new agreement names the other side's key.
	for i, side := range []string{SideAcceptor, SideOfferer} {
		third := newReplacementWith(t, d, d.buyer, "deal-"+strings.Repeat(strconv.Itoa(6+i), 16), nil, func(_ *Record, a *AgreeBody) {
			if a.Side == side {
				a.CounterpartyKey = Some(stranger.key())
			}
		})
		r, _, _ = replacedReport(t, d, dealprofile.AudienceKeep, third.HeldReplacement)
		require.NotNil(t, r.Replacement, side)
		assert.Equal(t, ReplacementNotAgreed, r.Replacement.State, side)
		c = x
		b := *x.Book.Replacement
		b.Offer, b.Agreements = third.Offer, third.Agreements
		c.Book.Replacement = &b
		refuse("the "+side+"'s new agreement names a third key", pair, c, "does not name the other side's key")
	}

	bare := newReplacementWith(t, d, d.buyer, "deal-"+strings.Repeat("8", 16), nil, func(r *Record, a *AgreeBody) {
		if a.Side == SideAcceptor {
			a.CounterpartyLayer, a.CounterpartyKey = new(bool), Null[string]{Present: true}
			r.Block.Seen = Null[string]{Present: true}
		}
	})
	r, _, _ = replacedReport(t, d, dealprofile.AudienceKeep, bare.HeldReplacement)
	require.NotNil(t, r.Replacement)
	assert.Equal(t, ReplacementNotAgreed, r.Replacement.State, "counterparty_key null")
	c = x
	bareX := *x.Book.Replacement
	bareX.Offer, bareX.Agreements = bare.Offer, bare.Agreements
	c.Book.Replacement = &bareX
	refuse("a new agreement with counterparty_key null", pair, c, "does not name the other side's key")

	// A report that states what its records do not show, sealed again.
	resealed := func(edit func(*ReportReplacement)) ([]byte, ReportBundle) {
		r, _, _ := replacedReport(t, d, dealprofile.AudienceKeep, mine.HeldReplacement)
		m := *r.Replacement
		edit(&m)
		r.Replacement = &m
		payload, err := ReportPayload(r)
		require.NoError(t, err)
		p := sealReport(t, "buyer", payload, "")
		read, err := VerifyReport(p, x.Book.Agreement)
		require.NoError(t, err)
		c := x
		c.SealedReport = read.CapsuleID
		return p, c
	}
	p, c := resealed(func(m *ReportReplacement) { m.At = "2026-01-01T00:00:00Z" })
	refuse("another date", p, c, "not what its records show")
	p, c = resealed(func(m *ReportReplacement) { m.By = RoleSeller })
	refuse("another side", p, c, "not what its records show")
	p, c = resealed(func(m *ReportReplacement) { m.State, m.Agreements = ReplacementNotAgreed, nil })
	refuse("not agreed beside both agreements", p, c, "not what its records show")

	writeOrCompare(t, replacedVectors, map[string]any{
		"description": "x-deal-v1 replacement of an agreement (actionstate#3809, PROFILE §10): VerifyReportBundle(report, extension) gives want, as the report-bundle vectors. report is the report pair's hex; extension is the x-deal-v1 extension. Written by dealprofile/xdealv1's TestReportReplacement (EB_WRITE_DEAL_V1_VECTORS=1).",
		"cases":       cases,
	})
}

func TestReportReplacementVectorsReplay(t *testing.T) {
	raw, err := os.ReadFile(replacedVectors)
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
