// SPDX-License-Identifier: Apache-2.0

package pack

// The member sets of a pack source that the compiler reads after validation
// has passed them (actionstate#4055). A view keeps the source mapping it was
// read from: the digests and compiled files are written from that, so a member
// a view does not name is kept.

// dealPack is a `scope.kind: deal` source that validateDeal accepts.
type dealPack struct {
	source                          *pyMap
	id, version, evaluator, edition string
	judgeModel                      string // of a pack with a judged row
	rows                            []dealRow
}

type dealRow struct {
	source                       *pyMap
	id, statement, tier, check   string
	answer, reason, side, ruleID string // of a dispute readiness row
	proves                       []string
}

func readDeal(source *pyMap) dealPack {
	judge, _ := source.get("judge").(*pyMap)
	pack := dealPack{source: source, id: text(source, "pack_id"), version: text(source, "pack_version"),
		evaluator: text(source, "evaluator"), edition: text(source, "rulebook_edition"), judgeModel: text(judge, "model_id")}
	rows, _ := source.get("rows").([]any)
	for _, v := range rows {
		m, _ := v.(*pyMap)
		proves, _ := stringList(m, "proves")
		pack.rows = append(pack.rows, dealRow{source: m, id: text(m, "id"), statement: text(m, "statement"), tier: text(m, "tier"),
			check: text(m, "check"), answer: text(m, "answer"), reason: text(m, "reason"), side: text(m, "side"), ruleID: text(m, "rule"),
			proves: proves})
	}
	return pack
}

func (p dealPack) dispute() bool { return p.evaluator == disputeEvaluator }

// requirement is one row of an Evidence Contract.
type requirement struct {
	id, statement, tier, evidenceRule, forward, backward string
}

func (r requirement) value() *pyMap {
	return newMap("id", r.id, "profile", "outcome", "statement", r.statement, "tier", r.tier,
		"evidence_rule", r.evidenceRule, "forward_verdict", r.forward, "backward_verdict", r.backward)
}
