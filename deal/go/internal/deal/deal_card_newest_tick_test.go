package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cardDealsAtNewestTick is how many deals the holder's card counts at the newest finished tick, with no tick cut first:
// what a page draws when the demo's own checkpoint is not newer than the deal's last step (evidencebook#2597).
func cardDealsAtNewestTick(t *testing.T, derivation string) int {
	t.Helper()
	var n int
	withSession(t, func(s *dealSession) {
		got, err := s.standardHistoryV1(t.Context(), 0, derivation)
		require.NoError(t, err)
		var card map[string]any
		require.NoError(t, json.Unmarshal(got.Card, &card))
		n = len(got.Deals)
	})
	return n
}

// Neither suspect for evidencebook#2597 holds. A deal whose counterpart agreement is held but whose own agreement is
// not yet written is no entry (xdealv1.Start step 4), which is right; and `deal agree` cuts its own checkpoint, so the card
// as of the newest tick already counts a deal the instant its holder has agreed: a card cut "at an older tick than the
// agreement" does not exist. A deal missing from a card cut after the holder's agreement is therefore not explained by
// either, and the next step is the miss's own data (examples/ard card-miss-report.py).
func TestTheBuyersCardCountsTheDealAtTheTickItsOwnAgreementCuts(t *testing.T) {
	const derivation = standardhistory.Derivation6
	h := newHandshakeV1(t)
	h.buyer.act(t)
	at := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	clockAt(t, at)
	dealRun(t, "standard-history", "declare", "--holder-kind", "person")
	dealRun(t, "receive", h.sellerAgree)

	// Suspect 2: the counterpart's agreement is held, the holder's own is not yet.
	clockAt(t, at.Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.Equal(t, 0, cardDealsAtNewestTick(t, derivation), "holding the acceptor's agreement alone starts no deal for its offerer")

	// Suspect 1: the holder agrees, and no tick is cut by the test: the card as of the newest tick counts the deal at once.
	clockAt(t, at.Add(2*time.Hour))
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)
	assert.Equal(t, 1, cardDealsAtNewestTick(t, derivation), "`deal agree` cuts a checkpoint, so the newest tick already covers the agreement")
}

// flakyStatus is the cadence's status provider failing the next fail asks the way a book that changes while it is read
// does (xdealv1 Status: ErrBusy "kept changing while it was read"), and counting every ask.
type flakyStatus struct {
	*xdealv1.StatusProvider
	fail, asks *int
}

func (f flakyStatus) BookValues(ctx context.Context, in evidencebook.StatusInput) (string, evidencebook.LinkValue, json.RawMessage, bool, error) {
	*f.asks++
	if *f.fail > 0 {
		*f.fail--
		return "", evidencebook.LinkValue{}, nil, false, fmt.Errorf("%w: status: book %s kept changing while it was read", evidencebook.ErrBusy, in.LogID)
	}
	return f.StatusProvider.BookValues(ctx, in)
}

// failStatus makes the next n status asks of a cadence fail; it returns the count of asks made. Retries are set for the test.
func failStatus(t *testing.T, n, retries int) (asks *int) {
	t.Helper()
	fail, asked := n, 0
	oldStatus, oldRetries, oldWait := cadenceStatus, dealapi.StampRetries, dealapi.StampRetryWait
	cadenceStatus = func(p *xdealv1.StatusProvider) evidencebook.BookStatusProvider {
		return flakyStatus{StatusProvider: p, fail: &fail, asks: &asked}
	}
	dealapi.StampRetries, dealapi.StampRetryWait = retries, 0
	t.Cleanup(func() { cadenceStatus, dealapi.StampRetries, dealapi.StampRetryWait = oldStatus, oldRetries, oldWait })
	return &asked
}

// sellerAwaitingTheBuyersAgreement is the seller's side of a deal at the point the card has seen its book but not started it
// (the offerer's agreement is not held yet), after a tick: the buyer's agreement then arrives with no stamp of its own. It
// returns the handshake, the buyer's agreement file and the clock.
func sellerAwaitingTheBuyersAgreement(t *testing.T) (*handshakeV1, string, *time.Time) {
	t.Helper()
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)
	h.seller.act(t)
	now := clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.Equal(t, 0, cardDealsAtNewestTick(t, standardhistory.Derivation6), "the offerer's agreement is not held: no deal has started")
	return h, buyerAgree, now
}

func cardVerb(t *testing.T) map[string]any {
	t.Helper()
	return dealRun(t, "standard-history", "card", "--derivation", standardhistory.Derivation6, "--out", filepath.Join(t.TempDir(), "card.json"))
}

// A book whose status is read while another record arrives for it is left without a fact by the stamp; `deal tick --now`, which
// the demo's checkpoint wait calls, takes the tick again, so the deal that the arriving agreement starts is on the card cut
// right after (evidencebook#2597). Without the retry the card said "all met" with the deal missing until the next stamp.
func TestTickNowTakesTheTickAgainWhileTheDealBookWasChanging(t *testing.T) {
	h, buyerAgree, now := sellerAwaitingTheBuyersAgreement(t)
	dealRun(t, "receive", buyerAgree)
	asks := failStatus(t, 1, 3)
	*now = now.Add(time.Hour)
	out := dealRun(t, "tick", "--now")
	assert.Equal(t, 2, *asks, "the first ask failed and the one retry read the book")
	assert.EqualValues(t, 1, out["status_retries"])
	assert.NotContains(t, out, "books_with_stale_status")
	assert.Equal(t, 1, cardDealsAtNewestTick(t, standardhistory.Derivation6), "the retried stamp states the book: the deal is on the card")
	assert.NotContains(t, cardVerb(t), "deals_not_stated")
	_ = h
}

