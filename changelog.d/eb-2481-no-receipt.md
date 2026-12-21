<!-- changelog: report/viewer/CHANGELOG.md -->
### Added: an "unsealed" receipt state for deals read from records made before deals were sealed

- The viewer's page options take `receiptsUnsealed` (Go `OfflineOptions.ReceiptsUnsealed`): deal ids with no sealed deal record, so no receipt can exist. A claim of such a deal says "No receipt: this deal was read from exchange records made before deals were sealed.", and the claims of those deals are drawn apart, after the sealed deals' rows, under a count of deals ("N deals read from older exchange records, no receipt"). A sealed deal with no entry still says "Receipt not carried with this page" (a build fault). The report builder sets the state in a later change (#2481).
