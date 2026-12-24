### Added

- x-deal-v1 `challenge_decision`: the adjudicator's decision on one challenge (`upheld`, `replaced` with a new final ruling, or `not_taken`), sealed in the case book (`xdealv1.SealDecision`); a `statement` names it (`names.challenge_decision`) (#2441).

### Changed

- The status value is version 4: when each challenge was decided, when a ruling was replaced or took effect, and `challenge_decisions_unnamed`. `xdealv1.RulingFinality` takes each challenge with its decision time (#2441).