// A book that stays busy is tried a bounded number of times; the tick's JSON keeps saying how many books are left, the deal
// is not on the card, and the card verb names it in its own output (never in the card). The next stamp that can read the book
// states it.
func TestADealBookThatStaysBusyIsRetriedBoundedlyAndTheCardVerbNamesWhatItLeftOut(t *testing.T) {
	h, buyerAgree, now := sellerAwaitingTheBuyersAgreement(t)
	dealRun(t, "receive", buyerAgree)
	asks := failStatus(t, 100, 3)
	*now = now.Add(time.Hour)
	start := time.Now()
	out := dealRun(t, "tick", "--now")
	assert.Equal(t, 4, *asks, "one stamp and three retries, no more")
	assert.Less(t, time.Since(start), 20*time.Second, "the retry is short")
	assert.EqualValues(t, 3, out["status_retries"])
	assert.EqualValues(t, 1, out["books_with_stale_status"])
	assert.Equal(t, 0, cardDealsAtNewestTick(t, standardhistory.Derivation6), "the deal's fact is the old one: not started")
	verb := cardVerb(t)
	require.Contains(t, verb, "deals_not_stated")
	assert.Equal(t, []any{h.dealID}, verb["deals_not_stated"])

	failStatus(t, 0, 3) // the book is readable again at the next stamp
	*now = now.Add(time.Hour)
	assert.NotContains(t, dealRun(t, "tick", "--now"), "books_with_stale_status")
	assert.Equal(t, 1, cardDealsAtNewestTick(t, standardhistory.Derivation6))
	assert.NotContains(t, cardVerb(t), "deals_not_stated")
}

// With nothing missing the card verb says nothing about it.
func TestTheCardVerbSaysNothingOfMissingDealsWhenTheTickStatesEveryDeal(t *testing.T) {
	_, buyerAgree, now := sellerAwaitingTheBuyersAgreement(t)
	dealRun(t, "receive", buyerAgree)
	*now = now.Add(time.Hour)
	dealRun(t, "tick", "--now")
	assert.Equal(t, 1, cardDealsAtNewestTick(t, standardhistory.Derivation6))
	assert.NotContains(t, cardVerb(t), "deals_not_stated")
}

// A deal the card already counts is named too when the newest stamp kept its book without a new fact: the card then shows it as
// of an older moment, which is not what the holder's own records say.
func TestADealTheCardCountsIsNamedWhenTheNewestStampKeptItsOldFact(t *testing.T) {
	h, buyerAgree, now := sellerAwaitingTheBuyersAgreement(t)
	dealRun(t, "receive", buyerAgree)
	*now = now.Add(time.Hour)
	dealRun(t, "tick", "--now")
	require.Equal(t, 1, cardDealsAtNewestTick(t, standardhistory.Derivation6))
	failStatus(t, 100, 1)
	*now = now.Add(time.Hour)
	dealRun(t, "tick", "--now")
	assert.Equal(t, 1, cardDealsAtNewestTick(t, standardhistory.Derivation6), "the card still counts the deal, from its old fact")
	verb := cardVerb(t)
	assert.Equal(t, []any{h.dealID}, verb["deals_maybe_stale"])
	assert.NotContains(t, verb, "deals_not_stated", "the card lists the deal: it is not missing")
}

// A deal not started (the counterpart's agreement is not held) is in neither list, even when its stamp kept it without a fact.
func TestADealNotStartedIsNamedInNeitherList(t *testing.T) {
	_, _, now := sellerAwaitingTheBuyersAgreement(t)
	failStatus(t, 100, 1)
	*now = now.Add(time.Hour)
	dealRun(t, "tick", "--now")
	verb := cardVerb(t)
	assert.NotContains(t, verb, "deals_not_stated")
	assert.NotContains(t, verb, "deals_maybe_stale")
}

// A deal the card lists as left out (not counted) is in neither list either, whatever its stamp kept: /3 leaves out a deal
// naming a witness that timed none of its records.
func TestADealTheCardListsAsLeftOutIsNamedInNeitherList(t *testing.T) {
	h := namingAWitness(t)
	at := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	card3(t, h, h.seller, at)
	failStatus(t, 100, 1)
	clockAt(t, at.Add(3*time.Hour))
	dealRun(t, "tick", "--now")
	withSession(t, func(s *dealSession) {
		// The builder the card verb used: only /3 leaves a deal out.
		_, err := s.standardHistoryBundle(t.Context(), false, standardhistory.Derivation3)
		require.NoError(t, err)
		assert.Empty(t, s.cardNotStated)
		assert.Empty(t, s.cardMaybeStale)
	})
}
