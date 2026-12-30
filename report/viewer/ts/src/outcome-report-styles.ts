// SPDX-License-Identifier: BSD-3-Clause
/**
 * The outcome-report card's own stylesheet, trimmed to the rules the
 * sections this card actually renders use (no modal, tabs or live-verify
 * button styling -- this card has none of those), and scoped
 * under one `.oi` class on every selector so it can never leak onto the rest of
 * the emitted page (the verification page, the generic Result page) or be
 * affected by it. Every custom property and base/body-level rule the design put
 * on `:root`/`*`/`body` is rewritten onto `.oi` itself, since this card's root
 * element stands in for the page body it would otherwise own.
 *
 * Inlined into a single `<style>` element by `renderOutcomeReportPage` --
 * no `<link>`, no external font, no external URL of any kind (view tests
 * assert zero `http(s)://` substrings and zero `link`/`img`/`script`/`iframe`
 * elements anywhere on the page).
 */
import { levelCss } from "./report-levels.js";
import { legendCss } from "./report-legend.js";
import { OUTCOME_FRAME_VARS } from "./frame-tokens.generated.js";
import { SUBJECT_HISTORY_CSS } from "./subject-history.js";
import {
  caseSetFrontCss,
  countLinesCss,
  frontCss,
  scrollCss,
} from "./report-front-styles.js";
import { caseTilesCss } from "./case-tiles.js";
import { STATUS_FILTERS } from "./report-view-panels.js";
import { REPORT_ROOT, REPORT_SCOPE } from "./report-tokens.generated.js";

