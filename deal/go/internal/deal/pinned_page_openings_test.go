// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal_page_openings.go
// (actionstate#4054 Group 6, sub-group 5).
//
// Expected bytes under testdata/pinned/group6/page_openings.json come from
// `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.

type pg6PageOpeningsFixture struct {
	DealPageOpenings map[string]pg6ReportJSONResult `json:"deal_page_openings"`
	StrOf            map[string]string              `json:"str_of"`
}

func pg6Commit(t *testing.T, nonce, text string) string {
	t.Helper()
	got, err := dealprofile.CommitText(nonce, text)
	require.NoError(t, err)
	return got
}

func pg6FP(t *testing.T, key []byte, kind, val string) string {
	t.Helper()
	got, err := dealprofile.Fingerprint(key, kind, val)
	require.NoError(t, err)
	return got
}

func TestPinnedPageOpenings(t *testing.T) {
	pg6IsolateEnv(t)
	dkey := pg3Secret32("pg6-page-openings-dkey")
	dkeyHex := hex.EncodeToString(dkey)

	askedNonce := pg3Hex32("asked-nonce")
	askedText := "buy one synthetic brass lamp"
	askedCommit := pg6Commit(t, askedNonce, askedText)

	card1Nonce := pg3Hex32("card1-nonce")
	card1Text := "CARD ONE: Pay 45 USD"
	card1Commit := pg6Commit(t, card1Nonce, card1Text)

	card2Nonce := pg3Hex32("card2-nonce")
	card2Text := "CARD TWO: Confirm shipping"
	card2Commit := pg6Commit(t, card2Nonce, card2Text)

	accNonce := pg3Hex32("acc-nonce")
	accText := "I accept your 45 USD offer"
	accCommit := pg6Commit(t, accNonce, accText)

	rep0Nonce := pg3Hex32("rep0-nonce")
	rep0Text := "brass base has one minor mark"
	rep0Commit := pg6Commit(t, rep0Nonce, rep0Text)

	rep1Nonce := pg3Hex32("rep1-nonce")
	rep1Text := "ships within 2 business days"
	rep1Commit := pg6Commit(t, rep1Nonce, rep1Text)

	repDirectNonce := pg3Hex32("rep-direct-nonce")
	repDirectText := "direct single claim from agent"
	repDirectCommit := pg6Commit(t, repDirectNonce, repDirectText)

	baseDisclosures := func() map[string]any {
		return map[string]any{
			"step-open": map[string]any{
				"agent_input": map[string]any{
					"x-deal-v0": map[string]any{
						"record_type": "baseline",
						"counterparty": map[string]any{
							"ids": map[string]any{
								"payee":  pg6FP(t, dkey, "payee", "acct-kettle"),
								"name":   pg6FP(t, dkey, "name", "Kettle Shop"),
								"domain": pg6FP(t, dkey, "domain", "kettle.example"),
							},
						},
					},
					"body": map[string]any{
						"intent": map[string]any{
							"verbatim_commitment": askedCommit,
						},
					},
				},
			},
			"step-typed-cp": map[string]any{
				"agent_input": map[string]any{
					"body": map[string]any{
						"counterparty": map[string]any{
							"ids": map[string]any{
								"phone": pg6FP(t, dkey, "phone", "+1-555-019-8877"),
								"email": pg6FP(t, dkey, "email", "orders@kettle.example"),
							},
						},
					},
				},
			},
			"step-app-v0": map[string]any{
				"agent_input": map[string]any{
					"x-deal-v0": map[string]any{"record_type": "approval"},
					"body":      map[string]any{"card_commitment": card1Commit},
				},
			},
			"step-app-typed": map[string]any{
				"agent_input": map[string]any{
					"type": dealprofile.TypeActionApproval,
					"body": map[string]any{"rendering_commitment": card2Commit},
				},
			},
			"step-check-not-approval": map[string]any{
				"agent_input": map[string]any{
					"x-deal-v0": map[string]any{"record_type": "check"},
					"body":      map[string]any{"card_commitment": card1Commit},
				},
			},
			"step-acc": map[string]any{
				"agent_input": map[string]any{
					"body": map[string]any{
						"kind":               counterpartyAcceptanceKind,
						"content_commitment": accCommit,
					},
				},
			},
			"step-acc-wrong-kind": map[string]any{
				"agent_input": map[string]any{
					"body": map[string]any{
						"kind":               "other-observation",
						"content_commitment": accCommit,
					},
				},
			},
			"step-claims-indexed": map[string]any{
				"agent_input": map[string]any{
					"body": map[string]any{
						"claims": []any{
							map[string]any{"source_kind": "agent", "text_commitment": rep0Commit},
							map[string]any{"source_kind": "agent", "text_commitment": rep1Commit},
							map[string]any{"source_kind": "counterparty", "text_commitment": rep0Commit},
						},
					},
				},
			},
			"step-claim-direct": map[string]any{
				"agent_input": map[string]any{
					"body": map[string]any{
						"source_kind":     "agent",
						"text_commitment": repDirectCommit,
					},
				},
			},
		}
	}

	inlineBundle := func(rep map[string]any) map[string]any {
		return map[string]any{
			"disclosures": baseDisclosures(),
			"extensions": map[string]any{
				dealprofile.Profile: rep,
			},
		}
	}

	out := map[string]pg6ReportJSONResult{}
	run := func(name string, b map[string]any) {
		got, err := dealPageOpenings(b)
		out[name] = pg6JSONRes(t, got, err)
	}

	// 1. No report.
	run("no_report", map[string]any{})

	// 2. Full valid own copy: asked + 2 cards (v0 & typed) + all 5 counterparty kinds +
	//    acceptance + direct & indexed representations (including OOB, non-agent, absent).
	fullOwnRep := map[string]any{
		"audience":      dealprofile.AudienceKeep,
		"asked_step":    "step-open",
		"asked_opening": map[string]any{"nonce": askedNonce, "text": askedText},
		"card_openings": []any{
			map[string]any{"step": "step-app-v0", "nonce": card1Nonce, "text": card1Text},
			map[string]any{"step": "step-app-typed", "nonce": card2Nonce, "text": card2Text},
		},
		"counterparty_openings": map[string]any{
			"key": dkeyHex,
			"steps": []any{
				map[string]any{"step": "step-open", "payee": "acct-kettle", "name": "Kettle Shop", "domain": "kettle.example"},
				map[string]any{"step": "step-typed-cp", "phone": "+1-555-019-8877", "email": "orders@kettle.example"},
				// Duplicate (step, kind) + wrong value + unknown step -> all reported false without error!
				map[string]any{"step": "step-open", "payee": "acct-kettle", "name": "Wrong Name"},
				map[string]any{"step": "step-unknown", "domain": "kettle.example"},
			},
		},
		"acceptance_openings": []any{
			map[string]any{"step": "step-acc", "nonce": accNonce, "text": accText},
			map[string]any{"step": "step-acc", "nonce": accNonce, "text": accText}, // duplicate -> false
			map[string]any{"step": "step-acc", "nonce": accNonce, "text": "tampered"},
			map[string]any{"step": "step-acc-wrong-kind", "nonce": accNonce, "text": accText},
		},
		"representations": []any{
			map[string]any{"step": "step-claim-direct", "nonce": repDirectNonce, "text": repDirectText},
			map[string]any{"step": "step-claims-indexed", "index": json.Number("0"), "nonce": rep0Nonce, "text": rep0Text},
			map[string]any{"step": "step-claims-indexed", "index": json.Number("1"), "nonce": rep1Nonce, "text": rep1Text},
			map[string]any{"step": "step-claims-indexed", "index": json.Number("2"), "nonce": rep0Nonce, "text": rep0Text}, // counterparty source -> false
			map[string]any{"step": "step-claims-indexed", "index": json.Number("-1"), "nonce": rep0Nonce, "text": rep0Text},
			map[string]any{"step": "step-claims-indexed", "index": json.Number("9"), "nonce": rep0Nonce, "text": rep0Text},
			map[string]any{"step": "step-claim-direct"}, // missing nonce/text -> false
		},
	}
	run("ok_own_copy_full_inline", inlineBundle(fullOwnRep))

	// Standalone sealed report location (`x-deal-report/v0`) and in-log report location (`disclosures[ptr]`).
	run("ok_own_copy_standalone_report", map[string]any{
		"disclosures": baseDisclosures(),
		"extensions": map[string]any{
			dealprofile.Profile: map[string]any{dealprofile.ReportPointer: "rep-sa"},
			dealprofile.ReportExtension: map[string]any{
				"record":      map[string]any{"capsule_id": "rep-sa"},
				"agent_input": map[string]any{"report": fullOwnRep},
			},
		},
	})
	inLogDisc := baseDisclosures()
	inLogDisc["rep-inlog"] = map[string]any{"agent_input": map[string]any{"report": fullOwnRep}}
	run("ok_own_copy_in_log_report", map[string]any{
		"disclosures": inLogDisc,
		"extensions": map[string]any{
			dealprofile.Profile: map[string]any{dealprofile.ReportPointer: "rep-inlog"},
		},
	})

	// Own copy with absent asked_opening -> asked: false, no error.
	run("ok_own_copy_no_asked_opening", inlineBundle(map[string]any{"audience": dealprofile.AudienceKeep}))

	// Own copy with bad hex key in counterparty_openings -> all kinds false, no error.
	run("ok_own_copy_bad_counterparty_key", inlineBundle(map[string]any{
		"audience": dealprofile.AudienceKeep,
		"counterparty_openings": map[string]any{
			"key":   "not-hex",
			"steps": []any{map[string]any{"step": "step-open", "name": "Kettle Shop"}},
		},
	}))

	// Shared copies ignore asked_opening (even tampered) and verify representations.
	run("ok_shared_counterparty_ignores_asked", inlineBundle(map[string]any{
		"audience":      dealprofile.AudienceCounterparty,
		"asked_step":    "step-open",
		"asked_opening": map[string]any{"nonce": askedNonce, "text": "tampered asked ignored on shared"},
		"representations": []any{
			map[string]any{"step": "step-claim-direct", "nonce": repDirectNonce, "text": repDirectText},
		},
	}))
	run("ok_shared_adjudicator_ignores_asked", inlineBundle(map[string]any{
		"audience":      dealprofile.AudienceAdjudicator,
		"asked_step":    "step-open",
		"asked_opening": map[string]any{"nonce": askedNonce, "text": "tampered asked ignored on adjudicator"},
	}))

	// Refusals: asked_opening mismatch.
	run("refuse_asked_mismatch", inlineBundle(map[string]any{
		"audience":      dealprofile.AudienceKeep,
		"asked_step":    "step-open",
		"asked_opening": map[string]any{"nonce": askedNonce, "text": "altered words"},
	}))

	// Refusals: shared copies carrying card_openings / counterparty_openings / acceptance_openings.
	run("refuse_shared_counterparty_card_openings", inlineBundle(map[string]any{
		"audience":      dealprofile.AudienceCounterparty,
		"card_openings": []any{},
	}))
	run("refuse_shared_adjudicator_card_openings", inlineBundle(map[string]any{
		"audience":      dealprofile.AudienceAdjudicator,
		"card_openings": []any{},
	}))
	run("refuse_shared_counterparty_counterparty_openings", inlineBundle(map[string]any{
		"audience":              dealprofile.AudienceCounterparty,
		"counterparty_openings": map[string]any{},
	}))
	run("refuse_shared_adjudicator_acceptance_openings", inlineBundle(map[string]any{
		"audience":            dealprofile.AudienceAdjudicator,
		"acceptance_openings": []any{},
	}))

	// Refusals: card_openings shape, mismatch (known step vs unknown step), duplicate step, non-approval step.
	run("refuse_card_openings_not_list", inlineBundle(map[string]any{
		"audience":      dealprofile.AudienceKeep,
		"card_openings": map[string]any{"bad": true},
	}))
	run("refuse_card_mismatch_known_step_second", inlineBundle(map[string]any{
		"audience": dealprofile.AudienceKeep,
		"card_openings": []any{
			map[string]any{"step": "step-app-v0", "nonce": card1Nonce, "text": card1Text},
			map[string]any{"step": "step-app-typed", "nonce": card2Nonce, "text": "TAMPERED CARD TWO"},
		},
	}))
	run("refuse_card_unknown_step", inlineBundle(map[string]any{
		"audience": dealprofile.AudienceKeep,
		"card_openings": []any{
			map[string]any{"step": "step-nonexistent", "nonce": card1Nonce, "text": card1Text},
		},
	}))
	run("refuse_card_duplicate_step", inlineBundle(map[string]any{
		"audience": dealprofile.AudienceKeep,
		"card_openings": []any{
			map[string]any{"step": "step-app-v0", "nonce": card1Nonce, "text": card1Text},
			map[string]any{"step": "step-app-v0", "nonce": card1Nonce, "text": card1Text},
		},
	}))
	run("refuse_card_non_approval_step", inlineBundle(map[string]any{
		"audience": dealprofile.AudienceKeep,
		"card_openings": []any{
			map[string]any{"step": "step-check-not-approval", "nonce": card1Nonce, "text": card1Text},
		},
	}))

	// Refusal: representation mismatch (direct & indexed).
	run("refuse_representation_mismatch_direct", inlineBundle(map[string]any{
		"audience": dealprofile.AudienceKeep,
		"representations": []any{
			map[string]any{"step": "step-claim-direct", "nonce": repDirectNonce, "text": "altered representation"},
		},
	}))
	run("refuse_representation_mismatch_indexed_on_shared", inlineBundle(map[string]any{
		"audience": dealprofile.AudienceCounterparty,
		"representations": []any{
			map[string]any{"step": "step-claims-indexed", "index": json.Number("1"), "nonce": rep1Nonce, "text": "altered indexed rep"},
		},
	}))

	strOfCases := map[string]string{
		"string": strOf("hello"),
		"empty":  strOf(""),
		"int":    strOf(42),
		"nil":    strOf(nil),
	}

	pg6Compare(t, "page_openings.json", pg3Marshal(t, pg6PageOpeningsFixture{
		DealPageOpenings: out,
		StrOf:            strOfCases,
	}))
}
