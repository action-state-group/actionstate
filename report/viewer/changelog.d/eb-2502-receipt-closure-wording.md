### Fixed

- A Mesh receipt whose bundle declares `completeness.closure_depth` 0 no longer says "Every record another record links to is included (verified)": no linked record was followed, so the page says "Linked records were not followed, so this page did not check whether every record another record links to is included" and counts that check as not checked, in the strip and the details list, and the receipt export's summary line says "two can't be run" (evidencebook#2502).
- A Mesh payer's receipt whose bundle names no billed-usage record shows "Billed tokens: Not in this receipt" instead of a bare "-", which read as a missing or zero figure (evidencebook#2502).
- A receipt page whose own checks include one it did not run (a producer selection's interval coverage, or the closure walk at `closure_depth` 0) reads "Incomplete" in its headline, not "Verified" (evidencebook#2502, evidencebook#2525).
