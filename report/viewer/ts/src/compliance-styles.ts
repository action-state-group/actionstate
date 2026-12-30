// SPDX-License-Identifier: BSD-3-Clause
/**
 * The compliance card's own stylesheet, trimmed to the sections this card
 * renders (summary, test results, findings, sessions drill-down via native
 * `<details>`, quality protocol, run info) and scoped under `.cc` on every
 * selector, so it can never leak onto, or be affected by, the verification
 * page or any other card on the same document.
 */
import { levelCss } from "./report-levels.js";
import { legendCss } from "./report-legend.js";
import { COMPLIANCE_FRAME_VARS } from "./frame-tokens.generated.js";
import {
  caseSetFrontCss,
  countLinesCss,
  frontCss,
  scrollCss,
} from "./report-front-styles.js";
import { REPORT_ROOT, REPORT_SCOPE } from "./report-tokens.generated.js";

/**
 * What holds the card's L1 blocks: the card itself, or All obligations'
 * pane of the view switcher inside it (capsule-viewer#801), at the
 * specificity `.cc` alone has (`:where`), so a rule written for `.cc >
 * section` keeps its weight.
 */
const L1 = `:is(.cc, .cc :where([data-view-panel="all"] > div))`;

// The card's element rules stop at its charts slot (#943): the core's
// calendar drawn there keeps the core's own look.
export const COMPLIANCE_CSS =
  `
.cc{${COMPLIANCE_FRAME_VARS}
  font:16px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,Helvetica,Arial,sans-serif;color:var(--ink);background:var(--aac-lit-surface,#fff);display:block;max-width:1080px;margin:26px auto;padding:0 28px}
.cc *{box-sizing:border-box}
.cc h1:not(.eu-charts *),.cc h2:not(.eu-charts *),.cc h3:not(.eu-charts *){font-family:Georgia,"Iowan Old Style",Cambria,serif;color:var(--navy);margin:0}
.cc a:not(.eu-charts *){color:var(--navy);cursor:pointer}
.cc .hd{background:var(--band);color:#fff;padding:28px 32px;border-radius:var(--r) var(--r) 0 0;margin-top:20px}
.cc .hd .kicker{font-size:13px;letter-spacing:.08em;text-transform:uppercase;color:#C9CED6}
.cc p.kicker[data-regulation]{font-size:12.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin:0 0 6px}
.cc .hd h1{color:#fff;font-size:28px;margin:6px 0 4px}
.cc .hd .sub{color:#DDE1E7;font-size:15px}
.cc section:not(.eu-charts *){padding:28px 32px;border:1px solid var(--line);border-top:0}
.cc section:not(.eu-charts *) h2:not(.eu-charts *){font-size:21px;margin-bottom:10px}
.cc .lede{color:var(--slate);margin:0 0 16px;max-width:760px}
.cc .oos-fold{margin:16px 0;font-size:14.5px;color:var(--ink)}
.cc .oos-fold p{margin:0 0 6px;color:var(--slate)}
.cc .oos-fold ul{margin:0;padding-left:20px}
.cc table.grid{width:100%;border-collapse:collapse;font-size:14.5px}
.cc table.grid th{text-align:left;font-size:11.5px;letter-spacing:.05em;text-transform:uppercase;color:var(--slate);border-bottom:2px solid var(--navy);padding:8px 10px}
.cc table.grid td{border-bottom:1px solid var(--line);padding:10px;vertical-align:top}
.cc table.grid td.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.cc .kind{display:inline-block;font-size:11px;font-weight:700;padding:2px 8px;border-radius:99px;text-transform:uppercase;letter-spacing:.03em}
.cc .kind.judged{background:var(--person-l);color:var(--person)}
.cc .kind.recomputed{background:var(--aac-lit-blue-l,#E6EEF6);color:var(--aac-lit-blue,#2B5A85)}
.cc .kind.unstated{background:var(--cream);color:var(--slate)}
.cc .tx{margin:8px 0 4px;font-size:13px}
.cc .tx .turn{padding:3px 0;border-top:1px solid var(--line);white-space:pre-wrap}
.cc .tx code{font-size:12px;color:var(--slate)}
.cc .hd .na{color:var(--ink)}
.cc .st{font-weight:700;font-size:13px}
.cc .st.ok{color:var(--ok)}.cc .st.exc{color:var(--bad)}.cc .st.ne{color:var(--aac-lit-mute,#8A93A6)}
.cc .fnd{border:1px solid var(--line);border-radius:12px;padding:14px 18px;margin-bottom:12px}
.cc .fnd .fh{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-bottom:8px}
.cc .fnd .fh b{color:var(--navy)}
.cc .sev{font-size:11px;font-weight:700;padding:2px 9px;border-radius:99px;text-transform:uppercase}
.cc .sev.high{background:var(--bad-l);color:var(--bad)}
.cc .sev.medium{background:var(--gold-l);color:var(--aac-lit-warn,#8A6A2F)}
.cc .sev.low{background:var(--ok-l);color:var(--ok)}
.cc .fnd table.fk{width:100%;font-size:14px}
.cc .fnd table.fk th{text-align:left;color:var(--slate);font-weight:600;width:140px;vertical-align:top;padding:4px 0}
.cc .fnd table.fk td{padding:4px 0}
.cc details:not(.eu-charts *){margin-top:8px;border:1px solid var(--line);border-radius:10px;padding:8px 14px}
.cc details:not(.eu-charts *) > summary{cursor:pointer;color:var(--navy);font-weight:600;font-size:14px}
.cc .sessrow{display:flex;gap:10px;align-items:center;padding:6px 0;font-size:14px}
.cc .sessrow code{font-size:12px;color:var(--slate)}
.cc .tk{display:inline-block;width:20px;height:20px;border-radius:6px;text-align:center;line-height:20px;font-size:12px;margin-left:3px}
.cc .tk.y{background:var(--ok-l);color:var(--ok)}.cc .tk.n{background:var(--bad-l);color:var(--bad)}.cc .tk.ne{background:var(--aac-lit-sunken-edeff2,#EDEFF2);color:var(--aac-lit-mute,#8A93A6)}
.cc .ck{border:1px solid var(--line);border-radius:10px;padding:10px 12px;margin:8px 0;font-size:14px}
.cc .ck .h{display:flex;gap:8px;align-items:center;font-weight:700;color:var(--navy)}
.cc .ck .why{margin-top:4px;color:var(--ink)}
.cc .ck .regrade{margin-top:4px;font-size:13px;color:var(--navy)}
.cc .ck .ev{margin-top:4px;font-size:12px;color:var(--slate)}
.cc .ck .ev code{background:var(--cream);padding:1px 6px;border-radius:5px;margin-right:4px}
.cc .na{margin-top:16px;font-size:13px;color:var(--slate);background:var(--cream);border-radius:10px;padding:10px 14px}
.cc .pill.na{margin-top:0}
.cc .ran{display:grid;grid-template-columns:repeat(3,1fr);gap:12px}
.cc .ran .it{background:var(--cream);border-radius:10px;padding:10px 12px}
.cc .ran .k{font-size:12.5px;color:var(--slate)}
.cc .ran .v{font-weight:600;color:var(--navy);word-break:break-word;font-size:13.5px}
.cc .applic{font-size:13px;color:var(--slate)}
.cc table.sum tbody tr.ob td{background:var(--cream);border-top:2px solid var(--navy);padding:12px 10px}
.cc table.sum .obn{font-size:16px;color:var(--navy)}
.cc table.sum .obn .art{font-family:Georgia,Cambria,serif}
.cc table.sum .plain{font-size:13.5px;color:var(--ink);margin-top:4px;max-width:720px}
.cc table.sum tr.test td.tn{padding-left:22px}
.cc table.sum .tnh{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.cc table.sum .tnh b{color:var(--navy)}
/* a row with nothing to open keeps the marker's width, so the titles line up (#1454 F7) */
.cc table.sum:has(tr.test.x) tr.test:not(.x) .tnh{padding-left:18px}
.cc table.sum td .applic{margin-top:4px}
.cc .fnd{margin:8px 0 0;padding:8px 12px;border-color:var(--bad-l);background:var(--aac-lit-rose-l,#FDF8F6)}
.cc .fnd .fh{margin-bottom:4px}
.cc .fnd .rec{font-size:13.5px}
.cc .fnd .own{font-size:12.5px;color:var(--slate);margin-top:2px}
.cc .ck .h .tname{color:var(--navy)}
.cc .ck .h .applic{font-weight:400}
.cc .rp-s{margin-top:18px;padding-top:12px;border-top:1px solid var(--line)}
.cc .rp-s h3{font-size:17px;margin:0 0 8px}
.cc .rp-s .asl{position:sticky;top:0;z-index:1;margin:0 0 6px;padding:4px 0;background:var(--aac-lit-surface,#fff);border-bottom:1px solid var(--line);font-size:12px;font-weight:600;color:var(--navy)}
.cc .asv{font-size:12px;word-break:normal;overflow-wrap:break-word}
.cc dl.pf dd[data-pin-stated]{word-break:normal;overflow-wrap:anywhere}
.cc .pf-b .ev{font-size:12px;color:var(--slate);margin:4px 0;overflow-wrap:anywhere}
.cc .pf-b .ev code{background:var(--cream);padding:1px 6px;border-radius:5px;margin-right:4px;font-size:11.5px;display:inline-block;max-width:100%}
.cc .obd{margin:10px 0 16px}
@media (max-width:760px){.cc .ran{grid-template-columns:1fr}}
` +
  levelCss("cc") +
  legendCss("cc") +
  frontCss(".cc") +
  countLinesCss(".cc") +
  scrollCss(".cc") +
  // The page layout (one left edge, bordered cards 16px apart, the header
  // on white like the Outcomes report's): last, so it wins over the rules
  // above. The page colour is the shell's (emitter-shell.html).
  `
.cc{background:transparent;padding:0;margin:0 auto;display:flow-root;--inset:var(--aac-report-box,18px)}
.cc .l0-card{background:var(--aac-lit-surface,#fff);border:1px solid var(--line);border-radius:var(--r);padding:40px var(--inset);margin:16px 0}
.cc .l0-card .hd{background:transparent;color:var(--ink);padding:0;margin:0 0 24px;border-radius:0}
.cc .l0-card .hd h1{color:var(--navy);font-size:30px;margin:0}
.cc .l0-card .hd .sub{color:var(--slate);margin-top:8px}
${L1} > section{background:var(--aac-lit-surface,#fff);border:1px solid var(--line);border-radius:var(--r);padding:32px var(--inset);margin:0 0 16px}
${L1} > section.findings{padding:32px calc(var(--inset) - 3px)}
${L1} > section.rp{padding:0}${L1} > section.rp>details.lv2{border:0;background:transparent;margin:0;padding:0}${L1} > section.rp>details.lv2>summary{padding:16px var(--inset)}${L1} > section.rp>details.lv2>summary~*{margin:0 var(--inset) var(--inset)}
@media (min-width:821px){.cc table.grid th{white-space:nowrap}}
.cc table.sum tbody tr.tier td{padding:28px 10px 8px;border-bottom:2px solid var(--navy)}
.cc table.sum tr.tier b{display:block;font-family:Georgia,Cambria,serif;font-size:19px;color:var(--navy)}
.cc table.sum tr.tier small{display:block;color:var(--slate);font-size:12.5px;margin-top:3px}
.cc .rtier{display:inline-block;font-size:11px;font-weight:700;padding:2px 8px;border-radius:99px;margin-left:6px;background:var(--cream);color:var(--slate)}
.cc .rtier[data-requirement-tier="must_have"]{background:var(--aac-lit-blue-l,#E6EEF6);color:var(--aac-lit-blue,#2B5A85)}
.cc .rtier[data-requirement-tier="informational"]{background:var(--aac-lit-amber-l,#FBEFD9);color:var(--aac-lit-amber-ink-8a5a00,#8A5A00)}
.cc .tier-note{margin:0 0 12px;font-size:13px;color:var(--slate)}
.cc .hd-meta{display:flex;flex-wrap:wrap;gap:6px 18px;align-items:baseline;margin:0 0 14px;font-size:13.5px;color:var(--slate)}
.cc .hd-meta .pk{font-size:11.5px;letter-spacing:.05em;text-transform:uppercase}
.cc .hd-meta .pv{color:var(--ink);font-weight:600}
.cc .pins{display:flex;flex-wrap:wrap;gap:8px}
.cc table.hct{width:100%;border-collapse:collapse;font-size:14px}
.cc table.hct th{text-align:left;font-size:11.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);border-bottom:2px solid var(--navy);padding:7px 10px}
.cc table.hct td{padding:9px 10px;border-bottom:1px solid var(--line);font-variant-numeric:tabular-nums}
.cc table.hct .n{text-align:right}
@media screen and (max-width:600px){.cc .hd-meta,.cc .pins{display:grid;grid-template-columns:minmax(0,1fr);gap:6px}.cc .hd-meta>*,.cc .pin{display:grid;grid-template-columns:minmax(0,8.5em) minmax(0,1fr);gap:8px;border-radius:8px}}
.cc .pin{display:inline-flex;gap:6px;align-items:baseline;background:var(--cream);border-radius:99px;padding:4px 12px;font-size:13px;max-width:100%}
.cc .pin .pk{color:var(--slate);font-size:11.5px;letter-spacing:.04em;text-transform:uppercase}
.cc .pin .pv{color:var(--navy);font-weight:600;overflow-wrap:anywhere}
.cc .pin .pv[data-not-stated]{color:var(--slate);font-weight:400;font-style:italic}
.cc > .eu-reports{background:var(--aac-lit-surface,#fff);border:1px solid var(--line);border-radius:var(--r);padding:28px var(--inset);margin:0 0 16px}
.cc .eu-reports .kicker{font-size:12.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin:0 0 6px}
.cc .eu-reports .compared{font-size:14px;margin:0 0 16px}
.cc .eu-tiers{display:grid;grid-template-columns:1fr 1fr;gap:12px}
.cc .eu-tier{border:1px solid var(--line);border-radius:12px;padding:14px 16px}
.cc .eu-tier .th b{font-family:Georgia,Cambria,serif;color:var(--navy);font-size:16px}
.cc .eu-tier p{margin:6px 0 0;font-size:13.5px;color:var(--slate)}
.cc .eu-tiles{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin:0 0 16px}
.cc .eu-tile{background:var(--aac-lit-surface,#fff);border:1px solid var(--line);border-radius:var(--r);padding:16px var(--inset)}
.cc .eu-tile .v{font-family:Georgia,Cambria,serif;font-size:28px;color:var(--navy);line-height:1.15;font-variant-numeric:tabular-nums}
.cc .eu-tile .k{font-size:13px;color:var(--slate);margin-top:4px}
.cc .eu-cards{margin:0 0 16px}
.cc .eu-cards > h2{font-size:21px;margin:8px 0 6px}
.cc .eu-card{background:var(--aac-lit-surface,#fff);border:1px solid var(--line);border-radius:var(--r);margin:0 0 12px;overflow:hidden}
.cc .eu-card .art.wide{grid-column:1/-1;max-width:none;justify-self:start}.cc .eu-card .ct.wa .ctt{grid-column:1/3}.cc .eu-card .ct.wa .applies{grid-column:3}
.cc .eu-card .ct{display:grid;grid-template-columns:auto 1fr auto;gap:14px;align-items:start;padding:18px var(--inset);border-bottom:1px solid var(--line)}
.cc .eu-card .art{font-family:Georgia,Cambria,serif;font-weight:700;color:#fff;background:var(--band);border-radius:8px;padding:4px 10px;font-size:14px;max-width:220px;overflow-wrap:anywhere}
.cc .eu-card .ctt h3{font-size:18px}
.cc .eu-card .ctt .plain{margin:4px 0 0;font-size:14px;color:var(--ink)}
.cc .eu-card .applies{font-size:12px;color:var(--slate);background:var(--cream);border-radius:99px;padding:3px 10px;max-width:260px}
.cc .eu-card .cb{padding:14px var(--inset) 18px}
.cc .eu-card .eu-k{font-size:11.5px;letter-spacing:.05em;text-transform:uppercase;color:var(--slate);margin-right:6px}
.cc .eu-card .terms{display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin:0 0 10px}
.cc .eu-card .term{background:var(--person-l);color:var(--person);border-radius:99px;padding:2px 10px;font-size:12.5px}
.cc .eu-card .method{background:var(--cream);border-radius:10px;padding:10px 12px;margin:0 0 10px;font-size:13.5px}
.cc .eu-card .method p{margin:2px 0 0}
.cc .eu-row{border-left:3px solid var(--line);padding:8px 12px;margin:8px 0}
.cc .eu-row.judged{border-left-color:var(--person)}
.cc .eu-row.recomputed{border-left-color:var(--aac-lit-blue,#2B5A85)}
.cc .eu-row .rh b{color:var(--navy)}
.cc .eu-row .rule{font-size:12px;color:var(--slate)}
.cc .eu-row .desc,.cc .eu-row .na-note{margin:4px 0 0;font-size:13px;color:var(--slate)}
.cc .eu-row .counts{margin:4px 0 0;font-size:14px;font-weight:600;color:var(--ink);font-variant-numeric:tabular-nums}
.cc .eu-card .blend,.cc .eu-card .cal{font-size:13px;color:var(--slate);margin:8px 0 0}
.cc .eu-card .drill{display:inline-block;margin-top:10px;font-weight:600;font-size:14px}
${L1} > .eu-judge .matrix{border-collapse:separate;border-spacing:6px;max-width:520px;margin:6px -6px}
.cc .eu-judge .mh{font-size:12px;font-weight:400;color:var(--slate);text-align:left;vertical-align:bottom;padding:0}
.cc .eu-judge .mh.row{vertical-align:middle;padding-right:6px}
.cc .eu-judge .mc{border-radius:10px;padding:10px 12px;font-size:12.5px}
.cc .eu-judge .mc b{display:block;font-family:Georgia,Cambria,serif;font-size:22px;color:var(--navy)}
.cc .eu-judge .mc.agree{background:var(--ok-l)}
.cc .eu-judge .mc.differ{background:var(--gold-l)}
.cc .eu-charts{margin:0 0 16px}
.cc .eu-dm{display:flex;flex-direction:column;gap:1px;margin-top:2px}
.cc .eu-dm .dm{font-size:10px;line-height:1.2;font-style:normal;max-width:100%;overflow:hidden}
.cc .eu-dm .dmv{display:flex;gap:3px}
.cc .eu-day-obs{margin:8px 0 10px}
.cc .eu-day-obs ul{margin:4px 0 0;padding-left:18px;font-size:13px;line-height:1.5}
.cc .eu-legend{margin-top:8px}
@media screen and (max-width:600px){.cc .eu-dm,.cc .eu-legend{display:none}}
.cc .eu-undecided{margin:14px 0 0;padding:14px 18px;border:1px solid var(--line);border-radius:12px}
.cc .eu-undecided ul{margin:6px 0 0;padding-left:18px;font-size:13.5px;line-height:1.6}
.cc .eu-dm .dm b{font-weight:600;color:var(--slate);min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:100%;display:inline-block;vertical-align:bottom}
.cc .eu-dm .dm i{font-style:normal;font-variant-numeric:tabular-nums}
.cc .eu-dm .dm i.m{color:var(--ok)}.cc .eu-dm .dm i.x{color:var(--bad)}.cc .eu-dm .dm i.u{color:var(--aac-lit-mute,#8A93A6)}
.cc .eu-dm .dm i.v{color:var(--aac-lit-warn,#8A6A2F)}.cc .eu-dm .dm i.o{color:var(--aac-lit-mute,#8A93A6)}
@media (max-width:760px){.cc .eu-tiles{grid-template-columns:1fr 1fr}.cc .eu-tiers{grid-template-columns:1fr}.cc .eu-card .ct{grid-template-columns:1fr}.cc .eu-card .art{justify-self:start;max-width:none}.cc .eu-card .applies{justify-self:start;max-width:none}.cc .eu-card .ct.wa .ctt,.cc .eu-card .ct.wa .applies{grid-column:auto}}
` +
  coreTableReflowCss("") +
  // The case-set look (capsule-viewer#963): last, so it wins over every rule above.
  caseSetFrontCss() +
  caseSetComplianceCss();

