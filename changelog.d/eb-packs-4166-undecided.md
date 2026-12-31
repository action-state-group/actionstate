<!-- changelog: engine/go/CHANGELOG.md -->
- In `asg/everyday/0.4.2`, the check for a changed account now also reads earlier records that carry no decision, when no accepted record names an account for that payee. An account that differs from any of them is a change. Before, the check said it did not apply (#4166).
- On an older rule set, when no accepted record names an account for the payee, a changed account after a record without a decision is not flagged.
