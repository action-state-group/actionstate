### Added

- `go/emitter` `UnreadReportViewKeys` names each `calendar.*` or `lane.*` key of a wording pack that the report views do not read (a misspelling the page would answer with its default word). It is opt-in: `CheckWordingPack` still leaves such keys to their owners. A `ts/` test ties its key list to the views' source (#1499).
