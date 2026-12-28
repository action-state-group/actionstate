// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const bookLinksVectors = "../../../../testdata/deal-v1/holder/book-links.json"

// linkRecords are records of one seller book: its agreement, two records that
// follow, and records that name another prev or another agreement.
type linkRecords struct {
	h     *handshake
	ids   map[string]string
	pairs map[string][]byte
}

func newLinkRecords(t *testing.T) linkRecords {
	t.Helper()
	h := newHandshake(t, nil)
	l := linkRecords{h: h, ids: map[string]string{"agreement": h.agreementID}, pairs: map[string][]byte{"agreement": h.agreementPair}}
	seal := func(name string, r Record) Record {
		l.ids[name], l.pairs[name] = h.seller.seal(h.sellerLog, r)
		return r
	}
	second := seal("second", settleRecord(t, 2, h.agreement, h.agreement, h.agreementID))
	seal("third", settleRecord(t, 3, second, h.agreement, h.agreementID))
	seal("other-prev-held-first", settleRecord(t, 4, h.agreement, h.agreement, h.agreementID))
	fifth := seal("other-prev", settleRecord(t, 5, h.agreement, h.agreement, h.agreementID))
	sixth := seal("other-agreement", settleRecord(t, 6, fifth, h.offer, h.agreementID))
	db := journalBlock(TypeDispute, "2026-11-01T10:30:00Z", true)
	pr, ag := RefTo(mustDigest(t, sixth)), RefTo(mustDigest(t, h.offer))
	db.Seq, db.Prev, db.AgreementRef, db.Seen = 7, &pr, &ag, Some(h.agreementID)
	dispute := Record{Block: db, Body: &DisputeBody{Kind: KindDispute, Row: "as_described", Statements: []Ref{}, Adjudicator: h.buyer.key(), Forum: fxForum}}
	require.NoError(t, Check(dispute))
	seal("other-agreement-dispute", dispute)
	seal("after-one", settleRecord(t, 8, dispute, h.agreement, h.agreementID))
	return l
}

// A holder receiving a book's records: one whose prev or agreement_ref
// contradicts what the holder has is kept, not counted and named.
func testBookLinks(t *testing.T) {
	l := newLinkRecords(t)
	h := l.h
	od, err := Digest(h.offer)
	require.NoError(t, err)
	h.buyer.recUseStatus(map[string][]byte{od: h.offerPair})
	ab := fxAgreement(&Ref{Type: RecordRef, DigestAlg: DigestAlg, Digest: od}, ref('e'), ref('f'), SideOfferer, RoleBuyer, h.seller.key())
	ab.CheckpointKey, ab.ShelfLogID = h.buyer.checkpointKey(), testCadenceLog
	bb := journalBlock(TypeAgree, "2026-11-01T10:00:00Z", true)
	bb.Seq, bb.Seen = 1, Some(h.agreementID)
	h.buyer.seal(caseBuyerLog, Record{Block: bb, Body: ab})
	h.buyer.receive(h.agreementPair, &h.proof)

	// Every record is kept; the ones that contradict their book are not
	// counted and are named.
	for _, name := range []string{"other-prev-held-first", "second", "third", "other-prev", "other-agreement", "other-agreement-dispute", "after-one"} {
		res := h.buyer.receive(l.pairs[name], nil)
		assert.True(t, res.Record.Stored, name)
	}
	_, err = h.buyer.recStampTick()
	require.NoError(t, err)
	r, err := h.buyer.recReport(caseBuyerLog, keepCopy(h.buyer.now.Format("2006-01-02T15:04:05Z07:00")))
	require.NoError(t, err)
	require.NotNil(t, r.RestsOn.Counterparty)
	assert.Equal(t, uint64(3), r.RestsOn.Counterparty.Counted)
	assert.Equal(t, l.ids["third"], r.RestsOn.Counterparty.Last)
	assert.ElementsMatch(t, []ReportNotCounted{
		{RecordID: l.ids["other-prev-held-first"], Why: NotCountedPrev},
		{RecordID: l.ids["other-prev"], Why: NotCountedPrev},
		{RecordID: l.ids["other-agreement"], Why: NotCountedAgreement},
		{RecordID: l.ids["other-agreement-dispute"], Why: NotCountedAgreement},
		{RecordID: l.ids["after-one"], Why: NotCountedAfter},
	}, r.NotCounted)
	assert.Empty(t, r.Disputes, "a dispute for another agreement marks no row")

	last, err := LastLinked(context.Background(), h.buyer.shelf, fxDealID, h.seller.key(), h.sellerLog, l.ids["other-prev-held-first"])
	require.NoError(t, err)
	assert.Equal(t, l.ids["third"], last)
}

type linkCase struct {
	Name            string   `json:"name"`
	Carried         []string `json:"carried"`
	HolderIsSigner  bool     `json:"holder_is_signer"`
	HolderAgreement string   `json:"holder_agreement"`
	Unchecked       []string `json:"unchecked"`
	Error           string   `json:"error"`
}

type notCountedCase struct {
	Name string             `json:"name"`
	Held []string           `json:"held"`
	Want []ReportNotCounted `json:"want"`
}

