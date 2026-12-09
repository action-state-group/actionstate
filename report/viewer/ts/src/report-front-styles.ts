// SPDX-License-Identifier: Apache-2.0
/**
 * Styles for the pieces report-front.ts draws (the footnotes, the folded
 * provenance line, rows that
 * open, "Check this report yourself", the provenance row that opens
 * L1, and the card that holds it when no section does), scoped under a grouping's frame class (`.oi` for
 * Outcomes, `.cc` for the EU AI Act). Each frame's stylesheet appends this,
 * so the CSP hashes of the frame stylesheets cover it.
 */
import { REPORT_ROOT, REPORT_SCOPE } from "./report-tokens.generated.js";
export function frontCss(scope: string): string {
  const s = scope;
  return `
${s}{--inset:clamp(20px,5vw,56px)}
${s} .front-card{background:var(--aac-lit-surface,#fff);max-width:1080px;margin:0 auto 16px;border:1px solid var(--line);border-radius:var(--r);padding:32px var(--inset)}
${s} .vs + .front-card{margin-top:16px}
${s} .findings{border:1px solid var(--line);border-left:4px solid var(--gold,#E8A33D);background:var(--aac-lit-note-l,#FFFBF2);border-radius:var(--r);padding:32px calc(var(--inset) - 3px);margin:0 0 16px}
${s} .findings h2{font-size:19px;margin:4px 0 10px}
${s} .plabel{font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:var(--aac-lit-amber-ink,#8A5A0B)}
${s} .footnotes{margin:22px 0 0;font-size:12.5px;color:var(--slate);display:grid;gap:4px}
${s} .trust h2{font-size:19px;margin:0 0 10px}
${s} .trust-pills{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 12px}
${s} .trust-pill{border:1px solid var(--line);border-radius:999px;padding:3px 10px;font-size:13px;background:var(--aac-lit-surface,#fff)}
${s} .trust-pill.passed,${s} .trust-state.passed{color:var(--aac-lit-ok-ink,#1B6B3A)}
${s} .trust-pill.failed,${s} .trust-state.failed{color:var(--aac-lit-bad-ink,#A32020)}
${s} .trust-pill.reported,${s} .trust-state.reported,${s} .trust-pill.not-checked,${s} .trust-state.not-checked{color:var(--aac-lit-olive,#6B5A1B)}
${s} .trust-rows details.trust-row{border:0;border-top:1px solid var(--line);margin:0;background:transparent}
${s} .trust-rows details.trust-row > summary{padding:8px 0;font-weight:500;color:var(--ink)}
${s} .trust-state{font-weight:600;margin-left:6px}
${s} .trust-text{margin:0 0 10px;font-size:14px;line-height:1.5;overflow-wrap:anywhere}
${s} .trust-close{margin:14px 0 0;padding-top:12px;border-top:1px solid var(--line);font-size:14px;color:var(--slate)}
${s} tr.x{cursor:pointer}
${s} tr.x:hover > td{background:var(--aac-lit-paper,#FAF8F4)}
${s} tr.x-detail{display:none}
${s} tr.x:has(details.rx[open]) + tr.x-detail{display:table-row}
body:has(.aac-static-notice) ${s} tr.x-detail:has(:target){display:table-row}
${s} tr.x-detail > td{padding:0 10px 12px;border-bottom:1px solid var(--line)}
${s} details.rx{display:inline;border:0;margin:0;padding:0;background:transparent}
${s} details.rx > summary{display:inline;padding:0;font-size:inherit;font-weight:inherit;color:inherit}
${s} table tr.x td details.rx > summary > *{display:inline}
${s} table tr.x td details.rx > summary > .tg{display:inline-block}
${s} details.rx > summary:focus-visible{outline:2px solid var(--navy);outline-offset:2px;border-radius:3px}
${s} .rule-na{font-size:12.5px;color:var(--slate);margin:4px 0 8px}
${s} .check h2{font-size:19px;margin:0 0 10px}
${s} .anchors{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:10px}
${s} .anchor{background:var(--cream);border-radius:8px;padding:8px 10px;font-size:12px;min-width:0}
${s} .anchor .k{display:block;color:var(--slate);margin-bottom:2px}
${s} .anchor code{font-size:11px;word-break:break-all}
${s} .check .steps{margin:12px 0 0;padding-left:20px;font-size:14px;line-height:1.6}
@media (max-width:640px){${s} .front-card{padding:24px var(--inset)}}
`;
}

