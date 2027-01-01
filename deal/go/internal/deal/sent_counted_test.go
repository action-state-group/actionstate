// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const totalUnknownWords = "Your spending total can't be worked out, because a payment record of another deal doesn't match."

// knowsTheTotal is that dealID, read as another deal's payment would read it
// just after its last sealed send, leaves the total known.
func knowsTheTotal(t *testing.T, dealID string) {
	t.Helper()
	pinEverydayLimits(t, 50000, 80000)
	s, err := openDealSession(context.WithValue(t.Context(), v1ReceiveKey{}, true), dealProfile(t))
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	require.NotEmpty(t, s.p.RulesChecker.Command)
	records, err := s.v1JournalRecords(t.Context())
	require.NoError(t, err)
	var last time.Time
	for _, r := range records {
		if at, err := time.Parse(time.RFC3339, r.rec.Block.At); err == nil && r.rec.Block.DealID == dealID && at.After(last) {
			last = at
		}
	}
	setClock(t, frozenAt(last.Add(time.Hour)))
	// A payment check reconciles every deal before it reads the total.
	_, err = s.reconcileAllV1(t.Context())
	require.NoError(t, err)
	sent, err := s.sentLately(t.Context())
	require.NoError(t, err)
	require.Contains(t, sent, dealID)
	ids, _, err := s.totalUnknown(t.Context(), "another")
	require.NoError(t, err)
	assert.Empty(t, ids)
}

// paidThenAnother is a sent payment of one deal and a passed or approved check
// of another, each of 1000 under limits neither reaches.
func paidThenAnother(t *testing.T) (first, second string) {
	t.Helper()
	h := everydayBuyer(t)
	g := againWith(t, h)
	pinEverydayLimits(t, 50000, 80000)
	var checks []string
	for i, deal := range []string{h.dealID, g.dealID} {
		out := everydayPayCheck(t, deal, 1000+i, strings.Repeat(fmt.Sprintf("e%d", i+1), 32))
		checks = append(checks, out["check_id"].(string))
		if out["verdict"] == "pause" {
			_, err := answer(t, deal, checks[i], "Buy anyway", shownCard(t, out["card"].(string)))
			require.NoError(t, err)
		}
	}
	dealRun(t, "settle", "--deal", h.dealID, "--check", checks[0], "--sent", "--payment-ref-type", "ln.payment_hash")
	return h.dealID, g.dealID
}

// A seller added and not yet used has an empty store, which stops no payment.
func TestAnEmptySellerStoreStopsNoPayment(t *testing.T) {
	_, second := paidThenAnother(t)
	dealRun(t, "seller", "on")
	dealRun(t, "seller", "add", "Kettle")
	out := everydayPayCheck(t, second, 1001, strings.Repeat("e2", 32))
	assert.NotContains(t, fmt.Sprint(out["card"]), totalUnknownWords)
}

// The yes to an over-limit ask is a sealed record: the person's own copy has
// their words and the answer's time.
func TestTheYesToAnOverLimitAskIsInThePersonsOwnCopy(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 500, 80000)
	out := everydayPayCheck(t, h.dealID, 1000, strings.Repeat("e1", 32))
	require.Equal(t, "pause", out["verdict"])
	_, err := answer(t, h.dealID, out["check_id"].(string), "yes, over the limit", shownCard(t, out["card"].(string)))
	require.NoError(t, err)
	theYesIsSealed(t, h.dealID, "yes, over the limit")
}