type linkVectors struct {
	Records    map[string]string `json:"records"`
	Follows    []map[string]any  `json:"follows"`
	Relied     []linkCase        `json:"relied"`
	NotCounted []notCountedCase  `json:"not_counted"`
}

// The shared accept and refuse cases of the links between a book's records,
// which Rust and Python read too.
func TestBookLinksVectors(t *testing.T) {
	l := newLinkRecords(t)
	v := linkVectors{Records: map[string]string{}}
	reads := map[string]BookRead{}
	for name, pair := range l.pairs {
		v.Records[name] = base64.StdEncoding.EncodeToString(pair)
		b, err := VerifyBook(pair)
		require.NoError(t, err, name)
		reads[name] = b
	}
	for _, f := range []struct {
		prev, next string
		want       bool
	}{
		{"agreement", "second", true}, {"second", "third", true},
		{"third", "other-prev-held-first", false}, {"other-prev-held-first", "other-prev", false},
		{"other-prev", "other-agreement", false},
		{"agreement", "third", false},
	} {
		assert.Equal(t, f.want, follows(reads[f.prev], reads[f.next]), f.next)
		v.Follows = append(v.Follows, map[string]any{"prev": f.prev, "next": f.next, "want": f.want})
	}
	agreement := reads["agreement"].Digest
	v.Relied = []linkCase{
		{Name: "linked", Carried: []string{"agreement", "second", "third"}, Unchecked: []string{}},
		{Name: "linked, the holder's own", Carried: []string{"second", "third"}, HolderIsSigner: true, Unchecked: []string{}},
		{Name: "agreement not carried", Carried: []string{"second", "third"}, Unchecked: []string{"second", "third"}},
		{Name: "another prev", Carried: []string{"third", "other-prev-held-first"}, Error: "prev is not"},
		{Name: "another agreement", Carried: []string{"agreement", "other-agreement"}, Error: "agreement_ref is not"},
		{Name: "another agreement, the holder's own", Carried: []string{"other-agreement-dispute"}, HolderIsSigner: true, Error: "agreement_ref is not"},
	}
	for i, c := range v.Relied {
		v.Relied[i].HolderAgreement = agreement
		carried, sides := map[string]BookRead{}, map[string]string{}
		for _, name := range c.Carried {
			carried[reads[name].RecordID] = reads[name]
			sides[reads[name].KeyID] = RoleBuyer
		}
		holder := RoleSeller
		if c.HolderIsSigner {
			holder = RoleBuyer
		}
		unchecked, err := verifyReliedLinks(carried, sides, holder, agreement)
		if c.Error != "" {
			assert.ErrorContains(t, err, c.Error, c.Name)
			continue
		}
		require.NoError(t, err, c.Name)
		want := []string{}
		for _, name := range c.Unchecked {
			want = append(want, l.ids[name])
		}
		assert.ElementsMatch(t, want, unchecked, c.Name)
		v.Relied[i].Unchecked = append([]string{}, unchecked...)
	}
	signer := reads["agreement"].KeyID
	for _, c := range []struct {
		name string
		held []string
		want map[string]string
	}{
		{name: "linked", held: []string{"agreement", "second", "third"}},
		{name: "a record in between not held", held: []string{"agreement", "third"}},
		{name: "another prev", held: []string{"agreement", "third", "other-prev-held-first"}, want: map[string]string{"other-prev-held-first": NotCountedPrev}},
		{name: "another agreement", held: []string{"agreement", "other-agreement"}, want: map[string]string{"other-agreement": NotCountedAgreement}},
		{name: "a dispute for another agreement", held: []string{"agreement", "other-agreement-dispute"}, want: map[string]string{"other-agreement-dispute": NotCountedAgreement}},
		{name: "another agreement, none held", held: []string{"other-agreement-dispute"}},
		{name: "after one that does not fit", held: []string{"agreement", "other-agreement-dispute", "after-one"},
			want: map[string]string{"other-agreement-dispute": NotCountedAgreement, "after-one": NotCountedAfter}},
	} {
		var held []evidencebook.HeldRecord
		for _, name := range c.held {
			h := evidencebook.HeldRecord{Record: l.pairs[name]}
			h.Digest, h.SenderKey = l.ids[name], signer
			held = append(held, h)
		}
		want := []ReportNotCounted{}
		for name, why := range c.want {
			want = append(want, ReportNotCounted{RecordID: l.ids[name], Why: why})
		}
		got := append([]ReportNotCounted{}, NotCountedRecords(held, []string{signer})...)
		assert.ElementsMatch(t, want, got, c.name)
		slices.SortFunc(want, func(a, b ReportNotCounted) int { return strings.Compare(a.RecordID, b.RecordID) })
		v.NotCounted = append(v.NotCounted, notCountedCase{Name: c.name, Held: c.held, Want: want})
	}
	out, err := json.MarshalIndent(v, "", "  ")
	require.NoError(t, err)
	out = append(out, '\n')
	if os.Getenv("EB_WRITE_DEAL_V1_VECTORS") == "1" {
		require.NoError(t, os.WriteFile(bookLinksVectors, out, 0o644))
	}
	have, err := os.ReadFile(bookLinksVectors)
	require.NoError(t, err)
	assert.Equal(t, string(have), string(out))
}
