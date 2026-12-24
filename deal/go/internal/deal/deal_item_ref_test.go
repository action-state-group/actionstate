// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// itemRefSale is one seller with offers from two buyers, a pinned checker that
// passes and keeps what it was given.
type itemRefSale struct {
	seller  v1Side
	checker string
}

// buyerOffer makes a buyer's offer to the seller and has the seller receive it
// with ref (none when empty), noting its intent; it returns the deal id, the
// offer's digest and the offer's file.
func (w *itemRefSale) buyerOffer(t *testing.T, buyer v1Side, ref string) (dealID, offer, file string) {
	t.Helper()
	buyer.act(t)
	file = filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offerTo(w.seller.party.signer)), "--out", file)
	w.seller.act(t)
	args := []string{"receive", file}
	if ref != "" {
		args = append(args, "--item-ref", ref)
	}
	got := dealRun(t, args...)
	require.Equal(t, "kept, and counted", got["record"], "%v", got)
	dealID, offer = res["deal_id"].(string), res["offer"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	return dealID, offer, file
}

// commit checks the seller's commit on a deal and returns what the checker
// was given: the input's item_ref and the history's.
func (w *itemRefSale) commit(t *testing.T, dealID string) (current string, history []string) {
	t.Helper()
	w.seller.act(t)
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, v1SellerCommit))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	raw := mustRead(t, w.checker+".input")
	if dir := os.Getenv("EB_ITEM_REF_DUMP"); dir != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, strings.ReplaceAll(t.Name(), "/", "_")+".json"), raw, 0o600))
	}
	var input struct {
		ItemRef string           `json:"item_ref"`
		History []map[string]any `json:"history"`
	}
	require.NoError(t, json.Unmarshal(raw, &input))
	for _, h := range input.History {
		ref, _ := h["item_ref"].(string)
		history = append(history, ref)
	}
	return input.ItemRef, history
}

func newItemRefSale(t *testing.T) (*itemRefSale, v1Side, v1Side) {
	t.Helper()
	w := &itemRefSale{seller: newV1Side(t)}
	a, b := newV1Side(t), newV1Side(t)
	w.checker = stubChecker(t, "rules-allow", checkerPrints("allow", passFinding))
	for _, side := range []v1Side{w.seller} {
		side.act(t)
		pinChecker(t, map[string]any{"command": []string{w.checker}})
	}
	return w, a, b
}

// What the rules checker is given for a second buyer's commit, by the
// references the seller gave (evidencebook#2654).
func TestASellersItemRefReachesTheCommitCheck(t *testing.T) {
	ref := itemRefDigest("lamp-1")
	for _, tc := range []struct {
		name, first, second string
		held                bool
	}{
		{"one item, two buyers", "lamp-1", "lamp-1", true},
		{"two equal items", "lamp-1", "lamp-2", false},
		{"an earlier sale with no reference", "", "lamp-1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, a, b := newItemRefSale(t)
			first, _, _ := w.buyerOffer(t, a, tc.first)
			w.commit(t, first)
			second, _, file := w.buyerOffer(t, b, tc.second)
			current, history := w.commit(t, second)
			assert.Equal(t, itemRefDigest(tc.second), current)
			// The first buyer's accepted commit, before anything is done on it,
			// is given only when it holds this item.
			assert.Equal(t, tc.held, slices.Contains(history, ref) && current == ref, "%v", history)
			for _, h := range history {
				assert.Len(t, h, 64, "an act with no reference reads as unknown and refuses")
			}
			sent := string(mustRead(t, file))
			assert.NotContains(t, sent, tc.second)
			assert.NotContains(t, sent, current)
		})
	}
}

// With no reference for the deal, the check is as it was.
func TestASellersCommitWithNoItemRefSendsNone(t *testing.T) {
	w, a, b := newItemRefSale(t)
	first, _, _ := w.buyerOffer(t, a, "lamp-1")
	w.commit(t, first)
	second, _, _ := w.buyerOffer(t, b, "")
	current, history := w.commit(t, second)
	assert.Empty(t, current)
	for _, h := range history {
		assert.Empty(t, h)
	}
}

