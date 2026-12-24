### Changed

- `capsulectl deal`: a refusal of a second payment on a check states a `code` in its result: `send_in_flight` while the payment is in flight, `check_used` once its leg is sealed (#2693).
