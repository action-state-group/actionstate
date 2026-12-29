// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"
	"testing/cryptotest"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/require"
)

type pg3CheckInputCase struct {
	Name                    string `json:"name"`
	PaymentRefAfter         string `json:"payment_ref_after"`
	AfterPaymentFlagCleared bool   `json:"after_payment_flag_cleared"`
	ErrorKind               string `json:"error_kind,omitempty"`
	Error                   string `json:"error,omitempty"`
	SafeError               string `json:"safe_error,omitempty"`
}

type pg3CapsuleWithInputCase struct {
	Name       string `json:"name"`
	IsNil      bool   `json:"is_nil"`
	CapsuleJCS string `json:"capsule_jcs,omitempty"`
	SHA256     string `json:"capsule_jcs_sha256,omitempty"`
	ErrorKind  string `json:"error_kind,omitempty"`
	Error      string `json:"error,omitempty"`
}

type pg3JournalCase struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	RecordsJCS string `json:"records_jcs,omitempty"`
	SHA256     string `json:"records_jcs_sha256,omitempty"`
	ErrorKind  string `json:"error_kind,omitempty"`
	Error      string `json:"error,omitempty"`
	SafeError  string `json:"safe_error,omitempty"`
}

type pg3UseCheckCase struct {
	Name           string `json:"name"`
	SessionV1After bool   `json:"session_v1_after,omitempty"`
	DKeySHA256     string `json:"dkey_sha256,omitempty"`
	Count          int    `json:"event_count"`
	EventsJCS      string `json:"events_jcs,omitempty"`
	SHA256         string `json:"events_jcs_sha256,omitempty"`
	ErrorKind      string `json:"error_kind,omitempty"`
	Error          string `json:"error,omitempty"`
	SafeError      string `json:"safe_error,omitempty"`
}

type pg3V1CheckSuite struct {
	Target           string                    `json:"target"`
	CheckInput       []pg3CheckInputCase       `json:"v1_check_input"`
	CapsuleWithInput []pg3CapsuleWithInputCase `json:"v1_capsule_with_input"`
	JournalOps       []pg3JournalCase          `json:"v1_journal_and_matches"`
	UseV1CheckCases  []pg3UseCheckCase         `json:"use_v1_check"`
}

