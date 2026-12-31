// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	emitartifact "github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// retailOffer is a buyer's x-deal-v1 offer to a shop that keeps no records
// of its own, at price minor units of USD.
func retailOffer(price int64) string {
	in := strings.Replace(v1OfferInput, `"terms": {"item": "lamp", "currency": "USD"}`, fmt.Sprintf(`"terms": {"item": "lamp", "price_minor": %d, "currency": "USD"}`, price), 1)
	return strings.Replace(in, `"amount_minor": 6000`, fmt.Sprintf(`"amount_minor": %d`, price), 1)
}

// packDeal is a buyer's deal with the Kettle Shop opened with a card
// payment recorded as refundable and a limit of limit minor units (none at
// 0), ready for `deal admit --pack`.
func packDeal(t *testing.T, price, limit int64, opening string) string {
	t.Helper()
	res := dealRun(t, "offer", "--input", writeJSON(t, retailOffer(price)), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	intent := `{"verbatim":"buy the lamp"}`
	if limit > 0 {
		intent = fmt.Sprintf(`{"verbatim":"buy the lamp, at most %d cents","max_total_minor":%d}`, limit, limit)
	}
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, intent), "--opening", writeJSON(t, opening))
	return dealID
}

// approvedRetail is a buyer's profile whose person approved the retail pack.
func approvedRetail(t *testing.T) contractKeys {
	t.Helper()
	newV1Side(t)
	keys := pinApprover(t)
	out, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, out)
	return keys
}

func admitPackArgs(dealID string, t *testing.T, more ...string) []string {
	return append([]string{"--profile", "deal", "deal", "admit", "--deal", dealID, "--pack", retailPackPath(t)}, more...)
}

func admissionEvents(t *testing.T, dealID string) []dealAdmission {
	t.Helper()
	var out []dealAdmission
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		for _, e := range events {
			if e.Event.Kind == "admission" {
				out = append(out, *e.Event.Admission)
			}
		}
	})
	return out
}

func admitOf(t *testing.T, digest string) *xdealv1.AdmitBody {
	t.Helper()
	var body *xdealv1.AdmitBody
	withSession(t, func(s *dealSession) {
		rec, held, err := s.journalRecord(t.Context(), digest)
		require.NoError(t, err)
		require.True(t, held, "the journal holds the admit")
		body = rec.Body.(*xdealv1.AdmitBody)
	})
	return body
}

// A first order with no card, within the person's limit, paid by a
// refundable card: GO, sealed with card_digest null, and kept with the deal.
func TestARetailFirstOrderWithNoCardIsAdmitted(t *testing.T) {
	keys := approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	res := dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Equal(t, "GO", res["verdict"])
	assert.Equal(t, false, res["card_received"])
	admit := res["admit"].(string)
	body := admitOf(t, admit)
	assert.Equal(t, retailPacks["asg/admission_retail/1.0.0"], body.PackDigest)
	assert.Nil(t, body.CardDigest.V, "no card was received")

	evs := admissionEvents(t, dealID)
	require.Len(t, evs, 1)
	assert.Equal(t, admit, evs[0].AdmitDigest)
	var in map[string]any
	require.NoError(t, json.Unmarshal(evs[0].Inputs, &in))
	assert.Equal(t, "40.00", in["amount"])
	assert.Equal(t, map[string]any{"amount": "50.00", "currency": "USD"}, in["buyer_limit"])
	assert.Equal(t, map[string]any{"rail": "card", "refundable": true}, in["payment"])

	// Again: the same digest, nothing new.
	again := dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Equal(t, admit, again["admit"])
	assert.Len(t, admissionEvents(t, dealID), 1)

	// The agreement cites the retail admit and the intent whose limit was
	// read; another intent is refused.
	offer := offerOf(t, dealID)
	assert.Contains(t, v1Err(t, "agree", offer, "--intent", strings.Repeat("e", 64)), "not the intent whose limit the retail rules read")
	// A withdrawal stops a deal not yet agreed; the approval again does
	// not revive the old one's admission.
	dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
	assert.Contains(t, v1Err(t, "agree", offer), "withdrew the retail rules")
	again2, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, again2)
	assert.Contains(t, v1Err(t, "agree", offer), "withdrew the retail rules")
	fresh := packDeal(t, 4000, 5000, v1Opening)
	freshAdmit := dealRun(t, "admit", "--deal", fresh, "--pack", retailPackPath(t))["admit"].(string)
	agreed := dealRun(t, "agree", offerOf(t, fresh), "--admit", freshAdmit, "--out", filepath.Join(t.TempDir(), "agreement.json"))
	assert.NotEmpty(t, agreed["agreement"], "%v", agreed)
}

func TestARetailOrderTheRulesDoNotAdmitSealsNoAdmit(t *testing.T) {
	for name, tc := range map[string]struct {
		price, limit int64
		opening      string
		verdict      string
	}{
		"over the limit":           {6000, 5000, v1Opening, "LIMIT"},
		"no limit stated":          {4000, 0, v1Opening, "LIMIT"},
		"not refundable at $10":    {4000, 5000, strings.Replace(v1Opening, `"refundable": true`, `"refundable": false`, 1), "LIMIT"},
		"lightning at $10 or more": {4000, 5000, strings.Replace(v1Opening, `"rail": "card"`, `"rail": "lightning"`, 1), "LIMIT"},
	} {
		t.Run(name, func(t *testing.T) {
			approvedRetail(t)
			dealID := packDeal(t, tc.price, tc.limit, tc.opening)
			out, err := invoke(t, "", admitPackArgs(dealID, t)...)
			require.ErrorIs(t, err, evidencecli.ErrRefused, out)
			assert.Contains(t, out, `"verdict":"`+tc.verdict+`"`)
			evs := admissionEvents(t, dealID)
			require.Len(t, evs, 1, "every evaluation is kept")
			assert.Empty(t, evs[0].AdmitDigest)
		})
	}
}

func TestARetailOrderUnderTenDollarsNeedsNoRefundableCard(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 900, 5000, strings.Replace(v1Opening, `"rail": "card"`, `"rail": "lightning"`, 1))
	res := dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Equal(t, "GO", res["verdict"])
}

func TestARetailAdmitRefusals(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	assert.Contains(t, strings.Join(admitErrs(t, dealID), "\n"), "has not approved")

	out, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, out)
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--input", "x.json", "--card", "x.json"), "for a decision under --pack")
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t), "--card", ""), "--card is the file")
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t), "--card-anchor", "x.json"), "give both")
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t), "--input", "x.json"), "give one")

	free := packDeal(t, 0, 5000, v1Opening)
	assert.Contains(t, v1Err(t, "admit", "--deal", free, "--pack", retailPackPath(t)), "states no price")

	noShop := packDeal(t, 4000, 5000, `{"type": "purchase", "who": {"name": "Kettle Shop"}, "recourse": {"rail": "card", "refundable": true}}`)
	assert.Contains(t, v1Err(t, "admit", "--deal", noShop, "--pack", retailPackPath(t)), "names the shop by no identifier")
}

// offerOf is the deal's offer digest.
func offerOf(t *testing.T, dealID string) string {
	t.Helper()
	var offer string
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		offer = d.OfferDigest
	})
	return offer
}

func admitErrs(t *testing.T, dealID string) []string {
	t.Helper()
	_, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.Error(t, err)
	return []string{err.Error()}
}

