- With a backup adjudicator named, no ruling is known to count: reports state it
  `provisional`, rows and disputes read as with no ruling, History and admission do not
  count it, and `deal receive` and `deal report` say so. `VerifyReport` accepts that case
  ([actionstate#4452](https://github.com/action-state-group/actionstate/issues/4452) is the full rule).
- The HTML report page cannot draw such a report yet: it shows the records and checks and no receipt.
- A ruling marked `stepped_in` on a deal that names no backup adjudicator is refused: rows
  read as with no ruling.
