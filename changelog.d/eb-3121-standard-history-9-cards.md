- `standard_history/9` cards (spec/standard-history-v0.md §18) are derived and checked in Go, Rust
  and Python, and admission reads one as it reads `/8`. The counts are labelled self reported; a
  business holder's card also tallies its deals with a payment as `outside_payment`.
  `capsulectl-deal` does not serve `/9` from the shelf yet, and no settlement check report is kept
  in a book (#3176): until that is done, a declared business holder's card from our own books will
  show every deal with a payment row under `outside_payment.no_outside_record`, and other cards
  carry no `outside_payment`, so `outside_payment` does not work yet. (#3121)
