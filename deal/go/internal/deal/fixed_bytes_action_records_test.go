// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixed bytes of actionstate#4054: what the builders of action_records.go
// and deal_profile.go, and the halves of deal_halves.go, made at
// actionstate/v0.51.0. The files under testdata/fixed-bytes are those bytes;
// DEAL_WRITE_FIXED_BYTES=1 rewrites them, only for an intended change.

// fixedJCS is a value's canonical bytes, encoded the way encodeDealRecord
// encodes a record.
func fixedJCS(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	require.NoError(t, err)
	out, err := canonical.JCS(doc)
	require.NoError(t, err)
	return string(out)
}

// assertFixedBytes compares each case with the bytes testdata/fixed-bytes/name
// holds: the same cases, byte for byte.
func assertFixedBytes(t *testing.T, name string, got map[string]string) {
	t.Helper()
	path := "testdata/fixed-bytes/" + name
	if os.Getenv("DEAL_WRITE_FIXED_BYTES") == "1" {
		raw, err := json.MarshalIndent(got, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, append(raw, '\n'), 0o644))
	}
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var want map[string]string
	require.NoError(t, json.Unmarshal(raw, &want))
	require.Equal(t, len(want), len(got), "the cases of %s", path)
	for k, v := range want {
		assert.Equal(t, v, got[k], "%s: %s", path, k)
	}
}

func fixedInt(v int64) *int64 { return &v }

func fixedHex(c string) string { return strings.Repeat(c, 64) }

// fixedNonces gives every committed text of a step a fixed nonce.
func fixedNonces(extra ...string) map[string]string {
	n := map[string]string{}
	for _, k := range append([]string{"verbatim", "bounds", "sale_authority", "confirmed", "rendered", "said", "card", "note", "reference", "description",
		"displayed_text", "returned_user_text", "accepted_words", "delegated", "asked_item", "materiality", "order_id", "value_0", "value_1"}, extra...) {
		n[k] = fixedHex("5")
	}
	return n
}

// fixedDeal is a typed deal as far as a sealed check: the opening, its task
// authority, the proposed action and its verdict.
func fixedDeal() []sealedEvent {
	open := &dealOpen{Type: "purchase", Records: recordsTyped, Terms: dealTerms{Item: "lamp", Currency: "USD"},
		Who: dealWho{Name: "Shop", Domain: "shop.example"}, Claims: []dealClaim{{Text: "it is new"}}}
	at := "2026-11-01T09:00:00Z"
	return []sealedEvent{
		{CapsuleID: "open", Digest: fixedHex("a"), Sequence: 1, Event: dealEvent{DealID: "deal-fixed", N: 1, Kind: "open", At: at, Open: open}},
		{CapsuleID: "authority", Digest: fixedHex("b"), Sequence: 2, Event: dealEvent{DealID: "deal-fixed", N: 2, Kind: "task_authority", At: at,
			TaskAuthority: &dealIntent{Verbatim: "buy the lamp", MaxTotalMinor: fixedInt(5000)}}},
		{CapsuleID: "snapshot", Digest: fixedHex("c"), Sequence: 3, Event: dealEvent{DealID: "deal-fixed", N: 3, Kind: "snapshot", At: at, Snapshot: &dealSnapshot{Action: "pay"}}},
		{CapsuleID: "check", Digest: fixedHex("d"), Sequence: 4, Event: dealEvent{DealID: "deal-fixed", N: 4, Kind: "check", At: at, Nonces: fixedNonces(),
			Check: &dealCheckResult{Snapshot: "snapshot", Verdict: "pause", Card: "Pay USD 45.40?", ValidUntil: "2026-11-02T09:00:00Z", RulesetDigest: fixedHex("e")}}},
	}
}

