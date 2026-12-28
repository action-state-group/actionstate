// SPDX-License-Identifier: BSD-3-Clause
/**
 * The report page's own styles (#756-#762), carried in the page only when it
 * explains itself, so no other page's look changes. Shell tokens only. It is
 * its own module so the emitter can list its hash in the page's CSP
 * (CORE_RUNTIME_STYLES).
 */
export const REPORT_PAGE_CSS = `
/* A host with no shell (no --aac tokens, no declared scheme) leaves this page's text the browser's default black, unreadable where the host paints a dark page (the iPhone test pages, #1066): the report's own container names its scheme and text colour. With the shell, --aac-fg is the same colour and the scheme the html element already declares. */
:where(:has(> style[data-report-page-css])) { color-scheme: light dark; color: var(--aac-fg, CanvasText); }
.cv-hint { color: var(--aac-muted, light-dark(#6b7482, #c2cad1)); font-size: 0.875em; }
.cv-report-scope { margin: 0 0 1rem; padding: 12px 16px; border: 1px solid var(--aac-line, #e3ded3); border-radius: var(--aac-radius, 10px); }
.cv-report-scope p { margin: 0 0 0.5rem; }
.cv-report-scope h2 { font-size: 1rem; margin: 12px 0 4px; }
.cv-report-scope ul { margin: 0; padding-inline-start: 1.25rem; }
.cv-legend { margin: 0 0 1rem; padding: 12px 16px; background: var(--aac-page-bg, light-dark(#eef0f3, #2c353e)); border-radius: var(--aac-radius, 10px); }
.cv-legend h2 { font-size: 1rem; margin: 0 0 0.25rem; }
.cv-legend ul { margin: 0; padding-inline-start: 1.25rem; }
table.cv-rows, table.cv-axes { border-collapse: collapse; width: 100%; }
table.cv-rows th, table.cv-rows td, table.cv-axes th, table.cv-axes td { text-align: start; vertical-align: top; padding: 0.375rem 0.5rem; border-bottom: 1px solid var(--aac-line, #e3ded3); }
table.cv-rows { table-layout: fixed; }
table.cv-rows th:last-child, table.cv-rows td[data-row-status] { width: 34%; }
table.cv-rows button { text-align: start; width: 100%; box-sizing: border-box; }
table.cv-rows td, [data-records="listed"] li, [data-page="verification"] dd { overflow-wrap: anywhere; }
table.cv-rows tr[data-row-detail] pre { white-space: pre-wrap; overflow-wrap: anywhere; }
table.cv-rows tr[data-row-detail] > td { background: var(--aac-page-bg, light-dark(#eef0f3, #2c353e)); }
.cv-axes-scroll { overflow-x: auto; }
/* The Evidence result's claims: an identifier no line can break wraps at any
   width (#3104). The claim and requirement ids hold a set share of the table,
   so a long one wraps there and leaves the other columns their words. On a
   phone seven columns do not fit, so each claim's cells stack under it. */
table[data-claims="rows"] td { overflow-wrap: break-word; vertical-align: top; }
table[data-claims="rows"] th { text-align: start; vertical-align: bottom; }
table[data-claims="rows"] td:nth-child(-n+2) { overflow-wrap: anywhere; }
@media screen and (min-width: 601px) {
table[data-claims="rows"] td:nth-child(1) { width: 14%; }
table[data-claims="rows"] td:nth-child(2) { width: 26%; }
}
[data-page="result"] button { max-width: 100%; overflow-wrap: anywhere; }
@media screen and (max-width: 600px) {
table[data-claims="rows"], table[data-claims="rows"] tbody, table[data-claims="rows"] tr, table[data-claims="rows"] td { display: block; }
table[data-claims="rows"] thead { display: none; }
table[data-claims="rows"] tr { padding: 0.5rem 0; border-bottom: 1px solid var(--aac-line, #e3ded3); }
table[data-claims="rows"] td { padding: 0.125rem 0; overflow-wrap: anywhere; }
/* Each stacked cell says which field it is, in the words of the claim's own view. */
table[data-claims="rows"] td:nth-child(n+2)::before { color: var(--aac-muted, light-dark(#6b7482, #c2cad1)); }
table[data-claims="rows"] td:nth-child(2)::before { content: "requirement: "; }
table[data-claims="rows"] td:nth-child(3)::before { content: "sufficiency: "; }
table[data-claims="rows"] td:nth-child(4)::before { content: "verdict: "; }
table[data-claims="rows"] td:nth-child(5)::before { content: "tier: "; }
table[data-claims="rows"] td:nth-child(6)::before { content: "grade: "; }
table[data-claims="rows"] td:nth-child(7)::before { content: "type: "; }
}
[data-page="report-rows"] button[aria-expanded="true"], [data-report-date][aria-expanded="true"], [data-case-id][aria-expanded="true"] { font-weight: 600; }
[data-report-date] { display: block; margin: 0.25rem 0; text-align: start; }
[data-report-date] .cv-opens { color: var(--aac-muted, light-dark(#6b7482, #c2cad1)); }
[data-records="listed"] ul { padding-inline-start: 1.25rem; }
/* A day's tile is a button: in the light scheme the browser's own button face, in the dark one a dark face the muted text reads on (#1275). */
@supports (color: light-dark(#000, #fff)) { [data-report-date] { background-color: light-dark(ButtonFace, #2c353e); } }
`;
