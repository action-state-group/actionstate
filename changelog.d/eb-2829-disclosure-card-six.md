- A disclosure pack may list `standard_history/6` beside `/5` in its identified and counterparty tiers; a reader that
  predates `/6` refuses such a member (#2829).
- The launcher modules and `capsule-cli` require `capsule-evidence/go` v0.13.0, whose disclosure pack reader takes `standard_history/6`; it brings `checkpointed-local-log/go` at the commit it requires ([#2829](https://github.com/action-state-group/actionstate/issues/2829)).
