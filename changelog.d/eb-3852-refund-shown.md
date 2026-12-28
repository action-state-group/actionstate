### Fixed

- A deal report copy now carries a refund, and the payment it reverses, when no
  payment row, or more than one, says `"recomputed": true`: every side's own and shared copies hold
  them, shown as not checked. The row's check is unchanged. Go, Rust and
  Python (actionstate#3852).
