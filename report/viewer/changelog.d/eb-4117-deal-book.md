### Fixed

- The page of an x-deal-v1 copy checks the digests and signatures of what the copy carries (the agreement, the offer, the records relied on and the rest of the book) against the records that seal them. A part that was changed or cannot be read fails the page (actionstate#4117).

### Changed

- An x-deal-v1 copy that passes reads "Checked in part", never "Sealed" or "Checks passed": the page does not check the deal rules, and says to run `capsulectl deal verify --bundle <file>` (actionstate#4117).