export const OUTCOME_REPORT_CSS =
  `
.oi{${OUTCOME_FRAME_VARS}
  font:16px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,Helvetica,Arial,sans-serif;color:var(--ink);background:var(--aac-lit-sunken,#EEF0F3);display:block}
.oi *{box-sizing:border-box}
.oi h1,.oi h2,.oi h3{font-family:Georgia,"Iowan Old Style",Cambria,serif;color:var(--navy);margin:0}
.oi a{color:var(--navy)}
.oi .sheet{background:var(--aac-lit-surface,#fff);max-width:1080px;margin:26px auto;border-radius:6px;box-shadow:0 1px 3px rgba(0,0,0,.08),0 10px 30px rgba(0,0,0,.06);position:relative;overflow:hidden}
.oi .sheet .pad{padding:64px 72px 56px}
.oi .ih-row{display:flex;justify-content:space-between;align-items:flex-start;gap:40px;margin-bottom:48px}
.oi .ih-title{text-align:right}
.oi .ih-title .inv-title{font-size:28px}
.oi [data-section="title"] .ih-row{margin-bottom:24px}
.oi [data-section="title"] .ih-title{text-align:left}
.oi .inv-title{font-family:Georgia,serif;font-size:30px;color:var(--navy);margin:0}
.oi .inv-sub{color:var(--slate);font-size:14px;margin-top:4px}
.oi .party .k{font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:var(--slate);margin-bottom:6px;font-weight:700;color:var(--navy)}
.oi .party .v{font-weight:600;color:var(--navy);font-size:16px}
.oi .party .d{font-size:14px;color:var(--slate);line-height:1.7;margin-top:4px}
.oi .meta{width:320px;flex:none;font-size:14px}
.oi .meta div{display:grid;grid-template-columns:130px 1fr}
.oi .meta span:first-child{color:var(--slate)}
.oi .meta span:last-child{text-align:right;overflow-wrap:break-word;min-width:0}
.oi .meta code{font-size:12.5px}
.oi table.lines{width:100%;border-collapse:collapse;margin-top:40px;font-size:14.5px}
.oi table.lines th{text-align:left;font-size:11.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);border-bottom:2px solid var(--navy);padding:8px 10px}
.oi table.lines td{border-bottom:1px solid var(--line);padding:16px 10px;vertical-align:top}
.oi table.lines td.n,.oi table.lines th.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.oi table.lines td.n{font-family:Georgia,"Iowan Old Style",Cambria,serif;font-size:24px;font-weight:700;line-height:1.1;color:var(--navy)}
.oi table.lines .desc b{color:var(--navy)}
.oi table.lines .desc small{display:block;color:var(--slate);font-size:12.5px}
.oi table.lines .src{font-size:11.5px;color:var(--slate);white-space:normal}
.oi .notes{font-size:13px;color:var(--slate);margin-top:44px;max-width:640px}
.oi .notes p{margin:0 0 8px;font-size:14px;color:var(--ink)}
.oi .notes .nh{font-size:11.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin-bottom:6px}
.oi .tamper-note{margin-top:24px;padding:14px 16px;border:1px solid var(--line);border-radius:12px;background:var(--aac-lit-paper,#FAF8F4);font-size:13.5px;color:var(--slate)}
.oi .sec{background:var(--aac-lit-surface,#fff);max-width:1080px;margin:0 auto 22px;border-radius:6px;box-shadow:0 1px 3px rgba(0,0,0,.06);padding:30px 42px}
.oi .sec h2{font-size:22px}
.oi .sec .lede{color:var(--slate);margin:6px 0 16px}
.oi .cal{display:grid;grid-template-columns:repeat(auto-fill,minmax(130px,1fr));gap:8px}
.oi .day{border:1px solid var(--line);border-radius:10px;padding:8px 9px;min-height:84px;background:var(--aac-lit-surface,#fff);position:relative}
.oi .day .dn{font-size:12px;color:var(--slate)}
.oi .day[data-linked]{cursor:pointer}
.oi .day .day-link{color:inherit;text-decoration:none}
.oi .day[data-linked] .day-link::after{content:"";position:absolute;inset:0;border-radius:10px}
.oi .day[data-linked]:hover{border-color:var(--gold)}
.oi .day[data-linked] .day-link:focus-visible{outline:none}
.oi .day[data-linked]:focus-within{outline:2px solid var(--navy);outline-offset:1px}
.oi .day-list{margin-top:16px;padding-top:12px;border-top:1px solid var(--line)}
.oi .day-list h3{font-size:15px;margin:0 0 4px}
.oi .day-list ul{margin:4px 0 0;padding-left:18px}
.oi .day .v{font-weight:700;font-size:17px;color:var(--navy);font-variant-numeric:tabular-nums}
.oi .day .v small{font-weight:400;color:var(--slate);font-size:12px}
.oi .day .amt{font-size:11px;color:var(--slate);font-variant-numeric:tabular-nums}
.oi .mini{height:6px;border-radius:99px;background:var(--bad-l);overflow:hidden;margin-top:6px}
.oi .mini i{display:block;height:100%;background:var(--ok)}
.oi .day .sealed{font-size:11px;color:var(--slate);margin-top:6px}
.oi .day .src-says{display:inline-block;font-size:10.5px;font-weight:700;color:var(--navy);background:var(--gold-l);border:1px solid var(--gold);border-radius:999px;padding:0 6px;margin-top:2px}
.oi .day .tz{font-size:11px;color:var(--bad);margin-top:2px}
.oi p.date-note{margin:0}
.oi .flag{position:absolute;top:7px;right:8px;font-size:11px;color:var(--gold)}
.oi .flag:before{content:"";display:inline-block;width:6px;height:6px;margin-right:5px;background:var(--gold);transform:rotate(45deg);vertical-align:1px}
.oi .legend{display:flex;gap:18px;flex-wrap:wrap;font-size:13px;color:var(--slate);margin-top:12px}
.oi .legend span i{display:inline-block;width:10px;height:10px;border-radius:3px;margin-right:6px;vertical-align:-1px}
.oi .hc-top{display:grid;grid-template-columns:repeat(4,1fr);border:1px solid var(--line);border-radius:10px;overflow:hidden;margin-bottom:14px}
.oi .hc-top div{padding:12px 14px;border-right:1px solid var(--line)}
.oi .hc-top div:last-child{border-right:0}
.oi .hc-top b{display:block;font-size:22px;color:var(--navy);font-variant-numeric:tabular-nums}
.oi .hc-top span{font-size:12.5px;color:var(--slate)}
.oi table.hct{width:100%;border-collapse:collapse;font-size:14px}
.oi table.hct th{text-align:left;font-size:11.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);border-bottom:2px solid var(--navy);padding:7px 10px}
.oi table.hct td{padding:9px 10px;border-bottom:1px solid var(--line);font-variant-numeric:tabular-nums}
.oi table.hct .n{text-align:right}
.oi .track{height:14px;background:var(--bad-l);border-radius:99px;overflow:hidden}
.oi .track i{display:block;height:100%;background:var(--ok);border-radius:99px}
.oi h3{font-size:19px;margin:26px 0 12px}
.oi .pack{display:grid;grid-template-columns:repeat(3,1fr);gap:0;border:1px solid var(--line);border-radius:10px;overflow:hidden;margin-bottom:14px}
.oi .pk{padding:10px 14px;border-right:1px solid var(--line);border-bottom:1px solid var(--line)}
.oi .pk:nth-child(3n){border-right:0}
.oi .pk .k{font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate)}
.oi .pk .v{color:var(--navy);font-weight:600;font-size:14px}
.oi .outcome{border:2px solid var(--navy);border-radius:var(--r);padding:18px 20px;margin-bottom:14px;display:flex;gap:16px;align-items:center}
.oi .outcome .t{font-size:13px;color:var(--slate);text-transform:uppercase;letter-spacing:.06em}
.oi .outcome .v{font-family:Georgia,Cambria,serif;font-size:22px;color:var(--navy)}
.oi .checks{display:grid;grid-template-columns:repeat(3,1fr);gap:14px}
.oi .check{border:1px solid var(--line);border-radius:var(--r);padding:16px 18px;background:var(--aac-lit-surface,#fff)}
.oi .check .ic{width:34px;height:34px;border-radius:10px;background:var(--gold-l);color:var(--navy);display:grid;place-items:center;margin-bottom:8px}
.oi .outcome .oic{width:40px;height:40px;flex:none;border-radius:10px;background:var(--gold-l);color:var(--navy);display:grid;place-items:center}
.oi svg{display:block}
.oi .check .q{font-weight:700;color:var(--navy);font-size:17px}
.oi .check .d{color:var(--slate);font-size:14px;margin-top:4px}
.oi ul.subs{list-style:none;padding:0;margin:10px 0 0;border-top:1px solid var(--line)}
.oi ul.subs li{padding:6px 0;border-bottom:1px dashed var(--line);font-size:12.5px}
.oi ul.subs li b{display:block;color:var(--navy);font-size:13px}
.oi ul.subs li b:before{content:"";display:inline-block;width:5px;height:5px;margin-right:6px;border:1.5px solid var(--gold);border-radius:50%;vertical-align:2px}
.oi ul.subs li span{color:var(--slate)}
.oi .rule{margin-top:14px;font-size:14px;color:var(--slate)}
.oi .rule b{color:var(--ink)}
.oi .ran{display:grid;grid-template-columns:repeat(3,1fr);gap:12px}
.oi .ran .it{background:var(--cream);border-radius:12px;padding:12px 14px}
.oi .ran .k{font-size:13px;color:var(--slate)}
.oi .ran .v{font-weight:600;color:var(--navy);word-break:break-word}
.oi .ran .v code{font-size:13px}
.oi .lock{margin-top:12px;font-size:14px;color:var(--slate)}
.oi .tech{display:grid;grid-template-columns:150px 1fr;gap:6px 14px;margin-top:12px;font-size:13px}
.oi .tech .k{color:var(--slate)}
.oi .tech .v{font-family:ui-monospace,Menlo,monospace;word-break:break-all;min-width:0}
.oi .note{font-size:13px;color:var(--slate);margin-top:12px}
.oi.oi-vp{padding:0 0 26px}
.oi.oi-vp .sec{margin-bottom:0}
.oi.oi-vp h4{font-size:12px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin:22px 0 8px;padding-top:14px;border-top:1px solid var(--line)}
.oi.oi-vp h2 + dl{margin-top:14px}
.oi.oi-vp dl:not(:where([data-technical-details] .td-foot)){display:grid;grid-template-columns:150px 1fr;gap:6px 14px;margin:0;font-size:13px}
.oi.oi-vp dt:not(:where([data-technical-details] .td-foot *)){color:var(--slate)}
.oi.oi-vp dd:not(:where([data-technical-details] .td-foot *)){margin:0;font-family:ui-monospace,Menlo,monospace;word-break:break-all;color:var(--navy)}
.oi.oi-vp p{font-size:14px;margin:6px 0}
.oi.oi-vp ul:not(:where([data-technical-details] :is(.td-rungs, [data-records]))),.oi.oi-vp ol:not(:where([data-technical-details] :is(.td-rungs, [data-records]))){margin:6px 0;padding-left:22px;font-size:14px}
.oi.oi-vp li{padding:2px 0}
.oi.oi-vp ol li strong{color:var(--navy)}
.oi.oi-vp [data-check-status="pass"] span,.oi.oi-vp [data-check-status="passed"] span{color:var(--ok)}
.oi.oi-vp details{margin-top:8px;font-size:13px}
.oi.oi-vp summary{cursor:pointer;color:var(--navy);font-weight:600}
.oi.oi-vp details ul{font-family:ui-monospace,Menlo,monospace;font-size:12px;word-break:break-all;max-height:420px;overflow:auto}
.oi.oi-vp .seal-checkpointed{color:var(--ok)}
.oi.oi-vp .seal-uncheckpointed,.oi.oi-vp .seal-membership_invalid{color:var(--bad)}
.oi.oi-vp > .sec > p:last-child{margin-top:18px;padding:12px 14px;border-radius:10px;background:var(--cream);color:var(--slate)}
.oi .pill{display:inline-block;padding:1px 9px;border-radius:99px;font-size:12px;font-weight:700;white-space:nowrap;text-align:center}
.oi .pill.ok{background:var(--ok-l);color:var(--ok)}
.oi .pill.bad{background:var(--bad-l);color:var(--bad)}
.oi .pill.na{background:var(--aac-lit-sunken,#EEF0F3);color:var(--slate);border:1px dashed var(--aac-lit-dash,#BFC4CC)}
.oi .pill.ne{background:var(--gold-l);color:var(--aac-lit-amber-ink-8a5a12,#8A5A12)}
.oi .tscroll{overflow-x:auto}
.oi .ccounts{display:flex;flex-wrap:wrap;gap:2px 14px}
.oi table.crit{width:100%;border-collapse:collapse;margin:0;font-size:12.5px}
.oi table.lines table.crit th,.oi table.crit th{text-align:left;font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);border-bottom:1px solid var(--navy);padding:5px 8px}
.oi table.lines table.crit td,.oi table.crit td{border-bottom:1px solid var(--line);padding:7px 8px;vertical-align:top}
.oi table.crit td.cn{width:30%}
.oi table.crit td.cn b{display:block;color:var(--navy);font-size:13px}
.oi table.crit td.cn small{display:block;color:var(--slate);font-size:11.5px}
.oi small.vhelp{display:block;color:var(--slate);font-size:11px;margin-top:4px;max-width:18rem}
.oi small.wsrc{display:block;font-style:italic;color:var(--slate);font-size:11px;margin-top:2px}
.oi p[data-wording-note]{font-size:12.5px;color:var(--slate);margin:10px 0}
.oi table.crit td.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.oi table.crit td.rat code{font-family:ui-monospace,Menlo,monospace;font-size:11px;color:var(--slate);word-break:break-word;white-space:normal}
.oi ul.why{margin:0;padding-left:20px}
.oi ul.why li{padding:2px 0}
.oi dl.chk{display:grid;grid-template-columns:190px 1fr;gap:4px 12px;margin:0;font-size:12px}
.oi dl.chk dt{color:var(--slate)}
.oi dl.chk dd{margin:0;font-family:ui-monospace,Menlo,monospace;word-break:break-all;color:var(--navy)}
.oi ol.turns{list-style:none;margin:6px 0 0;padding:0;display:grid;gap:6px;max-height:560px;overflow:auto;border:1px solid var(--line);border-radius:10px;padding:10px;background:var(--aac-lit-paper,#FAF8F4)}
.oi li.turn{border-radius:10px;padding:6px 10px;max-width:88%;background:var(--aac-lit-surface,#fff);border:1px solid var(--line)}
.oi li.turn.user{justify-self:end;background:var(--person-l);border-color:transparent}
.oi li.turn.assistant{justify-self:start}
.oi li.turn.tool{justify-self:center;max-width:96%;border-style:dashed}
.oi li.turn .who{font-size:10.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate)}
.oi li.turn .say{white-space:pre-wrap;word-break:break-word}
.oi li.turn pre{margin:4px 0 0;font-family:ui-monospace,Menlo,monospace;font-size:11px;white-space:pre-wrap;word-break:break-all;max-height:160px;overflow:auto;color:var(--slate)}
.oi li.turn pre.call{color:var(--navy);background:var(--gold-l);padding:3px 6px;border-radius:6px}
.oi p.verdict-line{font-size:14.5px;color:var(--ink);margin:12px 0 4px;font-weight:600}
.oi table.lines .desc small{margin-top:2px}
.oi p.na-note{margin:0}
.oi table.rules{width:100%;border-collapse:collapse;font-size:14px}
.oi table.rules th{text-align:left;font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);border-bottom:2px solid var(--navy);padding:7px 10px}
.oi table.rules th.n{text-align:right}
.oi table.rules td{border-bottom:1px solid var(--line);padding:9px 10px;vertical-align:top}
.oi table.rules td.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap;width:110px}
.oi table.rules td.n.ok{color:var(--ok);font-weight:600}
.oi table.rules td.n.bad{color:var(--bad);font-weight:700}
.oi table.rules td.nr{text-align:right;color:var(--slate);font-style:italic}
.oi table.rules tr.grp td{font-family:Georgia,Cambria,serif;color:var(--navy);font-size:16px;padding-top:18px;border-bottom:1px solid var(--navy)}
.oi table.rules td.cn b{display:block;color:var(--navy)}
.oi table.rules td.cn small{display:block;color:var(--slate);font-size:12px;max-width:620px}
.oi .sec.rp{padding:18px 26px}
.oi .rp-s{margin-top:18px;padding-top:12px;border-top:1px solid var(--line)}
.oi .rp-s h3{font-size:17px;margin:0 0 8px}
.oi .rp .tamper-note{margin-top:18px}
.oi table.crit td.mono{font-family:ui-monospace,Menlo,monospace;font-size:11px;word-break:break-all;color:var(--navy)}
.oi table.crit td.rat .sealed{font-size:12.5px;color:var(--ink)}
@media (max-width:820px){
  .oi .ih-row{flex-direction:column;gap:16px}
  .oi .ih-row .party:empty{display:none}
  .oi .ih-title{text-align:left}
  .oi .meta{width:100%}
  .oi .meta div{grid-template-columns:auto minmax(0,1fr);column-gap:12px}
  .oi .sheet .pad,.oi .sec{padding:22px}
  .oi .hc-top{grid-template-columns:1fr 1fr}
}
@media (max-width:760px){
  .oi .checks,.oi .ran{grid-template-columns:1fr}
  .oi .cal{grid-template-columns:repeat(auto-fill,minmax(80px,1fr));gap:4px}
  .oi .day{min-height:64px;padding:6px 4px;min-width:0}
  .oi .day .dn{font-size:11px}
  .oi .day .v{font-size:14px}
  .oi .tech,.oi.oi-vp dl:not(:where([data-technical-details] .td-foot)),.oi dl.chk{grid-template-columns:1fr}
}
@media print{
  .oi{background:var(--aac-lit-surface,#fff)}
  .oi .sheet,.oi .sec{box-shadow:none;margin:0 0 12px}
}
` +
  levelCss("oi") +
  legendCss("oi") +
  frontCss(".oi") +
  countLinesCss(".oi") +
  scrollCss(".oi") +
  caseTilesCss(".oi") +
  SUBJECT_HISTORY_CSS +
  // The page layout (one left edge, bordered cards 16px apart): last, so
  // it wins over the card's older rules above. The page colour is the
  // shell's (emitter-shell.html), so the frame itself stays transparent.
  `
.oi{background:transparent;display:flow-root;--inset:var(--aac-report-box,18px)}
.oi .sheet{margin:16px auto;border:1px solid var(--line);border-radius:var(--r);box-shadow:none}
.oi .sheet .pad{padding:40px var(--inset)}
.oi .sec{margin:0 auto 16px;padding:32px var(--inset);border:1px solid var(--line);border-radius:var(--r);box-shadow:none}
.oi .sec.rp{padding:0}.oi .sec.rp>details.lv2{border:0;background:transparent;margin:0}.oi .sec.rp>details.lv2>summary{padding:16px var(--inset)}.oi .sec.rp>details.lv2>summary~*{margin:0 var(--inset) var(--inset)}
@media (min-width:821px){.oi table.rules th{white-space:nowrap}}
/* The assurance words would else widen their column and squeeze the rationale a line taller (#3307). */
@media (min-width:601px){.oi table.crit.pft td.asc{width:14%}}
@media screen and (max-width:600px){
.oi table.lines th,.oi table.lines td{padding-left:4px;padding-right:4px}
.oi .tscroll > table.crit.pft{display:block}
.oi table.pft > thead{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
.oi table.pft > tbody,.oi table.pft > tbody > tr:not(.x-detail),.oi table.pft > tbody > tr > td{display:block;min-width:0}
.oi table.pft > tbody > tr.x:has(details.rx[open]) + tr.x-detail,body:has(.aac-static-notice) .oi table.pft > tbody > tr.x-detail:has(:target){display:block}
.oi table.pft > tbody > tr{border-bottom:1px solid var(--line);padding:0 0 10px}
.oi table.crit.pft > tbody > tr > td,.oi table.hct.pft > tbody > tr > td{border-bottom:0;padding:8px 0 0;text-align:left;overflow-wrap:anywhere}
/* The verdict and P share a line, so a long rationale and assurance keep a phone row short (#3307). */
.oi table.crit.pft > tbody > tr[data-proof-crit]{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));column-gap:12px}
.oi table.crit.pft > tbody > tr[data-proof-crit] > td{grid-column:1/-1;padding-top:6px}
.oi table.crit.pft > tbody > tr[data-proof-crit] > td:nth-child(2),.oi table.crit.pft > tbody > tr[data-proof-crit] > td:nth-child(3){grid-column:auto}
.oi table.rules.pft > tbody > tr > td.n{border-bottom:0;padding:8px 0 0;text-align:left;width:auto;white-space:normal}
.oi table.rules.pft > tbody > tr > td.n .nof{white-space:nowrap}
.oi .tscroll > table.rules.pft{display:block}
.oi table.pft > tbody > tr > td[data-head]::before{content:attr(data-head);display:block;margin:0 0 2px;font-family:system-ui,sans-serif;font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);white-space:normal;word-break:normal;overflow-wrap:anywhere}
}
.oi table.rules tr.grp td{font-family:inherit;font-size:12px;letter-spacing:.08em;text-transform:uppercase;font-weight:700;color:var(--slate);padding-top:22px;border-bottom:1px solid var(--line)}
@media (max-width:820px){.oi .sheet .pad,.oi .sec:not(.rp){padding:24px var(--inset)}}
.oi table.rules tr.tier td{padding-top:28px;border-bottom:2px solid var(--navy)}
.oi table.rules tr.tier b{display:block;font-family:Georgia,Cambria,serif;font-size:19px;color:var(--navy)}
.oi table.rules tr.tier small{display:block;color:var(--slate);font-size:12.5px;margin-top:3px}
.oi .rtier{display:inline-block;font-size:11px;font-weight:700;padding:1px 8px;border-radius:99px;margin-top:3px;background:var(--cream);color:var(--slate)}
.oi .rtier[data-requirement-tier="must_have"]{background:var(--aac-lit-blue-l,#E6EEF6);color:var(--aac-lit-blue,#2B5A85)}
.oi .rtier[data-requirement-tier="informational"]{background:var(--aac-lit-amber-l,#FBEFD9);color:var(--aac-lit-amber-ink-8a5a00,#8A5A00)}
.oi .tier-note{margin:0 0 12px;font-size:13px;color:var(--slate)}
/* A conversation card's name column is as wide as the longest name needs, so no name breaks (actionstate#4141). */
@media (min-width:761px){.oi details.lv2.conv > summary.conv-h{grid-template-columns:1em minmax(130px,max-content) auto 1fr auto}.oi details.lv2.conv > summary.conv-h:has(> [data-trust-glyph]){grid-template-columns:1em auto minmax(130px,max-content) auto 1fr auto}}
/* A status no conversation has says so where the filtered list would be (actionstate#4141). */
.oi p[data-filter-none]{display:none;margin:0;color:var(--slate)}
@media screen{${STATUS_FILTERS.map((k) => `.oi [data-status-filter="${k}"] .vs-pane:has(>p[data-filter-none="${k}"]){display:flex;flex-direction:column}.oi [data-status-filter="${k}"] p[data-filter-none="${k}"]{display:block;order:1}`).join("")}}
` +
  // The case-set look (capsule-viewer#963): last, so it wins over every rule above.
  caseSetFrontCss() +
  caseSetOutcomeCss();