func TestPinnedV1Check(t *testing.T) {
	ctx := t.Context()

	// 1. v1CheckInput (all validation and normalization branches).
	var inputCases []pg3CheckInputCase
	for _, tc := range []struct {
		name string
		snap dealSnapshot
	}{
		{
			name: "pay_with_trimmed_payment_ref",
			snap: dealSnapshot{Action: "pay", PaymentRef: "  ord-2026-0001  "},
		},
		{
			name: "pay_with_payment_ref_after_payment_clears_flag",
			snap: dealSnapshot{Action: "pay", PaymentRefAfterPayment: true},
		},
		{
			name: "non_pay_without_payment_ref",
			snap: dealSnapshot{Action: "commit"},
		},
		{
			name: "refuse_offer_action",
			snap: dealSnapshot{Action: offerAction},
		},
		{
			name: "refuse_after_payment_on_non_pay",
			snap: dealSnapshot{Action: "commit", PaymentRefAfterPayment: true},
		},
		{
			name: "refuse_both_after_payment_and_ref",
			snap: dealSnapshot{Action: "pay", PaymentRef: "ord-1", PaymentRefAfterPayment: true},
		},
		{
			name: "refuse_pay_missing_ref_and_flag",
			snap: dealSnapshot{Action: "pay"},
		},
		{
			name: "refuse_payment_ref_on_non_pay",
			snap: dealSnapshot{Action: "commit", PaymentRef: "ord-1"},
		},
		{
			name: "refuse_card_number_in_payment_ref",
			snap: dealSnapshot{Action: "pay", PaymentRef: "4111-1111-1111-1111"},
		},
	} {
		snap := tc.snap
		err := v1CheckInput(&snap)
		k, txt, safe := pg3ErrInfo(err)
		inputCases = append(inputCases, pg3CheckInputCase{
			Name:                    tc.name,
			PaymentRefAfter:         snap.PaymentRef,
			AfterPaymentFlagCleared: !snap.PaymentRefAfterPayment,
			ErrorKind:               k,
			Error:                   txt,
			SafeError:               safe,
		})
	}

	// 2. v1CapsuleWithInput (missing id, opening step at index 0, follow-up change at index 2).
	var capsuleCases []pg3CapsuleWithInputCase
	{
		p := newPG3Party(t, "buyer", "v1check-cap", true)
		s := p.session
		s.dkey = dealprofile.DealKey(s.secret, pg3DealID)

		openEv := pg3FixEvent(pg3DealID, nil, pg3BaseTime, pg3BuyerOpenEvent())
		openRaw, err := json.Marshal(openEv)
		require.NoError(t, err)
		openSealed := sealedEvent{
			CapsuleID: v1EventID(pg3DealID, 1),
			Digest:    digestBytesHex(openRaw),
			Sequence:  1,
			Event:     openEv,
		}
		intentEv := pg3FixEvent(pg3DealID, []sealedEvent{openSealed}, pg3BaseTime.Add(time.Minute), dealEvent{
			Kind:   "intent",
			Intent: &openEv.Open.Intent,
		})
		intentEv.Journey = ""
		intentSealed := sealedEvent{
			CapsuleID: v1EventID(pg3DealID, 2),
			Digest:    pg3Hex32("v1check-intent"),
			Sequence:  2,
			Event:     intentEv,
		}
		changeEv := pg3FixEvent(pg3DealID, []sealedEvent{openSealed, intentSealed}, pg3BaseTime.Add(2*time.Minute), dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "checkout_page",
				Terms:  &dealTerms{Item: "example lamp", PriceMinor: pg3Int64Ptr(4600), Currency: "USD"},
			},
		})
		changeSealed := sealedEvent{
			CapsuleID: v1EventID(pg3DealID, 3),
			Digest:    pg3Hex32("v1check-change"),
			Sequence:  3,
			Event:     changeEv,
		}
		events := []sealedEvent{openSealed, intentSealed, changeSealed}

		for _, tc := range []struct {
			name string
			id   string
		}{
			{"missing_capsule_id_returns_nil", pg3Hex32("missing-step")},
			{"opening_step_at_index_0", openSealed.CapsuleID},
			{"followup_change_at_index_2", changeSealed.CapsuleID},
		} {
			got, err := s.v1CapsuleWithInput(tc.id, events)
			c := pg3CapsuleWithInputCase{Name: tc.name, IsNil: got == nil}
			if err != nil {
				c.ErrorKind, c.Error, _ = pg3ErrInfo(err)
			} else if got != nil {
				c.CapsuleJCS, c.SHA256 = pg3JCS(t, got)
			}
			capsuleCases = append(capsuleCases, c)
		}
	}

	// 3. v1JournalRecords, v1DealJournal, v1JournalMatchesEvents, and useV1Check.
	var journalCases []pg3JournalCase
	var useCheckCases []pg3UseCheckCase
	{
		// Unmigrated store refusal on useV1Check.
		pUnmig := newPG3Party(t, "buyer", "v1check-unmig", false)
		_, err := pUnmig.session.useV1Check(ctx, pg3DealID)
		k, txt, safe := pg3ErrInfo(err)
		useCheckCases = append(useCheckCases, pg3UseCheckCase{
			Name: "refuse_unmigrated_store", ErrorKind: k, Error: txt, SafeError: safe,
		})

		// Real agreed deal (buyer + seller) to test both non-agreed and agreed paths.
		h := pg3MakeAgreedDeal(t, "v1check-main", false)
		s := h.buyer.session
		dealID := h.dealID

		// Empty journal before sealing steps on another deal.
		_, err = s.useV1Check(ctx, pg3OtherDealID)
		k, txt, safe = pg3ErrInfo(err)
		useCheckCases = append(useCheckCases, pg3UseCheckCase{
			Name: "refuse_empty_deal_no_intent", ErrorKind: k, Error: txt, SafeError: safe,
		})

		// Seal opening + opening intent + detail_change for dealID via storeV1.
		openEv := pg3BuyerOpenEvent()
		p1 := pg3DeterministicStep(t, s, dealID, nil, h.buyer.now, openEv, false, true)
		p2 := v1PendingStep{ev: new(dealEvent)}
		p2.step = dealapi.JournalStep{
			Kind: "intent",
			Build: func(sf dealapi.StepFacts) (dealapi.StepParts, error) {
				local1, err := json.Marshal(*p1.ev)
				if err != nil {
					return dealapi.StepParts{}, err
				}
				after1 := []sealedEvent{{
					CapsuleID: v1EventID(dealID, p1.ev.N),
					Digest:    digestBytesHex(local1),
					Sequence:  uint64(p1.ev.N),
					Event:     *p1.ev,
				}}
				inner := pg3DeterministicStep(t, s, dealID, after1, h.buyer.now, dealEvent{
					Kind:   "intent",
					Intent: &openEv.Open.Intent,
				}, true, false)
				parts, err := inner.step.Build(sf)
				*p2.ev = *inner.ev
				return parts, err
			},
		}
		batch1, err := s.storeV1(ctx, dealID, p1, p2)
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(time.Minute)
		se3, err := s.sealV1Step(ctx, dealID, batch1, dealEvent{
			Kind: "change",
			Change: &dealChange{
				Source: "checkout_page",
				Terms:  &dealTerms{Item: "example lamp", PriceMinor: pg3Int64Ptr(4600), Currency: "USD"},
			},
		})
		require.NoError(t, err)
		allEvs := append(batch1, se3)

		// Also append an unrelated non-xdealv1 payload directly to the journal book so
		// v1JournalRecords proves it skips non-xdealv1 payloads cleanly.
		jBook, err := s.shelf.Journal(ctx)
		require.NoError(t, err)
		_, err = jBook.Append(ctx, evidencebook.Entry{
			RecordType:    "observation",
			EpistemicType: evidencebook.ObservedEvent,
			SubjectRef:    "non-xdealv1-note",
			Payloads:      [][]byte{[]byte(`{"not":"x-deal-v1"}`)},
		})
		require.NoError(t, err)

		// v1JournalRecords (all journal records in order, skipping non-xdealv1).
		jRecs, err := s.v1JournalRecords(ctx)
		require.NoError(t, err)
		type jrSummary struct {
			Digest string `json:"digest"`
			Type   string `json:"record_type"`
			DealID string `json:"deal_id,omitempty"`
		}
		jrRows := make([]jrSummary, len(jRecs))
		for i, jr := range jRecs {
			jrRows[i] = jrSummary{Digest: jr.digest, Type: jr.rec.Block.RecordType, DealID: jr.rec.Block.DealID}
		}
		jcs, sum := pg3JCS(t, jrRows)
		journalCases = append(journalCases, pg3JournalCase{
			Name: "v1JournalRecords_all_in_order", Count: len(jrRows), RecordsJCS: jcs, SHA256: sum,
		})

		// v1DealJournal for dealID (includes propose + admit + bound intent + detail_change).
		dj, err := s.v1DealJournal(ctx, dealID)
		require.NoError(t, err)
		jcs, sum = pg3JCS(t, dj)
		journalCases = append(journalCases, pg3JournalCase{
			Name: "v1DealJournal_for_deal", Count: len(dj), RecordsJCS: jcs, SHA256: sum,
		})

		// v1DealJournal for another deal with no records -> empty.
		djOther, err := s.v1DealJournal(ctx, pg3OtherDealID)
		require.NoError(t, err)
		journalCases = append(journalCases, pg3JournalCase{
			Name: "v1DealJournal_unknown_deal_empty", Count: len(djOther),
		})

		// v1JournalMatchesEvents passes when every journal overlay record is in events.
		err = s.v1JournalMatchesEvents(ctx, dealID, allEvs)
		require.NoError(t, err)
		journalCases = append(journalCases, pg3JournalCase{
			Name: "v1JournalMatchesEvents_matching_passes", Count: len(allEvs),
		})

		// v1JournalMatchesEvents refuses when a deal's detail_change is missing from events.
		err = s.v1JournalMatchesEvents(ctx, dealID, allEvs[:2])
		k, txt, safe = pg3ErrInfo(err)
		journalCases = append(journalCases, pg3JournalCase{
			Name: "v1JournalMatchesEvents_outside_record_refused", ErrorKind: k, Error: txt, SafeError: safe,
		})

		// useV1Check on agreed deal succeeds (resets s.v1/s.dkey first so
		// dropping s.v1 = true fails, and walks ownBookV1 -> reconcileV1Acts -> v1JournalMatchesEvents).
		s.v1 = false
		s.dkey = nil
		gotEvs, err := s.useV1Check(ctx, dealID)
		require.NoError(t, err)
		eJCS, eSum := pg3JCS(t, summarizePG3Events(gotEvs))
		useCheckCases = append(useCheckCases, pg3UseCheckCase{
			Name:           "agreed_deal_useV1Check_passes",
			SessionV1After: s.v1,
			DKeySHA256:     digestBytesHex(s.dkey),
			Count:          len(gotEvs),
			EventsJCS:      eJCS,
			SHA256:         eSum,
		})

		// Interrupted act on seller's agreed deal: seal a return_received_unused
		// perform record directly into the book without writing its local event,
		// then call useV1Check -> reconcileV1Acts must record step 3 locally.
		{
			ss := h.seller.session
			ss.dkey = dealprofile.DealKey(ss.secret, dealID)
			sellerOpen := dealEvent{
				Kind: "open",
				Open: &dealOpen{
					Type:    "purchase",
					Channel: "web",
					Intent: dealIntent{
						Verbatim:      "sell the example lamp for at least 40 USD",
						PartyRole:     dealRoleSeller,
						MinTotalMinor: pg3Int64Ptr(4000),
						Allowed:       []string{"offer", "commit"},
					},
					Who:      dealWho{Name: "Example Buyer", Domain: "buyer.example"},
					Terms:    dealTerms{Item: "example lamp", PriceMinor: pg3Int64Ptr(4500), Currency: "USD"},
					Recourse: dealRecourse{Rail: "card", Refundable: pg3BoolPtr(true)},
				},
			}
			sp1 := pg3DeterministicStep(t, ss, dealID, nil, h.seller.now, sellerOpen, false, true)
			sp2 := v1PendingStep{ev: new(dealEvent)}
			sp2.step = dealapi.JournalStep{
				Kind: "intent",
				Build: func(sf dealapi.StepFacts) (dealapi.StepParts, error) {
					local1, mErr := json.Marshal(*sp1.ev)
					if mErr != nil {
						return dealapi.StepParts{}, mErr
					}
					after1 := []sealedEvent{{
						CapsuleID: v1EventID(dealID, sp1.ev.N),
						Digest:    digestBytesHex(local1),
						Sequence:  uint64(sp1.ev.N),
						Event:     *sp1.ev,
					}}
					inner := pg3DeterministicStep(t, ss, dealID, after1, h.seller.now, dealEvent{
						Kind:   "intent",
						Intent: &sellerOpen.Open.Intent,
					}, true, false)
					parts, bErr := inner.step.Build(sf)
					*sp2.ev = *inner.ev
					return parts, bErr
				},
			}
			sBatch, sErr := ss.storeV1(ctx, dealID, sp1, sp2)
			require.NoError(t, sErr)
			require.Len(t, sBatch, 2)

			h.seller.now = h.seller.now.Add(2 * time.Minute)
			acted, pErr := ss.store.Perform(ctx, dealID, dealapi.PerformIn{
				Act:      "return_received_unused",
				Observed: "box_sealed",
			})
			require.NoError(t, pErr)
			require.NotEmpty(t, acted.Digest)

			ss.v1 = false
			ss.dkey = nil
			cryptotest.SetGlobalRandom(t, 405432)
			recEvs, rErr := ss.useV1Check(ctx, dealID)
			require.NoError(t, rErr)
			require.Len(t, recEvs, 3)
			rJCS, rSum := pg3JCS(t, summarizePG3Events(recEvs))
			useCheckCases = append(useCheckCases, pg3UseCheckCase{
				Name:           "agreed_deal_reconciles_interrupted_act",
				SessionV1After: ss.v1,
				DKeySHA256:     digestBytesHex(ss.dkey),
				Count:          len(recEvs),
				EventsJCS:      rJCS,
				SHA256:         rSum,
			})
		}

		// Delete local step 3 while keeping the detail_change in the journal -> useV1Check refuses with ErrConflict.
		_, err = s.db.ExecContext(ctx, `DELETE FROM deal_v1_events WHERE deal_id=? AND n=3`, dealID)
		require.NoError(t, err)
		_, err = s.useV1Check(ctx, dealID)
		k, txt, safe = pg3ErrInfo(err)
		useCheckCases = append(useCheckCases, pg3UseCheckCase{
			Name: "refuse_journal_record_missing_local_step", ErrorKind: k, Error: txt, SafeError: safe,
		})

		// Also check unagreed deal path (OwnAgreementID == "") in useV1Check:
		pOffer := newPG3Party(t, "buyer", "v1check-unagreed", true)
		uOffer, err := pOffer.session.store.Offer(ctx, pg3BuyerOfferBody(pg3PubHex(pg3Ed25519Key("seller:signing")), nil), "unagreed")
		require.NoError(t, err)
		uDealID := uOffer.DealID
		pOffer.session.dkey = dealprofile.DealKey(pOffer.session.secret, uDealID)
		up1 := pg3DeterministicStep(t, pOffer.session, uDealID, nil, pOffer.now, openEv, false, true)
		_, err = pOffer.session.storeV1(ctx, uDealID, up1)
		require.NoError(t, err)
		pOffer.session.v1 = false
		pOffer.session.dkey = nil
		uEvs, err := pOffer.session.useV1Check(ctx, uDealID)
		require.NoError(t, err)
		uJCS, uSum := pg3JCS(t, summarizePG3Events(uEvs))
		useCheckCases = append(useCheckCases, pg3UseCheckCase{
			Name:           "unagreed_deal_useV1Check_passes",
			SessionV1After: pOffer.session.v1,
			DKeySHA256:     digestBytesHex(pOffer.session.dkey),
			Count:          len(uEvs),
			EventsJCS:      uJCS,
			SHA256:         uSum,
		})
	}

	suite := pg3V1CheckSuite{
		Target:           "deal/go/internal/deal/deal_v1_check.go",
		CheckInput:       inputCases,
		CapsuleWithInput: capsuleCases,
		JournalOps:       journalCases,
		UseV1CheckCases:  useCheckCases,
	}
	pg3Compare(t, "v1_check.json", pg3Marshal(t, suite))
}

type pg3EventSummary struct {
	CapsuleID string    `json:"capsule_id"`
	Digest    string    `json:"digest"`
	Sequence  uint64    `json:"sequence"`
	Event     dealEvent `json:"event"`
}

func summarizePG3Events(events []sealedEvent) []pg3EventSummary {
	out := make([]pg3EventSummary, len(events))
	for i, se := range events {
		out[i] = pg3EventSummary{
			CapsuleID: se.CapsuleID,
			Digest:    se.Digest,
			Sequence:  se.Sequence,
			Event:     se.Event,
		}
	}
	return out
}
