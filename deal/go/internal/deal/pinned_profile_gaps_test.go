// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/require"
)

// Group 7 (5/5): pinned-bytes tests for the functions and branches of
// deal_profile.go NOT covered by PR #4175 (fixed_bytes_profile_test.go) or
// existing tests (audit survivors DP02-DP03, DP05-DP08, DP11-DP31).
//
// Zero wall-clock or random dependency: all keys, nonces, and timestamps are
// fixed inputs.

type pg7ProfileGapsFixture struct {
	DealTexts        []pg7ProfileJSONCase    `json:"deal_texts"`
	LocalValues      []pg7LocalValuesCase    `json:"local_values"`
	SignerBaseline   []pg7SignerBaselineCase `json:"signer_baseline"`
	CounterpartyIDs  []pg7ProfileJSONCase    `json:"counterparty_ids"`
	AsToken          []pg7StringCase         `json:"as_token"`
	BuildDealRecord  []pg7RecordCase         `json:"build_deal_record"`
	CheckSealable    []pg7SealableCase       `json:"check_sealable"`
	ChannelAndSource []pg7TokenCase          `json:"channel_and_source"`
	Normalize        []pg7NormalizeCase      `json:"normalize"`
}

type pg7ProfileJSONCase struct {
	Name   string `json:"name"`
	JCS    string `json:"jcs"`
	Digest string `json:"digest"`
}

type pg7LocalValuesCase struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type pg7SignerBaselineCase struct {
	Name  string `json:"name"`
	Same  bool   `json:"same"`
	Known bool   `json:"known"`
}

type pg7StringCase struct {
	Name string `json:"name"`
	Got  string `json:"got"`
}

type pg7RecordCase struct {
	Name     string           `json:"name"`
	RawBytes pgSharedRawBytes `json:"raw_bytes"`
	JCS      string           `json:"jcs,omitempty"`
	Digest   string           `json:"digest"`
	Err      *pg7ErrRecord    `json:"err,omitempty"`
}

type pg7SealableCase struct {
	Name string        `json:"name"`
	Err  *pg7ErrRecord `json:"err,omitempty"`
}

type pg7TokenCase struct {
	Name string        `json:"name"`
	Got  string        `json:"got"`
	Err  *pg7ErrRecord `json:"err,omitempty"`
}

type pg7NormalizeCase struct {
	Name string        `json:"name"`
	JCS  string        `json:"jcs,omitempty"`
	Err  *pg7ErrRecord `json:"err,omitempty"`
}

