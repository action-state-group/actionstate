package admission

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// Compose decides admission under one or two packs on one node, the
// baseline first (evidencebook#1727 part B, as Sherlock answered it under
// Steven's 2026-12-19 ruling). One pack is Evaluate's decision, unchanged
// in every byte.
//
// With two packs: each keeps its own trust roots and its own ladder; a row
// id both packs carry that fails in either copy counts as failed in both,
// and each pack then applies its own on_fail; the outcome is the stricter
// of the two, in this order: NO; a LIMIT that does not admit the deal (no
// ask is sent, since the answer could not change it); ASK; a LIMIT that
// admits the deal; GO. When both say LIMIT (or both a non-admitting
// LIMIT) the lower ceiling in the deal's currency applies, and the
// decision names the pack its tier belongs to. A third pack is refused,
// and so is a pair where a shared row id is NO in one copy and its other
// copy's source may not decide NO; both when the packs are combined, never
// from a deal's inputs.
func Compose(packs []*Pack, in Inputs) (Decision, error) {
	if err := Composable(packs); err != nil {
		return Decision{}, err
	}
	if len(packs) == 1 {
		return Evaluate(packs[0], in), nil
	}
	ds := [2]Decision{Evaluate(packs[0], in), Evaluate(packs[1], in)}
	// A shared row that fails in either copy fails in both. A forced failure
	// can take back an amount lift, which moves the deal up a tier and reads
	// more rows, so this repeats until no shared row newly fails.
	forced := map[string]bool{}
	for more := true; more; {
		more = false
		for i := range ds {
			for _, r := range ds[i].Rows {
				if r.Result == Fail && !forced[r.Row] && hasRow(packs[1-i], r.Row) {
					forced[r.Row], more = true, true
				}
			}
		}
		if more {
			ds = [2]Decision{evaluate(packs[0], in, forced), evaluate(packs[1], in, forced)}
		}
	}

	// The outcome class: the lower the stricter.
	class := func(d Decision) int {
		switch {
		case d.Verdict == NO:
			return 0
		case d.Verdict == LIMIT && !d.AdmitsDeal:
			return 1
		case d.Verdict == ASK:
			return 2
		case d.Verdict == LIMIT:
			return 3
		}
		return 4
	}
	win := min(class(ds[0]), class(ds[1]))
	pick := -1
	for i := range ds {
		if class(ds[i]) != win {
			continue
		}
		if pick < 0 || ((win == 1 || win == 3) && lowerCeiling(packs[i], ds[i], packs[pick], ds[pick], in.Currency)) {
			pick = i
		}
	}
	out := ds[pick]
	out.Pack = ds[0].Pack
	out.Asks = nil
	if win == 2 {
		seen := map[string]bool{}
		for _, d := range ds {
			if d.Verdict != ASK {
				continue
			}
			for _, a := range d.Asks {
				if !seen[a.Derivation] {
					seen[a.Derivation] = true
					out.Asks = append(out.Asks, a)
				}
			}
		}
	}
	c := &Composition{TierPack: packs[pick].ID}
	for i, d := range ds {
		c.Packs = append(c.Packs, d.Pack)
		for range d.Rows {
			c.RowPacks = append(c.RowPacks, packs[i].ID)
		}
	}
	// Both packs' rows, baseline first; a row whose ask was not sent limits.
	out.Rows = nil
	for _, d := range ds {
		for _, r := range d.Rows {
			if r.Effect == ASK && win != 2 {
				r.Effect = LIMIT
			}
			out.Rows = append(out.Rows, r)
		}
	}
	if out.Coverage == nil {
		out.Coverage = ds[1-pick].Coverage
	}
	if out.CardReceived == nil {
		out.CardReceived = ds[1-pick].CardReceived
	}
	pair := canon.Arr([]canon.Value{refValue(c.Packs[0]), refValue(c.Packs[1])})
	dig, err := canon.Digest(canon.Obj(canon.M("packs", pair)))
	if err != nil {
		return Decision{}, err
	}
	c.Digest = dig
	out.Composed = c
	return out, nil
}

func refValue(p PackRef) canon.Value {
	return canon.Obj(canon.M("id", canon.Str(p.ID)), canon.M("digest", canon.Str(p.Digest)))
}

