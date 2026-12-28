package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// offerFromSeller is an offer a seller sends the buyer under the buyer's key.
func offerFromSeller(t *testing.T, seller v1Side, buyerKey string) (file, dealID string) {
	t.Helper()
	seller.act(t)
	file = filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(buyerKey)), "--out", file)
	return file, sent["deal_id"].(string)
}

// keyFor is the key the buyer gives the seller called name.
func keyFor(t *testing.T, buyer v1Side, name string) string {
	t.Helper()
	buyer.act(t)
	return dealRun(t, "seller", "add", name)["public_key"].(string)
}

// actionstate#3567: a turned-on profile keeps each seller in a store of its
// own, and a known name with another key is the person's to settle.
func TestEachSellerHasAStore(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	assert.ErrorContains(t, dealRunErr(t, "seller", "add", "Alder"), "keeps one store")
	dealRun(t, "seller", "on")
	alderKey := dealRun(t, "seller", "add", "Alder")["public_key"].(string)
	kestrelKey := dealRun(t, "seller", "add", "Kestrel")["public_key"].(string)
	assert.NotEqual(t, alderKey, kestrelKey)
	assert.NotContains(t, []string{alderKey, kestrelKey}, buyer.party.signer)

	a, aDeal := offerFromSeller(t, alder, alderKey)
	k, kDeal := offerFromSeller(t, kestrel, kestrelKey)
	buyer.act(t)
	assert.ErrorContains(t, dealRunErr(t, "receive", a), "give --with NAME")
	dealRun(t, "receive", a, "--with", "Alder")
	// The key Alder signs with, offered under another name, is refused.
	a2, _ := offerFromSeller(t, alder, alderKey)
	buyer.act(t)
	assert.ErrorContains(t, dealRunErr(t, "receive", a2, "--with", "Kestrel"), `signed by the key of "Alder"`)
	dealRun(t, "receive", k, "--with", "Kestrel")

	// A known name with another key: refused, showing no key of ours.
	other := newV1Side(t)
	o, _ := offerFromSeller(t, other, alderKey)
	buyer.act(t)
	err := dealRunErr(t, "receive", o, "--with", "Alder")
	require.ErrorContains(t, err, "another key than the one kept for that seller")
	for _, ours := range []string{alderKey, kestrelKey, buyer.party.signer} {
		assert.NotContains(t, err.Error(), ours)
	}
	// The person says it is the same seller's new key.
	dealRun(t, "receive", o, "--with", "Alder", "--new-key")

	// Both deals are listed, and --deal finds a deal's store.
	listed := dealRunRaw(t, "list", "--json")
	assert.Contains(t, listed, aDeal)
	assert.Contains(t, listed, kDeal)
	dealRun(t, "note", "--deal", kDeal, "--kind", "intent", "--opening", writeJSON(t, v1Opening), "--input", writeJSON(t, `{"verbatim":"a lamp","party_role":"seller"}`))
}

// The other answer: a new seller under another name.
func TestAKnownNameWithAnotherKeyCanBeANewSeller(t *testing.T) {
	alder, other, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	key := dealRun(t, "seller", "add", "Alder")["public_key"].(string)
	a, _ := offerFromSeller(t, alder, key)
	o, oDeal := offerFromSeller(t, other, key)
	buyer.act(t)
	dealRun(t, "receive", a, "--with", "Alder")
	require.Error(t, dealRunErr(t, "receive", o, "--with", "Alder"))
	// The offer is to Alder's key, so no other seller's store could agree it:
	// it is refused with the way on.
	assert.Contains(t, v1Err(t, "receive", o, "--with", "Alder Two"), "Give Alder Two the key")
	assert.NotContains(t, dealRunRaw(t, "list", "--json"), oDeal)
}

func TestWithIsForATurnedOnProfile(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	a, _ := offerFromSeller(t, alder, buyer.party.signer)
	buyer.act(t)
	assert.ErrorContains(t, dealRunErr(t, "receive", a, "--with", "Alder"), "`deal seller on`")
}