func TestPinnedProfileGaps(t *testing.T) {
	pg7IsolateEnv(t)
	key := pg7Secret32("profile-gaps-key")
	at := "2026-11-02T10:00:00Z"
	nonces := func(names ...string) map[string]string {
		m := map[string]string{}
		for _, n := range names {
			m[n] = pg7Hex32("nonce:" + n)
		}
		return m
	}

	var out pg7ProfileGapsFixture

	// 1. dealTexts: uncovered branches (DP02 wrapped headers, DP03 snapshot posting,
	// sale item_ref + bounds, thread/thread_opened/sale_cut, task_authority,
	// acceptance, platform, disclosure, outcome, claim).
	for _, tc := range []struct {
		name string
		ev   dealEvent
	}{
		{"evidence_wrapped_headers_and_detail", dealEvent{
			Kind: "evidence",
			Evidence: &dealEvidence{
				Detail: "Carrier proof attached",
				Email:  &merchantEmail{Parsed: merchantEmailParsed{OrderID: "ORD-99"}},
				Obligation: &dealObligation{
					Kind:  "deliver_by",
					DueBy: "2026-11-10",
					Terms: "Ship within 3 days",
				},
				Wrapped: &dealWrapped{
					Headers: []byte(`{"X-Carrier":"FastShip","Date":"2026-11-02"}`),
				},
			},
		}},
		{"snapshot_posting_and_representing", dealEvent{
			Kind: "snapshot",
			Snapshot: &dealSnapshot{
				Description:  "Listing post",
				ItemRef:      pg7Hex32("item-ref"),
				Representing: &dealRepresenting{Class: "condition", Text: "Mint condition", Source: "photo-1"},
				Posting:      &dealPosting{Platform: "classifieds", Classes: []string{"condition"}, Text: "Lamp for sale, mint condition"},
			},
		}},
		{"sale_with_bounds_and_item_ref", dealEvent{
			Kind:        "sale",
			ClaimCommit: dealClaimCommitVersion,
			Open: &dealOpen{
				ItemRef: pg7Hex32("sale-item"),
				Intent:  dealIntent{Verbatim: "Sell my lamp", MinTotalMinor: pg7Int64(4000)},
				Claims:  []dealClaim{{Text: "works great", Source: "owner"}},
			},
		}},
		{"sale_cut_and_threads", dealEvent{
			Kind:    "sale_cut",
			SaleCut: &dealSaleCut{Heads: []dealThreadHead{{Registration: pg7Hex32("reg-0"), Head: pg7Hex32("head-0")}, {Registration: pg7Hex32("reg-1"), Head: pg7Hex32("head-1")}}},
		}},
		{"thread_and_thread_opened", dealEvent{
			Kind:         "thread_opened",
			ThreadOpened: &dealThreadOpened{Registration: pg7Hex32("reg-0"), TaskAuthority: pg7Hex32("ta-0")},
		}},
		{"task_authority_all_fields", dealEvent{
			Kind:          "task_authority",
			SaleAuthority: pg7Hex32("sale-auth"),
			TaskAuthority: &dealIntent{Verbatim: "Sell it", MinTotalMinor: pg7Int64(4000), Confirmed: "confirmed yes", Rendered: "Card rendered"},
		}},
		{"disclosure_and_platform", dealEvent{
			Kind:     "platform_approval",
			Platform: &dealPlatformApproval{DisplayedText: "Pay $45?", UserText: "Yes, go ahead"},
		}},
		{"disclosure_fields", dealEvent{
			Kind:       "disclosure",
			Disclosure: &dealDisclosure{Fields: []dealDisclosureField{{Class: "email", Value: "alice@mail.example"}, {Class: "phone", Value: "+14155550100"}}},
		}},
	} {
		jcs, dig := pg7JCS(t, dealTexts(tc.ev))
		out.DealTexts = append(out.DealTexts, pg7ProfileJSONCase{Name: tc.name, JCS: jcs, Digest: dig})
	}

	// 2. dealLocalValues & localValuesBut (closes DP05, DP06, DP07, DP08).
	{
		// DP05: Disclosure field threshold (len==5 included, len==4 excluded).
		evDisc := dealEvent{
			Kind: "disclosure",
			Disclosure: &dealDisclosure{
				Fields: []dealDisclosureField{
					{Class: "code", Value: "1234"},
					{Class: "code", Value: " 12345 "},
				},
			},
		}
		out.LocalValues = append(out.LocalValues, pg7LocalValuesCase{
			Name: "disclosure_5_char_threshold", Values: dealLocalValues(nil, evDisc),
		})

		// DP06: Approval tapped button ShownOptions[Choice] exempted ONLY for ev itself, NOT an earlier event.
		longLabel := "Proceed and pay the full 45 dollars now"
		evApp := dealEvent{
			Kind: "approval",
			Approval: &dealApproval{
				Approver:     "user",
				Choice:       "proceed",
				Said:         longLabel,
				ShownOptions: map[string]string{"proceed": longLabel},
			},
		}
		out.LocalValues = append(out.LocalValues,
			pg7LocalValuesCase{Name: "approval_own_tapped_button_exempt", Values: dealLocalValues(nil, evApp)},
			pg7LocalValuesCase{Name: "approval_earlier_tapped_button_kept", Values: dealLocalValues([]sealedEvent{{Event: evApp}}, dealEvent{Kind: "message"})},
		)

		// DP07: Padded committed text >= 24 chars emits BOTH untrimmed and trimmed copies.
		evPad := dealEvent{
			Kind:    "message",
			Message: &dealMessage{Text: "  a long padded counterparty message over 24 chars  "},
		}
		out.LocalValues = append(out.LocalValues, pg7LocalValuesCase{
			Name: "padded_long_text_emits_both", Values: dealLocalValues(nil, evPad),
		})

		// DP08: Evidence.SettlementAccounts included alongside Who.
		evSettle := dealEvent{
			Kind: "evidence",
			Evidence: &dealEvidence{
				Who:                &dealWho{Name: "Seller Shop", Domain: "seller.example"},
				SettlementAccounts: []string{"acct-iban-001", "0xdeadbeef01"},
			},
		}
		out.LocalValues = append(out.LocalValues, pg7LocalValuesCase{
			Name: "evidence_settlement_accounts", Values: dealLocalValues(nil, evSettle),
		})
	}

	// 3. signerMatchesBaseline (closes DP11 subdomain checks both ways + email fallback).
	{
		passing := func(domain string) merchantEmailVerdict {
			return merchantEmailVerdict{
				Result:     "pass",
				FromDomain: domain,
				Signatures: []dealSignature{{Domain: domain, Result: "pass"}},
			}
		}
		for _, tc := range []struct {
			name string
			v    merchantEmailVerdict
			who  dealWho
		}{
			{"exact_domain", passing("shop.example"), dealWho{Domain: "shop.example"}},
			{"who_subdomain_of_signer", passing("shop.example"), dealWho{Domain: "orders.shop.example"}},
			{"signer_subdomain_of_who", passing("mail.shop.example"), dealWho{Domain: "shop.example"}},
			{"email_domain_fallback", passing("shop.example"), dealWho{Email: "sales@mail.shop.example"}},
			{"different_domain", passing("other.example"), dealWho{Domain: "shop.example"}},
			{"no_domain_or_email", passing("shop.example"), dealWho{Name: "Shop"}},
			{"no_passing_signature", merchantEmailVerdict{Result: "fail"}, dealWho{Domain: "shop.example"}},
		} {
			same, known := signerMatchesBaseline(tc.v, tc.who)
			out.SignerBaseline = append(out.SignerBaseline, pg7SignerBaselineCase{
				Name: tc.name, Same: same, Known: known,
			})
		}
	}

	// 4. counterpartyIDs (normalizable fields fingerprinted, bad values omitted).
	{
		ids := counterpartyIDs(key, dealWho{
			Name:   "Shop Example",
			Domain: "shop.example",
			Email:  "not-an-email",
			Phone:  "+1 415 555 0199",
			Payee:  "shop-payee-1",
		})
		jcs, dig := pg7JCS(t, ids)
		out.CounterpartyIDs = append(out.CounterpartyIDs, pg7ProfileJSONCase{
			Name: "mixed_valid_and_unnormalizable", JCS: jcs, Digest: dig,
		})
		emptyIDs := counterpartyIDs(key, dealWho{Email: "bad", Domain: "not a domain"})
		jcs, dig = pg7JCS(t, emptyIDs)
		out.CounterpartyIDs = append(out.CounterpartyIDs, pg7ProfileJSONCase{
			Name: "all_unnormalizable_empty", JCS: jcs, Digest: dig,
		})
	}

	// 5. asToken.
	for _, tc := range []struct{ name, in, fb string }{
		{"simple_normalized", "  Price Moved! ", "fallback"},
		{"digit_leading_uses_fallback", "123_rule", "fallback_tok"},
		{"empty_uses_fallback", "   ", "fallback_empty"},
		{"symbols_only_uses_fallback", "!!!", "fallback_sym"},
	} {
		out.AsToken = append(out.AsToken, pg7StringCase{
			Name: tc.name, Got: asToken(tc.in, tc.fb),
		})
	}

	// 6. buildDealRecord / encodeDealRecord: uncovered step kinds & all 7 unpinned refusals (closes DP12-DP20).
	baseEvents := []sealedEvent{
		{
			CapsuleID: "cap-open",
			Digest:    pg7Hex32("dig-open"),
			Sequence:  1,
			Event: dealEvent{
				DealID: pg7DealID, N: 1, Kind: "open", At: at,
				Open: &dealOpen{
					Type:    "purchase",
					Channel: "web",
					Intent:  dealIntent{Verbatim: "Buy lamp"},
					Who:     dealWho{Name: "Shop", Domain: "shop.example"},
					Terms:   dealTerms{Item: "lamp", PriceMinor: pg7Int64(4500), Currency: "USD"},
				},
			},
		},
		{
			CapsuleID: "cap-obl",
			Digest:    pg7Hex32("dig-obl"),
			Sequence:  2,
			Event: dealEvent{
				DealID: pg7DealID, N: 2, Kind: "evidence", At: at,
				Evidence: &dealEvidence{About: "terms", Source: "seller_message"},
			},
		},
		{
			CapsuleID: "cap-close",
			Digest:    pg7Hex32("dig-close"),
			Sequence:  3,
			Event: dealEvent{
				DealID: pg7DealID, N: 3, Kind: "close", At: at,
				Close: &dealCloseResult{Outcome: "ok"},
			},
		},
	}

	typedEvents := []sealedEvent{
		{
			CapsuleID: "cap-open-t",
			Digest:    pg7Hex32("dig-open-t"),
			Sequence:  1,
			Event: dealEvent{
				DealID: pg7DealID, N: 1, Kind: "open", At: at,
				Open: &dealOpen{
					Type:    "purchase",
					Records: recordsTyped,
					Channel: "web",
					Intent:  dealIntent{Verbatim: "Buy lamp"},
					Who:     dealWho{Name: "Shop", Domain: "shop.example"},
					Terms:   dealTerms{Item: "lamp", PriceMinor: pg7Int64(4500), Currency: "USD"},
				},
			},
		},
	}

	addRec := func(name string, ev dealEvent, evs []sealedEvent) {
		raw, dig, err := encodeDealRecord(ev, evs, key)
		if err != nil {
			out.BuildDealRecord = append(out.BuildDealRecord, pg7RecordCase{
				Name: name, RawBytes: pgSharedRawBytesOf(raw), Digest: dig, Err: pg7ErrOf(err, ""),
			})
			return
		}
		rb, jcs, _ := pgSharedRawJSON(t, raw)
		out.BuildDealRecord = append(out.BuildDealRecord, pg7RecordCase{
			Name: name, RawBytes: rb, JCS: jcs, Digest: dig,
		})
	}

	// Uncovered step kinds (successes).
	addRec("sale_root", dealEvent{
		DealID: "sale-7011223344556677", N: 1, Kind: "sale", At: at,
		Producer: pg7Producer, CommitAlg: dealprofile.CommitAlg,
		Nonces: nonces("verbatim", "bounds", "item_ref"),
		Open: &dealOpen{
			Type:    "sale",
			Demo:    true,
			ItemRef: pg7Hex32("sale-item-ref"),
			Intent:  dealIntent{Verbatim: "Sell my bike", PartyRole: "seller", MinTotalMinor: pg7Int64(10000)},
			Terms:   dealTerms{Item: "bike", PriceMinor: pg7Int64(12000), Currency: "USD", Handover: "in_person"},
		},
	}, nil)

	addRec("sale_thread", dealEvent{
		DealID: "sale-7011223344556677", N: 2, Kind: "thread", At: at,
		Nonces: nonces("thread_ref"),
		Thread: &dealThread{ThreadID: pg7DealID},
	}, baseEvents[:1])

	addRec("sale_thread_opened", dealEvent{
		DealID: "sale-7011223344556677", N: 3, Kind: "thread_opened", At: at,
		Nonces:       nonces("task_authority"),
		ThreadOpened: &dealThreadOpened{Registration: pg7Hex32("reg-1"), TaskAuthority: pg7Hex32("ta-1")},
	}, baseEvents[:1])

	addRec("sale_cut", dealEvent{
		DealID: "sale-7011223344556677", N: 4, Kind: "sale_cut", At: at,
		Nonces: nonces("head_0", "head_1"),
		SaleCut: &dealSaleCut{Heads: []dealThreadHead{
			{Registration: pg7Hex32("reg-0"), Head: pg7Hex32("head-0")},
			{Registration: pg7Hex32("reg-1"), Head: pg7Hex32("head-1")},
		}},
	}, baseEvents[:1])

	// DP19: sale_unpost.
	addRec("sale_unpost", dealEvent{
		DealID: "sale-7011223344556677", N: 5, Kind: "sale_unpost", At: at,
		SaleUnpost: &dealSaleUnpost{Platform: "classifieds", Post: pg7Hex32("post-act")},
	}, baseEvents[:1])

	addRec("sale_close", dealEvent{
		DealID: "sale-7011223344556677", N: 6, Kind: "sale_close", At: at,
	}, baseEvents[:1])

	addRec("outcome_note_with_confirms", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "outcome_note", At: at,
		Confirms:    "cap-close",
		OutcomeNote: &dealOutcomeNote{Reason: "seller_cancelled"},
	}, baseEvents)

	addRec("rules_verdict_with_confirms", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "rules_verdict", At: at,
		Confirms:     "cap-close",
		RulesVerdict: &dealRulesVerdict{Word: "met", PackDigest: pg7Hex32("pack-1")},
	}, baseEvents)

	addRec("counterparty_profile", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "counterparty_profile", At: at,
		CounterpartyProfile: &dealCounterpartyProfile{Check: "cap-open", Payee: pg7Hex32("payee-fp")},
	}, baseEvents)

	addRec("change_who_terms_recourse", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "change", At: at,
		Change: &dealChange{
			Source:   "seller_message",
			Who:      &dealWho{Domain: "newshop.example"},
			Terms:    &dealTerms{PriceMinor: pg7Int64(4800), When: "2026-11-05"},
			Recourse: &dealRecourse{Rail: "card", Refundable: pg7Bool(true)},
		},
	}, baseEvents)

	// DP20: close with carried obligations (both due_by and cancel_by).
	addRec("close_with_carried_obligations", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "close", At: at,
		Close: &dealCloseResult{
			Outcome:          "ok",
			UncheckedActions: 0,
			Carried: []dealCarried{
				{CapsuleID: "cap-obl", DueBy: "2026-11-10"},
				{CapsuleID: "cap-obl", CancelBy: "2026-11-12"},
			},
		},
	}, baseEvents)

	addRec("evidence_confirms_resolves_obligation_received_to_preimage", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "evidence", At: at,
		Confirms: "cap-close",
		Nonces:   nonces("detail", "terms"),
		Evidence: &dealEvidence{
			About:      "delivery",
			Source:     "wallet",
			Verified:   true,
			Detail:     "Payment settled",
			Resolves:   "cap-obl",
			ReceivedTo: "shop@pay.example",
			Preimage:   pg7Hex32("synthetic-test-hash-marker"),
			Who:        &dealWho{Domain: "shop.example", DomainAgeDays: pg7Int64(420)},
			Obligation: &dealObligation{
				Kind:        "deliver_by",
				DueBy:       "2026-11-10",
				TakesEffect: "2026-11-11",
				AmountMinor: pg7Int64(4500),
				Period:      "monthly",
				Terms:       "Deliver on time",
			},
		},
	}, baseEvents)

	// All 7 unpinned buildDealRecord refusals (DP12-DP18).
	addRec("refuse_missing_commitment_nonce", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "message", At: at,
		Message: &dealMessage{From: "counterparty", Channel: "web", Text: "hello"},
	}, baseEvents)

	addRec("refuse_open_unnormalizable_who", dealEvent{
		DealID: pg7DealID, N: 1, Kind: "open", At: at,
		Nonces: nonces("verbatim"),
		Open: &dealOpen{
			Type:    "purchase",
			Channel: "web",
			Intent:  dealIntent{Verbatim: "Buy lamp"},
			Who:     dealWho{Email: "not-an-email"},
			Terms:   dealTerms{Item: "lamp", Currency: "USD"},
		},
	}, nil)

	addRec("refuse_evidence_unnormalizable_received_to", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "evidence", At: at,
		Evidence: &dealEvidence{About: "pay", Source: "wallet", ReceivedTo: "   "},
	}, baseEvents)

	addRec("refuse_outcome_note_without_confirms", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "outcome_note", At: at,
		OutcomeNote: &dealOutcomeNote{Reason: "seller_cancelled"},
	}, baseEvents)

	addRec("refuse_rules_verdict_without_confirms", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "rules_verdict", At: at,
		RulesVerdict: &dealRulesVerdict{Word: "met", PackDigest: pg7Hex32("pack-1")},
	}, baseEvents)

	addRec("refuse_unknown_step_kind", dealEvent{
		DealID: pg7DealID, N: 4, Kind: "bogus_kind", At: at,
	}, baseEvents)

	addRec("refuse_counterparty_class_on_typed_deal", dealEvent{
		DealID: pg7DealID, N: 2, Kind: "snapshot", At: at,
		Snapshot: &dealSnapshot{Action: "pay", CounterpartyClass: "business_agent"},
	}, typedEvents)

	// 7. checkSealable (closes DP21 typed schema wording, DP22 v0 schema wording,
	// plus non-schema privacy leak refusal).
	{
		// DP22: x-deal-v0 schema failure.
		v0BadPayload := []byte(`{"body":{},"x-deal-v0":{"canonicalization":"jcs","deal_id":"` + pg7DealID + `","profile":"x-deal-v0","record_type":"baseline"}}`)
		err := checkSealable(v0BadPayload, nil, dealEvent{})
		require.Error(t, err)
		out.CheckSealable = append(out.CheckSealable, pg7SealableCase{
			Name: "refuse_v0_schema", Err: pg7ErrOf(err, ""),
		})

		// DP21: typed record schema failure (`the action-record/v0 record schema`).
		typedBadPayload := []byte(`{"body":{},"canonicalization":"jcs","type":"action-record/v0"}`)
		err = checkSealable(typedBadPayload, nil, dealEvent{})
		require.Error(t, err)
		out.CheckSealable = append(out.CheckSealable, pg7SealableCase{
			Name: "refuse_typed_record_schema", Err: pg7ErrOf(err, ""),
		})

		// Privacy leak refusal (local value appears in clear in payload -> sealError).
		leakEv := dealEvent{
			DealID: pg7DealID, N: 1, Kind: "open", At: at,
			Nonces: nonces("verbatim"),
			Open: &dealOpen{
				Type:    "purchase",
				Channel: "web",
				Intent:  dealIntent{Verbatim: "Buy lamp"},
				Who:     dealWho{Name: "Shop", Domain: "shop.example"},
				Terms:   dealTerms{Item: "lamp from shop.example", Currency: "USD"},
			},
		}
		leakPayload, _, encErr := encodeDealRecord(leakEv, nil, key)
		require.NoError(t, encErr)
		err = checkSealable(leakPayload, nil, leakEv)
		require.Error(t, err)
		out.CheckSealable = append(out.CheckSealable, pg7SealableCase{
			Name: "refuse_local_value_leak", Err: pg7ErrOf(err, ""),
		})
	}

	// 8. channelToken & sourceToken (closes DP23, DP24, DP25, DP26).
	for _, tc := range []struct{ name, in string }{
		{"channel_empty", "   "},
		{"channel_namespaced", " Com.Example.My_Chat "},
		{"channel_seeded", "WhatsApp"},
		{"channel_alias_messenger", "Facebook Messenger"},
		{"channel_alias_text_message", "text message"},
		{"channel_alias_in_person_meeting", "in_person_meeting"},
		{"channel_fallback_other", "carrier pigeon"},
	} {
		out.ChannelAndSource = append(out.ChannelAndSource, pg7TokenCase{
			Name: tc.name, Got: channelToken(tc.in),
		})
	}
	for _, tc := range []struct{ name, in string }{
		{"source_namespaced", "com.example.order_feed"},
		{"source_word", "Seller Message"},
		{"source_refuse_digits", "12345"},
		{"source_refuse_empty", "   "},
	} {
		got, err := sourceToken(tc.in)
		out.ChannelAndSource = append(out.ChannelAndSource, pg7TokenCase{
			Name: tc.name, Got: got, Err: pg7ErrOf(err, ""),
		})
	}

	// 9. normalizeTerms, normalizeOpen, normalizeNote (closes DP27, DP28, DP29, DP30, DP31).
	{
		// DP27: bad condition key refusal + valid normalization.
		goodTerms := dealTerms{Currency: " usd ", Handover: " Shipped ", Conditions: map[string]string{"return_window": "14d"}}
		require.NoError(t, normalizeTerms(&goodTerms))
		jcs, _ := pg7JCS(t, goodTerms)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "terms_valid", JCS: jcs})

		badCond := dealTerms{Currency: "usd", Conditions: map[string]string{"Bad-Key!": "1"}}
		err := normalizeTerms(&badCond)
		require.Error(t, err)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "terms_refuse_bad_condition_key", Err: pg7ErrOf(err, "")})

		badHandover := dealTerms{Handover: "drone"}
		err = normalizeTerms(&badHandover)
		require.Error(t, err)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "terms_refuse_bad_handover", Err: pg7ErrOf(err, "")})

		// normalizeOpen: empty channel -> other, seller defaults ordered_representations, strips claim authority.
		openSeller := dealOpen{
			Type:   "purchase",
			Intent: dealIntent{Verbatim: "Sell bike", PartyRole: dealRoleSeller},
			Claims: []dealClaim{{Text: "new", Source: "Seller Note", SourceKind: "merchant", AuthorizedBy: "spoofed-id", Unchecked: true, Rule: "spoofed"}},
			Terms:  dealTerms{Currency: "usd", Handover: "in_person"},
		}
		require.NoError(t, normalizeOpen(&openSeller))
		jcs, _ = pg7JCS(t, openSeller)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "open_seller_defaults_and_strips_claim", JCS: jcs})

		// DP28: buyer with ordered_representations refused.
		emptyReps := []string{}
		openBuyerReps := dealOpen{
			Type:   "purchase",
			Intent: dealIntent{Verbatim: "Buy bike", PartyRole: "buyer", OrderedRepresentations: &emptyReps},
		}
		err = normalizeOpen(&openBuyerReps)
		require.Error(t, err)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "open_refuse_buyer_ordered_reps", Err: pg7ErrOf(err, "")})

		// DP29: normalizeNote disclosure empty To -> "counterparty", channel alias, class lowercased.
		noteDisc := dealEvent{
			Kind: "disclosure",
			Disclosure: &dealDisclosure{
				Channel: "Facebook Messenger",
				Fields:  []dealDisclosureField{{Class: " Email ", Value: "a@b.example"}},
			},
		}
		require.NoError(t, normalizeNote(&noteDisc))
		jcs, _ = pg7JCS(t, noteDisc.Disclosure)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "note_disclosure_defaults_to_counterparty", JCS: jcs})

		// DP30: normalizeNote change with DomainAgeDays refused.
		noteChangeAge := dealEvent{
			Kind:   "change",
			Change: &dealChange{Source: "web", Who: &dealWho{DomainAgeDays: pg7Int64(10)}},
		}
		err = normalizeNote(&noteChangeAge)
		require.Error(t, err)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "note_change_refuse_domain_age", Err: pg7ErrOf(err, "")})

		// DP31: normalizeNote intent with blank Verbatim refused.
		noteBlankIntent := dealEvent{
			Kind:   "intent",
			Intent: &dealIntent{Verbatim: "   "},
		}
		err = normalizeNote(&noteBlankIntent)
		require.Error(t, err)
		out.Normalize = append(out.Normalize, pg7NormalizeCase{Name: "note_intent_refuse_blank_verbatim", Err: pg7ErrOf(err, "")})
	}

	pg7Compare(t, "profile_gaps.json", pg7Marshal(t, out))
}
