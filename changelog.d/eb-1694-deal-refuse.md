- `capsulectl deal refuse` signs the refusal of a request the responder did not
  run (`request_unauthenticated`, `capacity_exceeded`, `request_malformed`,
  `derivation_unsupported` or `policy_declined`) with the profile's key, as the
  flat evidence-interop JSON reply `deal respond` writes for an evidence-interop
  request. It records nothing in the book (#1695).
