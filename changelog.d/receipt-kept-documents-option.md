<!-- changelog: report/viewer/CHANGELOG.md -->
### Added

- `keptDocuments` (Go `OfflineOptions.KeptDocuments`), a receipt page option beside `heldOrders`: the documents the holder kept on the deal, as capsulectl reads them from the holder's own journal, signed by nothing. The page passes it to the receipt module on the holder's own page and leaves it out of a shared copy, page data included. Nothing draws it yet (actionstate#4573, #4599).
