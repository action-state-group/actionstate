package deal

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/evidencebook/deal/go/rowstatus"
	"github.com/action-state-group/evidencebook/internal/plugin/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A /6 card through the command line: the deal's row has no kind, so it is
// counted in kind_not_stated, its result carries kind not_stated and, not
// yet due, stated_by none; with no return the entry's returns are empty
// (SH §15).
func TestTheV6CardCountsRowsByKind(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	card := cardFile(t, standardhistory.Derivation6, time.Date(2026, 11, 1, 9, 30, 0, 0, time.UTC))
	assert.Equal(t, standardhistory.Derivation6, card["derivation"])
	assert.Contains(t, card, "kind_not_stated")
	assert.Contains(t, card, "returns")
	withSession(t, func(s *dealSession) {
		got, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation6)
		require.NoError(t, err)
		require.Len(t, got.Deals, 1)
		d := got.Deals[0]
		require.NotNil(t, d.Returns)
		assert.Empty(t, *d.Returns)
		require.NotEmpty(t, d.Rows)
		for _, r := range d.Rows {
			assert.Equal(t, "not_stated", r.Kind)
			assert.Equal(t, "none", r.StatedBy)
		}
	})
}

// The buyer's return, sealed with `deal perform`, is on its own /6 card as a
// return the buyer recorded alone, with the condition it states; the /5 card
// of the same deal carries no returns member (SH §15.2, §14).
func TestTheV6CardCarriesTheBuyersReturn(t *testing.T) {
	h, check := buyerCommitted(t)
	out := dealRun(t, "perform", "--deal", h.dealID, "--check", check, "--act", xdealv1.ActReturnUsed, "--observed", "self",
		"--out", filepath.Join(t.TempDir(), "return.json"))
	assert.Regexp(t, "^[0-9a-f]{64}$", out["record_id"], "perform prints the record id --answers takes: %v", out)
	at := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	_ = cardFile(t, standardhistory.Derivation6, at)
	withSession(t, func(s *dealSession) {
		got, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation6)
		require.NoError(t, err)
		require.Len(t, got.Deals, 1)
		require.NotNil(t, got.Deals[0].Returns)
		require.Len(t, *got.Deals[0].Returns, 1)
		r := (*got.Deals[0].Returns)[0]
		assert.Equal(t, "buyer", r.RecordedBy)
		assert.Equal(t, "used", r.Condition)

		five, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation5)
		require.NoError(t, err)
		require.Len(t, five.Deals, 1)
		assert.Nil(t, five.Deals[0].Returns)
		assert.Empty(t, five.Deals[0].Rows[0].Kind)
	})
}

// --answers takes a record id: anything else is refused before a record is
// sealed.
func TestPerformRefusesAnAnswersThatIsNoRecordID(t *testing.T) {
	h, check := buyerCommitted(t)
	err := dealRunErr(t, "perform", "--deal", h.dealID, "--check", check, "--act", xdealv1.ActReturnUsed, "--observed", "self",
		"--answers", "not-a-record-id", "--out", filepath.Join(t.TempDir(), "return.json"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--answers must be the record_id")
}

// buyerCommitted is a deal both sides agreed to, with the buyer's intent and
// its passing commit check (the check a perform rests on), whose digest it
// returns; the buyer is acting.
func buyerCommitted(t *testing.T) (*handshakeV1, string) {
	t.Helper()
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	// Within the buyer's intent (at most 50 dollars).
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	var check string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		check = checkDigest(t, journal)
	})
	return h, check
}

func sp(s string) *string { return &s }

