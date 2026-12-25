### Added

- x-deal-v1 `challenge_decision`: the adjudicator's decision on one challenge (`upheld`, `replaced` with a new final ruling, or `not_taken`), sealed in the case book (`xdealv1.SealDecision`); a `statement` names it (`names.challenge_decision`) (#2441).

### Changed

- The status value is version 4: when each challenge was decided, when a ruling was replaced or took effect, and `challenge_decisions_unnamed`; `standard_history/7` counts each decision in a dispute's finality. (#2441).
- A decision with no known time is not made and is not in the status value, so `replaced_at`, `effective_from` and `challenges_decided` are times, never stamps; a replacement holds only when it replaces the ruling that applies with one sealed after it, and a ruling is replaced once, whether or not that decision has its time yet (#2441).
