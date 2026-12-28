<!-- changelog: engine/go/CHANGELOG.md -->
- Raised to the library versions the rest of the repository uses. The referee now refuses a half or a Result capsule that it accepted before when its `decision_id` is not a string (#3892), its `digest_alg` is present and not `SHA-256` (#3517), or a re-anchor reference carries a digest that is not of the stated algorithm's length.
