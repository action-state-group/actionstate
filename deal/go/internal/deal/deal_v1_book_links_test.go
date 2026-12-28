package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// otherSidesRecord appends a record to the seller's book, its block edited
// after it is linked to the last one, and writes the file the seller hands
// over.
func otherSidesRecord(t *testing.T, h *handshakeV1, typ string, body xdealv1.Body, edit func(*xdealv1.Block)) string {
	t.Helper()
	h.seller.act(t)
	file := ""
	withSession(t, func(s *dealSession) {
		ctx := t.Context()
		d, err := s.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		book, err := s.shelf.Open(ctx, d.OwnLogID)
		require.NoError(t, err)
		last, err := book.Query(ctx, evidencebook.Filter{FromSeq: book.Size(), ToSeq: book.Size()})
		require.NoError(t, err)
		first, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: 1})
		require.NoError(t, err)
		prev, agreement := xdealv1.RefTo(last[0].Header.PayloadCommitments[0]), xdealv1.RefTo(first[0].Header.PayloadCommitments[0])
		block := xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, DealID: h.dealID,
			RecordType: typ, At: v1Now(), Seq: int64(book.Size()) + 1, Prev: &prev, AgreementRef: &agreement, Seen: xdealv1.NullOf[string]()}
		edit(&block)
		rec := xdealv1.Record{Block: block, Body: body}
		require.NoError(t, xdealv1.Check(rec))
		payload, _, err := xdealv1.Encode(rec)
		require.NoError(t, err)
		entry, err := xdealv1.BookEntry(rec, last[0].RecordID)
		require.NoError(t, err)
		appended, err := book.Append(ctx, entry)
		require.NoError(t, err)
		sealed, err := book.Sealed(ctx, appended.RecordID)
		require.NoError(t, err)
		pair, err := xdealv1.BookPair(sealed, payload, xdealv1.SignerKeys(s.shelf)...)
		require.NoError(t, err)
		data, err := json.Marshal(v1Push{Record: pair})
		require.NoError(t, err)
		file = filepath.Join(t.TempDir(), "record.json")
		require.NoError(t, os.WriteFile(file, data, 0o600))
	})
	h.buyer.act(t)
	return file
}

// A record of the other side that is not after the one it cites, or names
// another agreement, is kept, said not counted, listed in the report and
// changes no row.
func TestReceiveBookLinks(t *testing.T) {
	for _, c := range []struct {
		name, why  string
		otherPrev  bool
		isADispute bool
	}{
		{name: "another prev", why: xdealv1.NotCountedPrev, otherPrev: true},
		{name: "another agreement", why: xdealv1.NotCountedAgreement},
		{name: "a dispute for another agreement", why: xdealv1.NotCountedAgreement, isADispute: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, adj := adjudicatedDeal(t)
			other := xdealv1.RefTo(h.offer)
			typ, body := xdealv1.TypeStatement, xdealv1.Body(&xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: xdealv1.ValueNotMet}}})
			if c.isADispute {
				typ, body = xdealv1.TypeDispute, &xdealv1.DisputeBody{Kind: xdealv1.KindDispute, Row: "paid_as_agreed",
					Statements: []xdealv1.Ref{}, Adjudicator: adj.party.signer, Forum: "auto:twin"}
			}
			file := otherSidesRecord(t, h, typ, body, func(b *xdealv1.Block) {
				if c.otherPrev {
					b.Prev = &other
				} else {
					b.AgreementRef = &other
				}
			})
			assert.Equal(t, c.why, dealRun(t, "receive", file)["record"])
			assert.Equal(t, c.why, dealRun(t, "receive", file)["record"], "kept again")

			report := dealRun(t, "report", "--deal", h.dealID)["report"].(map[string]any)
			listed := report["not_counted"].([]any)
			require.Len(t, listed, 1)
			assert.Equal(t, c.why, listed[0].(map[string]any)["why"])
			assert.Len(t, listed[0].(map[string]any)["record_id"], 64)
			for _, row := range report["rows"].([]any) {
				assert.NotEqual(t, "in_dispute", row.(map[string]any)["status"])
				assert.NotEqual(t, "not_met", row.(map[string]any)["value"])
			}
		})
	}
}

// A record that does not fit and an honest one at one place of the other
// side's book stop the count at that place, as any two records at one place
// do. The report's fork_at and the words for a later record name it.
func TestBookLinksAtOnePlace(t *testing.T) {
	for _, badFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("bad first %v", badFirst), func(t *testing.T) {
			h, _ := adjudicatedDeal(t)
			h.seller.act(t)
			p, err := cli.LoadProfile("deal")
			require.NoError(t, err)
			dir := filepath.Dir(p.Connection.Database)
			saved := filepath.Join(t.TempDir(), "saved")
			copyDir(t, dir, saved)
			honest := filepath.Join(t.TempDir(), "honest.json")
			dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", honest)
			later := filepath.Join(t.TempDir(), "later.json")
			dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=cannot_tell", "--out", later)
			copyDir(t, saved, dir) // the store as it was before those statements
			other := xdealv1.RefTo(h.offer)
			bad := otherSidesRecord(t, h, xdealv1.TypeStatement,
				&xdealv1.StatementBody{Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: xdealv1.ValueNotMet}}},
				func(b *xdealv1.Block) { b.AgreementRef = &other })

			if badFirst {
				assert.Equal(t, xdealv1.NotCountedAgreement, dealRun(t, "receive", bad)["record"])
				assert.Equal(t, conflictingRecordKept, dealRun(t, "receive", honest)["record"])
			} else {
				assert.Equal(t, "kept, and counted", dealRun(t, "receive", honest)["record"])
				assert.Equal(t, xdealv1.NotCountedAgreement, dealRun(t, "receive", bad)["record"])
			}
			cp := dealRun(t, "report", "--deal", h.dealID)["report"].(map[string]any)["rests_on"].(map[string]any)["counterparty"].(map[string]any)
			assert.EqualValues(t, 2, cp["fork_at"])
			assert.EqualValues(t, 1, cp["counted"])
			assert.Equal(t, fmt.Sprintf(afterConflictKept, 2), dealRun(t, "receive", later)["record"])
		})
	}
}