/**
 * The core table on a phone (capsule-viewer#956): under 600 px (the phone
 * width chart-view.ts's calendar uses) each test is a block, its name, then
 * its checked-in count, then its result, each the panel's width and each
 * cell headed by its column's own head (`data-head`, the same word the
 * hidden table head says), so the RESULT column is never cut off and the
 * table needs no sideways scroll. An obligation's or a tier's heading row is
 * a block too. A row's detail keeps its open and closed rules
 * (report-front-styles.ts): only an open one, or a static page's targeted
 * one, is drawn, now as a block. A case card's claim heading wraps, so the
 * card keeps the panel's width (#977), in the table and in a view's list of
 * cards (capsule-viewer#801). `prefix` is "" for every EU page, and the
 * case-set root for the case-set look, whose cell rules it must outrank.
 */
function coreTableReflowCss(prefix: string): string {
  const t = `${prefix}.cc table.grid.sum`;
  // The cards' own list in each view (capsule-viewer#801), outside the table.
  const c = `${prefix}.cc [data-view-conversations]`;
  // The blind checks' tables (report-calibration.ts, class `hct pft`) stack as the outcome page's do (#1454 F1): the
  // outcome page's rule is scoped to `.oi`, so a table on the EU frame was clipped at the card's edge on a phone.
  const b = `${prefix}.cc table.hct.pft`;
  return `@media screen and (max-width:600px){
${t}{display:block;max-width:none;overflow:visible}
${t} > thead{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
${t} > tbody,${t} > tbody > tr:not(.x-detail),${t} > tbody > tr > td{display:block;min-width:0}
${t} > tbody > tr.x:has(details.rx[open]) + tr.x-detail,body:has(.aac-static-notice) ${t} > tbody > tr.x-detail:has(:target){display:block}
${t} > tbody > tr.test{border-bottom:1px solid var(--line);padding:0 0 10px}
${t} > tbody > tr.test > td{border-bottom:0;padding:8px 10px 0}
${t} > tbody > tr.test > td.n{text-align:left}
${t} > tbody > tr > td[data-head]::before{content:attr(data-head);display:block;margin:0 0 2px;font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:var(--slate)}
${t} summary{white-space:normal}
${t} .ck .h{flex-wrap:wrap}
${c} summary{white-space:normal}
${c} .ck .h{flex-wrap:wrap}
${b}{display:block;max-width:none;overflow:visible}
${b} > thead{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
${b} > tbody,${b} > tbody > tr,${b} > tbody > tr > td{display:block;min-width:0}
${b} > tbody > tr{border-bottom:1px solid var(--line);padding:0 0 10px}
${b} > tbody > tr > td{border-bottom:0;padding:8px 0 0;text-align:left;width:auto;white-space:normal;overflow-wrap:anywhere}
${b} > tbody > tr > td[data-head]::before{content:attr(data-head);display:block;margin:0 0 2px;font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);white-space:normal;overflow-wrap:anywhere}
}
`;
}

