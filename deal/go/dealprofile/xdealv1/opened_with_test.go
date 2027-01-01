// SPDX-License-Identifier: Apache-2.0

package xdealv1

// The intent's opened_with member (actionstate#4320): the record fixtures,
// the keep copy's vectors (in report-bundle/vectors.json) and what a copy for
// anyone else must not carry.

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openedValues are the four texts a deal was opened with.
type openedValues struct{ dealType, channel, rail, refundable string }

var (
	openedKnown   = openedValues{"retail-purchase-zq", "marketplace-app-zq", "bank-transfer-zq", RefundableNo}
	openedUnknown = openedValues{NotKnown, NotKnown, NotKnown, NotKnown}
)

// openedNonces are the fixed nonces of the four values, in member order.
var openedNonces = [4]string{label("opened nonce deal_type"), label("opened nonce channel"), label("opened nonce rail"), label("opened nonce refundable")}

// openedNameNonce is the nonce of the seller name these intents commit to.
var openedNameNonce = label("opened nonce seller name")

// openedOf is the intent's opened_with for v, in the word of role's agent,
// and the openings of its four commitments.
func openedOf(t *testing.T, role string, v openedValues) (*OpenedWith, *OpenedWithTexts) {
	t.Helper()
	var sealed [4]SealedValue
	var opened [4]*Opened
	for i, text := range [4]string{v.dealType, v.channel, v.rail, v.refundable} {
		c, err := dealprofile.CommitText(openedNonces[i], text)
		require.NoError(t, err)
		sealed[i] = SealedValue{Commitment: c, SaidBy: role + "_agent"}
		opened[i] = &Opened{Nonce: openedNonces[i], Text: text}
	}
	return &OpenedWith{DealType: sealed[0], Channel: sealed[1], Rail: sealed[2], Refundable: sealed[3]},
		&OpenedWithTexts{DealType: opened[0], Channel: opened[1], Rail: opened[2], Refundable: opened[3]}
}

// openedIntent is role's opening intent holding opened_with for v, naming
// the seller when sellerKey is given; leg makes it the record that starts a
// leg with another shop.
func openedIntent(t *testing.T, role, sellerKey string, v openedValues, leg bool) Record {
	t.Helper()
	sealed, _ := openedOf(t, role, v)
	max := int64(6000)
	body := &IntentBody{
		IntentBody: dealprofile.IntentBody{VerbatimCommitment: label("opened verbatim"), PartyRole: role, MaxTotalMinor: &max, Allowed: []string{"pay"}},
		OpenedWith: sealed,
	}
	if sellerKey != "" {
		name, err := dealprofile.CommitText(openedNameNonce, openingName)
		require.NoError(t, err)
		body.Seller = &Seller{Key: Some(sellerKey), NameCommitment: name}
	}
	r := Record{Block: journalBlock(TypeIntent, "2026-11-01T09:00:00Z", false), Body: body}
	if leg {
		r.Block.Counterparty = &dealprofile.Counterparty{FPAlg: "hmac-sha256-deal-key", IDs: map[string]string{"payee": label("second shop")}}
	}
	require.NoError(t, Check(r))
	return r
}

// openedOpening is the opening member of intent, built by openedIntent for
// role and v.
func openedOpening(t *testing.T, intent Record, role string, v openedValues) *ReportOpening {
	t.Helper()
	_, texts := openedOf(t, role, v)
	op := &ReportOpening{Intent: extJSON(t, intent), OpenedWith: texts}
	if intent.Body.(*IntentBody).Seller != nil {
		op.Seller = OpeningTexts{Name: Opened{Nonce: openedNameNonce, Text: openingName}}
	}
	return op
}