// returns6 takes, of each return, the records that exist as of the card's
// time: a pair whose later record is after it is the earlier side's alone, a
// return none of whose records exist yet is no result, and two sides that
// state different conditions differ (SH §15.2).
func TestReturns6AsOf(t *testing.T) {
	at := "2026-11-05T00:00:00Z"
	stamps := map[uint64]string{7: "2026-11-04T00:00:00Z"}
	side := func(cond string, tm xdealv1.StatusTime, index int, answers ...int) *xdealv1.StatusReturnSide {
		s := &xdealv1.StatusReturnSide{Condition: cond, Time: tm, Index: index}
		if len(answers) == 1 {
			s.Answers = &answers[0]
		}
		return s
	}
	known := xdealv1.KnownTime
	// The buyer's book: returns A to D. The seller's: receipts naming A, B, C
	// (after at) and D (after at), then D again with no time, and two lone
	// receipts, one after at and one whose stamp is not resolved.
	a, b := side("used", known("2026-11-02T00:00:00Z"), 0), side("unused", known("2026-11-03T00:00:00Z"), 1)
	c, d := side("used", known("2026-11-03T00:00:00Z"), 2), side("used", known("2026-11-04T00:00:00Z"), 3)
	rA, rB := side("used", xdealv1.StampTime(7), 0, 0), side("used", known("2026-11-01T00:00:00Z"), 1, 1)
	rC, rD := side("used", known("2026-11-09T00:00:00Z"), 2, 2), side("used", known("2026-11-09T00:00:00Z"), 3, 3)
	rLate, rUnresolved := side("unused", known("2026-11-09T00:00:00Z"), 4), side("unused", xdealv1.StampTime(8), 5)
	rD2 := side("unused", xdealv1.NoTime, 6, 3)
	value := []xdealv1.StatusReturn{
		{Buyer: a, Seller: rA}, {Buyer: b, Seller: rB}, {Buyer: c, Seller: rC}, {Buyer: d, Seller: rD},
		{Seller: rLate}, {Seller: rUnresolved}, {Seller: rD2},
	}
	pairA := standardhistory.Return{At: sp("2026-11-02T00:00:00Z"), RecordedBy: "both", Condition: "used"}
	pairB := standardhistory.Return{At: sp("2026-11-01T00:00:00Z"), RecordedBy: "both", Condition: "differs"}
	aloneC := standardhistory.Return{At: sp("2026-11-03T00:00:00Z"), RecordedBy: "buyer", Condition: "used"}
	// D's receipt after at does not yet exist, so D pairs with the untimed one.
	pairD := standardhistory.Return{At: sp("2026-11-04T00:00:00Z"), RecordedBy: "both", Condition: "differs"}
	unresolved := standardhistory.Return{At: nil, RecordedBy: "seller", Condition: "unused"}

	assert.Equal(t, []standardhistory.Return{pairA, pairB, aloneC, pairD, unresolved},
		returns6(value, xdealv1.RoleBuyer, at, stamps), "the buyer's book's order, then the seller's lone receipts")
	assert.Equal(t, []standardhistory.Return{pairA, pairB, unresolved, pairD, aloneC},
		returns6(value, xdealv1.RoleSeller, at, stamps), "the seller's book's order, then the buyer's lone returns")
	assert.Equal(t, []standardhistory.Return{}, returns6(nil, xdealv1.RoleBuyer, at, stamps))
}

func TestRowKind6(t *testing.T) {
	assert.Equal(t, "not_stated", rowKind6(""))
	assert.Equal(t, "delivery", rowKind6("delivery"))
}

