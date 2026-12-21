<!-- changelog: report/viewer/CHANGELOG.md -->
### Fixed

- A module stylesheet keyed to a state the core writes after the frame's last check (the counts' fill, the evidence-status line's fold, an opened record, a relabelled row) can no longer hide the verification bar, strip, counts or evidence-status line. After the last core write the page compares those parts with the module's own stylesheets (in the page, in `<head>` or adopted) on and off, and refuses the page as the frame check does: no module content, the verification checks below, a receipt that cannot be checked still reads incomplete (#2450).