// A shop on the deny list is refused (NO), and a deny list that cannot be
// read admits nothing (Sherlock2's condition for PR 3).
func TestTheDenyListRefusesAShop(t *testing.T) {
	approvedRetail(t)
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	dealID := packDeal(t, 4000, 5000, v1Opening)
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"NO"`)
}

// Any one identity the deny entry and the opening share is a match: naming
// one more identity in the opening does not get a denied shop past the list
// (Sherlock2's cases on PR 2606).
func TestTheDenyListMatchesAnyOneSharedIdentity(t *testing.T) {
	opening := func(extra string) string {
		return strings.Replace(v1Opening, `"domain": "kettle.example"`, `"domain": "kettle.example"`+extra, 1)
	}
	for _, c := range []struct {
		name    string
		deny    []string
		opening string
	}{
		{"domain, same domain", []string{"--domain", "kettle.example"}, opening("")},
		{"domain, same domain and an email", []string{"--domain", "kettle.example"}, opening(`, "email": "orders@kettle.example"`)},
		{"domain and email, same domain", []string{"--domain", "kettle.example", "--email", "orders@kettle.example"}, opening("")},
		{"domain and email, same domain and a phone", []string{"--domain", "kettle.example", "--email", "orders@kettle.example"}, opening(`, "phone": "+15555550100"`)},
		{"email, another domain and the email", []string{"--email", "orders@kettle.example"}, strings.Replace(v1Opening, `"domain": "kettle.example"`, `"domain": "kettle-outlet.example", "email": "orders@kettle.example"`, 1)},
	} {
		t.Run(c.name, func(t *testing.T) {
			approvedRetail(t)
			dealRun(t, append([]string{"pack", "deny"}, c.deny...)...)
			dealID := packDeal(t, 4000, 5000, c.opening)
			out, err := invoke(t, "", admitPackArgs(dealID, t)...)
			require.ErrorIs(t, err, evidencecli.ErrRefused, out)
			assert.Contains(t, out, `"verdict":"NO"`)
		})
	}
	// A shop that shares no identity is not on the list.
	approvedRetail(t)
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	other := packDeal(t, 4000, 5000, strings.Replace(v1Opening, `"domain": "kettle.example"`, `"domain": "lamp.example"`, 1))
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", other, "--pack", retailPackPath(t))["verdict"])
}

func TestAnUnreadableDenyListAdmitsNothing(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	orig := readPackEntries
	t.Cleanup(func() { readPackEntries = orig })
	readPackEntries = func(*dealSession, context.Context, evidencecli.Checker) ([]packEntry, error) {
		return nil, errors.New("the check log cannot be read, so your retail approvals and deny list are unknown: disk error")
	}
	_, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "deny list are unknown")
	assert.Empty(t, admissionEvents(t, dealID), "nothing evaluated")
}

// An --input output under a retail pack is refused: only --pack decides.
func TestDealAdmitInputRefusesARetailOutput(t *testing.T) {
	h := receivedOffer(t)
	retail := retailPacks["asg/admission_retail/1.0.0"]
	input := engineOutput(t, "GO", true, func(out map[string]any) {
		out["pack"] = map[string]any{"id": "asg/admission_retail/1.0.0", "digest": retail}
		out["admit"].(map[string]any)["pack_digest"] = retail
	})
	assert.Contains(t, v1Err(t, "admit", "--deal", h.dealID, "--input", input), "run `deal admit --deal ID --pack PACK` instead")
}

// A run stopped after its admission event is finished from the event: the
// same digest, never a second evaluation; once the approval it ran under is
// withdrawn, nothing is sealed.
func TestAStoppedRetailAdmitIsFinishedFromItsEvent(t *testing.T) {
	for _, withdraw := range []bool{false, true} {
		t.Run(fmt.Sprintf("withdrawn=%v", withdraw), func(t *testing.T) {
			approvedRetail(t)
			dealID := packDeal(t, 4000, 5000, v1Opening)
			orig := admissionStored
			admissionStored = func() error { return errors.New("stopped") }
			_, err := invoke(t, "", admitPackArgs(dealID, t)...)
			admissionStored = orig
			require.Error(t, err)
			evs := admissionEvents(t, dealID)
			require.Len(t, evs, 1)
			withSession(t, func(s *dealSession) {
				_, held, err := s.journalRecord(t.Context(), evs[0].AdmitDigest)
				require.NoError(t, err)
				assert.False(t, held, "the stop came before the seal")
			})
			if withdraw {
				dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
				_, err := invoke(t, "", admitPackArgs(dealID, t)...)
				require.ErrorIs(t, err, evidencecli.ErrRefused)
				assert.Contains(t, err.Error(), "was withdrawn")
				withSession(t, func(s *dealSession) {
					_, held, err := s.journalRecord(t.Context(), evs[0].AdmitDigest)
					require.NoError(t, err)
					assert.False(t, held, "nothing sealed")
				})
				return
			}
			res := dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
			assert.Equal(t, evs[0].AdmitDigest, res["admit"])
			assert.Len(t, admissionEvents(t, dealID), 1, "not evaluated again")
		})
	}
}

// The person's own book with the shop, end to end: an earlier deal with the
// shop whose adjudicator ruled finally against the shop decides NO, and once
// that ruling is older than the pack's 180 days it no longer counts.
func TestAnAdverseRulingInTheOwnBookRefusesTheShop(t *testing.T) {
	h, adj := adjudicatedDeal(t)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	keys := pinApprover(t)
	out, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, out)
	dispute := filepath.Join(t.TempDir(), "dispute.json")
	dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
	buyerCopy := adjudicatorCopy(t, h.buyer, h.dealID)
	sellerCopy := adjudicatorCopy(t, h.seller, h.dealID)
	adj.act(t)
	rulingFile := filepath.Join(t.TempDir(), "ruling.json")
	dealRun(t, "ruling", "--deal", h.dealID, "--row", "paid_as_agreed", "--value", "met", "--against", "seller", "--offer", h.offerFile, "--final",
		"--dispute", dispute, "--copy", buyerCopy, "--copy", sellerCopy, "--out", rulingFile)
	h.buyer.act(t)
	dealRun(t, "receive", rulingFile)
	clockAt(t, evidencecli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	dealID := packDeal(t, 4000, 5000, v1Opening)
	out, err = invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"NO"`)
	evs := admissionEvents(t, dealID)
	require.Len(t, evs, 1)
	var in struct {
		Own retailOwn `json:"own"`
	}
	require.NoError(t, json.Unmarshal(evs[0].Inputs, &in))
	assert.Equal(t, int64(1), in.Own.Exchanges)
	require.Len(t, in.Own.Verdicts, 1)
	v := in.Own.Verdicts[0]
	assert.True(t, v.Adverse && v.Final, "%+v", v)
	assert.Equal(t, adj.party.signer, v.Adjudicator)
	assert.NotEmpty(t, v.At)

	// An opening that names one more identity of the same shop is the same
	// shop.
	withEmail := strings.Replace(v1Opening, `"domain": "kettle.example"`, `"domain": "kettle.example", "email": "orders@kettle.example"`, 1)
	again := packDeal(t, 4000, 5000, withEmail)
	out, err = invoke(t, "", admitPackArgs(again, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"NO"`, "an added email does not get past the ruling")

	// 181 days on, the ruling is outside the window.
	clockAt(t, evidencecli.Clock().Add(181*24*time.Hour))
	later := packDeal(t, 4000, 5000, v1Opening)
	res := dealRun(t, "admit", "--deal", later, "--pack", retailPackPath(t))
	assert.Equal(t, "GO", res["verdict"])
}

// A deal whose two books disagree on a row is a conflicting deal: LIMIT.
func TestAConflictingDealWithTheShopLimits(t *testing.T) {
	approvedRetail(t)
	earlier := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", earlier, "--input", engineOutput(t, "GO", true, nil))
	dealRun(t, "agree", offerOf(t, earlier), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	orig := v1ListSnapshot
	t.Cleanup(func() { v1ListSnapshot = orig })
	v1ListSnapshot = func(context.Context, *xdealv1.StatusProvider, string, xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
		return xdealv1.ReportSnapshot{Report: xdealv1.Report{Rows: []xdealv1.ReportRow{{ID: "paid_as_agreed", Status: rowstatus.InDisagreement}}}}, nil
	}
	dealID := packDeal(t, 4000, 5000, v1Opening)
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"LIMIT"`)
	assert.Contains(t, out, `no-conflicting-deal`)
}

// An own book that cannot be computed admits nothing: it is unknown, never
// empty.
func TestAnUnreadableOwnBookAdmitsNothing(t *testing.T) {
	approvedRetail(t)
	earlier := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", earlier, "--input", engineOutput(t, "GO", true, nil))
	dealRun(t, "agree", offerOf(t, earlier), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	orig := v1ListSnapshot
	t.Cleanup(func() { v1ListSnapshot = orig })
	v1ListSnapshot = func(context.Context, *xdealv1.StatusProvider, string, xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
		return xdealv1.ReportSnapshot{}, errors.New("corrupt book")
	}
	dealID := packDeal(t, 4000, 5000, v1Opening)
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t)), "your own records with this shop cannot be read")
	assert.Empty(t, admissionEvents(t, dealID))
}

// A second order from a shop right after the first, before the first one's
// book is checkpointed, waits: the person is told when to ask again, nothing is
// sealed, and the same command decides the order once the checkpoint is there.
func TestASecondOrderBeforeTheFirstsCheckpointSaysToWait(t *testing.T) {
	approvedRetail(t)
	earlier := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", earlier, "--input", engineOutput(t, "GO", true, nil))
	dealRun(t, "agree", offerOf(t, earlier), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	orig := v1ListSnapshot
	t.Cleanup(func() { v1ListSnapshot = orig })
	v1ListSnapshot = func(_ context.Context, _ *xdealv1.StatusProvider, log string, _ xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
		return xdealv1.ReportSnapshot{}, errors.New("xdealv1: report: book " + log + " has no checkpoint at its size 2; a stamp checkpoints it")
	}
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "tick", "--now")
	var due time.Time
	withSession(t, func(s *dealSession) {
		last, ok, err := s.newestTick(t.Context())
		require.NoError(t, err)
		require.True(t, ok)
		due = last.DueNext
	})
	at := due.Add(-150 * time.Second)
	old := evidencecli.Clock
	t.Cleanup(func() { evidencecli.Clock = old })
	evidencecli.Clock = func() time.Time { return at }
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrInput, out)
	assert.Contains(t, err.Error(), earlier)
	assert.Contains(t, err.Error(), "the next cadence tick, due "+due.UTC().Format(time.RFC3339))
	assert.Contains(t, out, "The next checkpoint is due in about 3 minutes; ask me again after it.")
	assert.Contains(t, out, "Nothing was ordered or paid this time.")
	assert.NotContains(t, out, "Something went wrong")
	assert.NotContains(t, out, "Something in the request")
	assert.Empty(t, admissionEvents(t, dealID))

	// A whole minute left is said as it is, not rounded up.
	at = due.Add(-time.Minute)
	out, err = invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrInput, out)
	assert.Contains(t, out, "due in about 1 minute; ask me again after it.")

	// A schedule that cannot be read is not said to have stopped.
	withSession(t, func(s *dealSession) {
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		err := s.waitingOrder(gone, &v1Deal{DealID: dealID}, errors.New("no checkpoint"))
		var r *rulesRefusal
		require.ErrorAs(t, err, &r)
		assert.Contains(t, r.reason, "due within about 5 minutes; ask me again after it.")
		assert.NotContains(t, r.reason, "running")
		assert.NotContains(t, err.Error(), "setup.md")

		// The money sentence follows refusedOrder's rule: after the agreement
		// only that nothing was paid, and neither when the steps cannot be read.
		require.ErrorAs(t, s.waitingOrder(t.Context(), &v1Deal{DealID: earlier, OwnAgreementID: "x"}, errors.New("no checkpoint")), &r)
		assert.Contains(t, r.reason, " Nothing was paid this time.")
		assert.NotContains(t, r.reason, "ordered")
		require.ErrorAs(t, s.waitingOrder(gone, &v1Deal{DealID: earlier, OwnAgreementID: "x"}, errors.New("no checkpoint")), &r)
		assert.NotContains(t, r.reason, "Nothing was")
	})

	// The due time has passed and the schedule is only late: due now.
	at = due.Add(time.Second)
	out, err = invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrInput, out)
	assert.Contains(t, out, "The next checkpoint is due now; ask me again after it.")

	// No tick in two intervals: waiting does not help, and the setup step is named.
	at = due.Add(time.Hour)
	out, err = invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrInput, out)
	assert.Contains(t, out, "doesn't seem to be running. Ask me to check it, then try this order again after the next checkpoint. Nothing was ordered or paid this time.")
	assert.NotContains(t, out, "ask me again after it")
	assert.Contains(t, err.Error(), "capsulectl --profile deal cll checkpoint cadence --wait-up-to 5m")
	assert.Contains(t, err.Error(), "setup.md")
	assert.Empty(t, admissionEvents(t, dealID))
	at = due.Add(-150 * time.Second)

	v1ListSnapshot = func(context.Context, *xdealv1.StatusProvider, string, xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
		return xdealv1.ReportSnapshot{}, nil
	}
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
}

