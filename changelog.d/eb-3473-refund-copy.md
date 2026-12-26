### Added

- x-deal-v1: a copy's payment row also relies on the refunds and remedy payments the payment check does not
  read, of both sides' books (actionstate#3473). They never count as money returned and `check` is unchanged; a
  verifier refuses a refund whose reversed payment leg the copy does not carry (Go, Rust, Python).
