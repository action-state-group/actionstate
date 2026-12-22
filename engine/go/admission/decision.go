package admission

import "github.com/action-state-group/actionstate/engine/go/canon"

// Block is the decision as the admission_decision block a caller seals
// (Mesh-LLM/capsules-plugin's admission.rs BLOCK). It keeps that block's
// names, verdict, source, reads and rows with row and result, so loop step
// 04 reads what it reads today, and adds tier, band, asks and each row's
// count, denominator and effect; a card.verified row that fails with a
// reason records it, a served periods row its label (self_reported) and the
// periods it did not count, and a decision on a card with served periods its
// coverage, population NOT_CHECKED. reads holds the policy entry only; the
// caller appends what it read (the card, by its own commitment) and names
// the counterparty by its own reference. The block is local-only: it is
// about one counterparty and is never exported for another party.
func (d Decision) Block() canon.Value {
	tier := canon.Null()
	if d.Tier != "" {
		tier = canon.Str(d.Tier)
	}
	band := canon.Null()
	if d.Band != nil {
		band = canon.Obj(canon.M("currency", canon.Str(d.Band.Currency)), canon.M("decade", canon.Int(int64(d.Band.Decade))))
	}
	rows := make([]canon.Value, len(d.Rows))
	for i, r := range d.Rows {
		ms := []canon.Member{canon.M("row", canon.Str(r.Row)), canon.M("result", canon.Str(r.Result)), canon.M("effect", canon.Str(r.Effect))}
		if r.Count != nil {
			ms = append(ms, canon.M("count", canon.Int(*r.Count)))
		}
		if r.Denominator != nil {
			ms = append(ms, canon.M("denominator", canon.Int(*r.Denominator)))
		}
		if r.Label != "" {
			ms = append(ms, canon.M("label", canon.Str(r.Label)))
		}
		if r.Reason != "" {
			ms = append(ms, canon.M("reason", canon.Str(r.Reason)))
		}
		if nc := r.NotCounted; nc != nil {
			ms = append(ms, canon.M("label", canon.Str("self_reported")), canon.M("not_counted", canon.Obj(
				canon.M("below_floor", canon.Int(nc.BelowFloor)), canon.M("complementary", canon.Int(nc.Complementary)),
				canon.M("not_listed", canon.Int(nc.NotListed)))))
		}
		if d.Composed != nil {
			ms = append(ms, canon.M("pack", canon.Str(d.Composed.RowPacks[i])))
		}
		rows[i] = canon.Obj(ms...)
	}
	asks := make([]canon.Value, len(d.Asks))
	for i, a := range d.Asks {
		asks[i] = canon.Obj(canon.M("row", canon.Str(a.Row)), canon.M("derivation", canon.Str(a.Derivation)),
			canon.M("deadline_s", canon.Int(a.DeadlineS)))
	}
	policyOf := func(p PackRef) canon.Value {
		return canon.Obj(
			canon.M("kind", canon.Str("policy")),
			canon.M("policy", canon.Str(p.ID)),
			canon.M("digest", canon.Obj(canon.M("alg", canon.Str("SHA-256")), canon.M("digest", canon.Str(p.Digest)))),
		)
	}
	reads := []canon.Value{policyOf(d.Pack)}
	if d.Composed != nil {
		reads = reads[:0]
		for _, p := range d.Composed.Packs {
			reads = append(reads, policyOf(p))
		}
	}
	ms := []canon.Member{
		canon.M("verdict", canon.Str(d.Verdict)),
		canon.M("source", canon.Str(d.Source)),
		canon.M("tier", tier),
		canon.M("band", band),
		canon.M("reads", canon.Arr(reads)),
		canon.M("rows", canon.Arr(rows)),
		canon.M("asks", canon.Arr(asks)),
	}
	// coverage is written only for a card with served periods, so a
	// decision on any other card keeps its bytes.
	if d.Coverage != nil {
		ms = append(ms, canon.M("coverage", canon.Obj(canon.M("kind", canon.Str(d.Coverage.Kind)),
			canon.M("population", canon.Str(d.Coverage.Population)))))
	}
	// card_received is written only under a pack with a no_card row, so a
	// decision under any other pack keeps its bytes.
	if d.CardReceived != nil {
		ms = append(ms, canon.M("card_received", canon.Bool(*d.CardReceived)))
	}
	// A composed decision names the pair and the pack its tier belongs to;
	// a one-pack decision keeps its bytes.
	if c := d.Composed; c != nil {
		ms = append(ms, canon.M("composed_pack_digest", canon.Obj(canon.M("alg", canon.Str("SHA-256")), canon.M("digest", canon.Str(c.Digest)))),
			canon.M("tier_pack", canon.Str(c.TierPack)))
	}
	return canon.Obj(ms...)
}