// A denied shop is refused as denied at once, whatever the records with it say.
func TestADeniedShopIsNotToldToWaitForACheckpoint(t *testing.T) {
	approvedRetail(t)
	earlier := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", earlier, "--input", engineOutput(t, "GO", true, nil))
	dealRun(t, "agree", offerOf(t, earlier), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	orig := v1ListSnapshot
	t.Cleanup(func() { v1ListSnapshot = orig })
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	for _, why := range []string{"xdealv1: report: book x has no checkpoint at its size 2; a stamp checkpoints it", "corrupt book"} {
		v1ListSnapshot = func(context.Context, *xdealv1.StatusProvider, string, xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
			return xdealv1.ReportSnapshot{}, errors.New(why)
		}
		dealID := packDeal(t, 4000, 5000, v1Opening)
		out, err := invoke(t, "", admitPackArgs(dealID, t)...)
		require.ErrorIs(t, err, evidencecli.ErrRefused, out)
		assert.Contains(t, out, "list of shops not to buy from")
		assert.NotContains(t, out, "ask me again")
	}
}

// strangerLog is a check log whose one record another key signed: what a
// damaged or foreign log holds.
type strangerLog struct {
	evidencecli.CheckLog
	rec emitartifact.Record
}

func (l strangerLog) Entries(_ context.Context, fn func(string, emitartifact.Record) bool) error {
	fn(l.rec.CapsuleID, l.rec)
	return nil
}

// A check-log record that does not verify as the profile's own (it may be a
// deny entry) makes the deny list unknown: the read is an error, never a
// record skipped.
func TestACheckLogRecordThatDoesNotVerifyIsAnError(t *testing.T) {
	keys := approvedRetail(t)
	body, err := json.Marshal(map[string]any{"kind": "check-action-record/v0", "action_name": packActionDeny, "shop": []string{"domain:kettle.example"}})
	require.NoError(t, err)
	rec, err := evidencecli.Seal(evidencecli.Request{Version: "capsule-seal-request/v1", Capsule: emit.Input{ActionID: "check-action-record/v0:x", ActionType: emit.ActionTypeFYI,
		Operator: "capsulectl", Developer: "capsulectl", Timestamp: time.Now().UTC()}, Payload: body}, keys.stranger)
	require.NoError(t, err)
	withSession(t, func(s *dealSession) {
		c, err := s.packChecker(t.Context())
		require.NoError(t, err)
		c.Log = strangerLog{CheckLog: c.Log, rec: rec}
		_, err = s.packEntries(t.Context(), c)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not verify as this profile's")
	})
}

// A shop denied after the evaluation and before the seal is refused when the
// stopped run is finished.
func TestAStoppedRetailAdmitIsNotSealedForAShopDeniedSince(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	orig := admissionStored
	admissionStored = func() error { return errors.New("stopped") }
	_, err := invoke(t, "", admitPackArgs(dealID, t)...)
	admissionStored = orig
	require.Error(t, err)
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	_, err = invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "deny list after this deal was evaluated")
	evs := admissionEvents(t, dealID)
	require.Len(t, evs, 1)
	withSession(t, func(s *dealSession) {
		_, held, err := s.journalRecord(t.Context(), evs[0].AdmitDigest)
		require.NoError(t, err)
		assert.False(t, held)
	})
}

// --input reads the pack members as ParseAdmission does: any spelling of the
// name, and members that cannot be read are refused.
func TestDealAdmitInputFindsTheRetailPackUnderAnySpelling(t *testing.T) {
	h := receivedOffer(t)
	retail := retailPacks["asg/admission_retail/1.0.0"]
	upper := engineOutput(t, "GO", true, func(out map[string]any) {
		delete(out, "pack")
		out["PACK"] = map[string]any{"id": "asg/admission_retail/1.0.0", "digest": retail}
		out["admit"].(map[string]any)["pack_digest"] = retail
	})
	assert.Contains(t, v1Err(t, "admit", "--deal", h.dealID, "--input", upper), "--pack PACK` instead")
	badPacks := engineOutput(t, "GO", true, func(out map[string]any) { out["packs"] = "x" })
	assert.Contains(t, v1Err(t, "admit", "--deal", h.dealID, "--input", badPacks), "pack members cannot be read")
}

// deal agree refuses a retail admit that this deal's own admission did not
// seal, however it was sealed: the pay check could not evaluate it again.
func TestAgreeRefusesARetailAdmitSealedOutsideDealAdmit(t *testing.T) {
	h := receivedOffer(t)
	nonce, err := xdealv1.NewNonce()
	require.NoError(t, err)
	admit := sealAdmitBody(t, xdealv1.AdmitBody{Outcome: "GO", Tier: "T2", Rows: []string{"deny-list"}, Asks: []xdealv1.Ref{},
		PackDigest: retailPacks["asg/admission_retail/1.0.0"], CardDigest: xdealv1.Null[string]{}, Answers: []xdealv1.Ref{}, Nonce: nonce})
	assert.Contains(t, v1Err(t, "agree", h.offer, "--admit", admit), "is not the one `deal admit --pack` sealed")
}

// The limit in force names its source: the opening intent's limit has none
// (""), and a later intent's new limit names that intent.
func TestTheAdmissionNamesTheIntentWhoseLimitIsInForce(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Empty(t, admissionEvents(t, dealID)[0].Intent, "the opening's limit")
}

// A EUR limit is read in EUR: a USD order against it is not within it.
func TestTheLimitIsReadInItsOwnCurrency(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 0, v1Opening)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at most 50 euros","max_total_minor":5000,"asked":{"currency":"EUR"}}`))
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"LIMIT"`)
	evs := admissionEvents(t, dealID)
	var in map[string]any
	require.NoError(t, json.Unmarshal(evs[len(evs)-1].Inputs, &in))
	assert.Equal(t, map[string]any{"amount": "50.00", "currency": "EUR"}, in["buyer_limit"])
	var last string
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		for _, e := range events {
			if e.Event.Kind == "intent" {
				last = e.Digest
			}
		}
	})
	assert.Equal(t, last, evs[len(evs)-1].Intent, "the intent that set the limit in force")
}

// A JPY limit on a USD offer is read in yen, never as dollars.
func TestAJPYLimitOnAUSDOfferIsNotRead(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 0, v1Opening)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at most 5000 yen","max_total_minor":5000,"asked":{"currency":"JPY"}}`))
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"LIMIT"`)
	evs := admissionEvents(t, dealID)
	var in map[string]any
	require.NoError(t, json.Unmarshal(evs[len(evs)-1].Inputs, &in))
	assert.Equal(t, map[string]any{"amount": "5000", "currency": "JPY"}, in["buyer_limit"])
}

// A BTC price is read at the satoshi: 9,999 sat is admitted and 10,000 sat
// is not, whatever the rail (price_minor is millisatoshi).
func TestABTCPriceIsReadAtTheSatoshi(t *testing.T) {
	approvedRetail(t)
	for _, c := range []struct {
		sat     int64
		verdict string
	}{{9999, "GO"}, {10000, "LIMIT"}} {
		msat := c.sat * 1000
		offer := strings.ReplaceAll(retailOffer(msat), `"currency": "USD"`, `"currency": "BTC"`)
		res := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))
		dealID := res["deal_id"].(string)
		dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input",
			writeJSON(t, `{"verbatim":"at most 20000 sat","max_total_minor":20000000,"asked":{"currency":"BTC"}}`), "--opening", writeJSON(t, v1Opening))
		out, err := invoke(t, "", admitPackArgs(dealID, t)...)
		if c.verdict == "GO" {
			require.NoError(t, err, out)
		} else {
			require.ErrorIs(t, err, evidencecli.ErrRefused, out)
		}
		assert.Contains(t, out, `"verdict":"`+c.verdict+`"`, "%d sat: %s", c.sat, out)
		withSession(t, func(s *dealSession) {
			var n int
			require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM deal_v1_admits WHERE deal_id=?`, dealID).Scan(&n))
			assert.Equal(t, map[bool]int{true: 1, false: 0}[c.verdict == "GO"], n, "%d sat: an admit is sealed only when admitted", c.sat)
		})
		evs := admissionEvents(t, dealID)
		require.NotEmpty(t, evs)
		var in map[string]any
		require.NoError(t, json.Unmarshal(evs[len(evs)-1].Inputs, &in))
		assert.Equal(t, minorDecimal(msat, 11), in["amount"], "%d sat", c.sat)
		assert.Equal(t, "BTC", in["currency"])
	}
}

