<!-- changelog: report/viewer/CHANGELOG.md -->
### Changed: a deal the node sealed no deal for says so, with why where the records show it

- A claim of an unsealed deal says "No receipt: this node sealed no deal for this exchange." This replaces "No receipt: this deal was read from exchange records made before deals were sealed.", which was not true of those deals; it shipped in viewer npm 0.43.1 and in the page code of capsulectl v0.1.20 and v0.1.21, where no capsulectl report set the state.
- `receiptsUnsealed` (Go `OfflineOptions.ReceiptsUnsealed`) is now deal id to reason, not a list: `""`, `paid`, `missed`, `served`, `no_invoice` or `records_only`. `served`, `no_invoice`, `missed` and `records_only` add to or replace the sentence.
- The unsealed deals are listed apart in up to three counted groups: paid deals this version should have sealed (marked as a problem), paid deals, and the rest. A sealed deal with no entry still says "Receipt not carried with this page" (a build fault). The report builder sets the state in a later change (#2481).
