// SPDX-License-Identifier: BSD-3-Clause
/**
 * The report page's own styles (#756-#762), carried in the page only when it
 * explains itself, so no other page's look changes. Shell tokens only. It is
 * its own module so the emitter can list its hash in the page's CSP
 * (CORE_RUNTIME_STYLES).
 */
export const REPORT_PAGE_CSS = `
.cv-hint { color: var(--aac-muted, #6b7482); font-size: 0.875em; }
.cv-report-scope { margin: 0 0 1rem; padding: 12px 16px; border: 1px solid var(--aac-line, #e3ded3); border-radius: var(--aac-radius, 10px); }
.cv-report-scope p { margin: 0 0 0.5rem; }
.cv-report-scope h2 { font-size: 1rem; margin: 12px 0 4px; }
.cv-report-scope ul { margin: 0; padding-inline-start: 1.25rem; }
.cv-legend { margin: 0 0 1rem; padding: 12px 16px; background: var(--aac-page-bg, #eef0f3); border-radius: var(--aac-radius, 10px); }
.cv-legend h2 { font-size: 1rem; margin: 0 0 0.25rem; }
.cv-legend ul { margin: 0; padding-inline-start: 1.25rem; }
table.cv-rows, table.cv-axes { border-collapse: collapse; width: 100%; }
table.cv-rows th, table.cv-rows td, table.cv-axes th, table.cv-axes td { text-align: start; vertical-align: top; padding: 0.375rem 0.5rem; border-bottom: 1px solid var(--aac-line, #e3ded3); }
table.cv-rows { table-layout: fixed; }
table.cv-rows th:last-child, table.cv-rows td[data-row-status] { width: 34%; }
table.cv-rows button { text-align: start; width: 100%; box-sizing: border-box; }
table.cv-rows td, [data-records="listed"] li, [data-page="verification"] dd { overflow-wrap: anywhere; }
table.cv-rows tr[data-row-detail] pre { white-space: pre-wrap; overflow-wrap: anywhere; }
table.cv-rows tr[data-row-detail] > td { background: var(--aac-page-bg, #eef0f3); }
.cv-axes-scroll { overflow-x: auto; }
[data-page="report-rows"] button[aria-expanded="true"], [data-report-date][aria-expanded="true"], [data-case-id][aria-expanded="true"] { font-weight: 600; }
[data-report-date] { display: block; margin: 0.25rem 0; text-align: start; }
[data-report-date] .cv-opens { color: var(--aac-muted, #6b7482); }
[data-records="listed"] ul { padding-inline-start: 1.25rem; }
/* A day's tile is a button: in the light scheme the browser's own button face, in the dark one a dark face the muted text reads on (#1275). */
@supports (color: light-dark(#000, #fff)) { [data-report-date] { background-color: light-dark(ButtonFace, #2c353e); } }
`;