// A confirmed new limit is in force from the person's yes, and the admission
// names the intent that proposed it (what an agreement cites), not the yes.
func TestAConfirmedLimitNamesTheIntentThatProposedIt(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 6500, 5000, v1Opening)
	res := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"up to 70 dollars is fine","max_total_minor":7000}`))
	require.NotNil(t, res["proposed"], "%v", res)
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"LIMIT"`, "the proposal is not in force before the yes")
	assert.Empty(t, admissionEvents(t, dealID)[0].Intent, "the opening's limit")

	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", res["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes, up to 70")
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	var proposing string
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		for _, e := range events {
			if e.CapsuleID == res["capsule_id"] {
				proposing = e.Digest
			}
		}
	})
	require.NotEmpty(t, proposing)
	evs := admissionEvents(t, dealID)
	assert.Equal(t, proposing, evs[len(evs)-1].Intent)

	// The agreement cites that intent, the one whose limit the rules read.
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		book, err := s.ownBookV1(t.Context(), d)
		require.NoError(t, err)
		ref := book[0].Body.(*xdealv1.AgreeBody).Intent
		require.NotNil(t, ref)
		assert.Contains(t, proposing, ref.Digest)
	})
}

// An id the check log holds without its capsule (a deny entry whose
// original is gone, say) makes the pack records unknown: an error, while
// Entries for other readers still skips it as the CheckLog contract allows.
func TestACheckLogIDWithoutItsCapsuleIsAnErrorForThePackRecords(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	withSession(t, func(s *dealSession) {
		c, err := s.packChecker(t.Context())
		require.NoError(t, err)
		l := c.Log.(shelfCheckLog)
		require.NoError(t, l.host.Write(t.Context(), func(st evidencebook.HostLogStores) error {
			_, err := st.Log.Append(t.Context(), cll.AppendInput{Value: bytes.Repeat([]byte{7}, 32), AppendedAt: time.Now().UTC()})
			return err
		}))
		n := 0
		require.NoError(t, c.Log.Entries(t.Context(), func(string, emitartifact.Record) bool { n++; return false }))
		assert.Positive(t, n)
		_, err = s.packEntries(t.Context(), c)
		require.Error(t, err)
	})
	_, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Empty(t, admissionEvents(t, dealID))
}

// An answer asked for before a withdrawal does not approve again after it.
func TestAnAnswerAskedBeforeAWithdrawalDoesNotApproveAgain(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	ask := func() loggedCapsule {
		out, err := invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", retailPackPath(t))
		require.ErrorIs(t, err, evidencecli.ErrPaused, out)
		caps := checkLogCapsules(t)
		return caps[len(caps)-1]
	}
	first, second := ask(), ask()
	dealRun(t, "pack", "approve", "--pack", retailPackPath(t), "--approval", humanAnswer(t, keys.person, first.Payload, first.ID, "allow"))
	dealRun(t, "pack", "deny", "--domain", "other.example")
	dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
	stale := humanAnswer(t, keys.person, second.Payload, second.ID, "allow")
	_, err := invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", retailPackPath(t), "--approval", stale)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "before the approval was withdrawn")

	// A new request approves again, and the deny list kept its entry.
	fresh := ask()
	dealRun(t, "pack", "approve", "--pack", retailPackPath(t), "--approval", humanAnswer(t, keys.person, fresh.Payload, fresh.ID, "allow"))
	withSession(t, func(s *dealSession) {
		c, err := s.packChecker(t.Context())
		require.NoError(t, err)
		entries, err := s.packEntries(t.Context(), c)
		require.NoError(t, err)
		assert.True(t, s.readDenyList(t.Context(), c, entries).denies([]string{"domain:other.example"}))
	})
	assert.Equal(t, 2, approvalsSealed(t), "the stale answer sealed no approval")
	// The answer already used does not approve twice.
	_, err = invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", retailPackPath(t), "--approval", humanAnswer(t, keys.person, fresh.Payload, fresh.ID, "allow"))
	require.NoError(t, err, "the pack is approved: nothing sealed")
}

func TestMinorDecimal(t *testing.T) {
	for in, want := range map[[2]int64]string{{4000, 2}: "40.00", {5, 2}: "0.05", {123, 0}: "123", {1, 11}: "0.00000000001"} {
		assert.Equal(t, want, minorDecimal(in[0], int(in[1])))
	}
}

// approvalsSealed counts the check log's approvals sealed as run.
func approvalsSealed(t *testing.T) int {
	t.Helper()
	n := 0
	withSession(t, func(s *dealSession) {
		c, err := s.packChecker(t.Context())
		require.NoError(t, err)
		entries, err := s.packEntries(t.Context(), c)
		require.NoError(t, err)
		for _, e := range entries {
			if e.str("action_name") == packActionApprove && e.str("decision") == "allow_by_human" {
				n++
			}
		}
	})
	return n
}

// retailAgreed is a buyer's deal with the Kettle Shop at price, admitted
// under the retail rules with no card and agreed: ready for its pay check.
func retailAgreed(t *testing.T, price, limit int64) string {
	t.Helper()
	approvedRetail(t)
	dealID := packDeal(t, price, limit, v1Opening)
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	return dealID
}

// retailPay is a pay check's input: the checkout's total, currency, payment
// and payee (who, as JSON; "" for none).
func retailPay(total int64, currency, rail string, refundable bool, who string) string {
	// The item's price stays the agreed 4000: the total carries tax and
	// shipping.
	in := fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"terms":{"item":"lamp","price_minor":4000,"currency":%q},"recourse":{"rail":%q,"refundable":%t},"payment_ref_after_payment":true`,
		total, total, currency, rail, refundable)
	if who != "" {
		in += `,"who":` + who
	}
	return in + "}"
}

const kettleWho = `{"name":"Kettle Shop","domain":"kettle.example"}`

// A checkout within what the admission covers passes, and says what the
// admission covered before the person pays: the payment, the limit used and
// the point 6 sentence (design section 8). The admit's own output said it.
func TestARetailPayCheckWithinTheAdmissionPassesAndSaysWhatItCovered(t *testing.T) {
	dealID := retailAgreed(t, 4000, 5000)
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPay(4100, "USD", "card", true, kettleWho)))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	assert.Equal(t, evidencecli.VoiceLine, out["voice"])
	say := out["say"].(string)
	assert.Contains(t, say, "You pay by card, recorded as refundable.")
	assert.Contains(t, say, "Your retail rules allowed this order, within the $50 limit you set.")
	assert.Contains(t, say, "Admitted under your retail rules. This shop showed no History card, so its record was not checked.")
}

// deal admit says the point 6 sentence when it admits with no card, and
// deal report says it beside the report, after a withdrawal too.
func TestTheNoCardSentenceIsSaidByAdmitAndReport(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	res := dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	sentence := "Admitted under your retail rules. This shop showed no History card, so its record was not checked."
	assert.Equal(t, sentence, res["say"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	clockAt(t, evidencecli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	assert.Equal(t, sentence, dealRun(t, "report", "--deal", dealID)["admitted_note"])
	dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
	assert.Equal(t, sentence, dealRun(t, "report", "--deal", dealID)["admitted_note"], "a later withdrawal changes nothing an earlier deal shows")

	// A deal admitted with --input under another pack says nothing of it.
	h := receivedOffer(t)
	plain := dealRun(t, "admit", "--deal", h.dealID, "--input", engineOutput(t, "GO", true, nil))
	assert.NotContains(t, plain, "say")
}

// A checkout the admission does not cover is held with no way to pay past
// it: Lightning at $10 or more, over the limit, another currency, another
// payee or none named.
func TestARetailCheckoutTheAdmissionDoesNotCoverIsHeld(t *testing.T) {
	for name, tc := range map[string]struct {
		input string
		says  string
		next  string // what the card says to do, "start a new offer" where empty
	}{
		"lightning":        {retailPay(4000, "USD", "lightning", false, kettleWho), "orders of $10 or more need a refundable card payment", ""},
		"over the limit":   {retailPay(5100, "USD", "card", true, kettleWho), "the total is 51.00 USD, above your 50.00 USD limit", ""},
		"another currency": {retailPay(4000, "EUR", "card", true, kettleWho), "it is charged in EUR, and your limit is in USD", ""},
		"another payee":    {retailPay(4000, "USD", "card", true, `{"name":"Lamp Shop","domain":"lamp.example"}`), "I can't confirm this is the shop your rules admitted", ""},
		"no payee":         {retailPay(4000, "USD", "card", true, ""), "I can't confirm this is the shop your rules admitted", ""},
		"not refundable":   {retailPay(4000, "USD", "card", false, kettleWho), "orders of $10 or more need a refundable card payment", ""},
		// The opening's payment is not the checkout's: one that does not
		// show it is said as that, and the person is asked (actionstate#4502).
		"no recourse": {strings.Replace(retailPay(4000, "USD", "card", true, kettleWho), `"recourse":{"rail":"card","refundable":true},`, "", 1), "the checkout doesn't show how it is paid", "Tell me how you pay here"},
		"rail only":   {strings.Replace(retailPay(4000, "USD", "card", true, kettleWho), `"recourse":{"rail":"card","refundable":true}`, `"recourse":{"rail":"card"}`, 1), "orders of $10 or more need a refundable card payment", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := retailAgreed(t, 4000, 5000)
			out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, tc.input))
			require.Equal(t, "pause", out["verdict"], "%v", out)
			var rules []string
			for _, d := range out["differences"].([]any) {
				d := d.(map[string]any)
				rules = append(rules, d["rule"].(string))
				if d["rule"] == ruleAdmissionNotCovering {
					assert.Contains(t, d["text"], tc.says)
				}
			}
			assert.Contains(t, rules, ruleAdmissionNotCovering)
			assert.Equal(t, []any{map[string]any{"id": "hold", "label": "Hold"}}, out["options"], "no way to pay past it")
			assert.Contains(t, strings.ToLower(out["card"].(string)), "this checkout is not what your retail rules admitted")
			assert.Contains(t, out["card"], cmp.Or(tc.next, "start a new offer"))
			assert.NotContains(t, out["card"], "Saying yes also agrees", "Hold is the only option")
		})
	}
}

// A deal under no retail admission is checked as before: no coverage, and a
// passing pay check says nothing.
func TestAPayCheckOutsideTheRetailRulesIsUnchanged(t *testing.T) {
	h := buyerOpenedV1(t)
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"},"payment_ref":"`+strings.Repeat("ab", 32)+`"}`))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	assert.Equal(t, evidencecli.VoiceSilent, out["voice"])
}

