// SPDX-License-Identifier: BSD-3-Clause
/**
 * The Technical details section (docs/design/sources/technical-details-v15.html,
 * capsule-viewer#693): one renderer, drawn by the outcome report pages (Outcomes
 * and EU, the contract report template) and by the deal receipt inside its
 * `data-core-slot`, on a full page and from `renderReceipt` alike.
 *
 * Section 1, "How it was checked", is one `<ol>` of rung rows: each a
 * `<details>` whose closed line is the rung's name, what it counts and its
 * status pill, and whose body says what the rung proves, what it does not and
 * the command to check it yourself. The rows are the page ladder: every
 * record's rungs from `ladder()`, aggregated once over the records the page
 * shows. Section 2, "Every sealed record", wraps the core's records list
 * (built by the caller, which owns the record addresses and the bodies it
 * builds only when a row opens). Section 4, "About this file", is one list of
 * the file's fingerprint and what it was checked against. Section 3, Terms, is
 * drawn only when the caller has a deal's terms, so never on a report.
 */
import type { Words } from "./contract-report-wording.js";
import {
  el,
  footer,
  ladder,
  shortHex,
  STATUS_ORDER,
  withWitnessLine,
  WITNESS_LINE,
  type PageLadderInput,
  type PageLadderWords,
  type RungStatus,
} from "./record-page.js";

/** The full section's own parts. */
export interface TechnicalDetailsSections {
  readonly ladderHeading: string;
  readonly ladderLede: string;
  readonly recordsHeading: string;
  readonly recordsLede: string;
  /** The core's records list, from `renderRecordsList`. */
  readonly records: HTMLElement;
  /** Section 3, a deal's terms: its heading and the term rows, as the deal's module drew them. */
  readonly terms?: {
    /** The module's own title node, so its source mark stays. */
    readonly heading: Node;
    readonly nodes: readonly Node[];
  };
  readonly aboutHeading: string;
  /** Label and value of each "About this file" row, in order; a row with no value is not drawn. */
  readonly about: readonly (readonly [string | Node, string | Node])[];
  /** The one line that says how to run the check yourself: label and the host's command, or undefined. */
  readonly recheck?: { readonly label: string; readonly command: string };
  /** A deal's own re-check block (its commands, what to expect and the proof file), in place of `recheck`. */
  readonly recheckNodes?: readonly Node[];
  /** More lines under a rung, by rung number: the deal's half checks (9) and the countersignatures (11). */
  readonly rungExtra?: ReadonlyMap<number, readonly Node[]>;
  /** The closing line: what the page proves and does not. */
  readonly closing?: HTMLElement;
  /** Extra nodes under section 2's list (a withheld claim's cited digests). */
  readonly recordsExtra?: readonly Node[];
}

/**
 * A status only some records have names them by short id when there are few;
 * with many, the count says it (a rung over 265 records does not list 235 ids).
 */
const MAX_NAMED = 5;

/** How a status is written in the pill's class: v15's three colours, and red for a failure. */
const PILL: Readonly<Record<RungStatus, string>> = {
  PASS: "pass",
  FAIL: "fail",
  NOT_PRESENT: "np",
  NOT_CHECKED: "nc",
  INCONCLUSIVE: "nc",
};

/**
 * Section 1: the page's one ladder as rung rows. Each rung's status is counted
 * over every record the page shows ("PASS · 4 of 4 records"), and a status only
 * some records have names which ones by short id. What a rung proves does not
 * change from record to record, so the row says it once, in the record words
 * `w` (the receipt's, on a receipt; the report's own, on a report).
 */
