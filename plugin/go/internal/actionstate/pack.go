// SPDX-License-Identifier: Apache-2.0

// Package actionstate is the public surface of the capsulectl actionstate
// plugin: the verbs the install page and the actionstate-rules skill call
// (rules list, rules compare, rules commit-envelope, report, doctor,
// presentation install, check). It is built from the published rules packs of
// capsule-engine and capsule-cli's plugin contract; the rules check itself is
// internal/check.
package actionstate

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/action-state-group/actionstate/engine/go/pack"
)

// Packs are the two rules packs the plugin carries: the buyer's (the installed
// rules) and the seller's, which a seller's deals are checked against.
type Packs struct {
	Buyer, Seller pack.Pack
}

// LoadPacks loads the embedded packs at the digests their provenance records.
func LoadPacks() (Packs, error) {
	buyer, err := pack.LoadEveryday038()
	if err != nil {
		return Packs{}, fmt.Errorf("load the buyer's rules: %w", err)
	}
	seller, err := pack.LoadSeller015()
	if err != nil {
		return Packs{}, fmt.Errorf("load the seller's rules: %w", err)
	}
	return Packs{Buyer: buyer, Seller: seller}, nil
}

var idPrefix = regexp.MustCompile(`^r[0-9]+-`)

// RuleName is a rule's id as a person reads it: "r02-ordinary-purchase" is
// "ordinary purchase".
func RuleName(id string) string {
	return strings.ReplaceAll(idPrefix.ReplaceAllString(id, ""), "-", " ")
}

// checkWords gives the table's Check column for each rule of p, tested in a
// fixed order: declared first (those rules are also state-required), then a
// check this plugin does not run, then the rule's own
// mechanism. A check that covers only some action classes says which.
func checkWords(p pack.Pack) func(pack.Rule) string {
	notRun := guard.NotYetRunRules(p)
	scopes, _ := guard.ClassScopes(p)
	return func(r pack.Rule) string {
		switch {
		case r.Declared:
			return "Declared, not measured"
		case notRun[r.ID]:
			return "Not yet run by this plugin"
		case r.Implementation() == pack.Enforced:
			if classes := scopes[r.Check]; len(classes) > 0 {
				return "Rule check: " + strings.Join(classes, ", ") + " only"
			}
			return "Rule check"
		case r.Implementation() == pack.Asked:
			return "AI judgment"
		}
		return "Unknown"
	}
}

// spendingLimitsLine is the closing message's limits line, read from the
// pack's own caps config; a pack that sets none is refused.
func spendingLimitsLine(p pack.Pack) (string, error) {
	l, err := guard.PurchaseLimits(p)
	if err != nil {
		return "", err
	}
	window := strings.TrimSuffix(l.WindowDuration, "d")
	if window == l.WindowDuration {
		return "", fmt.Errorf("the pack's spending window %q is not a number of days", l.WindowDuration)
	}
	return fmt.Sprintf("Your spending limits: $%s a purchase, $%s in any %s days. Above either, it asks you first.",
		money(l.PerActionMinor), money(l.WindowMinor), window), nil
}

// The sentences that stand in the closing message for the limits line while
// the rules check does not apply the limits that line states.
const (
	limitsNotChecked    = "Your spending limits are not being checked yet. To turn them on, ask me to set up the rules check."
	rulesLeaveLimitsOut = "Your rules check is set up to leave the spending limits out. To have them checked, ask me to set it up again with them."
	rulesOwnLimits      = "Your rules check uses limits of its own, not the ones in these rules."
	rulesWouldNotRun    = "Your rules check is set up but would not run as it is, so your spending limits are not being checked. Ask me to set it up again."
)

// money is an amount in minor units as dollars, with cents only when there are some.
func money(minor int64) string {
	if minor%100 == 0 {
		return fmt.Sprint(minor / 100)
	}
	return fmt.Sprintf("%d.%02d", minor/100, minor%100)
}