// retailPayRef is retailPay with a reference fixed before paying, so the
// check can be sent under.
func retailPayRef(total int64, rail string, who string) string {
	in := retailPay(total, "USD", rail, true, who)
	return strings.Replace(in, `"payment_ref_after_payment":true`, `"payment_ref":"`+strings.Repeat("cd", 32)+`"`, 1)
}

// The limit binds the most the payment may be authorized for, and two
// sellers with different profile ids are two payees even when they share
// an email (design section 8).
func TestARetailCheckoutHoldsOnTheAuthorizedMaximumAndConflictingProfiles(t *testing.T) {
	dealID := retailAgreed(t, 4000, 5000)
	over := strings.Replace(retailPay(4000, "USD", "card", true, kettleWho), `"authorized_max_minor":4000`, `"authorized_max_minor":6000`, 1)
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, over))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	assert.Equal(t, []any{map[string]any{"id": "hold", "label": "Hold"}}, out["options"])
	assert.Contains(t, out["card"], "What changed: the payment may be authorized for up to 60.00 USD, above your 50.00 USD limit.", "the card says what changed")

	approvedRetail(t)
	shop := `{"name":"Kettle Shop","email":"sales@kettle.example","profile_id":"seller-1.kettle.example"}`
	deal2 := packDeal(t, 4000, 5000, `{"type":"purchase","who":`+shop+`,"recourse":{"rail":"card","refundable":true}}`)
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", deal2, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, deal2), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	other := `{"name":"Kettle Shop","email":"sales@kettle.example","profile_id":"seller-2.kettle.example"}`
	out = dealRun(t, "check", "--deal", deal2, "--input", writeJSON(t, retailPay(4000, "USD", "card", true, other)))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	assert.Contains(t, out["card"], "I can't confirm this is the shop your rules admitted")
	same := dealRun(t, "check", "--deal", deal2, "--input", writeJSON(t, retailPay(4000, "USD", "card", true, shop)))
	assert.Equal(t, "pass", same["verdict"], "the same profile id is the shop: %v", same)
}

// A check made before the admit was never evaluated under it, and a card
// check is not sent as a Lightning payment: both are refused at the send.
func TestARetailSendIsCheckedAgainstTheAdmission(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	early := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPayRef(4000, "card", "")))
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	require.Equal(t, "pass", early["verdict"], "before the admit no coverage is read: %v", early)
	{
		err := dealRunErr(t, "settle", "--deal", dealID, "--check", early["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "was made before this deal was admitted under the retail rules")
	}

	card := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPayRef(4000, "card", kettleWho)))
	require.Equal(t, "pass", card["verdict"], "%v", card)
	err := dealRunErr(t, "settle", "--deal", dealID, "--check", card["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "was admitted for a card payment, and a ln.payment_hash reference is not one")
	// Only a card checkout's reference types are a card payment.
	err = dealRunErr(t, "settle", "--deal", dealID, "--check", card["check_id"].(string), "--sent", "--payment-ref-type", "iso20022.uetr")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "a iso20022.uetr reference is not one")
	// The same check sent as the card payment it is passes the retail
	// guards and reaches the profile's check plugin, which runs last (this
	// profile's stub answers nothing it accepts).
	err = dealRunErr(t, "settle", "--deal", dealID, "--check", card["check_id"].(string), "--sent",
		"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the check did not allow this payment")
	assert.NotContains(t, err.Error(), "retail")
	assert.NotContains(t, err.Error(), "card payment")
}

// The agreement cites the intent the rules read; once sealed, it is written
// again after the approval is withdrawn, as Store.Agree returns it.
func TestARetailAgreementCitesTheEvaluatedIntentAndIsWrittenAgainAfterAWithdrawal(t *testing.T) {
	dealID := retailAgreed(t, 4000, 5000)
	var evaluated, cited string
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		evaluated = admittingEvent(events).Intent
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		if evaluated == "" { // the opening intent's limit
			evaluated, err = s.openingIntent(t.Context(), d.OfferDigest)
			require.NoError(t, err)
		}
		book, err := s.ownBookV1(t.Context(), d)
		require.NoError(t, err)
		ref := book[0].Body.(*xdealv1.AgreeBody).Intent
		require.NotNil(t, ref)
		cited = ref.Digest
	})
	require.NotEmpty(t, evaluated)
	require.NotEmpty(t, cited)
	assert.Contains(t, evaluated, cited)
	dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
	// A run that appended the agreement and stopped before recording it is
	// found again after the withdrawal too.
	_, err := openWritableDB(t).Exec(`UPDATE deal_v1 SET own_agreement_id='', own_agreement_digest='' WHERE deal_id=?`, dealID)
	require.NoError(t, err)
	again := filepath.Join(t.TempDir(), "again.json")
	dealRun(t, "agree", offerOf(t, dealID), "--out", again)
	assert.FileExists(t, again)
}

// A retail admission stopped before its admit was sealed is finished by
// deal admit --pack; no other decision takes its place.
func TestARetailAdmissionUnderWayIsNotReplacedByAnother(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	orig := admissionStored
	admissionStored = func() error { return errors.New("stopped") }
	_, err := invoke(t, "", admitPackArgs(dealID, t)...)
	admissionStored = orig
	require.Error(t, err)
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--input", engineOutput(t, "GO", true, nil)), "was admitted under the retail rules")
	assert.Contains(t, v1Err(t, "agree", offerOf(t, dealID), "--admit", sealAdmit(t, "GO")), "was admitted under the retail rules", "nor cited in its place")
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
}

// A deal holding an admit sealed with --input is not admitted again under
// the retail rules, and nothing retail is kept for it.
func TestTheRetailRulesDoNotAdmitADealAlreadyAdmitted(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	dealRun(t, "admit", "--deal", dealID, "--input", engineOutput(t, "GO", true, nil))
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t)), "already has an admission decision")
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		assert.Nil(t, admittingEvent(events))
	})
}

// A step a library wrote in its own local form does not stop a deal that
// was never admitted under the retail rules: only admission steps are read.
func TestALibraryStepDoesNotStopANonRetailAdmit(t *testing.T) {
	h := receivedOffer(t)
	withSession(t, func(s *dealSession) {
		st, err := s.dealStore(t.Context())
		require.NoError(t, err)
		_, err = st.SealJournal(t.Context(), h.dealID, dealapi.JournalStep{Kind: "open", Build: func(dealapi.StepFacts) (dealapi.StepParts, error) {
			return dealapi.StepParts{Local: json.RawMessage(`{"open":true}`)}, nil
		}})
		require.NoError(t, err)
		ev, err := s.retailAdmissionUnderWay(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.Nil(t, ev)
	})
	assert.NotEmpty(t, dealRun(t, "admit", "--deal", h.dealID, "--input", engineOutput(t, "GO", true, nil))["admit"])
}

// The hold's advice fits its cause (Sherlock2, 2622): only a total above the
// limit suggests raising it; the $10 rule suggests a refundable card; a
// payee that cannot be confirmed suggests checking with the shop.
func TestARetailHoldAdvisesForItsCause(t *testing.T) {
	for name, tc := range map[string]struct {
		price, limit int64
		input        string
		says, next   string
	}{
		"$9 by Lightning becomes $11": {900, 5000, retailPay(1100, "USD", "lightning", false, kettleWho),
			"orders of $10 or more need a refundable card payment", "start a new offer paid by a refundable card"},
		"over the limit": {4000, 5000, retailPay(5100, "USD", "card", true, kettleWho),
			"the total is 51.00 USD, above your 50.00 USD limit", "raise your limit and start a new offer"},
		"another payee": {4000, 5000, retailPay(4000, "USD", "card", true, `{"name":"Lamp Shop","domain":"lamp.example"}`),
			"I can't confirm this is the shop your rules admitted", "Check with the shop first"},
	} {
		t.Run(name, func(t *testing.T) {
			approvedRetail(t)
			opening := v1Opening
			if tc.price < 1000 {
				opening = `{"type":"purchase","who":` + kettleWho + `,"recourse":{"rail":"lightning","refundable":false}}`
			}
			dealID := packDeal(t, tc.price, tc.limit, opening)
			dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
			dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
			out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, tc.input))
			require.Equal(t, "pause", out["verdict"], "%v", out)
			card := out["card"].(string)
			assert.Contains(t, card, tc.says)
			assert.Contains(t, card, tc.next)
			if name != "over the limit" {
				assert.NotContains(t, card, "raise your limit")
			}
		})
	}
}