// agreeWith is a deal of the buyer's with seller, agreed by both, in the store
// the buyer keeps for name.
func agreeWith(t *testing.T, buyer, seller v1Side, name string) (dealID string) {
	t.Helper()
	buyer.act(t)
	offer := filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, "offer", "--with", name, "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", offer)
	dealID = sent["deal_id"].(string)
	seller.act(t)
	dealRun(t, "receive", offer)
	agreement := filepath.Join(t.TempDir(), "agreement.json")
	dealRun(t, "agree", sent["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", agreement)
	buyer.act(t)
	dealRun(t, "receive", agreement, "--with", name)
	dealRun(t, "agree", sent["offer"].(string), "--admit", sealAdmitIn(t, name), "--out", filepath.Join(t.TempDir(), "own.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	return dealID
}

func paySeller(t *testing.T, dealID string) map[string]any {
	t.Helper()
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))
}

// buyFrom is a purchase of the buyer's from seller, paid, in the store the
// buyer keeps for name.
func buyFrom(t *testing.T, buyer, seller v1Side, name string) (dealID string) {
	t.Helper()
	dealID = agreeWith(t, buyer, seller, name)
	out := paySeller(t, dealID)
	require.Equal(t, "pass", out["verdict"], "%v", out)
	dealRun(t, "settle", "--deal", dealID, "--check", out["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	return dealID
}

// sealAdmitIn is sealAdmit in the store kept for name, where `deal admit`
// on its offer seals it.
func sealAdmitIn(t *testing.T, name string) string {
	t.Helper()
	nonce, err := xdealv1.NewNonce()
	require.NoError(t, err)
	payload, digest, err := xdealv1.Encode(xdealv1.Record{
		Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, RecordType: xdealv1.TypeAdmit, At: v1Now()},
		Body: xdealv1.AdmitBody{Outcome: "GO", Tier: "standard", Rows: []string{"paid_as_agreed"}, Asks: []xdealv1.Ref{},
			PackDigest: strings.Repeat("a", 64), CardDigest: xdealv1.Some(strings.Repeat("b", 64)), Answers: []xdealv1.Ref{}, Nonce: nonce},
	})
	require.NoError(t, err)
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), name)
		require.NoError(t, err)
		require.NotNil(t, st)
		_, _, err = st.shelf.SealSent(t.Context(), evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}}, "admit/sent")
		require.NoError(t, err)
	})
	return digest
}

// A limit over a period holds over every seller's store together, and a store
// that cannot be read leaves the history incomplete, never short.
func TestTheRulesHistoryReadsEverySellersStore(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	buyFrom(t, buyer, kestrel, "Kestrel")
	history := func() (int, bool) {
		var n int
		var complete bool
		withSession(t, func(s *dealSession) {
			got, scope, err := s.rulesHistory(t.Context())
			require.NoError(t, err)
			n, complete = len(got), scope.Complete
		})
		return n, complete
	}
	n, complete := history()
	assert.Equal(t, 2, n, "one payment in each seller's store")
	assert.True(t, complete)

	// One tick run ticks every store, each on its own log.
	ticked := dealRun(t, "tick", "--now")
	require.Len(t, ticked["sellers"], 2, "%v", ticked)

	var database string
	withSession(t, func(s *dealSession) {
		stores, err := s.profileStores(t.Context())
		require.NoError(t, err)
		require.Len(t, stores, 3)
		database = stores[1].p.Connection.Database
		// The seller's records name its own operator, never the profile.
		for _, st := range stores[1:] {
			assert.NotEqual(t, s.p.Name, st.operator())
		}
		assert.NotEqual(t, stores[1].operator(), stores[2].operator())
	})
	require.NoError(t, os.WriteFile(database, []byte("not a database"), 0o600))
	n, complete = history()
	assert.Equal(t, 1, n)
	assert.False(t, complete, "what a store that cannot be read holds is unknown")
}

// actionstate#3567's acceptance line: a limit over seven days that neither
// seller's purchase exceeds alone, and both together do, asks.
func TestASevenDayLimitHoldsOverBothSellers(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	// Pinned after the first purchase, which the rules would ask about anyway
	// as the first with a shop.
	pinEverydayLimits(t, 5000, 8000)
	second := agreeWith(t, buyer, kestrel, "Kestrel")
	out := paySeller(t, second)
	assert.Equal(t, "pause", out["verdict"], "%v", out)
	assertCaps(t, out, "7d", "fail", 8000, 9000)
	// The shop was paid in Alder's store: a rule that reads who was paid
	// before knows it from any of them.
	assert.NotContains(t, fmt.Sprint(out["differences"]), "no earlier payment to this merchant")
}

