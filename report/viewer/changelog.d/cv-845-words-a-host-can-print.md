### Added

- `capsule-viewer-words`, a command a Python or Go host runs to print the viewer's own words instead of keeping a copy (#845): `receipt-model` prints a receipt's model with each term's shown status and its words as JSON, `counts` prints a History card's counts line for its `reader` ("3 deals, 0 not met, 2 not final yet" for the holder, "didn't go as agreed" for a card someone was sent), and `time` prints one fixed time form with the zone the caller names ("2026-11-25 12:16:32 CST").
- `historyCountsLine` (`@action-state-group/capsule-viewer/history-view`), `plainTime` (`.../plain-time`) and `receiptModel` (`.../receipt`) are the same three as library calls.

### Changed

- A deal term the other side's own statement calls not met, on a row that is waiting, not due or has no statement, reads "Other side said not met", with or without a recorded payment. It is never counted as settled, so the top line is "The ... said ... was not met" instead of "Payment recorded" or "Going as agreed", and the Raise a problem row lists it (#845, Sherlock2's ruling). A waiting term with a settled payment and no such statement still reads "Payment recorded".