// A shop the person denies after the agreement is not paid: the pay check
// and the send read the deny list as it is then (Sherlock2, 2622).
func TestAShopDeniedAfterTheAgreementIsNotPaid(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	passed := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPayRef(4000, "card", kettleWho)))
	require.Equal(t, "pass", passed["verdict"], "%v", passed)

	// Denied between the check and the send: the send is refused.
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	err := dealRunErr(t, "settle", "--deal", dealID, "--check", passed["check_id"].(string), "--sent",
		"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "you put this shop on your deny list")
	assert.Contains(t, err.Error(), "Nothing was sent")

	// Denied before the check: the check holds.
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPay(4000, "USD", "card", true, kettleWho)))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	assert.Equal(t, []any{map[string]any{"id": "hold", "label": "Hold"}}, out["options"])
	assert.Contains(t, out["card"], "you put this shop on your deny list")
	assert.Contains(t, out["card"], "Don't buy from this shop while it is on your deny list.")
}

// The $10 rule is said in the order's own terms: the pack admits a payment
// that is not a refundable card only under $10 in USD and 10,000 sat in BTC,
// and in any other currency never (Sherlock2, 2622).
func TestTheRefundableCardRuleIsSaidInTheOrdersCurrency(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	dec := admission.Decision{Rows: []admission.RowResult{{Row: "refundable-card", Effect: "LIMIT"}}}
	for currency, want := range map[string]string{
		"USD": "orders of $10 or more need a refundable card payment",
		"BTC": "orders of 10,000 sat or more need a refundable card payment",
		"EUR": "orders in EUR need a refundable card payment",
	} {
		cov := &retailCoverage{}
		cov.checkoutCauses(w, dec, retailWire{Amount: "9.00", Currency: currency, Payment: retailPayment{Rail: new("lightning")}})
		assert.Equal(t, []string{want}, cov.changes, currency)
		assert.Equal(t, "retail.next.card", cov.next)
	}
}

// A deny list that cannot be read when the person pays holds the check and
// refuses the send: nothing is paid on a list nobody can read.
func TestAnUnreadableDenyListHoldsThePayment(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	passed := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPayRef(4000, "card", kettleWho)))
	require.Equal(t, "pass", passed["verdict"], "%v", passed)

	orig := readPackEntries
	t.Cleanup(func() { readPackEntries = orig })
	readPackEntries = func(*dealSession, context.Context, evidencecli.Checker) ([]packEntry, error) {
		return nil, errors.New("disk error")
	}
	err := dealRunErr(t, "settle", "--deal", dealID, "--check", passed["check_id"].(string), "--sent",
		"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "your deny list can't be read")
	assert.Contains(t, err.Error(), "Nothing was sent")
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPay(4000, "USD", "card", true, kettleWho)))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	assert.Contains(t, out["card"], "your deny list can't be read")
}

// shopCard is a card a shop's own plugin served, with the clock, the witness
// that stamped it and the shop's signing key.
type shopCard struct {
	answer, anchor string
	signer         string
	endpoint       string
	witnessKey     ed25519.PrivateKey
	now            *time.Time
}

// servedShopCard runs a shop's side for real: a shop with an agreed deal cuts
// a checkpoint, a witness stamps it, and `deal respond` answers a request for
// its History card.
func servedShopCard(t *testing.T, derivation string) shopCard {
	t.Helper()
	return cardServedBy(t, bothAgreed(t), derivation)
}

// cardServedBy is the card h's seller serves; its signer is the seller's
// record key.
func cardServedBy(t *testing.T, h *handshakeV1, derivation string) shopCard {
	t.Helper()
	h.seller.act(t)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
	require.NoError(t, evidencecli.SaveProfile(p, true))
	now := clockAt(t, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	deliverAt(t, p, cadenceSize(t, p), key, *now)

	size := uint64(1)
	request, err := evidencerequest.EncodeRequest(evidencerequest.Request{Subject: fullHistory, Derivation: derivation, Profile: evidencerequest.ProfileID,
		Coverage: evidencerequest.Coverage{MinFreshness: &evidencerequest.Freshness{Size: &size}}}, evidencerequest.MediaTypeJSON)
	require.NoError(t, err)
	answer := filepath.Join(t.TempDir(), "answer.json")
	res := dealRun(t, "respond", "--request", writeJSON(t, string(request)), "--requester", "a buyer", "--output", answer)
	require.Equal(t, "artifact", res["outcome"], "%v", res)
	assert.Contains(t, res["note"], cardAnchorSuffix)
	return shopCard{answer: answer, anchor: answer + cardAnchorSuffix, signer: h.seller.party.signer, endpoint: endpoint, witnessKey: key, now: now}
}

// buyerFor is a buyer whose person approved the retail rules and whose own
// profile pins the card's witness.
func (c shopCard) buyerFor(t *testing.T) {
	t.Helper()
	approvedRetail(t)
	// A new party's fixture sets its own clock; both sides live at one time.
	evidencecli.Clock = func() time.Time { return *c.now }
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = c.endpoint, hex.EncodeToString(c.witnessKey.Public().(ed25519.PublicKey))
	require.NoError(t, evidencecli.SaveProfile(p, true))
}

// shopWebsite serves handler for every domain the plugin asks, and returns
// the URLs asked.
func shopWebsite(t *testing.T, handler http.HandlerFunc) *[]string {
	t.Helper()
	asked := &[]string{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, "https://"+r.Host+r.URL.Path)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	client := srv.Client()
	// The test server's certificate names example.com; its transport dials the
	// server whatever the host.
	client.Transport.(*http.Transport).TLSClientConfig.ServerName = "example.com"
	client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (c net.Conn, err error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	client.CheckRedirect = shopProfileHTTP.CheckRedirect
	old := shopProfileHTTP
	shopProfileHTTP = client
	t.Cleanup(func() { shopProfileHTTP = old })
	return asked
}

// ucpProfile is a business profile (the shape of AAC's
// schemas/examples/ucp-extension/business-profile.json) whose record_kids
// names the key signer.
func ucpProfile(t *testing.T, signer string) string {
	t.Helper()
	raw, err := hex.DecodeString(signer)
	require.NoError(t, err)
	return `{"ucp":{"version":"2026-08-25","capabilities":{"dev.ucp.shopping.checkout":[{"version":"2026-08-25"}],
	  "org.agentactioncapsule.shopping.evidence_link":[{"version":"2026-12-16","config":{"record_kids":["records-2026"]}}]}},
	  "keys":[{"kid":"rfc7515-appendix-a3","kty":"EC","crv":"P-256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU","y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"},
	  {"kid":"records-2026","kty":"OKP","crv":"Ed25519","x":"` + base64.RawURLEncoding.EncodeToString(raw) + `","use":"sig","alg":"EdDSA"}]}`
}

func (c shopCard) publishes(t *testing.T, signer string) *[]string {
	t.Helper()
	return shopWebsite(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(ucpProfile(t, signer))) })
}

// mldsaKeyEntry is a published ML-DSA-65 record key (AAC ucp-extension.md §3).
func mldsaKeyEntry(t *testing.T, public string) string {
	t.Helper()
	raw, err := hex.DecodeString(public)
	require.NoError(t, err)
	require.Len(t, raw, mldsa.MLDSA65PublicKeySize)
	return `{"kid":"records-mldsa","kty":"AKP","alg":"ML-DSA-65","use":"sig","pub":"` +
		base64.RawURLEncoding.EncodeToString(raw) + `"}`
}

// withMLDSAKey is profile publishing the ML-DSA record key public too, with
// record_kids set to kids.
func withMLDSAKey(t *testing.T, profile, public, kids string) string {
	t.Helper()
	out := strings.Replace(profile, `"keys":[`, `"keys":[`+mldsaKeyEntry(t, public)+`,`, 1)
	out = strings.Replace(out, `"record_kids":["records-2026"]`, `"record_kids":[`+kids+`]`, 1)
	require.Contains(t, out, `"record_kids":[`+kids+`]`)
	require.Contains(t, out, `"kty":"AKP"`)
	return out
}

// A shop whose records are signed with ML-DSA signs its card with its profile's
// Ed25519 key, trusted_keys' first: listing that beside the record key ties the
// card (#3595).
func TestAShopWithAnMLDSARecordKeyAndItsHistorySignerIsTied(t *testing.T) {
	h := agreedMLDSA(t, false)
	h.seller.act(t)
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	require.Len(t, p.TrustedCOSEKeys, 1, "the seller's records are signed with ML-DSA")
	require.NotEmpty(t, p.TrustedKeys)
	ed25519Key, recordKey := p.TrustedKeys[0], h.seller.party.signer

	c := cardServedBy(t, h, standardhistory.Derivation5)
	raw, err := os.ReadFile(c.answer)
	require.NoError(t, err)
	reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
	require.NoError(t, err)
	assert.Equal(t, ed25519Key, reply.Envelope.Responder)

	c.buyerFor(t)
	profile := withMLDSAKey(t, ucpProfile(t, ed25519Key), recordKey, `"records-mldsa","records-2026"`)
	shopWebsite(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(profile)) })
	res, err := admitWithCard(t, packDeal(t, 4000, 5000, v1Opening), "--card", c.answer, "--card-anchor", c.anchor)
	require.NoError(t, err, "%v", res)
	assert.Equal(t, servedCardVerified, cardStateOf(res))
}

