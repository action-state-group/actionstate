### Changed

- The History page's four referee-verdict sharing sentences say the node that asks the referee sends the verdict to the nodes judged (#1543).
- The claims table says each claim's evidence state, verdict, tier and grade in words, and the producer's code stays on the cell's data attribute (#1549).
- A claim a rule computed from the records, whose conversation text is not in the copy, says "The conversation text in this claim's records is not in this copy", not "judged on" (#1549).
- The report page's axes say "could not decide", the one name for that state (#1545).
- The saved History page drops the subtitle that repeated its "Copy made for anyone who asks" tag, and its "What this does not show" line no longer points at a list that is not there (#1539).

### Fixed

- A receipt carrying a copy whose records are only sealed but not yet checkpointed reads Incomplete on both sides, and its sentence counts those records (#1551).
- A History page with a chain says a witness vouched for only part of the log when a row's witness passed on the page and the chain's was checked and found none, instead of saying none did (#1552).
