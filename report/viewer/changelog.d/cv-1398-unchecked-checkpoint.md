### Fixed

- `packCitation` refuses a bundle whose checkpoint signature was not checked, and the History pick page shows no receipts from one and says so (#1398). Both used to treat an unsigned checkpoint as verified.
- A receipt whose checkpoint signature was not checked, or that holds a record its producer did not sign, reads "Incomplete" with a sentence saying which, never "Verified" (#1398, #1390). Under an unchecked checkpoint its record rows read "checkpoint not checked here" instead of "checkpointed".