export function renderLadderRows(
  input: PageLadderInput,
  w: Words,
  words: PageLadderWords,
  heading: {
    readonly title: string;
    readonly lede?: string;
    /** Every rung row open: a receipt page with no slot for the rows shows its ladder as it always did. */
    readonly open?: boolean;
    readonly extra?: ReadonlyMap<number, readonly Node[]>;
    /** A rung whose records differ says how many have each status. */
    readonly counted?: boolean;
  },
): HTMLElement {
  const n = input.capsuleIds.length;
  const per = input.capsuleIds.map((capsuleId) => ({
    capsuleId,
    rungs: ladder({ ...input, capsuleId }, w).map((rung) =>
      withWitnessLine(rung, input.witnessLine),
    ),
  }));
  const page = el("div", "cv-l3 cv-td-ladder");
  page.dataset.pageLadder = "";
  const card = el("section", "l3-card l3-ladder");
  card.dataset.l3 = "ladder";
  card.append(
    el("h3", "l3-title", heading.title),
    el("p", "l3-note", heading.lede ?? words.lede(n)),
  );
  const list = el("ol", "td-rungs");
  const rungCount = per[0]?.rungs.length ?? 0;
  for (let i = 0; i < rungCount; i++) {
    const number = per[0]!.rungs[i]!.n;
    const by = new Map<RungStatus, string[]>();
    for (const record of per) {
      const status = record.rungs[i]!.status;
      const ids = by.get(status);
      if (ids === undefined) by.set(status, [record.capsuleId]);
      else ids.push(record.capsuleId);
    }
    const li = el("li");
    li.dataset.rung = String(number);
    li.dataset.rungStatus = [...by.keys()].sort().join(" ");
    const row = document.createElement("details");
    row.className = "td-rung";
    if (heading.open === true) row.open = true;
    const summary = el("summary");
    const name = el("span", "td-t");
    name.append(
      w.t(`record.rung.${number}.title`),
      el(
        "small",
        "",
        // A rung's line names one record's parent or log position on a
        // record's own ladder; here it names no record.
        number === 4
          ? w.t("record.rung.4.sub.none")
          : number === 5
            ? words.inclusionSub()
            : per[0]!.rungs[i]!.sub,
      ),
    );
    const pills = el("span", "td-pills");
    for (const state of STATUS_ORDER) {
      if (!by.has(state)) continue;
      const pill = el(
        "span",
        `td-pill ${PILL[state]}`,
        // Where the records differ, each status says for how many of them.
        heading.counted === true && by.size > 1
          ? `${state} ${by.get(state)!.length}`
          : state,
      );
      pill.dataset.status = state;
      pills.append(pill);
    }
    summary.append(
      el("span", "td-rn", String(number)),
      name,
      pills,
      el("span", "td-chev"),
    );
    row.append(summary);
    const body = el("div", "td-rb");
    for (const state of STATUS_ORDER) {
      const ids = by.get(state);
      if (ids === undefined) continue;
      const line = el("p", "td-count");
      line.dataset.status = state;
      line.append(el("b", "", state));
      // The witness rung is the checkpoint's: AAC's receipt results cover the whole checkpoint, not a record
      // (#1075), so it states the result once, with the receipt count in its note, and no "N of N records".
      if (number !== 7) line.append(" ", words.count(ids.length, n));
      if (number !== 7 && ids.length < n && ids.length <= MAX_NAMED)
        line.append(
          " · ",
          words.records(ids.map((id) => shortHex(id)).join(", ")),
        );
      body.append(line);
      // Each rung's own note (what was disclosed, why it was not checked),
      // once per distinct note, with the records it is about when it is not
      // every record of this status.
      const notes = new Map<string, string[]>();
      for (const record of per)
        if (record.rungs[i]!.status === state) {
          const note = record.rungs[i]!.note;
          if (note !== undefined) {
            const about = notes.get(note);
            if (about === undefined) notes.set(note, [record.capsuleId]);
            else about.push(record.capsuleId);
          }
        }
      for (const [note, about] of notes) {
        const said = el("p", "td-note", note === WITNESS_LINE ? "" : note);
        // The witness's name is a mention the page names once (#607), so the line's own nodes stand here.
        if (note === WITNESS_LINE && input.witnessLine !== undefined) {
          said.append(...Array.from(input.witnessLine.node.childNodes));
          said.dataset.witnessLine = input.witnessLine.answer;
        }
        said.dataset.rungNote = "";
        if (about.length < ids.length && about.length <= MAX_NAMED)
          said.append(
            " · ",
            words.records(about.map((id) => shortHex(id)).join(", ")),
          );
        body.append(said);
      }
    }
    body.append(...(heading.extra?.get(number) ?? []));
    body.append(
      el("p", "td-proves", w.t(`record.rung.${number}.proves.${input.voice}`)),
    );
    const check = el("div", "td-mono", w.t(`record.rung.${number}.check`));
    check.dataset.rungCheck = "";
    body.append(check);
    row.append(body);
    li.append(row);
    list.append(li);
  }
  card.append(list, footer(w));
  page.append(card);
  return page;
}