// An offer the seller declines, or the buyer withdraws, frees its item. A
// stored reference that cannot be read refuses a check that has one, and no
// other.
func TestAnItemRefIsFreedAndRefusesUnreadable(t *testing.T) {
	ref := itemRefDigest("lamp-1")
	for _, end := range []string{"decline", "cancel"} {
		t.Run(end, func(t *testing.T) {
			w, a, b := newItemRefSale(t)
			first, offer, _ := w.buyerOffer(t, a, "lamp-1")
			w.commit(t, first)
			second, _, _ := w.buyerOffer(t, b, "lamp-1")
			_, history := w.commit(t, second)
			require.Contains(t, history, ref)
			file := filepath.Join(t.TempDir(), end+".json")
			if end == "decline" {
				w.seller.act(t)
				dealRun(t, "offer", "decline", offer, "--out", file)
			} else {
				a.act(t)
				dealRun(t, "offer", "cancel", offer, "--out", file)
				w.seller.act(t)
				dealRun(t, "receive", file)
			}
			_, history = w.commit(t, second)
			assert.NotContains(t, history, ref)
		})
	}
	t.Run("unreadable", func(t *testing.T) {
		w, a, b := newItemRefSale(t)
		first, _, _ := w.buyerOffer(t, a, "lamp-1")
		second, _, _ := w.buyerOffer(t, b, "lamp-1")
		third, _, _ := w.buyerOffer(t, newV1Side(t), "")
		w.seller.act(t)
		withSession(t, func(s *dealSession) {
			_, err := s.db.ExecContext(t.Context(), `UPDATE deal_item_refs SET ref='torn' WHERE deal_id=?`, first)
			require.NoError(t, err)
		})
		assert.Contains(t, v1Err(t, "check", "--deal", second, "--input", writeJSON(t, v1SellerCommit)), "cannot be read")
		current, _ := w.commit(t, third)
		assert.Empty(t, current)
	})
}

// A reference is set once, and an act on the approved commit does not take its
// acceptance out of the history.
func TestAnItemRefCannotBeChangedAndItsAcceptanceStays(t *testing.T) {
	w, a, b := newItemRefSale(t)
	first, _, file := w.buyerOffer(t, a, "lamp-1")
	assert.Contains(t, v1Err(t, "receive", file, "--item-ref", "lamp-2"), "cannot be changed")
	dealRun(t, "receive", file, "--item-ref", "lamp-1")
	w.commit(t, first)
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), first)
		require.NoError(t, err)
		approval := events[len(events)-1]
		require.NotNil(t, approval.Event.Approval)
		_, err = s.storeV1(t.Context(), first, s.v1LocalStep(first, events, dealEvent{Kind: "act", Act: &dealAct{Action: "commit", AuthorizedBy: approval.CapsuleID}}, approval.Event.At, strings.Repeat("ab", 32)))
		require.NoError(t, err)
		record, err := s.acceptedCommitRecord(t.Context(), first)
		require.NoError(t, err)
		require.NotNil(t, record)
	})
	second, _, _ := w.buyerOffer(t, b, "lamp-1")
	_, history := w.commit(t, second)
	assert.Contains(t, history, itemRefDigest("lamp-1"))
}

func TestItemRefGoesOnlyWithTheSellersSide(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	seller.act(t)
	assert.Contains(t, v1Err(t, "offer", "--input", writeJSON(t, offerTo(buyer.party.signer)), "--item-ref", "lamp-1", "--out", filepath.Join(t.TempDir(), "o.json")), "role seller")
	buyer.act(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	offer := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["offer"].(string)
	decline := filepath.Join(t.TempDir(), "cancel.json")
	dealRun(t, "offer", "cancel", offer, "--out", decline)
	seller.act(t)
	assert.Contains(t, v1Err(t, "receive", decline, "--item-ref", "lamp-1"), "a buyer's offer")
}

// The seller's counter-offer keeps its reference, and its chain names the
// offer it counters, so that offer's acceptance does not stand against it.
func TestASellersCounterOfferIsTheSameRenegotiation(t *testing.T) {
	w, a, b := newItemRefSale(t)
	first, offer, _ := w.buyerOffer(t, a, "lamp-1")
	other, _, _ := w.buyerOffer(t, b, "lamp-1")
	w.seller.act(t)
	counter := strings.Replace(offerTo(a.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)
	file := filepath.Join(t.TempDir(), "counter.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, counter), "--counter-to", offer, "--item-ref", "lamp-1", "--out", file)
	sent := string(mustRead(t, file))
	assert.NotContains(t, sent, "lamp-1")
	assert.NotContains(t, sent, itemRefDigest("lamp-1"))
	withSession(t, func(s *dealSession) {
		refs, err := s.itemRefs(t.Context())
		require.NoError(t, err)
		deal := res["deal_id"].(string)
		assert.Equal(t, itemRefDigest("lamp-1"), refs[deal])
		chain, err := s.counterChain(t.Context(), deal)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{first: true}, chain, "not %s, another buyer's", other)
	})
}
