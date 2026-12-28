### Fixed

- A deal report copy now carries a refund, and the payment it reverses, when no
  payment row says `"recomputed": true`: every side's own and shared copies hold
  them, shown as not checked. The row's check stays `not_recomputed`. Go, Rust and
  Python (actionstate#3852).
