### Changed: report and capsulectl use capsule-viewer's own reading and page builder (capsule-viewer#842)

- `report` and `capsulectl` require capsule-viewer/go v0.38.0, so pages carry the capsule-viewer 0.38.0 runtime (#1239, #1240).
- `report`: the diagnostic, coverage and case-set banners are the viewer's notices (`emitter.OfflineOptions.Notices`); their wording is unchanged. The exported `report.DiagnosticTitle` and `report.ResultBackfillOnly` are removed (#1239, #1238).
- Backfill-only is read with the viewer's `presentation.BackfillOnly`, which matches member names exactly (#1238).
- `report` reads a page's embedded bundle with the viewer's `emitter.ExtractBundle`; a page with no readable bundle is still refused, with the viewer's reason in the message (#1244).
- `capsulectl`: the History and x-deal-v0 receipt pages are built with the viewer's `BuildOfflineHTML`; their bootstrap script and its CSP hash change, and the visible text does not (#1240).
