package standardhistoryhost

// The host's side of the neutral Standard History seams (docs/design/
// standard-history-home.md §4): the store keeps the gate, the anchor, the
// reply envelope and the seal, and this file supplies what the card means.
// The derivation and the checker are this repository's standardhistory
// package, never the store's.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	store "github.com/action-state-group/capsule-evidence/go/store"

	"github.com/action-state-group/actionstate/internal/plugin/standardhistory"
)

// ErrMaterialWithheld is what a DealMapping returns for a member it reads that
// a handed bundle withholds: the check is then NOT_CHECKED, never a FAIL that
// would blame the holder for what it was not shown.
var ErrMaterialWithheld = errors.New("evidencebook: a record member the deal mapping reads is withheld")

// StandardHistoryCheck is the card's six properties and, when
// counts_recompute is NOT_CHECKED for want of material, why.
type StandardHistoryCheck struct {
	Properties map[string]string
	// Why is empty unless counts_recompute is NOT_CHECKED because of the
	// handed material or its mapping.
	Why string
}

// DealMapping reads the deal entries out of the records a handed bundle
// verified, as the company's standardhistory types. It returns
// ErrMaterialWithheld for a payload a member needs and the bundle withholds,
// and an error of its own for a record that is no deal's.
type DealMapping func(records []MaterialRecord) ([]standardhistory.Deal, error)

// StandardHistoryMaterial is what a recipient holds of a standard_history
// card: the store's verified-bundle fields around the company's card types.
type StandardHistoryMaterial struct {
	Card   []byte
	AsOf   standardhistory.AsOf
	Policy *standardhistory.Policy
	// Keys pins the holder's checkpoint key (and the recipient's witness
	// directory) the bundles are verified under.
	Keys store.ResponderKeys
	// Committed is every log the anchor commits, as the store states it; empty
	// for an anchor that commits its logs through a salted or sparse tree.
	Committed map[string]store.CommittedLog
	Bundles   [][]byte
	Deals     DealMapping
}

// CheckStandardHistoryMaterial reports the card's properties (SH §6),
// recomputing the counts from the handed bundles when, and only when,
// coverage is shown for every log the anchor commits, the mapping reads every
// member it needs and the card is well formed. Otherwise counts_recompute is
// NOT_CHECKED: a partial handover never yields PASS, and never FAIL. The store
// verifies the bundles (store.VerifyHandedMaterial); the card and the recount
// are checked here. The error is for a malformed input or a mapping failure.
func CheckStandardHistoryMaterial(m StandardHistoryMaterial) (StandardHistoryCheck, error) {
	properties, err := standardhistory.Check(m.Card, m.Policy, &m.AsOf, nil)
	if err != nil {
		return StandardHistoryCheck{}, err
	}
	notChecked := func(why string) (StandardHistoryCheck, error) {
		return StandardHistoryCheck{Properties: properties, Why: why}, nil
	}
	for _, p := range []string{"card_form", "counts_integral", "denominator"} {
		if properties[p] != standardhistory.Pass {
			return notChecked("the card's " + p + " is not PASS")
		}
	}
	if m.Deals == nil {
		return notChecked("no deal-entry mapping for the card's host")
	}
	records, why := store.VerifyHandedMaterial(store.HandedMaterial{Anchor: m.AsOf.Anchor, AnchorTime: m.AsOf.AnchorTime, Keys: m.Keys, Committed: m.Committed, Bundles: m.Bundles})
	if why != "" {
		return notChecked(why)
	}
	deals, err := m.Deals(records)
	switch {
	case errors.Is(err, ErrMaterialWithheld):
		return notChecked(err.Error())
	case err != nil:
		return StandardHistoryCheck{}, err
	}
	if deals == nil {
		deals = []standardhistory.Deal{}
	}
	// The counts are recomputed over the card's own window (SH §6), so the
	// check runs under a policy made of the card's two members: it must not
	// stand in for the real policy, whose properties are already in properties.
	var stated struct {
		Window standardhistory.Window `json:"window"`
		Policy string                 `json:"policy"`
	}
	if err := json.Unmarshal(m.Card, &stated); err != nil {
		return notChecked("the card's window is unreadable")
	}
	recomputed, err := standardhistory.Check(m.Card, &standardhistory.Policy{Digest: stated.Policy, Window: stated.Window}, &m.AsOf, deals)
	if err != nil {
		return StandardHistoryCheck{}, err
	}
	properties["counts_recompute"] = recomputed["counts_recompute"]
	return StandardHistoryCheck{Properties: properties}, nil
}

