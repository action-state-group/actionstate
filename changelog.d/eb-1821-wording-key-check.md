### Changed (breaking): `report` refuses a wording pack key the report views do not read (#1821)

- `report.Build` refuses a wording pack that carries a `calendar.*` or `lane.*` key the report views do not read, and names each one. Before, the page ignored such a key, with no sign that it did. Correct or remove the named keys.
- The accepted keys are those of the capsule-viewer version the module requires (`UnreadReportViewKeys`), so a viewer bump can change them.
