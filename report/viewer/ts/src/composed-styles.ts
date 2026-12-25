// SPDX-License-Identifier: BSD-3-Clause
/**
 * The composition section's own stylesheet, inserted as the first child of
 * its `<section>` (composed-view.ts). Member, observer and pair cells carry
 * unbroken 64-hex ids, which made the ten-column members table wider than
 * the page at 1280px and in print (capsule-viewer#57). A value cell may
 * break anywhere, so a table's narrowest width no longer includes a whole
 * id; the full value is still the cell's text. On screen each table also
 * sits in a container that scrolls sideways rather than widening the page;
 * in print it does not scroll, so nothing is clipped. Every selector is
 * scoped to the section.
 */
export const COMPOSED_CSS = `
[data-section=composition] .cv-composed-table{max-width:100%}
@media screen{[data-section=composition] .cv-composed-table{overflow-x:auto}}
[data-section=composition] table{font-size:.875em}
[data-section=composition] :is(th,td){text-align:left;vertical-align:top;overflow-wrap:normal;word-break:normal}
[data-section=composition] dd,[data-section=composition] td[data-long]{overflow-wrap:anywhere}
/* On a phone each row stacks, each value under its column's name, so no table is cut off and no word is split (#2802). */
@media screen and (max-width:600px){[data-section=composition] :is(table,tbody,tr,td){display:block}
[data-section=composition] thead{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
[data-section=composition] tr{padding:6px 0;border-bottom:1px solid var(--aac-line,#e3ded3)}
[data-section=composition] td{padding:2px 0}
[data-section=composition] td::before{content:attr(data-head) ": ";font-weight:700}}
`;
