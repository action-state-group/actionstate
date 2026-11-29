// SPDX-License-Identifier: Apache-2.0
/**
 * Styles for the pieces report-front.ts draws (the footnotes, the folded
 * provenance line, rows that
 * open, "Check this report yourself", the provenance row that opens
 * L1, and the card that holds it when no section does), scoped under a grouping's frame class (`.oi` for
 * Outcomes, `.cc` for the EU AI Act). Each frame's stylesheet appends this,
 * so the CSP hashes of the frame stylesheets cover it.
 */
export function frontCss(scope: string): string {
  const s = scope;
  return `
${s}{--inset:clamp(20px,5vw,56px)}
${s} .front-card{background:#fff;max-width:1080px;margin:0 auto 16px;border:1px solid var(--line);border-radius:var(--r);padding:32px var(--inset)}
${s} .findings{border:1px solid var(--line);border-left:4px solid var(--gold,#E8A33D);background:#FFFBF2;border-radius:var(--r);padding:32px calc(var(--inset) - 3px);margin:0 0 16px}
${s} .findings h2{font-size:19px;margin:4px 0 10px}
${s} .plabel{font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:#8A5A0B}
${s} .footnotes{margin:22px 0 0;font-size:12.5px;color:var(--slate);display:grid;gap:4px}
${s} .trust h2{font-size:19px;margin:0 0 10px}
${s} .trust-pills{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 12px}
${s} .trust-pill{border:1px solid var(--line);border-radius:999px;padding:3px 10px;font-size:13px;background:#fff}
${s} .trust-pill.passed,${s} .trust-state.passed{color:#1B6B3A}
${s} .trust-pill.failed,${s} .trust-state.failed{color:#A32020}
${s} .trust-pill.reported,${s} .trust-state.reported,${s} .trust-pill.not-checked,${s} .trust-state.not-checked{color:#6B5A1B}
${s} .trust-rows details.trust-row{border:0;border-top:1px solid var(--line);margin:0;background:transparent}
${s} .trust-rows details.trust-row > summary{padding:8px 0;font-weight:500;color:var(--ink)}
${s} .trust-state{font-weight:600;margin-left:6px}
${s} .trust-text{margin:0 0 10px;font-size:14px;line-height:1.5;overflow-wrap:anywhere}
${s} .trust-close{margin:14px 0 0;padding-top:12px;border-top:1px solid var(--line);font-size:14px;color:var(--slate)}
${s} tr.x{cursor:pointer}
${s} tr.x:hover > td{background:#FAF8F4}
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