/** One `<h3>` of the section, numbered as v15 numbers them. */
function heading(n: number, text: string | Node): HTMLElement {
  const h = el("h3", "td-h");
  h.append(el("span", "td-n", String(n)), text);
  return h;
}

/**
 * The whole Technical details section as a report page draws it: heading, then
 * section 1 (the ladder), 2 (the records), 3 (a deal's terms) and 4 (about this
 * file).
 */
export function renderTechnicalDetails(
  input: PageLadderInput,
  w: Words,
  words: PageLadderWords,
  sections: TechnicalDetailsSections,
): HTMLElement {
  const root = el("div", "td");
  root.dataset.technicalDetails = "";

  root.append(heading(1, sections.ladderHeading));
  const ladderNode = renderLadderRows(input, w, words, {
    title: sections.ladderHeading,
    lede: sections.ladderLede,
    ...(sections.rungExtra === undefined
      ? {}
      : { extra: sections.rungExtra, counted: true }),
  });
  // v15 numbers the section with its heading above; the card's own title is that heading.
  ladderNode.querySelector(".l3-title")?.remove();
  root.append(ladderNode);
  if (sections.recheck !== undefined) {
    // v15 puts the one re-check line in the legend's box, under the status words.
    const line = el("p", "td-recheck");
    line.dataset.recheck = "";
    line.append(el("b", "", sections.recheck.label), " ");
    const code = el("code", "", sections.recheck.command);
    code.dataset.verifierHint = "";
    line.append(code);
    const foot = ladderNode.querySelector(".l3-foot");
    if (foot !== null) foot.append(line);
    else {
      const box = el("div", "td-leg");
      box.append(line);
      root.append(box);
    }
  }

  if (sections.recheckNodes !== undefined) {
    const box = el("div", "td-leg");
    box.dataset.recheck = "";
    box.append(...sections.recheckNodes);
    root.append(box);
  }

  root.append(heading(2, sections.recordsHeading));
  root.append(el("p", "td-lede", sections.recordsLede));
  root.append(sections.records);
  if (sections.recordsExtra !== undefined)
    root.append(...sections.recordsExtra);

  if (sections.terms !== undefined) {
    root.append(heading(3, sections.terms.heading));
    root.append(...sections.terms.nodes);
  }

  root.append(heading(4, sections.aboutHeading));
  const dl = el("dl", "td-foot");
  dl.dataset.about = "";
  for (const [label, value] of sections.about) {
    const dt = el("dt", "");
    dt.append(label);
    dl.append(dt);
    const dd = el("dd");
    // A long hex value (a fingerprint, a digest) breaks anywhere; prose breaks only between words.
    if (typeof value === "string" && /^[0-9a-f]{40,}/u.test(value))
      dd.className = "td-hex";
    dd.append(value);
    dl.append(dd);
  }
  root.append(dl);
  if (sections.closing !== undefined) root.append(sections.closing);
  return root;
}

