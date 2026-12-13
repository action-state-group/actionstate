- `capsulectl deal refuse` signs the refusal of a request the responder did not
  run (`request_unauthenticated`, `capacity_exceeded`, `request_malformed`,
  `derivation_unsupported` or `policy_declined`) with the profile's key, in the
  form `deal respond` writes. It records nothing in the book (#1695).
