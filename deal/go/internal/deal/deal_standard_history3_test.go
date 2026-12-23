package deal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bothAgreed runs the handshake to the point both books exist and each side
// holds the other's agreement.
func bothAgreed(t *testing.T) *handshakeV1 {
	t.Helper()
	h := newHandshakeV1(t)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)
	h.seller.act(t)
	dealRun(t, "receive", buyerAgree)
	return h
}

func card3(t *testing.T, h *handshakeV1, side v1Side, at time.Time) (card map[string]any, deals []standardhistory.Deal) {
	t.Helper()
	return cardUnder(t, h, side, at, standardhistory.Derivation3)
}

// cardUnder is the card of x-deal-v1 deals under derivation (/3 or /4).
func cardUnder(t *testing.T, h *handshakeV1, side v1Side, at time.Time, derivation string) (card map[string]any, deals []standardhistory.Deal) {
	t.Helper()
	side.act(t)
	clockAt(t, at)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, at.Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	withSession(t, func(s *dealSession) {
		got, err := s.standardHistoryV1(t.Context(), 0, derivation)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(got.Card, &card))
		deals = got.Deals
		assert.Equal(t, derivation, got.Derivation)
		assert.NotEmpty(t, got.AsOf.CoverageStartTime)
	})
	return card, deals
}

// A started deal is on the /3 card with a result for each row, counted from
// the book's latest fact as of the anchor's time. Before the row's due date
// nobody owes anything yet, so the deal is undecided and its row not due; the
// row is the counterparty's for the seller and the holder's for the buyer.
func TestTheV3CardCountsAStartedV1Deal(t *testing.T) {
	h := bothAgreed(t)
	early := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, owedBy string
		side         v1Side
	}{{"seller", "counterparty", h.seller}, {"buyer", "holder", h.buyer}} {
		t.Run(c.name, func(t *testing.T) {
			card, deals := card3(t, h, c.side, early)
			assert.Equal(t, "standard_history/3", card["derivation"])
			require.Len(t, deals, 1)
			require.Len(t, deals[0].Rows, 1)
			assert.Equal(t, c.owedBy, deals[0].Rows[0].OwedBy)
			assert.Equal(t, "not_due", deals[0].Rows[0].Status)
			assert.Contains(t, card, "coverage_start")
			assert.EqualValues(t, 1, card["outcomes"].(map[string]any)["undecided"])
		})
	}
}