/**
 * A report's sideways scrollers on a phone (capsule-viewer#994, #977), under
 * 760 px where the shell makes a table a scroller (emitter-shell.html). The
 * Outcomes and EU AI Act frames append it (their draws start
 * report-view-render.ts's installScrollCues); `.cv-charts` is the core's
 * charts beside such a frame.
 *
 * The cue: an edge with content past it (`data-scroll-cue`, which
 * installScrollCues keeps) fades over 20 px to 10%, so the cut column reads
 * as going on.
 *
 * One scroller per table: a table inside a scroller box (.tscroll, a view's
 * or a chart's table box) stays a table, so the box is the one that scrolls
 * and sticky content inside it sticks to the box. The calendar keeps the
 * shell's rule.
 *
 * A rule's opened row (#977): the box is a size container and the row's
 * content sticks 20 px in from its left, no wider than the box less 20 px a
 * side, so each case card stays in view at the panel's width while the table
 * scrolls under it, and no fade reaches its text.
 */
export function scrollCss(s: string): string {
  const edge = 20;
  const fade = "rgba(0,0,0,.1)";
  const right = `linear-gradient(to left,${fade},#000 ${edge}px)`;
  const left = `linear-gradient(to right,${fade},#000 ${edge}px)`;
  const both = `linear-gradient(to right,${fade},#000 ${edge}px,#000 calc(100% - ${edge}px),${fade})`;
  const mask = (g: string): string => `-webkit-mask-image:${g};mask-image:${g}`;
  return `@media screen and (max-width:760px){
${s} [data-scroll-cue="right"],.cv-charts [data-scroll-cue="right"]{${mask(right)}}
${s} [data-scroll-cue="left"],.cv-charts [data-scroll-cue="left"]{${mask(left)}}
${s} [data-scroll-cue="left right"],.cv-charts [data-scroll-cue="left right"]{${mask(both)}}
${s} :is(.tscroll, .cv-view-table, .cv-chart-table) > table:not(.cv-cal),.cv-charts :is(.cv-view-table, .cv-chart-table) > table:not(.cv-cal){display:table;max-width:none;overflow:visible}
${s} .tscroll{container-type:inline-size}
${s} .tscroll > table > tbody > tr:is(.drill-row, .x-detail) > td > *{position:sticky;left:${edge}px;box-sizing:border-box;max-width:calc(100cqi - ${2 * edge}px)}
}
`;
}

/**
 * The case-set look of what both report frames draw (capsule-viewer#963): the headline sentence, headings, tables,
 * the trust card, Show evidence pills, the producer's note, the legend. Under the case-set scope; --rpt-* tokens only.
 */