/**
 * The case-set look of the EU AI Act frame (capsule-viewer#963): header card, pins, the two reports, tiles,
 * obligation cards, the judge matrix, calendar marks (which wrap, never clip).
 */
function caseSetComplianceCss(): string {
  const B = REPORT_SCOPE;
  const S = REPORT_ROOT;
  return `
${S} ${L1} > section{margin: 0 0 var(--rpt-gap); padding: var(--rpt-pad);}
${S} ${L1} > section.rp{padding: 0;}
${S} .cc .l0-card{padding: var(--rpt-pad); margin: 0 0 var(--rpt-gap);}
${S} .cc .l0-card .hd h1{font-size: var(--rpt-fs-xl); font-weight: 700; color: var(--rpt-brand);}
${S} .cc .l0-card .hd .sub{font-size: var(--rpt-fs-sm); color: var(--rpt-muted);}
${S} .cc .hd-meta{font-size: var(--rpt-fs-sm);}
${S} .cc .pin{padding: 4px 12px; border: 1px solid var(--rpt-line); background: var(--rpt-sunken); font-size: var(--rpt-fs-xs);}
${S} .cc .pin .pv{color: var(--rpt-ink);}
${S} .cc > .eu-reports{padding: var(--rpt-pad); margin: 0 0 var(--rpt-gap);}
${S} .cc .eu-reports .compared{color: var(--rpt-ink-2); font-size: var(--rpt-fs-sm);}
${S} .cc .eu-tier{border-radius: var(--rpt-radius-tile); padding: 16px 18px; border-color: var(--rpt-line);}
${S} .cc .eu-tier:has(.kind.recomputed){background: var(--rpt-recomputed-bg); border-color: var(--rpt-recomputed-line);}
${S} .cc .eu-tier:has(.kind.judged){background: var(--rpt-rater-bg); border-color: var(--rpt-rater-line);}
${S} .cc .eu-tier .th b{font-family: var(--rpt-font); font-size: var(--rpt-fs-base); font-weight: 700;}
${S} .cc .eu-tier p{color: var(--rpt-ink-2);}
${S} .cc .eu-tiles{gap: 12px; margin: 0 0 var(--rpt-gap);}
${S} .cc .eu-tile{padding: 16px 18px;}
${S} .cc .eu-tile .v{font-family: var(--rpt-font); font-size: var(--rpt-fs-num); font-weight: 700; letter-spacing: -0.02em; color: var(--rpt-brand);}
${S} .cc .eu-tile .k{font-size: var(--rpt-fs-xs); color: var(--rpt-muted);}
${S} .cc .eu-cards > h2{margin: 24px 4px 6px;}
${S} .cc .eu-cards > .lede{margin-left: 4px;}
${S} .cc .eu-card{margin: 0 0 12px;}
${S} .cc .eu-card .ct{padding: 20px var(--rpt-pad);}
${S} .cc .eu-card .art{font-family: var(--rpt-mono); font-size: var(--rpt-fs-xs); font-weight: 700; border-radius: 6px; padding: 4px 9px; background: var(--rpt-band);}
${S} .cc .eu-card .ctt h3{font-size: var(--rpt-fs-md); font-weight: 700;}
${S} .cc .eu-card .ctt .plain{color: var(--rpt-ink-2); font-size: var(--rpt-fs-sm); line-height: 1.6;}
${S} .cc .eu-card .applies{border: 1px solid var(--rpt-line); background: var(--rpt-sunken); font-size: var(--rpt-fs-2xs);}
${S} .cc .eu-card .cb{padding: 16px var(--rpt-pad) 22px;}
${S} .cc .eu-card .eu-k{font-size: var(--rpt-fs-2xs); font-weight: 700; color: var(--rpt-muted);}
${S} .cc .eu-card .term{font-size: var(--rpt-fs-xs);}
${S} .cc .eu-card .method{padding: 12px 14px; border: 1px dashed var(--rpt-line-strong); border-radius: var(--rpt-radius-tile); background: var(--rpt-sunken); font-size: var(--rpt-fs-sm); color: var(--rpt-ink-2);}
${S} .cc .eu-row{margin: 10px 0; padding: 10px 14px; border: 1px solid var(--rpt-line); border-left: 3px solid var(--rpt-line-strong); border-radius: 8px; background: var(--rpt-surface);}
${S} .cc .eu-row.judged{border-left-color: var(--rpt-rater);}
${S} .cc .eu-row.recomputed{border-left-color: var(--rpt-recomputed);}
${S} .cc .eu-row .rh b{color: var(--rpt-ink);}
${S} .cc .eu-row .desc{color: var(--rpt-muted);}
${S} .cc .eu-row .counts{font-size: var(--rpt-fs-sm); color: var(--rpt-ink);}
${S} .cc .eu-card .drill{display: inline-block; padding: 6px 14px; border: 1px solid var(--rpt-line-strong); border-radius: var(--rpt-radius-chip); color: var(--rpt-brand); text-decoration: none; font-size: var(--rpt-fs-xs);}
${S} .cc .eu-card .drill:hover{border-color: var(--rpt-brand);}
${S} .cc .eu-judge .mc{border-radius: var(--rpt-radius-tile);}
${S} .cc .eu-judge .mc b{font-family: var(--rpt-font); font-weight: 700;}
${S} .cc table.grid{font-size: var(--rpt-fs-sm);}
${S} .cc table.grid td{padding: 12px 10px; border-bottom: 1px solid var(--rpt-line);}
${S} .cc table.sum tbody tr.ob td{background: var(--rpt-sunken); border-top: 1px solid var(--rpt-line-strong);}
${S} .cc table.sum .obn,${S} .cc table.sum .obn .art{font-family: var(--rpt-font); font-weight: 700; color: var(--rpt-brand);}
${S} .cc table.sum tr.tier b{font-family: var(--rpt-font); font-size: var(--rpt-fs-md); font-weight: 700;}
${S} .cc .fnd{border-radius: var(--rpt-radius-tile);}
${S} .cc .eu-undecided{border-radius: var(--rpt-radius-tile); background: var(--rpt-sunken);}
@media (max-width: 760px){${S} .cc .eu-tiles{grid-template-columns: 1fr 1fr;}}
${S} .cc .eu-dm .dm{font-size: var(--rpt-fs-2xs); line-height: 1.3; overflow: visible;}
${S} .cc .eu-dm .dm b{white-space: normal; overflow: visible; text-overflow: clip; display: inline; font-weight: 600; color: var(--rpt-ink-2);}
${S} .cc .eu-dm .dm i{font-weight: 700; white-space: nowrap;}
${S} .cc .eu-tile .v{overflow-wrap: anywhere;}
@media (max-width: 760px){${S} .cc .eu-tile .v{font-size: var(--rpt-fs-md); line-height: 1.3;}}
${S} .cc .st.ne{color: var(--rpt-muted);}
${S} .cc .eu-dm .dm i.m{color: var(--rpt-ok);}
${S} .cc .eu-dm .dm i.x{color: var(--rpt-bad);}
${S} .cc .eu-dm .dm :is(i.u, i.o){color: var(--rpt-muted);}
${S} .cc .eu-dm .dm i.v{color: var(--rpt-open);}
${coreTableReflowCss(`${S} `)}`;
}