/**
 * The case-set look of the Outcomes frame (capsule-viewer#963): the sheet, case tiles, result lines.
 */
function caseSetOutcomeCss(): string {
  const B = REPORT_SCOPE;
  const S = REPORT_ROOT;
  return `
${S} .oi .sheet{margin: 0 0 var(--rpt-gap);}
${S} .oi .sheet .pad{padding: var(--rpt-pad);}
${S} .oi .case-tiles{gap: 12px; margin-bottom: 28px;}
${S} .oi .case-tile b,${S} .oi .case-tile .n{font-family: var(--rpt-font); font-weight: 700; letter-spacing: -0.02em;}
${S} .oi .inv-title{font-size: var(--rpt-fs-xl); font-weight: 700;}
${S} .oi .ih-row{margin-bottom: 28px;}
${S} .oi .party .k,${S} .oi .notes .nh{font-size: var(--rpt-fs-2xs); font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: var(--rpt-muted);}
${S} .oi .party .d{color: var(--rpt-ink-2); font-size: var(--rpt-fs-sm); line-height: 1.6;}
${S} .oi .meta{font-size: var(--rpt-fs-sm);}
${S} .oi .meta div{padding: 4px 0; border-bottom: 1px solid var(--rpt-line);}
${S} .oi .meta span:first-child{color: var(--rpt-muted);}
${S} .oi table.lines{margin-top: 12px; font-size: var(--rpt-fs-sm);}
${S} .oi table.lines td{padding: 14px 10px; border-bottom: 1px solid var(--rpt-line);}
${S} .oi table.lines .desc b{font-size: var(--rpt-fs-base); color: var(--rpt-ink);}
${S} .oi table.lines .desc small{color: var(--rpt-muted); font-size: var(--rpt-fs-xs);}
${S} .oi table.lines td.n{font-family: var(--rpt-font); font-size: 22px;}
${S} .oi .sec{margin: 0 0 var(--rpt-gap); padding: var(--rpt-pad);}
${S} .oi .sec.rp{padding: 0;}
${S} .oi table.rules tr.tier b{font-family: var(--rpt-font); font-size: var(--rpt-fs-md); font-weight: 700;}
${S} .oi table.rules tr.grp td{font-family: var(--rpt-font-head);}
/* The outcome opens with its three conversation totals: the one line before the banner, its numbers large (inline only: the core frame allows nothing else there). */
${S} .oi .ccounts{grid-column: 1 / -1; order: 10; font-size: var(--rpt-fs-xs); color: var(--rpt-muted); margin: 2px 0 0;}
${S} .oi .ccounts b{font-variant-numeric: tabular-nums; font-size: var(--rpt-fs-sm);}
${S} .oi .cc-met b{color: var(--rpt-ok);}
${S} .oi .cc-missed b{color: var(--rpt-bad);}
${S} .oi .cc-undecided b{color: var(--rpt-open-num);}
${S} tr.rule td:first-child{min-width: 11em;}
/* The five count heads wrap rather than widen the table past its box on a wider font (the hosted runner's), so the page never scrolls sideways. */
${S} .oi table.rules th{white-space: normal;}
${S} .oi table.rules td.n{white-space: normal;}
${S} .oi table.rules td.n .nof{white-space: nowrap;}
/* One rule's lists open together stay inside the card: the records chip and its list wrap rather than widen their column, a conversation's name never breaks, and a count column has room for its toggle on two lines (actionstate#4141). */
@media (min-width: 641px){
  ${S} .oi table.rules td.n .cv-ev > summary{white-space: normal;}
  ${S} .oi table.rules td.n .cv-ev > .cv-ev-body{min-width: 11em; overflow-wrap: anywhere;}
  ${S} .oi table.rules td.n .conv-row a.cid{white-space: nowrap;}
}
@media (min-width: 1000px){
  ${S} .oi table.rules td.n{width: 150px;}
}
/* A phone's first screens stay short (#2416 H): the rule rows read two counts a line, a conversation row is its name, its why on one line and its four counts. */
@media (max-width: 640px){
  /* Each cell names itself (its data-head), so the header row, six columns wide, is dropped: it was the part that ran past the viewport. */
  ${S} table.rules.pft > thead{display: none;}
  ${S} tr.rule{display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 0 12px; max-width: 100%;}
  ${S} tr.rule td.desc{grid-column: 1 / -1;}
  ${S} tr.rule td.desc small{display: none;}
  ${S} tr.rule td[data-column]{padding: 4px 0; min-width: 0;}
  ${S} tr.rule td[data-column] :is(.convs, .conv-row, details, .cv-ev-body, .cv-ev-body > *){min-width: 0; max-width: 100%; box-sizing: border-box;}
  ${S} tr.rule td[data-column] .conv-row{flex-wrap: wrap; overflow-wrap: anywhere;}
  ${S} tr.rule td.desc .pill, ${S} tr.rule td.desc .tier{display: none;}
  ${S} .oi .ccounts{gap: 0 8px; font-size: 11px;}
  ${S} details.lv2.conv > summary.conv-h{padding: 6px 10px; gap: 4px 8px;}
  /* The conversations table's counts ("48 of 50") stay whole inside the page. */
  ${S} .oi table.lines > thead > tr > th, ${S} .oi table.lines > tbody > tr > td{padding-left: 4px; padding-right: 4px;}
}
${S} tr.rule td.n .cv-ev summary, ${S} tr.rule details.line > summary{font-size: var(--rpt-fs-xs);}
/* The three totals are the opening's headline; the tiles repeat them (#2416 C). */
${S} .case-tiles[data-unit="conversations"]{display: none;}
${S} [data-opening] .headline{font-size: 22px; line-height: 1.25;}
${S} [data-opening] .headline data[data-derive^="convstatus"]{font-size: 56px; line-height: 1; letter-spacing: -0.02em; margin: 0 4px 0 0;}
${S} [data-opening] .headline data[data-derive="number"]{font-size: 30px;}
${S} [data-opening] .headline data[data-derive$=":undecided"],${S} [data-opening] .headline data[data-derive$=":nothing-applied"]{color: var(--rpt-open-num);}
@media (max-width: 640px){${S} [data-opening] .headline{font-size: 18px;}${S} [data-opening] .headline data[data-derive^="convstatus"]{font-size: 40px;}${S} [data-opening] .headline data[data-derive="number"]{font-size: 24px;}}
`;
}