// Two payments that both passed before either left: the second send is checked
// again against what every seller's store holds by then, and refused.
func TestASecondSendIsHeldToWhatAnotherSellersStoreSent(t *testing.T) {
	alder, kestrel, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	buyFrom(t, buyer, kestrel, "Kestrel")
	// Room for one more purchase of 4500 beside the 9000 paid, not two.
	pinEverydayLimits(t, 5000, 14000)
	first := agreeWith(t, buyer, alder, "Alder")
	second := agreeWith(t, buyer, kestrel, "Kestrel")
	checks := map[string]string{}
	for _, deal := range []string{first, second} {
		out := paySeller(t, deal)
		// The same shop and amount as before makes the rules ask; the limit
		// is not among what they ask about, and the person says yes.
		assert.NotContains(t, fmt.Sprint(out["differences"]), "r05-spending-limits")
		checks[deal] = out["check_id"].(string)
		dealRun(t, "note", "--deal", deal, "--kind", "approval", "--check", checks[deal], "--choice", "proceed", "--shown-card", shownCardFile(t, out["card"].(string)))
	}
	dealRun(t, "settle", "--deal", first, "--check", checks[first], "--sent", "--payment-ref-type", "ln.payment_hash")
	refused := v1Err(t, "settle", "--deal", second, "--check", checks[second], "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, refused, "r05-spending-limits")
}

// An offer is cancelled or declined, and a copy of the deal received, in the
// store that holds it.
func TestAnOfferIsAnsweredInTheStoreThatHoldsIt(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	// The key the buyer gives Alder: the one their offers are sent to.
	toAlder := dealRun(t, "seller", "add", "Alder")["public_key"].(string)

	// Their own offer, written for Alder, withdrawn.
	sent := dealRun(t, "offer", "--with", "Alder", "--input", writeJSON(t, offerTo(alder.party.signer)), "--out", filepath.Join(t.TempDir(), "offer.json"))
	out := dealRun(t, "offer", "cancel", sent["offer"].(string), "--out", filepath.Join(t.TempDir(), "cancel.json"))
	assert.NotEmpty(t, out)

	// An offer of Alder's, declined.
	alder.act(t)
	theirs := filepath.Join(t.TempDir(), "theirs.json")
	made := dealRun(t, "offer", "--input", writeJSON(t, offerTo(toAlder)), "--out", theirs)
	buyer.act(t)
	dealRun(t, "receive", theirs, "--with", "Alder")
	declined := dealRun(t, "offer", "decline", made["offer"].(string), "--out", filepath.Join(t.TempDir(), "decline.json"))
	assert.Equal(t, made["offer"], declined["declined"])

	// A copy of a deal from Alder's side.
	dealID := buyFrom(t, buyer, alder, "Alder")
	alder.act(t)
	cp := filepath.Join(t.TempDir(), "copy.json")
	clockAt(t, cli.Clock().Add(72*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", cp)
	buyer.act(t)
	got := dealRun(t, "receive", cp)
	for _, row := range got["records"].([]any) {
		assert.NotContains(t, row.(map[string]any), "refused", "%v", got)
	}
}

// The three answers to a refused offer each put the deal in the store the
// person said: another seller's new one, the known seller's with its new key,
// or the store of the name the key is already known under.
func TestARefusedOfferLandsInTheStoreThePersonNames(t *testing.T) {
	alder, other, buyer := newV1Side(t), newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	alderKey, eastKey := keyFor(t, buyer, "Alder"), keyFor(t, buyer, "Alder East")
	offerFrom := func(seller v1Side, to string) (string, string) {
		file, dealID := offerFromSeller(t, seller, to)
		buyer.act(t)
		return file, dealID
	}
	// storeOf is the name of the seller whose store holds the deal.
	storeOf := func(dealID string) (name string) {
		withSession(t, func(s *dealSession) {
			st, err := s.storeOfDeal(t.Context(), dealID)
			require.NoError(t, err)
			name = st.label
		})
		return name
	}
	first, firstID := offerFrom(alder, alderKey)
	dealRun(t, "receive", first, "--with", "Alder")
	// The same file again under another seller's name is refused.
	assert.Contains(t, v1Err(t, "receive", first, "--with", "Alder East"), "already holds deal")
	require.Equal(t, "Alder", storeOf(firstID))

	// Another seller under a known name: run again with a new name.
	file, dealID := offerFrom(other, eastKey)
	v1Err(t, "receive", file, "--with", "Alder")
	dealRun(t, "receive", file, "--with", "Alder East")
	assert.Equal(t, "Alder East", storeOf(dealID))

	// A key known under another name: the name it is known under.
	file, dealID = offerFrom(other, eastKey)
	v1Err(t, "receive", file, "--with", "Birch")
	dealRun(t, "receive", file, "--with", "Alder East")
	assert.Equal(t, "Alder East", storeOf(dealID))

	// The same seller with a new key: --new-key, into the same store.
	renewed := newV1Side(t)
	buyer.act(t)
	file, dealID = offerFrom(renewed, alderKey)
	v1Err(t, "receive", file, "--with", "Alder")
	dealRun(t, "receive", file, "--with", "Alder", "--new-key")
	assert.Equal(t, "Alder", storeOf(dealID))
}

// A seller's store that is gone, or the secret the sellers' keys come from, is
// a loss to restore: nothing is made again empty, and nothing reads as unspent.
func TestALostSellerStoreIsNeverMadeAgain(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	buyFrom(t, buyer, alder, "Alder")
	var database, root string
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Alder")
		require.NoError(t, err)
		database, root = st.p.Connection.Database, filepath.Join(s.storeDir(), sellersRootFile)
		// The history hands the checker no other store's signature.
		history, _, err := s.rulesHistory(t.Context())
		require.NoError(t, err)
		require.Len(t, history, 1)
		assert.NotContains(t, history[0].(map[string]any), "signature")
	})
	require.NoError(t, os.Remove(database))
	withSession(t, func(s *dealSession) {
		_, scope, err := s.rulesHistory(t.Context())
		require.NoError(t, err)
		assert.False(t, scope.Complete)
	})
	_, err := os.Stat(database)
	assert.ErrorIs(t, err, os.ErrNotExist, "not made again")
	require.NoError(t, os.Remove(root))
	assert.Contains(t, v1Err(t, "seller", "add", "Birch"), "restore it from a backup")
}

// A key is a seller's once their offer is kept, or the person's offer to them
// is sealed; an offer written to a key another name has is refused.
func TestASellersKeyIsKeptOnlyFromWhatWasKept(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	send := func(name string, extra ...string) []string {
		return append([]string{"offer", "--with", name, "--input", writeJSON(t, offerTo(alder.party.signer)), "--out", filepath.Join(t.TempDir(), "o.json")}, extra...)
	}
	dealRun(t, send("Alder")...)
	assert.Contains(t, v1Err(t, send("Birch")...), `signed by the key of "Alder"`)

	// An offer of theirs that is refused (it names no key) records none.
	alder.act(t)
	refused := filepath.Join(t.TempDir(), "open.json")
	dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(offerTo(alder.party.signer), `"`+alder.party.signer+`"`, "null", 1)), "--out", refused)
	buyer.act(t)
	v1Err(t, "receive", refused, "--with", "Cedar")
	withSession(t, func(s *dealSession) {
		st, err := s.namedSeller(t.Context(), "Cedar")
		require.NoError(t, err)
		if st != nil {
			keys, err := st.sellerKeys()
			require.NoError(t, err)
			assert.Empty(t, keys)
		}
	})
}