func hasRow(p *Pack, id string) bool {
	for _, r := range p.Rows {
		if r.ID == id {
			return true
		}
	}
	return false
}

// cannotDecideNO are the sources whose rows may not decide NO (a card, a
// judge, a vouch, a stake, a bound or a deal fact failing limits, never bans).
func cannotDecideNO(source string) bool {
	switch source {
	case SourceCard, SourceJudged, SourceVouch, SourceStake, SourceBound, SourceDeal:
		return true
	}
	return false
}

// Composable refuses a set of packs Compose would refuse, from the packs
// alone: none, more than two, or a pair with a shared row id that is NO in
// one pack and a card, judged, vouch, stake, bound or deal row in the other (a
// failure there would ban on a source that may only limit). The error names
// the row and both packs. A caller can check before it reads a deal.
func Composable(packs []*Pack) error {
	switch len(packs) {
	case 0:
		return errors.New("no pack to compose")
	case 1:
		return nil
	case 2:
		return composable(packs[0], packs[1])
	}
	return fmt.Errorf("compose: %d packs; at most two (a baseline and the node's)", len(packs))
}

// composable refuses a pair where one copy of a shared row id is NO and the
// other copy's source may not decide NO: a failure of that other copy would
// ban on a card, judge, vouch, stake, bound or deal fact.
func composable(a, b *Pack) error {
	for _, ra := range a.Rows {
		for _, rb := range b.Rows {
			if ra.ID != rb.ID {
				continue
			}
			switch {
			case ra.OnFail == NO && cannotDecideNO(rb.Source):
				return fmt.Errorf("compose: row %q is NO in pack %s but a %s row in pack %s, which may not decide NO", ra.ID, a.ID, rb.Source, b.ID)
			case rb.OnFail == NO && cannotDecideNO(ra.Source):
				return fmt.Errorf("compose: row %q is NO in pack %s but a %s row in pack %s, which may not decide NO", ra.ID, b.ID, ra.Source, a.ID)
			}
		}
	}
	return nil
}

// lowerCeiling reports whether decision d of pack p admits at a lower
// ceiling, in the deal's currency, than decision e of pack q; without a band
// to read, by tier index.
func lowerCeiling(p *Pack, d Decision, q *Pack, e Decision, currency string) bool {
	cd, okd := ceilingOf(p, d, currency)
	ce, oke := ceilingOf(q, e, currency)
	if okd && oke {
		return cd < ce
	}
	return tierIndex(p, d.Tier) < tierIndex(q, e.Tier)
}

// ceilingOf is the decade, in the deal's own currency, of the largest amount
// the decision's tier holds: the tier's ceiling in the pack's band unit less
// the scale the pack gives the deal's currency. Two packs may name their
// bands and scales differently, so their bare ceilings do not compare.
func ceilingOf(p *Pack, d Decision, currency string) (int, bool) {
	if d.Band == nil {
		return 0, false
	}
	i := tierIndex(p, d.Tier)
	u, known := p.Accept[currency]
	if i < 0 || !known {
		return 0, false
	}
	c, ok := p.Tiers[i].MaxDecade[d.Band.Currency]
	if !ok {
		// A tier that does not name the band holds no amount in it (§3),
		// so it is below any ceiling another pack names (an empty tier,
		// evidencebook#1715).
		return noCeiling, true
	}
	// An amount lift that took effect raised the tier's ceiling: its row
	// reads "lift" in the decision.
	for _, r := range p.Rows {
		if r.Lift == nil || r.Lift.Tier != i {
			continue
		}
		up, has := r.Lift.MaxDecade[d.Band.Currency]
		if has && slices.ContainsFunc(d.Rows, func(rr RowResult) bool { return rr.Row == r.ID && rr.Effect == "lift" }) {
			c = up
		}
	}
	return c - u.Scale, true
}

// noCeiling is the ceiling of a tier that holds no amount of the deal's
// band: below every decade a tier can name.
const noCeiling = math.MinInt32

func tierIndex(p *Pack, id string) int {
	for i, t := range p.Tiers {
		if t.ID == id {
			return i
		}
	}
	return -1
}
