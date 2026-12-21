### Fixed

- A Mesh receipt whose bundle declares `completeness.closure_depth` 0 no longer says "Every record another record links to is included (verified)": no linked record was followed, so the page says "Linked records were not followed: this receipt carries only this node's own records, so the records they link to are not checked here" and counts that check as not checked, in the strip, the details list and the banner line ("two can't be run") (evidencebook#2502).
