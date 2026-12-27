package deal

import (
	"context"
	"encoding/json"
)

// Which skill instructions were present when a deal opened.
//
// `deal open --skill FILE` digests the SKILL.md the agent says it is
// following and seals the digest in the deal's baseline, with how many other
// copies of the same skill sit beside it in the skills folder. Like a
// toolset digest, this is a boundary marker, not a detector: the agent
// computes it, so it catches accidents (a stale backup the host loaded, a
// partial upgrade, skill files that drifted from the binary), not a
// dishonest agent, and it records which instructions were present, never
// that the agent followed them. The paths stay on this device.

// dealSkillCaveat is said wherever the digest is shown.
const dealSkillCaveat = "This records which skill instructions were present when the exchange began, as the agent reported them: a marker for accidents such as a stale copy, not proof the agent followed them."

type dealSkill struct {
	Digest      string   `json:"skill_md_digest"`
	OtherCopies int      `json:"other_copies"`
	Path        string   `json:"path,omitempty"`   // local only
	Others      []string `json:"others,omitempty"` // local only
}

func shortDigest(digest string) string {
	if len(digest) > 12 {
		return digest[:12]
	}
	return digest
}

// previousSkill is the skill recorded by the deal opened most recently
// before this one, or nil when there is none or it recorded none.
func (s *dealSession) previousSkill(ctx context.Context, dealID, openedAt string) (*dealSkill, error) {
	openings, err := s.profileSteps(ctx, stepFilter{N: 1, ExceptDeal: dealID})
	if err != nil {
		return nil, err
	}
	var best *dealEvent
	for _, st := range openings {
		var ev dealEvent
		if json.Unmarshal([]byte(st.Local), &ev) != nil || ev.Kind != "open" || ev.Open == nil || ev.At > openedAt {
			continue
		}
		if best == nil || ev.At > best.At || (ev.At == best.At && ev.DealID > best.DealID) {
			e := ev
			best = &e
		}
	}
	if best == nil {
		return nil, nil
	}
	return best.Open.Skill, nil
}

// dealReportFor is the deal's report with what its skill record shows: the
// instructions line, and anomalies for another visible copy of the skill
// and for a change since the previous deal.
func (s *dealSession) dealReportFor(ctx context.Context, events []sealedEvent) (dealReport, error) {
	report := buildDealReport(events, s.p.RulesChecker)
	// The AUTHORITY block, from each step's record as sealed: the bytes the
	// log holds (loading the deal refused any that re-derive differently).
	records := make([][]byte, len(events))
	for i, se := range events {
		raw, _, err := encodeDealRecord(se.Event, events[:i], s.dkey)
		if err != nil {
			return report, err
		}
		records[i] = raw
	}
	report.Authority = buildDealAuthority(events, records)
	open := events[0].Event
	skill := open.Open.Skill
	if skill == nil {
		report.Instructions = "Which skill instructions were present was not recorded (the exchange began without --skill)."
		return report, nil
	}
	report.Instructions = "Instructions present when the exchange began: deal SKILL.md sha256:" + shortDigest(skill.Digest) + ". " + dealSkillCaveat
	base := []string{events[0].CapsuleID}
	if skill.OtherCopies > 0 {
		report.Anomalies = append(report.Anomalies, dealReportItem{Side: "agent", Kind: "skill_copies_visible",
			Text: "Another copy of the deal skill was visible to the agent when this exchange began: an old copy may be the one it followed", Steps: base})
	}
	prev, err := s.previousSkill(ctx, open.DealID, open.At)
	if err != nil {
		return report, err
	}
	if prev != nil && prev.Digest != skill.Digest {
		report.Anomalies = append(report.Anomalies, dealReportItem{Side: "agent", Kind: "skill_changed",
			Text: "The skill instructions changed since the previous receipt (sha256:" + shortDigest(prev.Digest) + " → sha256:" + shortDigest(skill.Digest) + ")", Steps: base})
	}
	return report, nil
}
