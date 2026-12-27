// SPDX-License-Identifier: Apache-2.0
/** The month page's styles (actionstate#3655). Every colour follows the page's own, so dark works. */

export const MONTH_REPORT_CSS = `
.cv-month{box-sizing:border-box;max-width:1080px;margin:0 auto;padding:16px;color:var(--aac-fg,inherit);text-align:left;overflow-wrap:anywhere;}
.cv-month *{box-sizing:border-box;}
.cv-month h1{margin:0;font-size:20px;}
.cv-month h2{margin:24px 0 10px;font-size:17px;}
.cv-month-card{border:1px solid rgba(107,114,128,.3);border-radius:12px;padding:16px;margin:0 0 10px;}
.cv-month-head{display:flex;flex-wrap:wrap;justify-content:space-between;gap:8px;}
.cv-month-meta,.cv-month-counts,.cv-month-held{display:flex;flex-wrap:wrap;gap:6px 14px;align-items:baseline;margin:10px 0;font-size:13px;}
.cv-month-meta small{margin-right:6px;text-transform:uppercase;letter-spacing:.06em;opacity:.7;}
.cv-month-tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:10px;margin:0 0 10px;}
.cv-month-tiles>div{border:1px solid rgba(107,114,128,.3);border-radius:12px;padding:16px;}
.cv-month-tiles strong{display:block;font-size:28px;}
.cv-month-limits{margin:0 0 10px;padding:10px 14px;border-left:3px solid #b87817;background:rgba(184,120,23,.1);font-size:13px;}
.cv-month-check,.cv-month-headline{margin:0 0 10px;font-size:15px;font-weight:700;}
.cv-month-rule{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:8px;margin:8px 0;}
.cv-month-rule>span:first-child{flex:1 1 320px;}
.cv-month-tier{display:flex;gap:10px;align-items:baseline;font-size:13px;}
.cv-month-tier strong{font-size:16px;}
.cv-month-tier [data-state="not-met"]{color:color-mix(in srgb,#d92d20 75%,currentColor);}
.cv-month-tier [data-state="unchecked"],.cv-month-tier [data-state="undecided"]{color:color-mix(in srgb,#b87817 75%,currentColor);}
.cv-month-legend{margin:-4px 0 10px;font-size:12px;opacity:.8;}
.cv-month-chip{border:1px solid rgba(107,114,128,.3);border-radius:6px;padding:2px 8px;font-size:12px;}
.cv-month-full>summary{cursor:pointer;font-weight:700;padding:14px 0;}
@media screen and (max-width:600px){.cv-month{padding:10px;}.cv-month-tiles{grid-template-columns:repeat(2,minmax(0,1fr));}}
@media print{.cv-month-full::details-content{content-visibility:visible;display:block;}}
`;

/** The calendar's rules, appended to the shell's sheet. */
export const MONTH_CALENDAR_CSS = `
.cv-month-cal select{font:inherit;font-size:13px;padding:6px;width:100%;}
.cv-month-guide{display:flex;flex-wrap:wrap;gap:6px 12px;font-size:12px;margin:8px 0;align-items:baseline;}
.cv-month-name{grid-column:1/-1}
.cv-month-grid{display:grid;grid-template-columns:repeat(7,minmax(0,1fr));gap:2px;font-size:12px;}
.cv-month-grid.weekly{grid-template-columns:repeat(8,minmax(0,1fr));}
.cv-month-day{display:flex;flex-direction:column;align-items:flex-start;gap:4px;min-height:72px;padding:4px;border:1px solid rgba(107,114,128,.3);border-radius:4px;background:none;color:inherit;font:inherit;text-align:left;}
button.cv-month-day{cursor:pointer;}
.cv-month-day.off{opacity:.55;}
.cv-month-day.out{border-color:transparent;opacity:.4;}
.cv-month-day>b{font-size:15px;}
.cv-month-dots,.cv-month-band{display:flex;flex-direction:column;gap:3px;align-self:stretch;}
.cv-month-band{flex-direction:row;flex-wrap:wrap;justify-content:center;border-radius:4px;padding:2px;background:rgba(37,99,235,.1);}
.cv-month-band.judged{background:rgba(124,58,237,.1);}
.cv-month-dot{width:7px;height:7px;border-radius:50%;background:rgba(107,114,128,.3);}
.cv-month-dot.pass{background:#12805c;}
.cv-month-dot.miss{background:#d92d20;}
.cv-month-dot.limit{background:#b87817;}
.cv-month-week{align-self:center;text-align:center;}
.cv-month-tray li{margin:4px 0;overflow-wrap:anywhere;}
@media print{.cv-month-tray{display:none;}}
`;