func TestFixedBytesOfTheTypedRecords(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	at := "2026-11-01T10:00:00Z"
	step := func(kind string) dealEvent {
		return dealEvent{DealID: "deal-fixed", N: 5, Kind: kind, At: at, Nonces: fixedNonces(), CommitAlg: "sha256-jcs-nonce/v0",
			Producer: &dealProducer{Name: "capsulectl-deal", Version: "0.51.0", Commit: "bb34c5a98c"}}
	}
	got := map[string]string{}
	record := func(name string, ev dealEvent, events []sealedEvent) {
		raw, digest, err := encodeDealRecord(ev, events, key)
		require.NoError(t, err, name)
		got[name] = string(raw)
		got[name+" digest"] = digest
	}

	ev := step("approval")
	ev.Approval = &dealApproval{Check: "check", Choice: "confirm_limits", Approver: "user", Said: "up to 60", Proceed: true,
		Limits: &dealLimits{New: dealLimitSet{MaxTotalMinor: fixedInt(6000), BoundsCommitment: fixedHex("9"), Allowed: []string{"pay"}, OrderedRepresentations: &[]string{}}}}
	proposing := fixedDeal()
	proposing[3].Event.Intent = &dealIntent{Verbatim: "up to 60 is fine"}
	record("approval confirms new limits", ev, proposing)

	ev = step("approval")
	ev.Approval = &dealApproval{Check: "check", Choice: "confirm_limits", Approver: "user", Said: "too late", Limits: &dealLimits{}}
	record("approval late confirm_limits", ev, fixedDeal())

	ev = step("approval")
	ev.Approval = &dealApproval{Check: "check", Choice: "proceed", Approver: "agent_card", Proceed: true, ShownCard: "Pay USD 45.40?"}
	record("approval by the card", ev, fixedDeal())

	ev = step("act")
	ev.Act = &dealAct{Action: "pay", AmountMinor: fixedInt(4540), Payee: "shop.example", AuthorizedBy: "check", Reference: "ref-1", Description: "the lamp",
		Rail: "card", Direction: "out", FeeMinor: fixedInt(40)}
	ev.TaxonomyVersion = "1"
	observed := append(fixedDeal(), sealedEvent{CapsuleID: "platform", Digest: fixedHex("f"), Sequence: 5, Event: dealEvent{Kind: "platform_approval",
		Platform: &dealPlatformApproval{Check: "check", AmountMinor: fixedInt(100)}}})
	record("action beside a platform approval of another amount", ev, observed)

	ev = step("outcome")
	ev.Outcome = &dealCloseResult{dealCloseInput: dealCloseInput{Status: "not_received", Note: "never came", Actor: "user", Reason: "not_delivered",
		Delivered: &dealTerms{Item: "lamp", Quantity: 1, PriceMinor: fixedInt(4540), DepositMinor: fixedInt(100), Currency: "USD", When: "2026-11-03", Place: "home",
			Handover: "post", Conditions: map[string]string{"state": "new"}}},
		Outcome: "mismatch", Differences: []dealDifference{{Question: "remote", Rule: "Not A Token!", Field: "price_minor"}}}
	record("outcome with every optional member", ev, fixedDeal())

	ev = step("disclosure")
	ev.Disclosure = &dealDisclosure{To: "shop", Channel: "email", AuthorizedBy: "check", Fields: []dealDisclosureField{{Class: "email", Value: "a@b.example"}}}
	record("disclosure with approval", ev, fixedDeal())

	ev = step("check")
	ev.ClaimCommit = "sha256-jcs-nonce/v0"
	ev.Check = &dealCheckResult{Snapshot: "snapshot", Verdict: "deny", Card: "Do not pay.", ValidUntil: "2026-11-02T09:00:00Z", RulesetDigest: fixedHex("e"),
		Unverified: []string{"it is new"}, Notes: []string{"Price moved"}, Options: []dealOption{{ID: "stop", Label: "Stop"}},
		Remote: dealRemoteResult{Status: "used", ResponseSHA256: fixedHex("1")}, Rules: &dealRules{Status: rulesNotApplicable}}
	ev.Check.Materiality.Name, ev.Check.Materiality.Version, ev.Check.Materiality.Digest = "mine", "1", fixedHex("2")
	record("evaluation with unverified claims and no rules", ev, fixedDeal())

	ev = step("task_authority")
	ev.RuleInputs = "1"
	ev.SaleAuthority = fixedHex("3")
	ev.SaleRegistration = fixedHex("4")
	ev.ThreadRegistration = fixedHex("6")
	ev.TaskAuthority = &dealIntent{Verbatim: "sell it", MaxTotalMinor: fixedInt(9000), MinTotalMinor: fixedInt(8000), Allowed: []string{"offer", "commit"},
		OrderedRepresentations: &[]string{"condition"}, Confirmed: "yes"}
	record("task authority with every member", ev, fixedDeal()[:1])

	ev = step("platform_approval")
	ev.Platform = &dealPlatformApproval{Check: "check", Platform: "goose", Mechanism: "dialog", DisplayedText: "Pay?", UserText: "ok", ObservedAt: at, AmountMinor: fixedInt(4540)}
	record("platform approval observation", ev, fixedDeal())

	ev = step("acceptance")
	ev.Acceptance = &dealAcceptance{Offer: "snapshot", Channel: "email", ObservedAt: at, Words: "deal"}
	record("counterparty acceptance", ev, fixedDeal())

	ev = step("snapshot")
	ev.RuleInputs = "1"
	ev.Snapshot = &dealSnapshot{Action: "pay"}
	record("proposed action under a task authority", ev, fixedDeal()[:2])
	require.Contains(t, got["proposed action under a task authority"], `"task_authority_ref"`)

	events := fixedDeal()
	events[3].Event.Check.Differences = []dealDifference{{Question: "asked", Rule: "over_limit", Field: "price_minor"}, {Question: "remote", Rule: "x"}}
	got["check response"] = fixedJCS(t, checkResponseFor(events[3].Event, events, events[3].Digest))
	got["policy change approval"] = fixedJCS(t, policyChangeApproval(fixedHex("1"), fixedHex("2"), fixedHex("3"), fixedHex("4")))

	// The refusals the typed builders make themselves.
	for name, c := range map[string]struct {
		ev     dealEvent
		events []sealedEvent
	}{
		"an unregistered sale thread": {func() dealEvent {
			ev := step("task_authority")
			ev.SaleAuthority, ev.ThreadRegistration = fixedHex("3"), fixedHex("6")
			ev.TaskAuthority = &dealIntent{Verbatim: "sell it"}
			return ev
		}(), fixedDeal()[:1]},
		"an acceptance of no offer": {func() dealEvent {
			ev := step("acceptance")
			ev.Acceptance = &dealAcceptance{Offer: "none", Words: "deal"}
			return ev
		}(), fixedDeal()},
		"an observation of no check": {func() dealEvent {
			ev := step("platform_approval")
			ev.Platform = &dealPlatformApproval{Check: "none", DisplayedText: "Pay?"}
			return ev
		}(), fixedDeal()},
	} {
		_, _, err := encodeDealRecord(c.ev, c.events, key)
		got["refused: "+name] = fmt.Sprint(err)
		require.Error(t, err, name)
	}
	assertFixedBytes(t, "typed-records.json", got)
}