/** The section's stylesheet: v15's, on the tokens the report page already declares. */
export const TECHNICAL_DETAILS_CSS = `
.td{margin:16px 0}
.td h3.td-h{font:700 12px/1.4 system-ui,-apple-system,"Segoe UI",sans-serif;text-transform:uppercase;letter-spacing:.06em;color:#8e8e93;margin:22px 0 6px}
.td-n{display:inline-grid;place-items:center;width:18px;height:18px;border-radius:50%;background:#1d1d1f;color:#fff;font-size:11px;margin-right:6px;vertical-align:1px}
.td-lede{font-size:13px;margin:0 0 6px}
.td .cv-td-ladder{margin:0}
.td .cv-td-ladder .l3-card{border:0;padding:0;background:none}
.td-rungs{list-style:none;margin:0;padding:0}
.td-rungs>li{border-top:1px solid var(--l3-line,#e8e8ed)}
.td-rungs>li:first-child{border-top:0}
.td-rung>summary,.td-rec>summary{cursor:pointer;list-style:none}
.td-rung>summary::-webkit-details-marker,.td-rec>summary::-webkit-details-marker{display:none}
.td-rung>summary{display:grid;grid-template-columns:28px minmax(0,1fr) auto 18px;gap:0 10px;align-items:center;padding:10px 0}
.td-rn{font:600 12px ui-monospace,Menlo,monospace;text-align:right;color:var(--l3-muted,#8e8e93)}
.td-t{font-size:15px;font-weight:500;line-height:1.3;overflow-wrap:break-word}
.td-t small{display:block;font-weight:400;font-size:13px;color:var(--l3-muted,#8e8e93)}
.td-pills{display:flex;gap:4px;flex-wrap:wrap;justify-content:flex-end}
.td-pill{font:600 11px/1 ui-monospace,Menlo,monospace;padding:4px 7px;border-radius:99px;white-space:nowrap;background:var(--l3-neutral-bg,#f5f5f7);color:var(--l3-muted,#8e8e93)}
.td-pill.pass{background:var(--l3-ok-bg,#eef8f0);color:var(--l3-ok,#1e7d3a)}
.td-pill.fail{background:var(--l3-bad-bg,#fdf1f0);color:var(--l3-bad,#c4271b)}
.td-pill.nc{background:var(--l3-caution-bg,#fff7e8);color:var(--l3-caution,#a05a00)}
.td-chev{width:9px;height:9px;border-right:2px solid var(--l3-muted,#8e8e93);border-bottom:2px solid var(--l3-muted,#8e8e93);transform:rotate(-45deg);transition:transform .15s;justify-self:end;margin-right:4px}
details[open]>summary .td-chev{transform:rotate(45deg)}
.td-rb{padding:0 0 12px 38px;font-size:14px}
.td-rb p{margin:4px 0}
.td-note{color:var(--l3-muted,#8e8e93)}
.td-mono{font:12px/1.5 ui-monospace,Menlo,monospace;background:var(--l3-sunken,#f5f5f7);border-radius:10px;padding:8px 10px;overflow-x:auto;white-space:pre-wrap;overflow-wrap:break-word}
.td-leg{font-size:13px;background:var(--l3-sunken,#f5f5f7);border-radius:12px;padding:10px 12px;margin-top:8px}
.td-leg p{margin:3px 0}
.td .cv-td-ladder .l3-foot{display:block;margin-top:8px;font-size:13px;color:var(--l3-muted,#6e6e73);background:var(--l3-sunken,#f5f5f7);border-radius:12px;padding:10px 12px}
.td .l3-foot p{margin:3px 0}
.td-recs [data-records=coverage]{list-style:none;margin:0;padding:0}
.td-recs [data-records=coverage]>li{border-top:1px solid var(--l3-line,#e8e8ed)}
.td-rec>summary{display:grid;grid-template-columns:minmax(0,1.6fr) minmax(0,1fr) 18px;gap:0 8px;align-items:center;padding:9px 0;font-size:14px}
.td-rec .td-cov{font-size:12px}
.td-rec>summary>:first-child>code,.td-rec .td-dot{white-space:nowrap}
.td-foot{display:grid;grid-template-columns:auto minmax(0,1fr);gap:3px 14px;font-size:13px;background:var(--l3-sunken,#f5f5f7);border-radius:12px;padding:12px 14px;margin:0}
.td-foot dt{color:var(--l3-muted,#8e8e93)}
.td-foot dd{margin:0;overflow-wrap:break-word}.td-foot code,.td-foot dd.td-hex{overflow-wrap:anywhere}
/* The report chrome sets word-break:break-all on its own dd and code rules; prose here breaks between words, hex anywhere. */
html [data-technical-details] .td-foot dd,html [data-technical-details] .td-mono{word-break:normal;overflow-wrap:break-word}html [data-technical-details] .td-foot dd.td-hex,html [data-technical-details] .td-foot code{word-break:break-all;overflow-wrap:anywhere}
/* An opened record's labels are v15's .anat .k on every page, over the report's own heading and list styles (#1141). */
html [data-technical-details] .cv-record-body :is(h4,h5){font-size:11px;font-weight:400;color:#8e8e93;text-transform:uppercase;letter-spacing:.05em;margin:10px 0 2px;border:0;padding:0}
html [data-technical-details] .cv-record-body dd{margin-inline-start:0}
/* Its Provenance list, capsule JSON fields and disclosed body are v15's .mono blocks on every page; a list is one column on a phone and text wraps, so nothing scrolls sideways. */
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields){display:grid;grid-template-columns:fit-content(40%) minmax(0,1fr);gap:0 14px}
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields,pre:not([class])){margin:0;padding:8px 10px;border-radius:10px;font:12px/1.5 ui-monospace,"SF Mono",Menlo,monospace;background-color:#f5f5f7;background-color:light-dark(#f5f5f7,#2c353e);color:#1d1d1f;color:light-dark(#1d1d1f,#dee3e7)}
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields) :is(dt,dd){margin:0;font:inherit;word-break:normal;overflow-wrap:anywhere}
/* The JSON block's scroll cue covers with this block's colour (record-content.ts). */
html [data-technical-details] .cv-record-body .cv-content>pre:not([class]){--cvc-more-bg:#f5f5f7}
@supports (color: light-dark(#000, #fff)){html [data-technical-details] .cv-record-body .cv-content>pre:not([class]){--cvc-more-bg:light-dark(#f5f5f7,#2c353e)}}
/* The envelope's protected header rows draw the same on every report: two columns, one on a phone (#1157). */
html [data-technical-details] .cv-record-body dl.l3-kv{display:grid;grid-template-columns:max-content minmax(0,1fr);gap:2px 12px;font-size:12px}
html [data-technical-details] .cv-record-body dl.l3-kv :is(dt,dd){margin:0;color:inherit;font:inherit;word-break:normal;overflow-wrap:anywhere}
/* One seal status colour on every report, in a record's summary row and its Provenance (#1216). */
html [data-technical-details][data-technical-details] .seal-checkpointed{color:#2e7d5b;color:light-dark(#2e7d5b,#7fd8a2)}
html [data-technical-details][data-technical-details] :is(.seal-uncheckpointed,.seal-membership_invalid){color:#b5462f;color:light-dark(#b5462f,#ff9a92)}
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields) :is(dt,dd:not([data-seal])){color:#1d1d1f;color:light-dark(#1d1d1f,#dee3e7)}
@media (max-width:40rem){html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields){grid-template-columns:minmax(0,1fr)}html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields)>dt:not([data-seal]){color:#8e8e93;color:light-dark(#8e8e93,#c2cad1)}html [data-technical-details] .cv-record-body dl.l3-kv{grid-template-columns:minmax(0,1fr)}html [data-technical-details] .cv-record-body dl.l3-kv>dt{color:var(--l3-muted)}}
@media (max-width:520px){.td-rb{padding-left:0}.td-pills{flex-direction:column;align-items:flex-end}.td-foot{grid-template-columns:minmax(0,1fr)}.td-foot dd{margin-bottom:6px}.td-rec>summary{grid-template-columns:minmax(0,1fr) 18px}.td-rec>summary:has(>:nth-child(4))>:nth-child(2){display:none}.td-rec>summary:not(:has(>:nth-child(4))){row-gap:2px}.td-rec>summary:not(:has(>:nth-child(4)))>.td-cov{grid-column:1;grid-row:2;font-size:12px}.td-rec>summary:not(:has(>:nth-child(4)))>.td-chev{grid-column:2;grid-row:1/3}}
`;
