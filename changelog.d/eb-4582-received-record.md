- **A deal gets no report while a record received for it no longer matches what was recorded when it arrived** (#4582).
  `deal report` with its page and every copy, `deal settlement` and the answer to a referee stop, name the record and
  write nothing. `deal list` shows the deal with the state `record_unmatched` and says why in `record_note`, and counts
  it neither as open nor as settled. A History card's answer says how many deals it couldn't count for this reason
  (`record_note`, `deals_record_unmatched`), and with `--shared` no card is written then; who asks
  for a card with `deal respond` gets none, and the person is told why. A sealed record of the deal that no longer
  matches what was sealed stops its report too, and is named, whatever its kind: the request, a check, an answer, a
  note, a payment or a statement; `deal list` shows such a deal the same way. Other deals are as before.