// DeriveStandardHistory is the standard_history/1 card (SH §4) as of asOf, in
// its JCS octets. Before it returns, the card is checked against the very
// inputs it was derived from (SH §6), so inputs that make no standard card are
// ErrInvalid, never a card.
func DeriveStandardHistory(holderKind string, asOf standardhistory.AsOf, policy standardhistory.Policy, deals []standardhistory.Deal) ([]byte, error) {
	if deals == nil {
		deals = []standardhistory.Deal{}
	}
	controller, ok := map[string]string{"person": "person_declared", "node": "node_declared"}[holderKind]
	if !ok {
		return nil, fmt.Errorf("%w: standard history holder kind %q is neither person nor node", store.ErrInvalid, holderKind)
	}
	derived, err := standardhistory.Derive(holderKind, controller, asOf, policy, deals)
	if err != nil {
		return nil, fmt.Errorf("%w: standard history: %v", store.ErrInvalid, err)
	}
	decoded, err := evidencerequest.DecodeJSON(derived)
	if err != nil {
		return nil, err
	}
	card, err := evidencerequest.EncodeJCS(decoded)
	if err != nil {
		return nil, err
	}
	properties, err := standardhistory.Check(card, &policy, &asOf, deals)
	if err != nil {
		return nil, fmt.Errorf("%w: standard history: %v", store.ErrInvalid, err)
	}
	for _, property := range standardhistory.Properties {
		if properties[property] != standardhistory.Pass {
			return nil, fmt.Errorf("%w: standard history: the card fails %s against its own inputs", store.ErrInvalid, property)
		}
	}
	return card, nil
}

// StandardHistorySource is what a host supplies to answer standard_history/1
// over the full_history subject through the store's registered seam
// (Config.CardDerivations; see CardDerivations). The book defines neither a
// disclosure policy format nor how its records make deals: the host reads both
// (SH §5.1, SH-2).
type StandardHistorySource struct {
	// HolderKind is "person" or "node": the kind of holder the book's key
	// answers for, as the holder's own controller declaration states it.
	HolderKind string
	// Inputs returns the policy in force at the anchor (its digest and window,
	// SH §5.1) and one deal entry per deal the records make (SH §5.2). The
	// store calls it without the book's lock, possibly for several requests at
	// once, and its result must depend on its arguments only, so the card does
	// not depend on who asks (ER §5).
	Inputs func(ctx context.Context, in store.DeriveInput) (standardhistory.Policy, []standardhistory.Deal, error)
}

// CardDerivations is the store's Config.CardDerivations for s: the
// standard_history/1 derivation this package defines. The card is derived by
// DeriveStandardHistory, which checks it against its own inputs, and Doctor
// compares it with the policy in force by DoctorStandardHistoryCompare.
func (s StandardHistorySource) CardDerivations() (map[string]store.CardDerivation, error) {
	if !slices.Contains([]string{"person", "node"}, s.HolderKind) {
		return nil, fmt.Errorf("%w: standard history holder kind %q is neither person nor node", store.ErrInvalid, s.HolderKind)
	}
	if s.Inputs == nil {
		return nil, fmt.Errorf("%w: standard history needs its inputs", store.ErrInvalid)
	}
	return map[string]store.CardDerivation{store.DerivationStandardHistory: {
		Derive: func(ctx context.Context, in store.DeriveInput) ([]byte, error) {
			policy, deals, err := s.Inputs(ctx, in)
			if err != nil {
				return nil, err
			}
			asOf := standardhistory.AsOf{Anchor: in.Anchor, AnchorTime: in.AnchorTime, FirstCheckpointTime: in.FirstCheckpointTime}
			return DeriveStandardHistory(s.HolderKind, asOf, policy, deals)
		},
		Compare: func(card, policy []byte) (store.CompareResult, error) {
			return DoctorStandardHistoryCompare(s.HolderKind, card, policy)
		},
	}}, nil
}