export function caseSetFrontCss(): string {
  const B = REPORT_SCOPE;
  const S = REPORT_ROOT;
  return `
${S} .oi[data-opening]{margin: 4px 0 var(--rpt-gap);}
${S} .oi[data-opening] .headline,${S} [data-opening] .headline{margin: 0; padding: 0 4px; font-family: var(--rpt-font-head); font-size: 26px; line-height: 1.35; font-weight: 400; color: var(--rpt-brand);}
${S} :is(.oi, .cc) .tier-note{margin: 0 0 12px; padding: 0 4px; font-size: var(--rpt-fs-xs); color: var(--rpt-muted);}
${S} :is(.oi, .cc){font-family: var(--rpt-font); font-size: var(--rpt-fs-base); line-height: var(--rpt-lh); color: var(--rpt-ink);}
${S} :is(.oi, .cc) :is(h1, h2, h3):not(:where([data-technical-details] .td-h)){font-family: var(--rpt-font-head); color: var(--rpt-brand); font-style: normal;}
${S} :is(.oi, .cc) h2{font-size: var(--rpt-fs-lg); font-weight: 700; line-height: 1.3;}
${S} :is(.oi, .cc) h3:not(:where([data-technical-details] .td-h)){font-size: var(--rpt-fs-md); font-weight: 650;}
${S} :is(.oi, .cc) .lede{color: var(--rpt-muted); font-size: var(--rpt-fs-sm); max-width: 72ch;}
${S} :is(.oi, .cc) table :is(th){font-size: var(--rpt-fs-2xs); font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: var(--rpt-muted);}
${S} :is(.oi, .cc) table :is(th){border-bottom: 1px solid var(--rpt-line-strong); padding: 8px 10px;}
${S} :is(.oi, .cc) details.lv > summary .tg{color: var(--rpt-accent-ink); width: 14px; text-align: center; vertical-align: -1px;}
${S} :is(.oi, .cc) details.lv > summary .tg::before{content: ""; display: inline-block; width: 0; height: 0; border-left: 11px solid currentColor; border-top: 7px solid transparent; border-bottom: 7px solid transparent; transition: none;}
${S} :is(.oi, .cc) details.lv[open] > summary .tg::before{transform: rotate(90deg);}
${S} :is(.oi, .cc) details.lv > summary{color: var(--rpt-brand);}
${S} :is(.oi, .cc) .footnotes{margin-top: 24px; padding-top: 16px; border-top: 1px solid var(--rpt-line); font-size: var(--rpt-fs-xs); color: var(--rpt-muted); line-height: 1.55; gap: 6px;}
${S} :is(.cv-day-section, .oi, .cc) details.cv-ev{margin: 2px 0 6px;}
${S} :is(.cv-day-section, .oi, .cc) details.cv-ev > summary{display: inline-flex; align-items: center; gap: 6px; padding: 2px 10px; border: 1px solid var(--rpt-line); border-radius: var(--rpt-radius-chip); background: var(--rpt-surface); color: var(--rpt-link); font-size: var(--rpt-fs-2xs); font-weight: 600; cursor: pointer; list-style: none;}
${S} :is(.cv-day-section, .oi, .cc) details.cv-ev > summary::-webkit-details-marker{display: none;}
${S} :is(.cv-day-section, .oi, .cc) details.cv-ev > summary::before{content: ""; width: 0; height: 0; border-left: 5px solid currentColor; border-top: 4px solid transparent; border-bottom: 4px solid transparent;}
${S} :is(.cv-day-section, .oi, .cc) details.cv-ev[open] > summary::before{transform: rotate(90deg);}
${S} :is(.oi, .cc) .front-card{margin: 0 0 var(--rpt-gap); padding: var(--rpt-pad);}
${S} :is(.oi, .cc) .vs + .front-card{margin-top: var(--rpt-gap);}
${S} :is(.oi, .cc) details.lv2.conv + details.lv2.conv{margin-top: var(--rpt-gap-sm);}
${S} :is(.oi, .cc) table.rules td{padding: 12px 10px; border-bottom: 1px solid var(--rpt-line);}
${S} :is(.oi, .cc) table.rules tr.grp td{padding-top: 22px; font-size: var(--rpt-fs-2xs); color: var(--rpt-muted); border-bottom: 1px solid var(--rpt-line-strong);}
${S} :is(.oi, .cc) table.rules td.n{font-size: var(--rpt-fs-base);}
${S} :is(.oi, .cc) table.rules td.cn b{font-size: var(--rpt-fs-base); color: var(--rpt-ink);}
${S} :is(.oi, .cc) table.rules td.cn small{color: var(--rpt-muted); font-size: var(--rpt-fs-xs);}
${S} :is(.oi, .cc) table.rules tr.x:hover > td{background: var(--rpt-sunken);}
${S} :is(.oi, .cc) .kind,${S} :is(.oi, .cc) .rtier{border-radius: var(--rpt-radius-chip); font-size: 10.5px; letter-spacing: 0.04em;}
${S} :is(.oi, .cc) .trust h2{margin-bottom: 12px;}
${S} :is(.oi, .cc) .trust-pill{padding: 3px 12px; border: 0; font-size: var(--rpt-fs-xs); font-weight: 600;}
${S} :is(.oi, .cc) .trust-pill.passed{background: var(--rpt-ok-bg); color: var(--rpt-ok);}
${S} :is(.oi, .cc) .trust-pill:is(.reported, .not-checked){background: var(--rpt-open-bg); color: var(--rpt-open);}
${S} :is(.oi, .cc) .trust-pill.failed{background: var(--rpt-bad-bg); color: var(--rpt-bad);}
${S} :is(.oi, .cc) .trust-rows details.trust-row > summary{padding: 12px 0;}
${S} :is(.oi, .cc) .trust-state.passed{color: var(--rpt-ok);}
${S} :is(.oi, .cc) .trust-state:is(.reported, .not-checked){color: var(--rpt-open);}
${S} :is(.oi, .cc) .anchor{border-radius: 8px; background: var(--rpt-sunken);}
${S} :is(.oi, .cc) details.lv2 > summary{font-weight: 650; color: var(--rpt-brand);}
${S} :is(.oi, .cc) .pnote .pn-k{color: var(--rpt-accent-ink);}
${S} :is(.oi, .cc) .pnote .pn-t{font-size: var(--rpt-fs-md);}
${S} :is(.oi, .cc) .pnote .pn-l{font-size: var(--rpt-fs-sm); color: var(--rpt-ink-2);}
${S} :is(.oi, .cc) .footnotes p{margin: 0;}
${S} :is(.oi, .cc) .trust-rows details.trust-row{border-radius: 0;}
${S} :is(.oi, .cc) .cv-legend{padding: 0 4px; margin-bottom: var(--rpt-gap); font-size: var(--rpt-fs-2xs); color: var(--rpt-muted);}
${S} :is(.oi, .cc) .cv-legend-note{text-align: left;}
${S} :is(.oi, .cc) :is(.cv-legend-toggles, .cv-legend-note, .cv-legend-sources){margin: 0 0 var(--rpt-gap-sm);}
${S} :is(.oi, .cc) .cv-legend-sources{margin-bottom: 0;}
${S} :is(.oi, .cc) .trust-close{padding: 12px 4px 0; font-size: var(--rpt-fs-xs); color: var(--rpt-muted);}
/* The closing line a contract report moves under [data-region="L2"] keeps no trailing margin: the page-end gap is the shell's (#1078). */
${S} [data-region="L2"] > .trust-close{margin-bottom: 0;}
${S} :is(.oi, .cc) [data-src="producer"]:not(.cv-src){font-style: normal;}
${S} :is(.oi, .cc) :is(p, li, div, h3, h4)[data-src="producer"]:not(.cv-src),${S} :is(.oi, .cc) :is(p, li, div, h3, h4):has(> [data-src="producer"]:not(.cv-src)){box-shadow: inset 2px 0 0 var(--rpt-accent-ink); padding-left: 10px;}
${S} :is(.oi, .cc) .rtier{background: var(--rpt-sunken); color: var(--rpt-muted);}
${S} :is(.oi, .cc) .cv-lg.core{color: var(--rpt-muted);}
${S} [data-opening] .headline data[data-derive$=":resolved"],${S} [data-opening] .headline data[data-derive$=":met"]{color: var(--rpt-ok); font-weight: 700;}
${S} [data-opening] .headline data[data-derive$=":missed"]{color: var(--rpt-bad); font-weight: 700;}
${S} [data-opening] .headline data[data-derive$=":undecided"]{color: var(--rpt-open); font-weight: 700;}
${S} [data-opening] .headline data[data-derive="number"]{font-weight: 700;}
@media (max-width: 640px){${S} .oi[data-opening] .headline,${S} [data-opening] .headline{font-size: 21px;}}
`;
}
