<!-- changelog: rust/evidencebook/CHANGELOG.md -->
- `actionstate_deal::v1` reads a record nested 128 levels deep, as the Go and Python readers do, and refuses 129
  (actionstate#4303).
