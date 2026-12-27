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
  rungCheck,
  el,
  footer,
  ladder,
  shortHex,
  mldsaName,
  rung3Words,
  STATUS_ORDER,
  withWitnessLine,
  WITNESS_LINE,
  type PageLadderInput,
  type PageLadderWords,
  type RungStatus,
} from "./record-page.js";
import { dom, rungEnd, rungRow } from "./technical-details-tree.js";

export {
  TECHNICAL_DETAILS_CSS,
  TECHNICAL_DETAILS_REPORT_CSS,
  layoutCheckedOverview,
  layoutLadderOverview,
} from "./technical-details-tree.js";

/** The full section's own parts. */
export interface TechnicalDetailsSections {
  readonly ladderHeading: string;
  readonly ladderLede: string;
  readonly recordsHeading: string;
  readonly recordsLede: string;
  /** The core's records list, from `renderRecordsList`. */
  readonly records: HTMLElement;
  /** What a record's envelope and capsule parts are, said once above the records (#1281); their rows then show values only. */
  readonly recordsNote?: HTMLElement;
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
  /** The failed check for a part of the report that cannot be read, and its reasons (#3541). */
  readonly unreadableNodes?: readonly Node[];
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

/** The signed records by signature algorithm, in the order first met: an ML-DSA name, or undefined for Ed25519. */
function algorithms(input: PageLadderInput): [string | undefined, string[]][] {
  const by = new Map<string | undefined, string[]>();
  for (const id of input.capsuleIds) {
    const record = input.context.recordIndex.get(id) as
      | { signature?: unknown }
      | undefined;
    if (typeof record?.signature !== "string") continue;
    const name = mldsaName(record.signature);
    const ids = by.get(name);
    if (ids === undefined) by.set(name, [id]);
    else ids.push(id);
  }
  return [...by];
}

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
  const signed = algorithms(input);
  const statusOf = (id: string, i: number): RungStatus | undefined =>
    per.find((record) => record.capsuleId === id)?.rungs[i]!.status;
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
    const pills = STATUS_ORDER.filter((state) => by.has(state)).map(
      (state) =>
        [
          state,
          // Where the records differ, each status says for how many of them.
          heading.counted === true && by.size > 1
            ? `${state} ${by.get(state)!.length}`
            : state,
        ] as const,
    );
    const body: Node[] = [];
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
      body.push(line);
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
      const lines = [...notes.keys()];
      for (const [note, about] of notes) {
        // Row 9's counts differ by record and end the same way: the sentence after the count is said once (#3754).
        const end = number === 9 ? note.indexOf(". ") + 1 : 0;
        const again =
          end > 0 &&
          lines
            .slice(lines.indexOf(note) + 1)
            .some((later) => later.endsWith(note.slice(end)));
        const said = el(
          "p",
          "td-note",
          note === WITNESS_LINE ? "" : again ? note.slice(0, end) : note,
        );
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
        body.push(said);
      }
    }
    body.push(...(heading.extra?.get(number) ?? []));
    if (number === 3 && signed.some(([name]) => name !== undefined)) {
      // A line per algorithm present, each with its own count and words: one
      // algorithm's words are false of another's records (actionstate#2566).
      for (const [name, ids] of signed) {
        const said = rung3Words(w, input.voice, name);
        const count = el("p", "td-count");
        count.dataset.algorithm = name ?? "Ed25519";
        const passed = ids.filter((id) => statusOf(id, i) === "PASS").length;
        count.append(
          el("b", "", name ?? "Ed25519"),
          ` PASS ${words.count(passed, ids.length)}`,
        );
        body.push(count, el("p", "td-proves", said.proves));
        if (said.check.command !== undefined) {
          const command = el("div", "td-mono", said.check.command);
          command.dataset.rungCheck = "";
          body.push(command);
        }
        if (said.check.note !== undefined) {
          const note = el("p", "td-note", said.check.note);
          note.dataset.rungCheckNote = "";
          body.push(note);
        }
      }
    } else
      body.push(
        ...rungEnd(
          dom,
          (key) => w.t(key),
          number,
          input.voice,
          // Nothing to ask for where every record that cites one found it (#3457).
          number === 9 && !by.has("NOT_CHECKED") ? {} : rungCheck(w, number),
          by.size === 1 && by.has("PASS"),
        ),
      );
    list.append(
      rungRow(dom, {
        number,
        statuses: [...by.keys()],
        open: heading.open === true,
        title: w.t(`record.rung.${number}.title`),
        // A rung's line names one record's parent or log position on a
        // record's own ladder; here it names no record.
        sub:
          number === 4
            ? w.t("record.rung.4.sub.none")
            : number === 5
              ? words.inclusionSub()
              : number === 3 && signed.some(([name]) => name !== undefined)
                ? signed
                    .map(
                      ([name, ids]) =>
                        `${rung3Words(w, input.voice, name).sub} (${ids.length})`,
                    )
                    .join(" · ")
                : per[0]!.rungs[i]!.sub,
        pills,
        body,
      }),
    );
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

  // Numbered as they are drawn, so a page without terms does not skip from 2 to 4 (#1454).
  let section = 0;
  root.append(heading(++section, sections.ladderHeading));
  const ladderNode = renderLadderRows(input, w, words, {
    title: sections.ladderHeading,
    lede: sections.ladderLede,
    ...(sections.rungExtra === undefined
      ? {}
      : { extra: sections.rungExtra, counted: true }),
  });
  // The anatomy said once above the records names Ed25519: say the signature
  // part once for each algorithm the records use.
  const signed = algorithms(input);
  const anatomy = sections.recordsNote?.querySelector<HTMLElement>(
    '[data-l3="anatomy-signature"]',
  );
  if (anatomy && signed.some(([name]) => name !== undefined))
    anatomy.replaceWith(
      ...signed.map(([name]) =>
        el("p", "l3-note", rung3Words(w, input.voice, name).anatomy),
      ),
    );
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

  if (sections.unreadableNodes !== undefined) {
    const box = el("div", "td-leg");
    box.append(...sections.unreadableNodes);
    root.append(box);
  }

  if (sections.recheckNodes !== undefined) {
    const box = el("div", "td-leg");
    box.dataset.recheck = "";
    box.append(...sections.recheckNodes);
    root.append(box);
  }

  root.append(heading(++section, sections.recordsHeading));
  root.append(el("p", "td-lede", sections.recordsLede));
  if (sections.recordsNote !== undefined) root.append(sections.recordsNote);
  root.append(sections.records);
  if (sections.recordsExtra !== undefined)
    root.append(...sections.recordsExtra);

  if (sections.terms !== undefined) {
    root.append(heading(++section, sections.terms.heading));
    root.append(...sections.terms.nodes);
  }

  root.append(heading(++section, sections.aboutHeading));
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
  if (sections.closing !== undefined) {
    sections.closing.dataset.closing = "";
    root.append(sections.closing);
  }
  return root;
}