// admitWithCard is the output and error of `deal admit --pack` with a card.
func admitWithCard(t *testing.T, dealID string, more ...string) (map[string]any, error) {
	t.Helper()
	out, err := invoke(t, "", admitPackArgs(dealID, t, more...)...)
	var res map[string]any
	require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&res), "%s %v", out, err)
	return res, err
}

func cardStateOf(res map[string]any) string {
	card, _ := res["card"].(map[string]any)
	state, _ := card["state"].(string)
	return state
}

// The real path (Sherlock2, #1715): a shop's plugin answers, a buyer's plugin
// reads that output with the key the shop's own website publishes, and every
// card row passes. The admit names the card, and the no-card sentence is not
// said.
func TestARetailShopsServedCardIsVerified(t *testing.T) {
	for _, derivation := range []string{standardhistory.Derivation5, standardhistory.Derivation6, standardhistory.Derivation8} {
		t.Run(derivation, func(t *testing.T) {
			c := servedShopCard(t, derivation)
			c.buyerFor(t)
			asked := c.publishes(t, c.signer)
			dealID := packDeal(t, 4000, 5000, v1Opening)
			res, err := admitWithCard(t, dealID, "--card", c.answer, "--card-anchor", c.anchor)
			require.NoError(t, err, "%v", res)
			assert.Equal(t, "GO", res["verdict"])
			assert.Equal(t, servedCardVerified, cardStateOf(res))
			assert.Equal(t, true, res["card_received"])
			assert.NotContains(t, fmt.Sprint(res["say"]), "showed no History card")
			assert.Equal(t, []string{"https://kettle.example/.well-known/ucp"}, *asked, "the plugin reads the keys itself, at the opening's domain")

			raw, err := os.ReadFile(c.answer)
			require.NoError(t, err)
			reply, err := evidencerequest.ParseReply(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
			require.NoError(t, err)
			body := admitOf(t, res["admit"].(string))
			require.NotNil(t, body.CardDigest.V)
			assert.Equal(t, reply.Envelope.ArtifactDigest, *body.CardDigest.V)

			// Eight days later the order still pays: the card was fresh when
			// the rules admitted it.
			dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
			*c.now = c.now.Add(8 * 24 * time.Hour)
			out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPayRef(4000, "card", kettleWho)))
			assert.Equal(t, "pass", out["verdict"], "%v", out)
			assert.NotContains(t, fmt.Sprint(out["say"]), "showed no History card")

			// The same card on a new order is now too old.
			stale, err := admitWithCard(t, packDeal(t, 4000, 5000, v1Opening), "--card", c.answer, "--card-anchor", c.anchor)
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.Equal(t, "LIMIT", stale["verdict"])
			assert.Equal(t, servedCardVerified, cardStateOf(stale))
			assert.Contains(t, stale["card"].(map[string]any)["reason"], "not within the 7 days")
			assert.Contains(t, err.Error(), "not within the 7 days")
			assert.Contains(t, v1Err(t, "admit", "--deal", packDeal(t, 900, 5000, v1Opening), "--pack", retailPackPath(t)), "did not pass your retail rules", "a card of a known age that is too old is remembered")
		})
	}
}

// Without a receipt from a witness the buyer trusts, a card has no time: it
// limits the order, whatever its own checkpoint says. It is not held against
// the shop, whose later order without a card is admitted (Sherlock2, #1715: a
// shop on capsulectl v0.1.19 or earlier writes no second file).
func TestARetailCardWithNoTrustedReceiptIsLimited(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	c.publishes(t, c.signer)
	raw, err := os.ReadFile(c.anchor)
	require.NoError(t, err)
	var file map[string]any
	require.NoError(t, json.Unmarshal(raw, &file))
	delete(file, shAnchorWitnessExtension)
	noReceipt, err := json.Marshal(file)
	require.NoError(t, err)
	file[shExtension].(map[string]any)["as_of"].(map[string]any)["checkpoint"] = "00"
	otherCheckpoint, err := json.Marshal(file)
	require.NoError(t, err)

	for name, tc := range map[string]struct {
		args []string
		why  string
	}{
		"no second file":     {nil, "no checkpoint and witness receipt came with the card"},
		"the receipt gone":   {[]string{"--card-anchor", writeJSON(t, string(noReceipt))}, "no receipt by a witness you trust"},
		"another checkpoint": {[]string{"--card-anchor", writeJSON(t, string(otherCheckpoint))}, "is not the one the card is as of"},
		"not such a file":    {[]string{"--card-anchor", writeJSON(t, `[]`)}, "holds no checkpoint"},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := admitWithCard(t, packDeal(t, 900, 5000, v1Opening), append([]string{"--card", c.answer}, tc.args...)...)
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.Equal(t, "LIMIT", res["verdict"], "limited even under $10")
			assert.Contains(t, err.Error(), tc.why)
			assert.Contains(t, err.Error(), "so its age is not known", "what the deal skill tells an agent to look for")
			assert.NotContains(t, res, "admit")
			assert.Equal(t, "GO", dealRun(t, "admit", "--deal", packDeal(t, 900, 5000, v1Opening), "--pack", retailPackPath(t))["verdict"], "a later order without a card")
		})
	}

	// A witness only the shop trusts: the buyer pins none.
	p, err := evidencecli.LoadProfile("deal")
	require.NoError(t, err)
	p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = "", ""
	require.NoError(t, evidencecli.SaveProfile(p, true))
	_, err = admitWithCard(t, packDeal(t, 900, 5000, v1Opening), "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, err.Error(), "no receipt by a witness you trust")
}

// A card that does not check, or is signed by a key the shop does not
// publish, limits the order, and the shop is not admitted as one that shows
// no card, on this deal or a later one, until a card from it passes.
func TestARetailCardThatFailsIsRemembered(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	raw, err := os.ReadFile(c.answer)
	require.NoError(t, err)
	var answer map[string]any
	require.NoError(t, json.Unmarshal(raw, &answer))
	answer["issued_at"] = "2026-11-03T10:00:01Z"
	altered, err := json.Marshal(answer)
	require.NoError(t, err)

	c.publishes(t, strings.Repeat("11", 32))
	first := packDeal(t, 4000, 5000, v1Opening)
	res, err := admitWithCard(t, first, "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Equal(t, servedCardFailed, cardStateOf(res))
	assert.Contains(t, err.Error(), "signed by a key kettle.example does not publish")

	c.publishes(t, c.signer)
	res, err = admitWithCard(t, first, "--card", writeJSON(t, string(altered)), "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Equal(t, servedCardFailed, cardStateOf(res))
	assert.Contains(t, err.Error(), "does not verify under the key it names")

	again := v1Err(t, "admit", "--deal", first, "--pack", retailPackPath(t))
	assert.Contains(t, again, "showed a History card for this order", "the same deal, with no card")
	assert.Contains(t, again, "does not verify under the key it names", "the latest card's reason, not the first's")
	refusedWhole(t, "This shop showed a History card for this order, but I didn't include it this time. I need to check it before I can order. Nothing was ordered or paid.",
		"admit", "--deal", first, "--pack", retailPackPath(t))
	second := packDeal(t, 900, 5000, v1Opening)
	assert.Contains(t, v1Err(t, "admit", "--deal", second, "--pack", retailPackPath(t)), "did not pass your retail rules", "a later deal")
	refusedWhole(t, "This shop showed a History card before that did not pass your rules. I can't order from it until it shows one that does. Nothing was ordered or paid.",
		"admit", "--deal", second, "--pack", retailPackPath(t))
	other := packDeal(t, 900, 5000, strings.Replace(v1Opening, "kettle.example", "teapot.example", 1))
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", other, "--pack", retailPackPath(t))["verdict"], "another shop")

	*c.now = c.now.Add(time.Millisecond) // the next card, in the same second
	res, err = admitWithCard(t, second, "--card", c.answer, "--card-anchor", c.anchor)
	require.NoError(t, err, "%v", res)
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", packDeal(t, 900, 5000, v1Opening), "--pack", retailPackPath(t))["verdict"], "a later order needs no card again")
}

// A card that cannot be checked limits this order, says so, and is not held
// against the shop.
func TestARetailCardThatCannotBeTiedLimitsThisOrderOnly(t *testing.T) {
	c := servedShopCard(t, standardhistory.Derivation5)
	c.buyerFor(t)
	page := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://elsewhere.example/")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	named := ucpProfile(t, c.signer)
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		opening string
		why     string
	}{
		"no profile":        {page(404, ""), v1Opening, "publishes no keys"},
		"a redirect":        {page(302, named), v1Opening, "HTTP 302"},
		"not JSON":          {page(200, "<html>"), v1Opening, "could not be read"},
		"too large":         {page(200, named+strings.Repeat(" ", shopProfileLimit)), v1Opening, "could not be read"},
		"no record_kids":    {page(200, strings.Replace(named, "record_kids", "other", 1)), v1Opening, "publishes no record key"},
		"not a signing key": {page(200, strings.Replace(named, `"use":"sig"`, `"use":"enc"`, 1)), v1Opening, "publishes no record key"},
		// An ML-DSA record key alone ties no card, and is never "failed" (#3595).
		"only an ML-DSA key": {page(200, withMLDSAKey(t, named, strings.Repeat("ab", mldsa.MLDSA65PublicKeySize), `"records-mldsa"`)), v1Opening, "publishes no record key"},
		"a marketplace":      {page(200, named), `{"type": "purchase", "who": {"name": "Kettle", "domain": "etsy.com", "profile_id": "etsy:kettle"}, "recourse": {"rail": "card", "refundable": true}}`, "names no website of the shop's own"},
	} {
		t.Run(name, func(t *testing.T) {
			shopWebsite(t, tc.handler)
			dealID := packDeal(t, 900, 5000, tc.opening)
			res, err := admitWithCard(t, dealID, "--card", c.answer, "--card-anchor", c.anchor)
			require.ErrorIs(t, err, evidencecli.ErrRefused)
			assert.Equal(t, "LIMIT", res["verdict"])
			assert.Equal(t, servedCardUntied, cardStateOf(res))
			assert.Equal(t, true, res["card_received"], "never said to be no card")
			assert.Contains(t, err.Error(), cardNotTied)
			assert.Contains(t, err.Error(), tc.why)
			assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t)), "showed a History card for this order", "this order, with the card left out")
			later := packDeal(t, 900, 5000, tc.opening)
			assert.Equal(t, "GO", dealRun(t, "admit", "--deal", later, "--pack", retailPackPath(t))["verdict"], "not held against the shop")
		})
	}
	asked := shopWebsite(t, page(200, named))
	res, err := admitWithCard(t, packDeal(t, 900, 5000, v1Opening), "--card", writeJSON(t, `{"a":1}`))
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Equal(t, servedCardUntied, cardStateOf(res))
	assert.Empty(t, *asked, "a file that is no answer asks no website")
}