// theYesIsSealed is that the person's answer is a sealed record of the deal:
// their own copy has the record, its time and their words. A History is the
// deal's book, which holds no check or answer, so it carries no words.
func theYesIsSealed(t *testing.T, dealID, words string) {
	t.Helper()
	dealRun(t, "tick", "--unless-scheduled")
	s, err := openDealSession(context.WithValue(t.Context(), v1ReceiveKey{}, true), dealProfile(t))
	require.NoError(t, err)
	events, err := s.v1Events(t.Context(), dealID)
	require.NoError(t, err)
	var said, digest, at string
	for _, se := range events {
		if se.Event.Approval != nil {
			said, digest, at = se.Event.Approval.Said, se.Digest, se.Event.At
		}
	}
	require.Equal(t, words, said)
	require.NotEmpty(t, at)
	journal, err := s.sealedJournal(t.Context())
	require.NoError(t, err)
	require.Contains(t, journal, digest)
	// The commands below take the store's writer lock.
	require.NoError(t, s.close())

	dir := t.TempDir()
	own, history := filepath.Join(dir, "own.json"), filepath.Join(dir, "history.json")
	dealRun(t, "report", "--deal", dealID, "--bundle", own)
	dealRun(t, "history", "--deal", dealID, "--to", "them", "--with-payments", "--out", history)
	raw, err := os.ReadFile(own)
	require.NoError(t, err)
	var copied struct {
		Extensions struct {
			Deal struct {
				Book struct {
					Words struct {
						Lines []struct {
							Record struct {
								Block struct {
									Type string `json:"record_type"`
									At   string `json:"at"`
								} `json:"x-deal-v1"`
							} `json:"record"`
							Openings []struct {
								Text string `json:"text"`
							} `json:"openings"`
						} `json:"lines"`
					} `json:"words"`
				} `json:"book"`
			} `json:"x-deal-v1"`
		} `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(raw, &copied))
	var answered []string
	for _, l := range copied.Extensions.Deal.Book.Words.Lines {
		for _, o := range l.Openings {
			if l.Record.Block.Type == xdealv1.TypeApproval {
				answered = append(answered, o.Text+" at "+l.Record.Block.At)
			}
		}
	}
	// A deal with an earlier answer has that one too.
	assert.Contains(t, answered, words+" at "+at)
	raw, err = os.ReadFile(history)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), words)
}

// A paid deal that matches asks nothing of another.
func TestAnHonestPaymentLeavesTheTotalKnown(t *testing.T) {
	_, second := paidThenAnother(t)
	out := everydayPayCheck(t, second, 1001, strings.Repeat("e2", 32))
	assert.NotContains(t, fmt.Sprint(out["card"]), totalUnknownWords)
}

// A person's note may hold the five things a send says. In any other bytes
// than a send commits to, it stops neither its own deal nor another.
func TestAnHonestNoteOfAPaymentsFiveFactsStopsNothing(t *testing.T) {
	for name, detail := range map[string]string{
		"check first": `{"check":"x","amount_minor":4000,"currency":"USD","ref_type":"ln.payment_hash","ref":"ab"}`,
		"spaced":      `{"amount_minor": 4000, "check": "x", "currency": "USD", "ref": "ab", "ref_type": "ln.payment_hash"}`,
	} {
		t.Run(name, func(t *testing.T) {
			first, second := paidThenAnother(t)
			note, err := json.Marshal(map[string]string{"about": "invoice", "source": "payment_sent", "detail": detail})
			require.NoError(t, err)
			dealRun(t, "note", "--deal", first, "--kind", "evidence", "--input", writeJSON(t, string(note)))
			everydayPayCheck(t, first, 100, strings.Repeat("e3", 32))
			out := everydayPayCheck(t, second, 1001, strings.Repeat("e2", 32))
			assert.NotContains(t, fmt.Sprint(out["card"]), totalUnknownWords)
		})
	}
}

// The four stores a release wrote ask nothing; "interrupted" is a write that
// stopped between the send row and its sealed record.
func TestAReleasedStoreLeavesTheTotalKnown(t *testing.T) {
	for _, name := range []string{"paid", "interrupted", "refund-buyer", "refund-seller"} {
		t.Run(name, func(t *testing.T) {
			knowsTheTotal(t, releasedStore(t, name))
		})
	}
}