// DoctorStandardHistoryCompare is Doctor's check of a standard_history/1 card
// against the canonical bytes of the disclosure policy in force (nil when the
// log holds none): the mismatch text is empty when they agree, and the window
// and counted deals are what Doctor prints.
func DoctorStandardHistoryCompare(holderKind string, card, policy []byte) (store.CompareResult, error) {
	var got struct {
		Policy string                 `json:"policy"`
		Window standardhistory.Window `json:"window"`
		In     struct {
			Counted int `json:"counted"`
		} `json:"in_window"`
	}
	if err := json.Unmarshal(card, &got); err != nil {
		return store.CompareResult{Mismatch: "the standard_history/1 card cannot be read"}, nil
	}
	window := fmt.Sprintf("%d months", got.Window.Months)
	if got.Window.All {
		window = "all time"
	}
	if policy == nil {
		return store.CompareResult{Window: window, Counted: got.In.Counted}, nil
	}
	var held store.DisclosurePolicy
	if err := json.Unmarshal(policy, &held); err != nil {
		return store.CompareResult{}, fmt.Errorf("the policy in force is unreadable: %w", err)
	}
	want, err := StandardPolicy(held)
	if err != nil {
		return store.CompareResult{Mismatch: "the policy in force has no digest: " + err.Error()}, nil
	}
	switch {
	case holderKind != held.Holder:
		return store.CompareResult{Mismatch: fmt.Sprintf("the host serves standard_history/1 for a %s, but the policy in force is a %s's", holderKind, held.Holder)}, nil
	case got.Policy != want.Digest:
		return store.CompareResult{Mismatch: "the card names a policy other than the one in force (digest " + got.Policy + ", in force " + want.Digest + ")"}, nil
	case got.Window != want.Window:
		return store.CompareResult{Mismatch: "the card counts a window other than the one the policy sets (window " + held.Window + ")"}, nil
	}
	return store.CompareResult{Window: window, Counted: got.In.Counted}, nil
}

// StandardPolicy is the two members of the policy a standard_history/1 card
// states, its digest and its window (SH §5.1), for the disclosure policy p.
func StandardPolicy(p store.DisclosurePolicy) (standardhistory.Policy, error) {
	digest, err := p.Digest()
	if err != nil {
		return standardhistory.Policy{}, err
	}
	if p.Window == "all" {
		return standardhistory.Policy{Digest: digest, Window: standardhistory.Window{All: true}}, nil
	}
	months, err := strconv.Atoi(p.Window)
	if err != nil {
		return standardhistory.Policy{}, fmt.Errorf("the policy's window %q is neither a month count nor all", p.Window)
	}
	return standardhistory.Policy{Digest: digest, Window: standardhistory.Window{Months: months}}, nil
}

// StandardHistoryCardTokens are the card derivation tokens StapleCardChecker
// and CardChecker answer for; standard_history/2 is not one of them.
var StandardHistoryCardTokens = []string{standardhistory.Derivation, standardhistory.Derivation3, standardhistory.Derivation4, standardhistory.Derivation5, standardhistory.Derivation6}

func cardProperties(token string, card []byte) (map[string]string, []store.PropertyRow, error) {
	if !slices.Contains(StandardHistoryCardTokens, token) {
		return nil, nil, nil
	}
	properties, err := standardhistory.CheckAs(token, card, nil, nil, nil)
	if err != nil {
		return nil, nil, err
	}
	rows := make([]store.PropertyRow, 0, len(standardhistory.Properties))
	for _, name := range standardhistory.Properties {
		rows = append(rows, store.PropertyRow{Name: name, Status: properties[name]})
	}
	return properties, rows, nil
}

// StapleCardChecker is the card check a staple receiver makes (store.CardChecker):
// a card of a StandardHistoryCardTokens derivation with a FAIL property is
// refused, the rows being the properties; a card whose properties none FAIL is
// accepted; any other token is not checked.
func StapleCardChecker(token string, card []byte) (store.CardVerdict, error) {
	properties, rows, err := cardProperties(token, card)
	if err != nil {
		return store.CardVerdict{}, err
	}
	if properties == nil {
		return store.CardVerdict{State: store.CardNotChecked}, nil
	}
	for _, name := range standardhistory.Properties {
		if properties[name] == standardhistory.Fail {
			return store.CardVerdict{State: store.CardRefuse, Properties: rows}, nil
		}
	}
	return store.CardVerdict{State: store.CardAccept}, nil
}

// CardChecker is the card check `verify history` asks of the book plugin
// (SH §6): a card passes when every property is PASS or NOT_CHECKED and its
// form, counts and denominators are PASS (standardhistory.IsStandard). A
// served answer does not carry the policy, the anchor time or the deal
// entries, so those properties stay NOT_CHECKED. Any other token is not checked.
func CardChecker(token string, card []byte) (store.CardVerdict, error) {
	properties, rows, err := cardProperties(token, card)
	if err != nil {
		return store.CardVerdict{}, err
	}
	if properties == nil {
		return store.CardVerdict{State: store.CardNotChecked}, nil
	}
	if !standardhistory.IsStandard(properties) {
		return store.CardVerdict{State: store.CardRefuse, Properties: rows}, nil
	}
	return store.CardVerdict{State: store.CardAccept, Properties: rows}, nil
}

// CheckStaple is store.CheckStapleWith with StapleCardChecker: the holder, the
// signed envelope and, on a card of a StandardHistoryCardTokens derivation, its
// properties.
func CheckStaple(s store.Staple, holder string) (store.StapleCheck, error) {
	return store.CheckStapleWith(s, holder, StapleCardChecker)
}