// The shop's website is read only at a public address: the opening's domain
// cannot point the plugin at a host inside the person's network.
func TestAShopsKeysAreReadOnlyAtAPublicAddress(t *testing.T) {
	for _, a := range []string{"127.0.0.1:443", "10.0.0.1:443", "169.254.169.254:443", "100.64.0.1:443", "198.18.0.1:443", "[::1]:443", "[fd00::1]:443", "[::ffff:127.0.0.1]:443"} {
		assert.Error(t, publicAddressOnly("tcp", a, nil), a)
	}
	assert.NoError(t, publicAddressOnly("tcp", "93.184.215.14:443", nil))
	assert.NoError(t, publicAddressOnly("tcp", "[2606:2800:21f:cb07:6820:80da:af6b:8b2c]:443", nil))
}

// A shop's signed refusal is no card: the agent is told to go on without one.
func TestAShopsRefusalIsNoRetailCard(t *testing.T) {
	newV1Side(t)
	withSession(t, func(s *dealSession) {
		signer, err := evidencebook.NewEd25519Signer(s.key)
		require.NoError(t, err)
		refusal, err := evidencebook.Refusal{RequestDigest: strings.Repeat("a", 64), Reason: evidencebook.ReasonPolicyDeclined, IssuedAt: "2026-11-03T10:00:00Z", KeyID: evidencebook.KeyID(signer)}.Sign(t.Context(), signer)
		require.NoError(t, err)
		reply, err := evidencerequest.EncodeReply(evidencerequest.MediaTypeJSON, nil, &refusal)
		require.NoError(t, err)
		_, err = readServedCard(t.Context(), reply.Octets, nil, "kettle.example", nil)
		assert.ErrorContains(t, err, "not a History card")
	})
}

// What a refusal says of a card that verified and did not pass the rules.
func TestARetailCardsFailedRowsAreSaid(t *testing.T) {
	row := func(id, result string) admission.RowResult { return admission.RowResult{Row: id, Result: result} }
	c := servedCard{State: servedCardVerified, disputes: &admission.Disputes{Decided: &admission.Decided{Against: 2, Of: 3}}}
	assert.Empty(t, c.failedRows([]admission.RowResult{row("card-fresh", "pass"), row("disputes-against", "pass")}))
	assert.Equal(t, "it shows 2 dispute(s) decided against the shop", c.failedRows([]admission.RowResult{row("disputes-against", "fail")}))
	assert.Equal(t, "it shows 2 dispute(s) decided against the shop", c.failedRows([]admission.RowResult{row("card-fresh", "fail"), row("disputes-against", "fail")}), "with no known time, its age is said by its own reason")
	c.disputes.Decided = nil
	assert.Contains(t, c.failedRows([]admission.RowResult{row("disputes-against", "fail")}), "does not say how the disputes")
}

// Which failures of a card count against the shop later: only a verified card
// whose one fault is that it has no known time does not.
func TestARetailCardOfNoKnownTimeIsNotHeldAgainstTheShop(t *testing.T) {
	packBytes, err := os.ReadFile(retailPackPath(t))
	require.NoError(t, err)
	p, err := admission.Load(packBytes)
	require.NoError(t, err)
	now := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	lost := &admission.Disputes{Decided: &admission.Decided{Against: 1, Of: 1}}
	none := &admission.Disputes{Decided: &admission.Decided{}}
	for name, tc := range map[string]struct {
		card             servedCard
		timeless, others bool
	}{
		"passes":                        {servedCard{State: servedCardVerified, disputes: none, witness: "w", witnessedTime: now.Add(-time.Hour)}, false, false},
		"no time":                       {servedCard{State: servedCardVerified, disputes: none}, true, false},
		"no time, a dispute against it": {servedCard{State: servedCardVerified, disputes: lost}, true, true},
		"too old":                       {servedCard{State: servedCardVerified, disputes: none, witness: "w", witnessedTime: now.Add(-8 * 24 * time.Hour)}, false, true},
		"failed":                        {servedCard{State: servedCardFailed}, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			wire := retailWire{Now: now.Format(time.RFC3339), Amount: "9.00", Currency: "USD", Card: tc.card.wire()}
			inputs, err := json.Marshal(wire)
			require.NoError(t, err)
			in, err := admission.DecodeInputs(inputs)
			require.NoError(t, err)
			out, err := retailEngineOutput(admission.Evaluate(p, in), nil)
			require.NoError(t, err)
			timeless, others, err := cardRowsFailed(&dealAdmission{Pack: packBytes, Inputs: inputs, Output: out, Card: &tc.card})
			require.NoError(t, err)
			assert.Equal(t, tc.timeless, timeless)
			assert.Equal(t, tc.others, others)
		})
	}
}

// A shop is told when its card goes out with no receipt, and a second file
// that cannot be written leaves nothing answered.
func TestRespondSaysWhetherAReceiptGoesWithTheCard(t *testing.T) {
	h := bothAgreed(t)
	h.seller.act(t)
	now := clockAt(t, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	dealRun(t, "standard-history", "declare", "--holder-kind", "node")
	*now = now.Add(time.Hour)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	request := request5(t, fullHistory, "")
	answer := filepath.Join(t.TempDir(), "answer.json")
	args := []string{"respond", "--request", request, "--requester", "a buyer", "--output", answer}

	require.NoError(t, os.WriteFile(answer+cardAnchorSuffix, []byte("{}"), 0o600))
	assert.Contains(t, v1Err(t, args...), "nothing was answered")
	assert.NoFileExists(t, answer)
	require.NoError(t, os.Remove(answer+cardAnchorSuffix))
	require.NoError(t, os.WriteFile(answer, []byte("an older answer"), 0o600))
	assert.Contains(t, v1Err(t, args...), "exists already")
	assert.NoFileExists(t, answer+cardAnchorSuffix, "never left beside another answer")
	require.NoError(t, os.Remove(answer))

	res := dealRun(t, args...)
	assert.Contains(t, res["note"], "no witness receipt is held")
	assert.FileExists(t, answer+cardAnchorSuffix)

	// An answer written, whose report alone failed, keeps its second file.
	withSession(t, func(s *dealSession) {
		raw, err := os.ReadFile(request)
		require.NoError(t, err)
		signer, err := evidencebook.NewEd25519Signer(s.key)
		require.NoError(t, err)
		c := &cobra.Command{}
		c.SetContext(t.Context())
		c.SetOut(noOutput{})
		check := evidencerequest.ParseRequest(evidencerequest.Message{Octets: raw, MediaType: evidencerequest.MediaTypeJSON})
		written := filepath.Join(t.TempDir(), "written.json")
		require.Error(t, s.respondStandardHistory(c, check, raw, "a buyer", written, signer))
		assert.FileExists(t, written)
		assert.FileExists(t, written+cardAnchorSuffix)
	})

	// A receipt that is held and does not verify is not said to be absent.
	_, note, err := cardAnchorFile(standardHistoryCard{Tick: evidencebook.CadenceTick{Witnessed: true, Checkpoint: []byte("x"),
		Receipt: &evidencebook.WitnessReceipt{TSURL: "https://witness.example", Receipt: []byte("not a receipt")}}}, witness.Directory{})
	require.NoError(t, err)
	assert.Contains(t, note, "does not verify against the witness")
	assert.NotContains(t, note, "deal tick")
}

// noOutput is a standard output that cannot be written.
type noOutput struct{}

func (noOutput) Write([]byte) (int, error) { return 0, errors.New("closed") }