// openedWithBundleCases are the keep copy's vectors of opened_with.
func openedWithBundleCases(t *testing.T) []bundleCase {
	t.Helper()
	var cases []bundleCase
	check := func(name string, report []byte, x ReportBundle, want string) {
		t.Helper()
		ext := extJSON(t, x)
		read, err := VerifyReportBundle(report, ext)
		bc := bundleCase{Name: name, Report: hex.EncodeToString(report), Extension: ext}
		if want == "" {
			require.NoError(t, err, name)
			bc.Want.KeyID = read.KeyID
		} else {
			require.ErrorContains(t, err, want, name)
			var se *StageError
			require.ErrorAs(t, err, &se, name)
			bc.Want.Stage, bc.Want.Error = se.Stage, want
		}
		cases = append(cases, bc)
	}
	// deal is a buyer's deal citing role's intent for v, and its keep copy
	// without the opening.
	deal := func(role string, seller bool, v openedValues, leg bool) (bundleDeal, Record, []byte, ReportBundle) {
		t.Helper()
		var intent Record
		d := newBundleDealCiting(t, nil, func(sellerKey string) Record {
			if !seller {
				sellerKey = ""
			}
			intent = openedIntent(t, role, sellerKey, v, leg)
			return intent
		})
		_, pair, x := d.bundle(t, keepCopy(d.at))
		return d, intent, pair, x
	}
	with := func(x ReportBundle, op *ReportOpening) ReportBundle {
		x.Book.Opening = op
		return x
	}

	_, intent, pair, x := deal(RoleBuyer, true, openedKnown, false)
	all := func() *ReportOpening { return openedOpening(t, intent, RoleBuyer, openedKnown) }
	check("opened-with-all-known", pair, with(x, all()), "")
	mutate := func(name string, edit func(op *ReportOpening), want string) {
		t.Helper()
		op := all()
		edit(op)
		check(name, pair, with(x, op), want)
	}
	// What a release that does not yet open the values writes.
	mutate("opened-with-intent-and-no-opening-of-it", func(op *ReportOpening) { op.OpenedWith = nil }, "")
	// The intent names a seller, so its opening is not left out.
	mutate("opened-with-a-named-seller-and-no-seller-opening", func(op *ReportOpening) { op.Seller = OpeningTexts{} }, "the name opening's nonce is not 64 lowercase hex")
	mutate("opened-with-one-value-opened", func(op *ReportOpening) {
		op.OpenedWith = &OpenedWithTexts{Refundable: op.OpenedWith.Refundable}
	}, "")
	mutate("opened-with-wrong-value", func(op *ReportOpening) {
		op.OpenedWith.Rail.Text = "cash"
	}, "the rail opening does not open the intent's rail commitment")
	mutate("opened-with-wrong-nonce", func(op *ReportOpening) {
		op.OpenedWith.DealType.Nonce = hx('9')
	}, "the deal_type opening does not open the intent's deal_type commitment")
	mutate("opened-with-another-value's-opening", func(op *ReportOpening) {
		op.OpenedWith.Channel = op.OpenedWith.Rail
	}, "the channel opening does not open")
	mutate("opened-with-nonce-not-hex", func(op *ReportOpening) {
		op.OpenedWith.Refundable.Nonce = "AA"
	}, "the refundable opening's nonce is not 64 lowercase hex")
	// What the intent sealed as not known is never read as no.
	unknown := openedValues{openedKnown.dealType, openedKnown.channel, openedKnown.rail, NotKnown}
	_, ui, up, ux := deal(RoleBuyer, true, unknown, false)
	uop := openedOpening(t, ui, RoleBuyer, unknown)
	uop.OpenedWith.Refundable.Text = RefundableNo
	check("opened-with-a-not-known-value-opened-as-no", up, with(ux, uop), "the refundable opening does not open")

	// The cited intent may serve more than one deal, never another deal.
	var foreign Record
	fd := newBundleDealCiting(t, nil, func(sellerKey string) Record {
		foreign = openedIntent(t, RoleBuyer, sellerKey, openedKnown, false)
		// Only a later intent, one that replaces an earlier, carries a deal_id.
		foreign.Block.DealID = "deal-fedcba9876543210"
		foreign.Block.Refs = []RelRef{{Rel: relReplaces, Type: "deal-record", DigestAlg: "SHA-256", Digest: label("an earlier intent")}}
		return foreign
	})
	_, fp, fx := fd.bundle(t, keepCopy(fd.at))
	check("opened-with-an-intent-of-another-deal", fp, with(fx, openedOpening(t, foreign, RoleBuyer, openedKnown)),
		"the intent the agreement cites is another deal's")

	// Each value not known, one at a time and all four.
	for _, c := range []struct {
		name string
		v    openedValues
	}{
		{"deal-type", openedValues{NotKnown, openedKnown.channel, openedKnown.rail, openedKnown.refundable}},
		{"channel", openedValues{openedKnown.dealType, NotKnown, openedKnown.rail, openedKnown.refundable}},
		{"rail", openedValues{openedKnown.dealType, openedKnown.channel, NotKnown, openedKnown.refundable}},
		{"refundable", openedValues{openedKnown.dealType, openedKnown.channel, openedKnown.rail, NotKnown}},
		{"all", openedUnknown},
	} {
		_, i, p, bx := deal(RoleBuyer, true, c.v, false)
		check("opened-with-"+c.name+"-not-known", p, with(bx, openedOpening(t, i, RoleBuyer, c.v)), "")
	}
	// A text no writer commits, committed to all the same.
	for _, c := range []struct {
		name string
		v    openedValues
		want string
	}{
		{"refundable-true", openedValues{"a", "b", "c", "true"}, "the refundable opening is not yes, no or not known"},
		{"rail-empty", openedValues{"a", "b", "", RefundableYes}, "the rail opening is empty"},
	} {
		_, i, p, bx := deal(RoleBuyer, true, c.v, false)
		check("opened-with-"+c.name, p, with(bx, openedOpening(t, i, RoleBuyer, c.v)), c.want)
	}

	// An intent that names no seller still opens what it holds.
	_, i, p, bx := deal(RoleBuyer, false, openedKnown, false)
	check("opened-with-and-no-seller", p, with(bx, openedOpening(t, i, RoleBuyer, openedKnown)), "")
	// A seller member that states nothing reads as left out.
	for _, c := range []struct {
		name    string
		seller  map[string]any
		refused string
	}{
		{"an-empty-seller", map[string]any{}, ""},
		{"a-null-domain", map[string]any{"domain": nil}, ""},
		{"an-empty-name", map[string]any{"name": map[string]any{}}, ""},
		{"a-null-name", map[string]any{"name": nil}, ""},
		{"a-name-of-null-members", map[string]any{"name": map[string]any{"nonce": nil, "text": ""}}, ""},
		{"an-empty-domain", map[string]any{"domain": map[string]any{}}, "the intent names no seller"},
	} {
		var stated map[string]any
		require.NoError(t, json.Unmarshal(extJSON(t, with(bx, openedOpening(t, i, RoleBuyer, openedKnown))), &stated))
		stated["book"].(map[string]any)["opening"].(map[string]any)["seller"] = c.seller
		raw, err := json.Marshal(stated)
		require.NoError(t, err)
		bc := bundleCase{Name: "opened-with-and-no-seller-" + c.name, Report: hex.EncodeToString(p), Extension: raw}
		read, err := VerifyReportBundle(p, raw)
		if c.refused == "" {
			require.NoError(t, err, c.name)
			bc.Want.KeyID = read.KeyID
		} else {
			require.ErrorContains(t, err, c.refused, c.name)
			var se *StageError
			require.ErrorAs(t, err, &se, c.name)
			bc.Want.Stage, bc.Want.Error = se.Stage, c.refused
		}
		cases = append(cases, bc)
	}
	op := openedOpening(t, i, RoleBuyer, openedKnown)
	op.Seller = OpeningTexts{Name: Opened{Nonce: openedNameNonce, Text: openingName}}
	check("opened-with-a-seller-opening-the-intent-does-not-name", p, with(bx, op), "the intent names no seller")

	// The record that starts a leg with another shop.
	_, i, p, bx = deal(RoleBuyer, true, openedKnown, true)
	check("opened-with-shop-switch", p, with(bx, openedOpening(t, i, RoleBuyer, openedKnown)), "")

	// A seller's intent cited by a buyer's agreement.
	_, i, p, bx = deal(RoleSeller, false, openedKnown, false)
	check("opened-with-of-the-other-side", p, with(bx, openedOpening(t, i, RoleSeller, openedKnown)), "not of the agreement's side")

	// The seller's own copy of its deal: its intent, its agreement.
	sellerIntent := openedIntent(t, RoleSeller, "", openedKnown, false)
	h := newHandshake(t, func(ab *AgreeBody) {
		r := RefTo(mustDigest(t, sellerIntent))
		ab.Intent = &r
	})
	od, err := Digest(h.offer)
	require.NoError(t, err)
	h.seller.recUseStatus(map[string][]byte{od: h.offerPair})
	// The seller journals its intent, as a holder does.
	journal, err := h.seller.shelf.Journal(context.Background())
	require.NoError(t, err)
	_, err = journal.Append(context.Background(), entryOf(t, sellerIntent))
	require.NoError(t, err)
	_, err = h.seller.recStampTick()
	require.NoError(t, err)
	at := h.seller.now.UTC().Truncate(time.Second).Format(time.RFC3339)
	_, ps, xs := holderBundle(t, h.seller, "seller", h.sellerLog, keepCopy(at))
	check("opened-with-seller-side", ps, with(xs, openedOpening(t, sellerIntent, RoleSeller, openedKnown)), "")

	// An intent sealed before the member holds nothing to open.
	var old Record
	dOld := newBundleDealCiting(t, nil, func(sellerKey string) Record {
		old = openingIntent(t, sellerKey, false)
		return old
	})
	_, po, xo := dOld.bundle(t, keepCopy(dOld.at))
	opOld := openingOf(t, old, false)
	_, opOld.OpenedWith = openedOf(t, RoleBuyer, openedKnown)
	check("opened-with-opening-over-an-intent-without-it", po, with(xo, opOld), "the intent holds no opened_with")

	// A copy for another reader never carries the opening.
	d, i, _, _ := deal(RoleBuyer, true, openedKnown, false)
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator, dealprofile.AudienceAudit} {
		_, pa, xa := d.bundle(t, copyAt(d.at, audience))
		check("opened-with-on-a-"+audience+"-copy", pa, with(xa, openedOpening(t, i, RoleBuyer, openedKnown)),
			"the opening is carried on a keep copy only")
	}
	return cases
}

