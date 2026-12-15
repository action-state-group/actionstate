### Changed: the NOT INDEPENDENT countersign line names a record-signing key

- `capsulectl-deal`: the `NOT INDEPENDENT` countersign line now reads "countersigned by a key that signs a record in this Bundle" instead of "the producer's own key", which was wrong for a second party whose key signed a record in the Bundle (capsule-cli 0.1.15 reports `not_independent` for any key that signs a record; [#1711](https://github.com/action-state-group/evidencebook/issues/1711)).