// An offer addressed to the profile's general key is not received into a
// seller's store, where it could never be agreed; `seller add` of a seller
// already there prints their key again and makes nothing.
func TestAnOfferToTheGeneralKeyIsNotReceived(t *testing.T) {
	alder, buyer := newV1Side(t), newV1Side(t)
	buyer.act(t)
	dealRun(t, "seller", "on")
	file, dealID := offerFromSeller(t, alder, buyer.party.signer)
	buyer.act(t)
	refused := v1Err(t, "receive", file, "--with", "Alder")
	assert.Contains(t, refused, "This offer is addressed to your general key, not to the key made for Alder.")
	key := keyFor(t, buyer, "Alder")
	assert.Equal(t, key, keyFor(t, buyer, "Alder"))
	withSession(t, func(s *dealSession) {
		stores, err := s.profileStores(t.Context())
		require.NoError(t, err)
		require.Len(t, stores, 2, "one seller, made once")
		held, err := stores[1].holdsDeal(t.Context(), dealID)
		require.NoError(t, err)
		assert.False(t, held)
		keys, err := stores[1].sellerKeys()
		require.NoError(t, err)
		assert.Empty(t, keys, "a refused offer records no key")
	})
	file, dealID = offerFromSeller(t, alder, key)
	buyer.act(t)
	dealRun(t, "receive", file, "--with", "Alder")
}