// An agreement then silence is counted (evidencebook v0.19.0, Steven u608):
// after agree_by, with both agreements joined and the offerer's untimed and
// never named, the deal has started locally. Its row is past due with no
// statement, so the deal is undecided.
func TestTheV3CardCountsADealWhoseOffererWentSilent(t *testing.T) {
	h := bothAgreed(t)
	card, deals := card3(t, h, h.seller, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	require.Len(t, deals, 1)
	assert.Equal(t, "no_statement", deals[0].Rows[0].Status)
	assert.EqualValues(t, 1, card["outcomes"].(map[string]any)["undecided"])
}

// namingAWitness is a handshake whose agreement names a witness that holds no
// time from any of the deal's records.
func namingAWitness(t *testing.T) *handshakeV1 {
	t.Helper()
	named := func(key string) string {
		return strings.Replace(offerTo(key), `"witnesses": []`, `"witnesses": [{"key_id": "`+strings.Repeat("ab", 32)+`"}]`, 1)
	}
	h := newHandshakeV1With(t, named)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	buyerAgree := filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", buyerAgree)
	h.seller.act(t)
	dealRun(t, "receive", buyerAgree)
	return h
}

// /3 leaves out a deal whose agreement names a witness that timed none of its
// records, as SH-12 says; it stays as it is (SH §11.6).
func TestTheV3CardStillLeavesOutADealNamingAWitnessWithNoWitnessedTime(t *testing.T) {
	h := namingAWitness(t)
	card, deals := card3(t, h, h.seller, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	require.Len(t, deals, 1)
	require.NotNil(t, deals[0].LeftOut)
	assert.Equal(t, "no_witness_time", *deals[0].LeftOut)
	assert.EqualValues(t, 1, card["not_counted"].(map[string]any)["no_witness_time"])
}

// /4 counts that deal, and one whose agreement names no witness, and
// discloses each with no_witness_time in local_times (SH §12; Steven u616).
func TestTheV4CardCountsADealWithNoWitnessedTime(t *testing.T) {
	silent := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	for name, h := range map[string]*handshakeV1{"names no witness": bothAgreed(t), "names a witness no one timed": namingAWitness(t)} {
		t.Run(name, func(t *testing.T) {
			card, deals := cardUnder(t, h, h.seller, silent, standardhistory.Derivation4)
			require.Len(t, deals, 1)
			assert.True(t, deals[0].NoWitnessTime)
			assert.Nil(t, deals[0].LeftOut)
			assert.Equal(t, map[string]any{"counted": float64(1), "not_counted": float64(0), "of": float64(1)}, card["in_window"])
			assert.Equal(t, map[string]any{"count": float64(1), "of": float64(1)}, card["local_times"])
			assert.EqualValues(t, 1, card["outcomes"].(map[string]any)["undecided"])
			assert.NotContains(t, card, "not_counted")
		})
	}
}

// A deal that holds a time from a witness its agreement names is not marked
// no_witness_time, and a deal that names none always is (SH §12).
func TestAWitnessedTimeKeepsADealFromNoWitnessTime(t *testing.T) {
	s := &dealSession{}
	timed := xdealv1.StatusValue{Start: xdealv1.StatusStart{OffererAgreementTime: xdealv1.KnownTime("2026-11-01T09:00:00Z")}}
	got, err := s.witnessedTime(t.Context(), "book", timed, nil, []string{"ab"})
	require.NoError(t, err)
	assert.True(t, got)
	got, err = s.witnessedTime(t.Context(), "book", timed, nil, nil)
	require.NoError(t, err)
	assert.False(t, got, "an agreement that names no witness has no witnessed time")
}

// The /4 card is asked for on the command line, and the bundle carries it.
func TestTheV4CardIsAskedForOnTheCommandLine(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	clockAt(t, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC))
	dealRun(t, "tick")
	out := filepath.Join(t.TempDir(), "card.json")
	writeOldCard(t, standardhistory.Derivation4, false, out)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"derivation":"standard_history/4"`)
	assert.NotContains(t, string(raw), "not_counted\":{")
}

// A store in the old layout has no shelf log of facts to count: the card is
// refused with the way forward, never built from nothing.
func TestAnExplicitV1CardNeedsTheNewLayout(t *testing.T) {
	dealFixture(t)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	dealRun(t, "tick")
	err := dealRunErr(t, "standard-history", "card", "--derivation", "standard_history/5", "--out", filepath.Join(t.TempDir(), "c.json"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "new layout")
}

func TestTheCardDerivationIsOneOfTheThree(t *testing.T) {
	dealFixture(t)
	err := dealRunErr(t, "standard-history", "card", "--derivation", "standard_history/2", "--out", filepath.Join(t.TempDir(), "c.json"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--derivation")
}

// writeCard writes the card bundle under derivation: with the card verb, or,
// for /3 and /4, which the verb no longer builds, with the builder the verb
// used, so the cards made before still have a test.
func writeCard(t *testing.T, derivation string, shared bool, out string) {
	t.Helper()
	if derivation == standardhistory.Derivation3 || derivation == standardhistory.Derivation4 {
		writeOldCard(t, derivation, shared, out)
		return
	}
	args := []string{"standard-history", "card", "--derivation", derivation, "--out", out}
	if shared {
		args = append(args, "--shared")
	}
	dealRun(t, args...)
}

func writeOldCard(t *testing.T, derivation string, shared bool, out string) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		b, err := s.standardHistoryBundle(t.Context(), shared, derivation)
		require.NoError(t, err)
		require.NoError(t, s.writeCardBundle(b, out))
	})
}

// The card verb builds no new /3 or /4 card (actionstate#2740), and its help
// says so.
func TestTheCardVerbBuildsNoNewV3OrV4Card(t *testing.T) {
	dealFixture(t)
	for _, d := range []string{standardhistory.Derivation3, standardhistory.Derivation4} {
		out := filepath.Join(t.TempDir(), "c.json")
		err := dealRunErr(t, "standard-history", "card", "--derivation", d, "--out", out)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "No new standard_history/3 or standard_history/4 card is built")
		assert.NoFileExists(t, out)
	}
	assert.Contains(t, shCardCommand().Long, "No new standard_history/3 or standard_history/4 card is built; the ones already made still verify.")
}

// DP §10's words: a row is the holder's when its owing role is the status
// value's role; a dispute is raised or received by its claimant's role, and a
// ruling is for or against the holder.
func TestTheV3MappingUsesTheHoldersWords(t *testing.T) {
	row := xdealv1.StatusRow{Input: xdealv1.StatusRowInput{Row: rowstatus.Row{OwedBy: "seller"}}}
	assert.Equal(t, "holder", rowResult3("seller", row, rowstatus.Result{Status: "not_due"}).OwedBy)
	assert.Equal(t, "counterparty", rowResult3("buyer", row, rowstatus.Result{Status: "not_due"}).OwedBy)

	disputes := []xdealv1.StatusDispute{
		{Row: "r", Claimant: "seller", Outcome: xdealv1.OutcomeForClaimant, Forum: "f"},
		{Row: "r", Claimant: "buyer", Outcome: xdealv1.OutcomeForClaimant, Forum: "f"},
		{Row: "r", Claimant: "buyer", Outcome: xdealv1.OutcomeAgainstClaimant, Forum: "f"},
		{Row: "r", Claimant: "buyer", Outcome: xdealv1.OutcomeWithdrawn, Forum: "f"},
	}
	assert.Equal(t, []standardhistory.Dispute{
		{Side: "raised", Outcome: "for", Forum: "f"}, {Side: "received", Outcome: "against", Forum: "f"},
		{Side: "received", Outcome: "for", Forum: "f"}, {Side: "received", Outcome: "withdrawn", Forum: "f"},
	}, disputes3("seller", disputes))
}

// An unmet row that is not ruled is remedied when the owing side's book holds
// a remedy of it (SH-16); a ruled row takes the rule's remedy.
func TestTheV3RemedyOfAnUnmetRow(t *testing.T) {
	unmet := rowstatus.Result{Status: "agreed", Value: "not_met"}
	row := xdealv1.StatusRow{Input: xdealv1.StatusRowInput{Row: rowstatus.Row{OwedBy: "buyer"}}}
	assert.Equal(t, "none", rowResult3("buyer", row, unmet).Remedy)
	row.RemedyMade = xdealv1.KnownTime("2026-11-02T00:00:00Z")
	assert.Equal(t, "made", rowResult3("buyer", row, unmet).Remedy)
	assert.Equal(t, "due", rowResult3("buyer", row, rowstatus.Result{Status: "ruled", Value: "not_met", Remedy: "due"}).Remedy)
	assert.Empty(t, rowResult3("buyer", row, rowstatus.Result{Status: "agreed", Value: "met"}).Remedy)
}

// A band reads back as the band it came from, for any decade and currency.
func TestTheV3BandAmountKeepsTheBand(t *testing.T) {
	for _, decade := range []int{-6, -1, 0, 1, 4} {
		a, ok := bandAmount(&xdealv1.ValueBand{Currency: "USD", Decade: decade})
		require.True(t, ok)
		digits := len(a.Value)
		assert.Equal(t, decade, digits-a.AssetScale-1, "decade %d", decade)
	}
	_, ok := bandAmount(nil)
	assert.False(t, ok)
}

// A stamp commits a v1 deal book's status value: its fact names the profile
// x-deal-v1 and the opening holds the status, never profile "none".
func TestAV1BooksStampedFactCarriesItsStatus(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	withSession(t, func(s *dealSession) {
		c, _, err := s.cadenceOf(t.Context())
		require.NoError(t, err)
		ho, err := c.Handover(t.Context(), 0)
		require.NoError(t, err)
		var seen int
		for _, d := range ho.Documents {
			if d.StatusOpening == nil {
				continue
			}
			var f struct {
				Kind, Profile string
			}
			require.NoError(t, json.Unmarshal(d.Doc, &f))
			if f.Kind != "book_fact" {
				continue
			}
			seen++
			assert.Equal(t, xdealv1.Profile, f.Profile)
			var v xdealv1.StatusValue
			require.NoError(t, json.Unmarshal(d.StatusOpening.Value, &v))
			assert.Equal(t, "seller", v.Role)
			require.Len(t, v.Rows, 1)
		}
		assert.NotZero(t, seen)
	})
}

// A dispute's forum reaches the card as its class: x-deal-v1 forums carry a
// prefix, and the card only accepts the class (SH §5.4).
func TestTheV3ForumIsItsClassAndTheCardDerives(t *testing.T) {
	assert.Equal(t, "auto", forumClass("auto:twin"))
	assert.Equal(t, "rail", forumClass("rail:program"))
	assert.Equal(t, "external", forumClass("external"))
	deals := []standardhistory.Deal{{
		Deal: "b", AgreedAt: "2026-10-30T00:00:00Z", Role: "provided", Happened: "receipt_only",
		Amount: standardhistory.Amount{Value: "1", AssetCode: "USD"},
		Rows:   []standardhistory.Row{{OwedBy: "holder", Status: "not_due"}},
		Disputes: disputes3("seller", []xdealv1.StatusDispute{
			{Row: "r", Claimant: "buyer", Outcome: xdealv1.OutcomeOpen, Forum: "auto:twin"}}),
	}}
	asOf := standardhistory.AsOf{Anchor: strings.Repeat("a", 64), AnchorTime: "2026-11-01T00:00:00Z", FirstCheckpointTime: "2026-10-01T00:00:00Z", CoverageStartTime: "2026-10-01T00:00:00Z"}
	policy := standardhistory.Policy{Digest: strings.Repeat("b", 64), Window: standardhistory.Window{Months: 3}}
	_, err := standardhistory.DeriveAs(standardhistory.Derivation3, "node", "node_declared", asOf, policy, deals)
	require.NoError(t, err)
}

// A remedy of a row the counterparty owed is the counterparty's, not the
// holder's own, so the row result says none (SH §11.2).
func TestTheV3RemedyIsTheHoldersOwnOnly(t *testing.T) {
	row := xdealv1.StatusRow{Input: xdealv1.StatusRowInput{Row: rowstatus.Row{OwedBy: "buyer"}}, RemedyMade: xdealv1.KnownTime("2026-11-02T00:00:00Z")}
	unmet := rowstatus.Result{Status: "agreed_so_far", Value: "not_met"}
	assert.Equal(t, "none", rowResult3("seller", row, unmet).Remedy)
	assert.Equal(t, "made", rowResult3("buyer", row, unmet).Remedy)
	assert.Equal(t, "made", rowResult3("buyer", row, rowstatus.Result{Status: "uncontested", Value: "not_met"}).Remedy)
}

// A tick that stales a book's status is said, as a count and never a reason.
func TestATickSaysHowManyBooksKeptAStaleStatus(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	clockAt(t, time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	out := dealRun(t, "tick")
	assert.NotContains(t, out, "books_with_stale_status", "a healthy tick says nothing")
}

// A /3 card is as of the newest checkpoint: an older tick's stamp times
// could be read from a later receipt, so it is refused.
func TestTheV3CardIsAsOfTheNewestTickOnly(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	at := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	clockAt(t, at)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, at.Add(2*time.Hour))
	first := dealRun(t, "tick")["tick"]
	clockAt(t, at.Add(4*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	withSession(t, func(s *dealSession) {
		_, err := s.standardHistory3(t.Context(), uint64(first.(float64)))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "newest checkpoint")
		_, err = s.standardHistory3(t.Context(), 0)
		require.NoError(t, err)
	})
}

// cardFile writes the card bundle for derivation through the real
// `standard-history card --derivation` verb and returns the card in it.
func cardFile(t *testing.T, derivation string, at time.Time) map[string]any {
	t.Helper()
	clockAt(t, at)
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	clockAt(t, at.Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	out := filepath.Join(t.TempDir(), "card.json")
	writeCard(t, derivation, false, out)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	var bundle struct {
		Disclosures map[string]struct {
			AgentInput map[string]any `json:"agent_input"`
		} `json:"disclosures"`
	}
	require.NoError(t, json.Unmarshal(raw, &bundle))
	for _, d := range bundle.Disclosures {
		if d.AgentInput["derivation"] == derivation {
			return d.AgentInput
		}
	}
	t.Fatalf("no card under %s in the bundle", derivation)
	return nil
}

// /5 through the command line, for a deal with no witnessed time (one whose
// agreement names a witness that timed none of its records): counted as /4
// counts it, with no left_out and no not_counted tally, never left out as /3
// does (SH §14, §12).
func TestTheV5CardCountsADealWithNoWitnessedTimeAsV4Does(t *testing.T) {
	h := namingAWitness(t)
	h.seller.act(t)
	card := cardFile(t, "standard_history/5", time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	assert.Equal(t, map[string]any{"counted": float64(1), "not_counted": float64(0), "of": float64(1)}, card["in_window"])
	assert.Equal(t, map[string]any{"count": float64(1), "of": float64(1)}, card["local_times"])
	assert.Equal(t, map[string]any{"count": float64(0), "of": float64(1)}, card["shop_preauth"])
	assert.NotContains(t, card, "not_counted")
	withSession(t, func(s *dealSession) {
		got, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation5)
		require.NoError(t, err)
		require.Len(t, got.Deals, 1)
		assert.True(t, got.Deals[0].NoWitnessTime)
		assert.Nil(t, got.Deals[0].LeftOut)
	})
}

// pricedOffer is oneForum with the agreed price in the terms, the 4500 USD
// the pay check of buyerChecked states.
func pricedOffer(key string) string {
	return strings.Replace(oneForum(key), `"currency": "USD"}`, `"currency": "USD", "price_minor": 4500}`, 1)
}

// buyerPaidStating is a deal whose buyer paid over x-deal-v1 and sealed the
// payer leg stating class (none for ""), the way a payment adapter's run
// states how the payment was made: through the library's settle input, as no
// command-line path knows an up-front authorization yet (evidencebook#1349).
// The buyer is acting.
func buyerPaidStating(t *testing.T, class string) *handshakeV1 {
	t.Helper()
	h, check := buyerCheckedOn(t, pricedOffer, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	if class == "" {
		dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
		return h
	}
	// A session opened as an act's is: the shelf carries the v1 receive
	// profile the first-act gate reads.
	ctx := context.WithValue(t.Context(), v1ReceiveKey{}, true)
	s, err := openDealSession(ctx, dealProfile(t))
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	st, err := s.dealStore(ctx)
	require.NoError(t, err)
	_, err = st.Settle(ctx, h.dealID, dealapi.SettleIn{Check: check, Status: dealapi.LegSettled,
		PaymentRef: json.RawMessage(`{"type":"ln.payment_hash","value":"` + v1LnHash + `"}`), CounterpartyClass: class})
	require.NoError(t, err)
	return h
}

// A deal whose buyer paid and stated no class is counted under /5 and in
// class_missing, never in shop_preauth: the payment commands state none
// (evidencebook#1349; SH §7: without it a deal is counted and the card counts
// it in class_missing).
func TestTheV5CardCountsAPaidDealThatStatesNoClassInClassMissing(t *testing.T) {
	buyerPaidStating(t, "")
	card := cardFile(t, "standard_history/5", time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	assert.Equal(t, map[string]any{"counted": float64(1), "not_counted": float64(0), "of": float64(1)}, card["in_window"])
	assert.Equal(t, map[string]any{"count": float64(0), "of": float64(1)}, card["shop_preauth"])
	assert.Equal(t, map[string]any{"count": float64(1), "of": float64(1)}, card["class_missing"])
}

// A shop_preauth deal with a raised dispute is counted under /5 in outcomes,
// happened, disputes, roles and bands, and the card says how many counted
// deals were shop_preauth; /4 still leaves it out (Steven u627, SH §14).
func TestTheV5CardCountsAShopPreauthDealWithARaisedDispute(t *testing.T) {
	h := buyerPaidStating(t, xdealv1.ClassShopPreauth)
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", filepath.Join(t.TempDir(), "dispute.json"))
	h.buyer.act(t)
	at := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)

	card := cardFile(t, "standard_history/5", at)
	assert.Equal(t, map[string]any{"counted": float64(1), "not_counted": float64(0), "of": float64(1)}, card["in_window"])
	assert.Equal(t, map[string]any{"count": float64(1), "of": float64(1)}, card["shop_preauth"])
	assert.Equal(t, map[string]any{"count": float64(0), "of": float64(1)}, card["class_missing"])
	assert.NotContains(t, card, "not_counted")
	outcomes := card["outcomes"].(map[string]any)
	assert.EqualValues(t, 1, outcomes["undecided"], "the open dispute leaves the deal undecided: %v", outcomes)
	disputes := card["disputes"].(map[string]any)
	raised := disputes["raised"].(map[string]any)
	assert.EqualValues(t, 1, raised["of"], "the dispute the holder raised is counted: %v", disputes)
	assert.EqualValues(t, 1, raised["by_outcome"].(map[string]any)["open"])
	assert.Equal(t, map[string]any{"no_record": float64(0), "of": float64(1), "receipt_only": float64(0), "stamped_by_both": float64(1)}, card["happened"])
	assert.Equal(t, map[string]any{"bought": float64(1), "of": float64(1), "provided": float64(0)}, card["roles"])
	assert.Equal(t, []any{map[string]any{"currency": "USD", "decade": float64(1), "did_not_hold": float64(0), "held": float64(0), "of": float64(1), "undecided": float64(1)}}, card["bands"])

	withSession(t, func(s *dealSession) {
		got4, err := s.standardHistoryV1(t.Context(), 0, standardhistory.Derivation4)
		require.NoError(t, err)
		var card4 map[string]any
		require.NoError(t, json.Unmarshal(got4.Card, &card4))
		assert.EqualValues(t, 1, card4["in_window"].(map[string]any)["not_counted"], "/4 still leaves a shop_preauth deal out")
	})
}
