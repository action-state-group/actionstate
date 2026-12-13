### Changed: capsulectl requires capsule-cli v0.1.14

- The plugins build against capsule-cli v0.1.14, the core released with them. The core adds History checkers: a plugin can declare a checker for the card of a served History answer, and `verify --history` takes the card's decision from it. A card whose checker cannot decide is not accepted, with nothing failed (exit 3). `record action` and `record answer` now refuse to run, before any check plugin starts, when neither `--operator` nor the profile gives an operator, and an unknown command of an installed plugin lists that plugin's commands. Read the [v0.1.14](https://github.com/action-state-group/capsule-cli/releases/tag/v0.1.14) notes.
- The book plugin's report page embeds capsule-viewer 0.36.0 (#1633).
