#!/usr/bin/env python3
"""The closed vocabulary of a dispute readiness pack (`scope.kind: deal`, `evaluator: dispute_readiness`;
actionstate#3420): what a row may name. A row answers, for one dispute reason and one side, whether the deal's
record holds one fact the card rules ask for. The pack is evaluated over a deal file by deal/go/readiness, not
here: this module is what the two validators (compiler/deal_pack.py, engine/go/pack/compile_deal.go) accept.
"""

REASONS = ("10.4", "13.1", "13.3", "13.6", "13.7")
SIDES = ("cardholder", "merchant")
# A row's `rule_text` is our own one-line summary of what the rule asks, beside its number and the pack's edition:
# never a sentence of the rulebook, which is its publisher's text.
# The fact a row's `check` names, and the one `proves` lists.
FACTS = (
    "attempt_to_resolve",
    "authenticated_or_earlier_purchases",
    "cancellation_date",
    "claim_answered",
    "credit_due",
    "credit_issued",
    "date_received",
    "delivery_proof",
    "expected_date_or_address",
    "item_description",
    "item_not_received",
    "limited_policy_shown",
    "matched_description",
    "participation_denied",
    "policy_not_followed",
    "problem_described",
    "purchase_description",
    "return_details",
    "return_made",
)
# The whole numbers a row's `limits` may carry, so an eligibility number is read from the pack, never written in code.
LIMITS = ("max_age_days", "min_age_days", "min_matching_identifiers", "min_prior_purchases")

# Asked of a return that was sent, and never a reason for a side to be missing.
OPTIONAL = "return_details"
