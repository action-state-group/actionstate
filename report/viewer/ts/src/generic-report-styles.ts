// SPDX-License-Identifier: BSD-3-Clause
/**
 * The generic contract-report view's own stylesheet, scoped under `.gr`. It is
 * its own module, as the other cards' are, so the emitter can list its hash in
 * the page's CSP (CORE_RUNTIME_STYLES): the view inserts it as a `<style>`
 * element at render time.
 */
import { COMPLIANCE_FRAME_VARS } from "./frame-tokens.generated.js";
import { levelCss } from "./report-levels.js";
import { countLinesCss, frontCss } from "./report-front-styles.js";

export const GENERIC_REPORT_CSS =
  `
.gr{${COMPLIANCE_FRAME_VARS}
  font:16px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,Helvetica,Arial,sans-serif;color:var(--ink);background:var(--aac-lit-surface,#fff);display:block;max-width:1080px;margin:26px auto;padding:0 28px}
.gr *{box-sizing:border-box}
.gr h1,.gr h2,.gr h3{font-family:Georgia,"Iowan Old Style",Cambria,serif;color:var(--navy);margin:0}
.gr h1{font-size:28px;margin:6px 0 4px}
.gr h2{font-size:21px;margin:0 0 6px}
.gr h3{font-size:17px;margin:18px 0 6px}
.gr .rsum,.gr .counts{color:var(--slate);margin:0 0 8px}
.gr .rnote{font-size:12.5px;color:var(--slate);margin:2px 0 8px}
.gr .tally{display:flex;flex-wrap:wrap;gap:6px 12px;font-size:13px;margin:4px 0}
.gr .rname{font-weight:600;color:var(--navy)}
.gr .rname code,.gr .cid{font-family:ui-monospace,Menlo,monospace;font-size:12.5px;overflow-wrap:anywhere}
.gr ul.claims{list-style:none;margin:6px 0 0;padding:0}
.gr .claim{margin:4px 0}
/* An open row's content sits on its summary's column, not on the card's border (#2909). */
.gr details.row>:not(summary){margin-inline:12px}
.gr details.row>:last-child:not(summary){margin-bottom:10px}
.gr .claim .pf-b{margin:4px 0 0 22px}
.gr .rreason,.gr .rflag{font-size:12.5px;border-radius:6px;padding:2px 8px;background:var(--aac-lit-sunken,#EEF0F3);color:var(--slate)}
.gr .rreason{margin:4px 0 6px 22px}
.gr .rreason[data-tone="warn"],.gr .rflag[data-tone="warn"]{background:var(--bad-l);color:var(--bad);font-weight:700}
.gr .tier-note{font-size:12.5px;color:var(--slate)}
.gr .rcpt{margin:6px 0 6px 22px;font-size:13px}
.gr .rcpt button{font:inherit;color:var(--navy);background:var(--aac-lit-surface,#fff);border:1px solid var(--navy);border-radius:6px;padding:2px 10px;cursor:pointer}
.gr .rcpt-note{color:var(--slate);margin:0}
.gr .rcpt-panel{margin-top:8px;border-top:1px solid var(--aac-lit-cool-line,#D9DDE3);padding-top:8px}
/* The blind-check table (report-calibration.ts); on a phone each row stacks, as on the other report frames (#1454 F1). */
.gr table.hct{width:100%;border-collapse:collapse;font-size:14px}
.gr table.hct th,.gr table.hct td{text-align:left;vertical-align:top;padding:7px 10px;border-bottom:1px solid var(--line);overflow-wrap:anywhere}
@media screen and (max-width:600px){.gr table.hct.pft,.gr table.hct.pft > tbody,.gr table.hct.pft > tbody > tr,.gr table.hct.pft > tbody > tr > td{display:block;min-width:0}
.gr table.hct.pft > thead{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
.gr table.hct.pft > tbody > tr{border-bottom:1px solid var(--line);padding:0 0 10px}
.gr table.hct.pft > tbody > tr > td{border-bottom:0;padding:8px 0 0}
.gr table.hct.pft > tbody > tr > td[data-head]::before{content:attr(data-head);display:block;font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:var(--slate)}}
` +
  levelCss("gr") +
  frontCss(".gr") +
  countLinesCss(".gr") +
  // A claim's values are words or ids: a line breaks between words, and inside only what cannot fit whole (#2802).
  `
.gr dl.pf dd{word-break:normal;overflow-wrap:anywhere}
` +
  // On the report column (emitter-shell.html, #942) the shell sets the
  // width and the gutter; the frame adds none of its own, so its text
  // starts at the column's edge like every other block's.
  `
.gr{background:transparent;max-width:none;margin:16px 0;padding:0;display:flow-root;--inset:var(--aac-report-box,18px)}
`;
