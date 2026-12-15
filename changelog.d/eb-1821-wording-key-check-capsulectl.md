### Changed (breaking): `capsulectl-book report check-wording` and `report build --wording` refuse a wording pack key the report views do not read (#1821)

- A `calendar.*` or `lane.*` key the report views do not read (a typo such as `calendar.activty.other`, or a lane title whose id is not a view id) is refused, and each one is named: `--wording wording pack carries keys the report views do not read (check the spelling): "calendar.activty.other"`. Before, the page ignored it with no sign that it did. Correct or remove the named keys.
- The accepted keys are those of the capsule-viewer version this build requires (`UnreadReportViewKeys`, since v0.39.0), so a viewer bump can change them. `lane.<id>.title` is judged by its form only: a well-formed title for an id the pack's charts do not declare still passes.
- Requires the report module of #1855. `report check` words the refusal of a file that is not a report page as the viewer's own reason (#1244).