// memberPaths are the member names of a JSON value, each with its path, list
// positions and record ids not told apart.
func memberPaths(v any, at string, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if nonceHex.MatchString(k) {
				k = "*"
			}
			out[at+"."+k] = true
			memberPaths(e, at+"."+k, out)
		}
	case []any:
		for _, e := range x {
			memberPaths(e, at+"[]", out)
		}
	}
}

// No copy for someone else (the other side, the adjudicator, an audit)
// carries any of the values a deal was opened with, or their hidden forms,
// and none says a value is hidden: it has the members a copy of a deal that
// sealed nothing has.
func TestCopiesForOthersCarryNothingOfOpenedWith(t *testing.T) {
	var intent Record
	d := newBundleDealCiting(t, nil, func(sellerKey string) Record {
		intent = openedIntent(t, RoleBuyer, sellerKey, openedKnown, false)
		return intent
	})
	plain := newBundleDeal(t)
	digest := mustDigest(t, intent)
	sealed := intent.Body.(*IntentBody)
	hidden := []string{
		"opened_with", "said_by", "buyer_agent", "seller_agent", NotKnown,
		openedKnown.dealType, openedKnown.channel, openedKnown.rail, openingName,
		openedNonces[0], openedNonces[1], openedNonces[2], openedNonces[3], openedNameNonce,
		sealed.OpenedWith.DealType.Commitment, sealed.OpenedWith.Channel.Commitment,
		sealed.OpenedWith.Rail.Commitment, sealed.OpenedWith.Refundable.Commitment,
		sealed.Seller.NameCommitment,
	}
	paths := func(d bundleDeal, audience string) (map[string]bool, []byte) {
		t.Helper()
		_, pair, x := d.bundle(t, copyAt(d.at, audience))
		ext := extJSON(t, x)
		_, err := VerifyReportBundle(pair, ext)
		require.NoError(t, err, audience)
		out := map[string]bool{}
		for _, doc := range [][]byte{pair, ext} {
			var v any
			require.NoError(t, json.Unmarshal(doc, &v))
			memberPaths(v, "", out)
		}
		return out, append(bytes.Clone(pair), ext...)
	}
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator, dealprofile.AudienceAudit} {
		got, raw := paths(d, audience)
		for _, s := range hidden {
			assert.NotContains(t, string(raw), s, audience)
		}
		want, _ := paths(plain, audience)
		assert.Equal(t, want, got, "%s copy: a deal that sealed what it was opened with has other members", audience)
	}
	// The agreement cites the intent by its digest, which is all of it that
	// leaves.
	_, _, x := d.bundle(t, copyAt(d.at, dealprofile.AudienceCounterparty))
	assert.Contains(t, string(x.Book.Agreement), digest)
}