// stated_by is whose statements a row's status rests on (SH §15.2), read as
// rowstatus reads them: the one side whose effective statement gives the
// value for waiting and uncontested; a cannot_tell, a statement after the
// card's time and a late one give none.
func TestStatedBy6(t *testing.T) {
	in := func(stmts ...rowstatus.Statement) rowstatus.Input {
		return rowstatus.Input{
			At: "2026-11-05T00:00:00Z", Parties: []string{"buyer", "seller"},
			Row:        rowstatus.Row{ID: "item_delivered", OwedBy: "seller", Due: rowstatus.Date{At: sp("2026-11-03T00:00:00Z")}, WindowEnd: rowstatus.Date{At: sp("2026-11-10T00:00:00Z")}},
			Statements: stmts,
		}
	}
	st := func(side, value, at string) rowstatus.Statement {
		return rowstatus.Statement{Side: side, Value: value, Time: sp(at)}
	}
	for _, c := range []struct {
		name string
		in   rowstatus.Input
		role string
		want string
	}{
		{"the seller's statement, held by the seller", in(st("seller", "met", "2026-11-04T00:00:00Z")), "seller", "holder"},
		{"the seller's statement, held by the buyer", in(st("seller", "met", "2026-11-04T00:00:00Z")), "buyer", "counterparty"},
		{"the buyer's cannot_tell gives no value", in(st("seller", "met", "2026-11-04T00:00:00Z"), st("buyer", "cannot_tell", "2026-11-04T01:00:00Z")), "buyer", "counterparty"},
		{"a statement after the card's time does not exist yet", in(st("seller", "met", "2026-11-04T00:00:00Z"), st("buyer", "met", "2026-11-06T00:00:00Z")), "buyer", "counterparty"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, err := rowstatus.Compute(c.in)
			require.NoError(t, err)
			require.Equal(t, rowstatus.Waiting, res.Status)
			got, err := statedBy6(c.role, c.in, res.Status)
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
	for status, want := range map[string]string{rowstatus.NotDue: "none", rowstatus.NoStatement: "none", rowstatus.Agreed: "both", rowstatus.AgreedSoFar: "both", rowstatus.NotReached: "none", rowstatus.InDispute: "both", rowstatus.InDisagreement: "both", rowstatus.Ruled: "both"} {
		got, err := statedBy6("seller", in(), status)
		require.NoError(t, err)
		assert.Equal(t, want, got, status)
	}
	// A waiting row with no side stating a value is a corrupt status value.
	_, err := statedBy6("seller", in(), rowstatus.Waiting)
	assert.Error(t, err)
}

// A /6 card of a deal whose row the holder disputes derives and checks: the
// disputed row's stated_by is both, as the /6 vectors give it, and the
// dispute carries its row's kind (SH §15.2).
func TestTheV6CardCountsADisputedRow(t *testing.T) {
	h := buyerPaidStating(t, "")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", filepath.Join(t.TempDir(), "dispute.json"))
	h.buyer.act(t)
	card := cardFile(t, standardhistory.Derivation6, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	assert.Equal(t, standardhistory.Derivation6, card["derivation"])
	withSession(t, func(s *dealSession) {
		got, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation6)
		require.NoError(t, err)
		require.Len(t, got.Deals, 1)
		d := got.Deals[0]
		require.Len(t, d.Disputes, 1)
		assert.Equal(t, "not_stated", d.Disputes[0].RowKind)
		var disputed int
		for _, r := range d.Rows {
			if r.Status == rowstatus.InDispute {
				disputed++
				assert.Equal(t, "both", r.StatedBy)
			}
		}
		assert.Equal(t, 1, disputed, "%+v", d.Rows)
	})
}

// A return recorded on both sides through `deal perform`: whichever side
// records second names the other's record_id in --answers, and each side's
// /6 card then carries one return recorded by both; the conditions differ
// when the seller found the item used and the buyer said unused (SH §15.1,
// §15.2).
func TestTheV6CardPairsAReturnAnsweredThroughPerform(t *testing.T) {
	for _, buyerFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "buyer first", false: "seller first"}[buyerFirst], func(t *testing.T) {
			h, buyerCheck := buyerCommitted(t)
			h.seller.act(t)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
			out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
			require.Equal(t, "pass", out["verdict"], "%v", out)
			var sellerCheck string
			withSession(t, func(s *dealSession) {
				journal, err := s.v1DealJournal(t.Context(), h.dealID)
				require.NoError(t, err)
				sellerCheck = checkDigest(t, journal)
			})
			buyerAct := func(answers string) (string, string) {
				h.buyer.act(t)
				file := filepath.Join(t.TempDir(), "return.json")
				args := []string{"perform", "--deal", h.dealID, "--check", buyerCheck, "--act", xdealv1.ActReturnUnused, "--observed", "self", "--out", file}
				if answers != "" {
					args = append(args, "--answers", answers)
				}
				return dealRun(t, args...)["record_id"].(string), file
			}
			sellerAct := func(answers string) (string, string) {
				h.seller.act(t)
				file := filepath.Join(t.TempDir(), "receipt.json")
				args := []string{"perform", "--deal", h.dealID, "--check", sellerCheck, "--act", xdealv1.ActReturnReceivedUsed, "--observed", "self", "--out", file}
				if answers != "" {
					args = append(args, "--answers", answers)
				}
				return dealRun(t, args...)["record_id"].(string), file
			}
			if buyerFirst {
				id, file := buyerAct("")
				h.seller.act(t)
				dealRun(t, "receive", file)
				_, file = sellerAct(id)
				h.buyer.act(t)
				dealRun(t, "receive", file)
			} else {
				id, file := sellerAct("")
				h.buyer.act(t)
				dealRun(t, "receive", file)
				_, file = buyerAct(id)
				h.seller.act(t)
				dealRun(t, "receive", file)
			}
			at := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
			for _, side := range []v1Side{h.buyer, h.seller} {
				side.act(t)
				card := cardFile(t, standardhistory.Derivation6, at)
				withSession(t, func(s *dealSession) {
					got, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation6)
					require.NoError(t, err)
					require.Len(t, got.Deals, 1)
					require.NotNil(t, got.Deals[0].Returns)
					require.Len(t, *got.Deals[0].Returns, 1, "one return, paired")
					r := (*got.Deals[0].Returns)[0]
					assert.Equal(t, "both", r.RecordedBy)
					assert.Equal(t, "differs", r.Condition)
				})
				if side == h.buyer {
					returns := card["returns"].(map[string]any)
					assert.EqualValues(t, 1, returns["of"], "%v", returns)
					assert.EqualValues(t, 1, returns["both"], "%v", returns)
					assert.EqualValues(t, 1, returns["condition_differs"], "%v", returns)
				}
				at = at.Add(2 * time.Hour)
			}
		})
	}
}
