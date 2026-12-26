// SPDX-License-Identifier: Apache-2.0

// Package readiness answers, for one deal, one dispute reason and one side,
// whether the deal's record holds the facts a dispute readiness pack asks for
// (actionstate#3420). Evaluate is a pure function of a compiled pack and the
// Facts read from a deal file: no network, no clock, the same answer twice.
//
// An answer never says a rule is met in law or who wins a dispute. A fact the
// file does not hold is missing or not evaluable, never held.
package readiness

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Evaluator is the `evaluator` of a compiled pack this package reads.
const Evaluator = "dispute_readiness"

// The one check that is not answered by a plain fact.
const checkAuthenticatedOrEarlier = "authenticated_or_earlier_purchases"

// Pack is a compiled dispute readiness pack (compiled.json).
type Pack struct {
	Scope      string `json:"scope"`
	Evaluator  string `json:"evaluator"`
	ContractID string `json:"contract_ref"`
	Edition    string `json:"rulebook_edition"`
	Digest     string `json:"definition_digest"`
	Rows       []Row  `json:"rows"`
}

// Row is one fact one reason asks of one side.
type Row struct {
	ID        string         `json:"id"`
	Statement string         `json:"statement"`
	Check     string         `json:"check"`
	Reason    string         `json:"reason"`
	Side      string         `json:"side"`
	Rule      string         `json:"rule"`
	RuleText  string         `json:"rule_text"`
	Get       string         `json:"get"`
	Limits    map[string]int `json:"limits"`
	// Answer names the answer the row is part of. A reason and side needs
	// every row without one, and every row of any one answer.
	Answer string `json:"answer"`
}

// Load reads a compiled pack. The sources' validators are the compilers'
// (engine/go/pack); Load refuses only what Evaluate could not answer from.
func Load(data []byte) (Pack, error) {
	var p Pack
	if err := json.Unmarshal(data, &p); err != nil {
		return Pack{}, fmt.Errorf("readiness: the pack: %w", err)
	}
	if p.Scope != "deal" || p.Evaluator != Evaluator {
		return Pack{}, fmt.Errorf("readiness: not a dispute readiness pack (scope %q, evaluator %q)", p.Scope, p.Evaluator)
	}
	if p.Edition == "" || len(p.Rows) == 0 {
		return Pack{}, errors.New("readiness: the pack names no rulebook edition or no rows")
	}
	for _, r := range p.Rows {
		if r.ID == "" || r.Check == "" || r.Rule == "" || r.Get == "" {
			return Pack{}, fmt.Errorf("readiness: row %q lacks a check, a rule or what to get", r.ID)
		}
	}
	return p, nil
}

// cell is the pack's rows for one reason and side, in the pack's order.
func (p Pack) cell(reason, side string) []Row {
	return slices.DeleteFunc(slices.Clone(p.Rows), func(r Row) bool { return r.Reason != reason || r.Side != side })
}

// embedded is packs/dispute-readiness/compiled/compiled.json, copied here so
// that an installed capsulectl carries the pack; a test holds them equal.
//
//go:embed pack.json
var embedded []byte

// Embedded is the dispute readiness pack this build carries.
func Embedded() (Pack, error) { return Load(embedded) }
