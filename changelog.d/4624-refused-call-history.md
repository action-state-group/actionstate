- Engine, Go and Python: a history record saying `disposition.decision` `accept` beside
  `disposition.verdict_class` `blocked` or `denied` was a refused call. The history
  reader refuses it, naming both members, and a refused call adds nothing to the spend
  window ([actionstate#4624](https://github.com/action-state-group/actionstate/issues/4624)).
- Engine, Python: no fold reads such a record as accepted, and
  `outcome_from_disposition` gives `deny` for it.
