### Fixed

- An amount or a count of up to six digits under one of a fixed list of condition names (`fee_minor`,
  `deposit_minor`, `non_refundable_minor`, `quantity` and the like) no longer withholds the buyer's signed copy,
  and neither does a date with a time: "2026-12-28 21:30" in a term is written "2026-12-28T21:30" before
  signing, and the command says so. A refusal names the term, never its value. An amount of seven digits or
  more is still refused; write it with its currency, as "$15,000.00" (#3853).
