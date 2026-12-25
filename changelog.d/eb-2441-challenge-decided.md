### Added

- x-deal-v1 `challenge_decision`: the adjudicator's decision on one challenge, sealed in the case book; `xdealv1.SealDecision` seals `upheld` or `not_taken`, and a `statement` names it (`names.challenge_decision`) (#2441).

### Changed

- The status value is version 4: when each challenge was decided, `replacement_decided_at`, and `challenge_decisions_unnamed`; `standard_history/7` counts each decision in a dispute's finality (#2441).
- A `replaced` decision is read but neither applied nor sealed by this version: the challenged ruling stands, its challenge counts as not decided, the ruling named as replacement never applies when sealed after that one, and receiving the decision says so. Applying it is #3279 (#2441).
