### Fixed

- A monthly outcome report with calibration claims of its own contract draws its own layout through `contract-report/v1`, the human checks in their own section, instead of the generic Result page (#1417).
- On a History card, "Both sides signed" opens the other side's check, not the producer envelope (#1421).
- On a deal receipt, a badge name that wraps starts level with the others (#1421), the second money unit takes its own line on a phone, and "Technical details" lines up with the rows above (#1420).
- The History page's last tile of an odd count fills its row (#1420).
- A receipt says its verification covers every step only when the page checked each step's record and its place in the log; otherwise it counts the steps it did check, or says it verified none (#1422).
- A receipt or page whose checkpoint signature was not checked is drawn and reads Incomplete, Mesh receipts included (#1399).
- A Bundle strict verification calls INVALID is refused; records not yet in a checkpoint read "Sealed, not yet checkpointed" (#1406).
- A countersignature by a key that signed the Bundle's own records is not drawn as independent, and a signed empty history reads "No history" (#1418).
- An ML-DSA record is verified when the reader gives its key (`candidateKeys`), and otherwise reads not checked, never failed (#1066).
