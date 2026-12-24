### Added

- On an x-deal-v1 deal whose agreement names an adjudicator, noting the order (`deal note --kind evidence` with source
  `ucp_order` or `acp_checkout` and its `sha256:` in the detail) also seals a commitment to it in the buyer's deal book,
  so the adjudicator's copy carries it; `deal dispute` prints the nonce to hand the adjudicator with the order file.
  **Both sides and the adjudicator must update first:** earlier versions refuse the new record (#3185).
