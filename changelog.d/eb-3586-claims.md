<!-- changelog: engine/go/CHANGELOG.md -->
- An admission pack can set a threshold on each outcome of the claims a History card's holder raised (`card.claims_raised_open`, `_for`, `_against`, `_split`, `_no_finding`, `_withdrawn`, each with `max`), in Go and Rust (actionstate#3586).
- A `card` row of an admission pack can raise a tier's limit to a higher decade the pack names, when it and every card row up to that tier pass (`lift: {tier, max_decade}`); a pack without one decides as before (actionstate#3586).
