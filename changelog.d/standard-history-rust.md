<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Added

- `evidencebook-deal`: the `standard_history/1` derivation (`standard_history_card`), registered through the store's `Responder::card_derivation` with `card_derivation`; and the `/1` and `/3` card checks (`standard_history_check`), with `card_checker` for the store's `check_staple_with` and `check_staple`, which applies it, so a stapled card with a malformed value is refused as Go and Python refuse it, and a non-canonical card (a duplicate member, a number that is not a plain integer of at most 2^53 - 1) is refused too (evidencebook#1624).
