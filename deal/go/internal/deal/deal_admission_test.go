// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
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
	approvedRetail(t)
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

	// 3a: no agreement cites a retail admit yet.
	offer := offerOf(t, dealID)
	assert.Contains(t, v1Err(t, "agree", offer), "not enabled yet")
	assert.Contains(t, v1Err(t, "agree", offer, "--admit", admit), "not enabled yet")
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
	assert.Contains(t, v1Err(t, "admit", "--deal", dealID, "--pack", retailPackPath(t), "--card", "x.json"), "--card is not supported yet")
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

// The person's own book with the shop: an earlier deal with the same shop
// whose final ruling went against the shop decides NO.
func TestAnAdverseRulingInTheOwnBookRefusesTheShop(t *testing.T) {
	approvedRetail(t)
	earlier := packDeal(t, 4000, 5000, v1Opening)
	// The earlier deal is agreed on a non-retail admission.
	dealRun(t, "admit", "--deal", earlier, "--input", engineOutput(t, "GO", true, nil))
	dealRun(t, "agree", offerOf(t, earlier), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	ruling := strings.Repeat("e", 64)
	at := evidencecli.Clock().UTC().Add(-24 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	rec := rulingRecordAt(t, at)
	seller := xdealv1.RoleSeller
	orig := v1ListSnapshot
	t.Cleanup(func() { v1ListSnapshot = orig })
	v1ListSnapshot = func(context.Context, *xdealv1.StatusProvider, string, xdealv1.ReportCopy) (xdealv1.ReportSnapshot, error) {
		return xdealv1.ReportSnapshot{
			Report: xdealv1.Report{Rows: []xdealv1.ReportRow{{ID: "paid_as_agreed", Status: rowstatus.Ruled, Ruling: &xdealv1.ReportRuling{Record: ruling, Against: &seller, Final: true}}}},
			Book:   xdealv1.ReportBook{Records: map[string]json.RawMessage{ruling: json.RawMessage(rec)}},
		}, nil
	}
	dealID := packDeal(t, 4000, 5000, v1Opening)
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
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
	assert.Equal(t, retailVerdict{At: at, Adverse: true, Final: true}, in.Own.Verdicts[0])
}

// rulingRecordAt is the case book's ruling fixture (against the seller), at at.
func rulingRecordAt(t *testing.T, at string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "deal-v1", "records", "challenge-by.json"))
	require.NoError(t, err)
	var f struct {
		Cases []struct {
			Record map[string]any `json:"record"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &f))
	rec := f.Cases[0].Record
	rec["x-deal-v1"].(map[string]any)["at"] = at
	delete(rec["body"].(map[string]any), "challenge_by")
	out, err := json.Marshal(rec)
	require.NoError(t, err)
	return out
}

func TestMinorDecimal(t *testing.T) {
	for in, want := range map[[2]int64]string{{4000, 2}: "40.00", {5, 2}: "0.05", {123, 0}: "123", {1, 11}: "0.00000000001"} {
		assert.Equal(t, want, minorDecimal(in[0], int(in[1])))
	}
}
