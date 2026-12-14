<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Added

- `evidencebook-deal`: the `standard_history/1` derivation (`standard_history_card`), and the
  `/1` and `/3` card checks with a staple entry point that applies them
  (`standard_history_check::check_staple`), so a card with a malformed value is refused, as Go and
  Python refuse it (evidencebook#1624).
