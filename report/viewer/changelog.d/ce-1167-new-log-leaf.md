### Changed

- Pages read the evidence of a log in the `mmr-profile-01` leaf format, which stores that answer under `evidence-interop/3` write, as well as an older log's. Page code before this one shows such a file as changed. The kinds of a countersignature are named as `agent-action-capsule` 0.24.0 names them (`none`, `not_independent`, `unresolved_signer`; also the values of `data-stamp-kind`); the receipt modules still read the earlier names. (capsule-evidence#1167)
