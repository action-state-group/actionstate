- x-deal-v1 dispute copy readers (Go, Rust, Python): each readiness verdict is checked against the
  copy's own records or listed as stated by the sender, not checked (PROFILE rule 17,
  actionstate#3823). For the delivery date stated, the date received, the return and its carrier
  details, the cancel request and the refund owed, a verdict the records contradict is refused, as
  is `met` with no record that shows it. The read's `checked` and `stated` lists hold every row once. A definition row with no id is refused (Rust
  panicked). A referee's ruling with `stepped_in`, or with no `dispute` where a backup is named,
  is refused, and a ruling with `stepped_in` decides no row.
