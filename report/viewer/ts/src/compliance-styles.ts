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
import { frontCss } from "./report-front-styles.js";

// The card's element rules stop at its charts slot (#943): the core's
// calendar drawn there keeps the core's own look.
export const COMPLIANCE_CSS =
  `
.cc{${COMPLIANCE_FRAME_VARS}
  font:16px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,Helvetica,Arial,sans-serif;color:var(--ink);background:#fff;display:block;max-width:1080px;margin:26px auto;padding:0 28px}
.cc *{box-sizing:border-box}
.cc h1:not(.eu-charts *),.cc h2:not(.eu-charts *),.cc h3:not(.eu-charts *){font-family:Georgia,"Iowan Old Style",Cambria,serif;color:var(--navy);margin:0}
.cc a:not(.eu-charts *){color:var(--navy);cursor:pointer}
.cc .hd{background:var(--navy);color:#fff;padding:28px 32px;border-radius:var(--r) var(--r) 0 0;margin-top:20px}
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
.cc .kind.recomputed{background:#E6EEF6;color:#2B5A85}
.cc .kind.unstated{background:var(--cream);color:var(--slate)}
.cc .tx{margin:8px 0 4px;font-size:13px}
.cc .tx .turn{padding:3px 0;border-top:1px solid var(--line);white-space:pre-wrap}
.cc .tx code{font-size:12px;color:var(--slate)}
.cc .hd .na{color:var(--ink)}
.cc .st{font-weight:700;font-size:13px}
.cc .st.ok{color:var(--ok)}.cc .st.exc{color:var(--bad)}.cc .st.ne{color:#8A93A6}
.cc .fnd{border:1px solid var(--line);border-radius:12px;padding:14px 18px;margin-bottom:12px}
.cc .fnd .fh{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-bottom:8px}
.cc .fnd .fh b{color:var(--navy)}
.cc .sev{font-size:11px;font-weight:700;padding:2px 9px;border-radius:99px;text-transform:uppercase}
.cc .sev.high{background:var(--bad-l);color:var(--bad)}
.cc .sev.medium{background:var(--gold-l);color:#8A6A2F}
.cc .sev.low{background:var(--ok-l);color:var(--ok)}
.cc .fnd table.fk{width:100%;font-size:14px}
.cc .fnd table.fk th{text-align:left;color:var(--slate);font-weight:600;width:140px;vertical-align:top;padding:4px 0}
.cc .fnd table.fk td{padding:4px 0}
.cc details:not(.eu-charts *){margin-top:8px;border:1px solid var(--line);border-radius:10px;padding:8px 14px}
.cc details:not(.eu-charts *) > summary{cursor:pointer;color:var(--navy);font-weight:600;font-size:14px}
.cc .sessrow{display:flex;gap:10px;align-items:center;padding:6px 0;font-size:14px}
.cc .sessrow code{font-size:12px;color:var(--slate)}
.cc .tk{display:inline-block;width:20px;height:20px;border-radius:6px;text-align:center;line-height:20px;font-size:12px;margin-left:3px}
.cc .tk.y{background:var(--ok-l);color:var(--ok)}.cc .tk.n{background:var(--bad-l);color:var(--bad)}.cc .tk.ne{background:#EDEFF2;color:#8A93A6}
.cc .ck{border:1px solid var(--line);border-radius:10px;padding:10px 12px;margin:8px 0;font-size:14px}
.cc .ck .h{display:flex;gap:8px;align-items:center;font-weight:700;color:var(--navy)}
.cc .ck .why{margin-top:4px;color:var(--ink)}
.cc .ck .ev{margin-top:4px;font-size:12px;color:var(--slate)}
.cc .ck .ev code{background:var(--cream);padding:1px 6px;border-radius:5px;margin-right:4px}
.cc .na{margin-top:16px;font-size:13px;color:var(--slate);background:var(--cream);border-radius:10px;padding:10px 14px}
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
.cc table.sum td .applic{margin-top:4px}
.cc .fnd{margin:8px 0 0;padding:8px 12px;border-color:var(--bad-l);background:#FDF8F6}
.cc .fnd .fh{margin-bottom:4px}
.cc .fnd .rec{font-size:13.5px}
.cc .fnd .own{font-size:12.5px;color:var(--slate);margin-top:2px}
.cc .ck .h .tname{color:var(--navy)}
.cc .ck .h .applic{font-weight:400}
.cc .rp-s{margin-top:18px;padding-top:12px;border-top:1px solid var(--line)}
.cc .rp-s h3{font-size:17px;margin:0 0 8px}
.cc .pf-b .ev{font-size:12px;color:var(--slate);margin:4px 0;word-break:break-all}
.cc .pf-b .ev code{background:var(--cream);padding:1px 6px;border-radius:5px;margin-right:4px;font-size:11.5px}
.cc .obd{margin:10px 0 16px}
@media (max-width:760px){.cc .ran{grid-template-columns:1fr}}
` +
  levelCss("cc") +
  legendCss("cc") +
  frontCss(".cc") +
  // The page layout (one left edge, bordered cards 16px apart, the header
  // on white like the Outcomes report's): last, so it wins over the rules
  // above. The page colour is the shell's (emitter-shell.html).
  `
.cc{background:transparent;padding:0;margin:0 auto;display:flow-root;--inset:var(--aac-report-box,18px)}
.cc .l0-card{background:#fff;border:1px solid var(--line);border-radius:var(--r);padding:40px var(--inset);margin:16px 0}
.cc .l0-card .hd{background:transparent;color:var(--ink);padding:0;margin:0 0 24px;border-radius:0}
.cc .l0-card .hd h1{color:var(--navy);font-size:30px;margin:0}
.cc .l0-card .hd .sub{color:var(--slate);margin-top:8px}
.cc > section{background:#fff;border:1px solid var(--line);border-radius:var(--r);padding:32px var(--inset);margin:0 0 16px}
.cc > section.findings{padding:32px calc(var(--inset) - 3px)}
.cc > section.rp{padding:0}.cc > section.rp>details.lv2{border:0;background:transparent;margin:0;padding:0}.cc > section.rp>details.lv2>summary{padding:16px var(--inset)}.cc > section.rp>details.lv2>summary~*{margin:0 var(--inset) var(--inset)}
@media (min-width:821px){.cc table.grid th{white-space:nowrap}}
.cc table.sum tbody tr.tier td{padding:28px 10px 8px;border-bottom:2px solid var(--navy)}
.cc table.sum tr.tier b{display:block;font-family:Georgia,Cambria,serif;font-size:19px;color:var(--navy)}
.cc table.sum tr.tier small{display:block;color:var(--slate);font-size:12.5px;margin-top:3px}
.cc .rtier{display:inline-block;font-size:11px;font-weight:700;padding:2px 8px;border-radius:99px;margin-left:6px;background:var(--cream);color:var(--slate)}
.cc .rtier[data-requirement-tier="must_have"]{background:#E6EEF6;color:#2B5A85}
.cc .rtier[data-requirement-tier="informational"]{background:#FBEFD9;color:#8A5A00}
.cc .tier-note{margin:0 0 12px;font-size:13px;color:var(--slate)}
.cc .hd-meta{display:flex;flex-wrap:wrap;gap:6px 18px;align-items:baseline;margin:0 0 14px;font-size:13.5px;color:var(--slate)}
.cc .hd-meta .pk{font-size:11.5px;letter-spacing:.05em;text-transform:uppercase}
.cc .hd-meta .pv{color:var(--ink);font-weight:600}
.cc .pins{display:flex;flex-wrap:wrap;gap:8px}
.cc .pin{display:inline-flex;gap:6px;align-items:baseline;background:var(--cream);border-radius:99px;padding:4px 12px;font-size:13px;max-width:100%}
.cc .pin .pk{color:var(--slate);font-size:11.5px;letter-spacing:.04em;text-transform:uppercase}
.cc .pin .pv{color:var(--navy);font-weight:600;overflow-wrap:anywhere}
.cc .pin .pv[data-not-stated]{color:var(--slate);font-weight:400;font-style:italic}
.cc > .eu-reports{background:#fff;border:1px solid var(--line);border-radius:var(--r);padding:28px var(--inset);margin:0 0 16px}
.cc .eu-reports .kicker{font-size:12.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin:0 0 6px}
.cc .eu-reports .compared{font-size:14px;margin:0 0 16px}
.cc .eu-tiers{display:grid;grid-template-columns:1fr 1fr;gap:12px}
.cc .eu-tier{border:1px solid var(--line);border-radius:12px;padding:14px 16px}
.cc .eu-tier .th b{font-family:Georgia,Cambria,serif;color:var(--navy);font-size:16px}
.cc .eu-tier p{margin:6px 0 0;font-size:13.5px;color:var(--slate)}
.cc .eu-tiles{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin:0 0 16px}
.cc .eu-tile{background:#fff;border:1px solid var(--line);border-radius:var(--r);padding:16px var(--inset)}
.cc .eu-tile .v{font-family:Georgia,Cambria,serif;font-size:28px;color:var(--navy);line-height:1.15;font-variant-numeric:tabular-nums}
.cc .eu-tile .k{font-size:13px;color:var(--slate);margin-top:4px}
.cc .eu-cards{margin:0 0 16px}
.cc .eu-cards > h2{font-size:21px;margin:8px 0 6px}
.cc .eu-card{background:#fff;border:1px solid var(--line);border-radius:var(--r);margin:0 0 12px;overflow:hidden}
.cc .eu-card .art.wide{grid-column:1/-1;max-width:none;justify-self:start}.cc .eu-card .ct.wa .ctt{grid-column:1/3}.cc .eu-card .ct.wa .applies{grid-column:3}
.cc .eu-card .ct{display:grid;grid-template-columns:auto 1fr auto;gap:14px;align-items:start;padding:18px var(--inset);border-bottom:1px solid var(--line)}
.cc .eu-card .art{font-family:Georgia,Cambria,serif;font-weight:700;color:#fff;background:var(--navy);border-radius:8px;padding:4px 10px;font-size:14px;max-width:220px;overflow-wrap:anywhere}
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
.cc .eu-row.recomputed{border-left-color:#2B5A85}
.cc .eu-row .rh b{color:var(--navy)}
.cc .eu-row .rule{font-size:12px;color:var(--slate)}
.cc .eu-row .desc,.cc .eu-row .na-note{margin:4px 0 0;font-size:13px;color:var(--slate)}
.cc .eu-row .counts{margin:4px 0 0;font-size:14px;font-weight:600;color:var(--ink);font-variant-numeric:tabular-nums}
.cc .eu-card .blend,.cc .eu-card .cal{font-size:13px;color:var(--slate);margin:8px 0 0}
.cc .eu-card .drill{display:inline-block;margin-top:10px;font-weight:600;font-size:14px}
.cc > .eu-judge .matrix{border-collapse:separate;border-spacing:6px;max-width:520px;margin:6px -6px}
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
.cc .eu-dm .dm i.m{color:var(--ok)}.cc .eu-dm .dm i.x{color:var(--bad)}.cc .eu-dm .dm i.u{color:#8A93A6}
.cc .eu-dm .dm i.v{color:#8A6A2F}.cc .eu-dm .dm i.o{color:#8A93A6}
@media (max-width:760px){.cc .eu-tiles{grid-template-columns:1fr 1fr}.cc .eu-tiers{grid-template-columns:1fr}.cc .eu-card .ct{grid-template-columns:1fr}.cc .eu-card .art{justify-self:start;max-width:none}.cc .eu-card .applies{justify-self:start;max-width:none}.cc .eu-card .ct.wa .ctt,.cc .eu-card .ct.wa .applies{grid-column:auto}}
`;
