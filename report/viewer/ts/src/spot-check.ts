// SPDX-License-Identifier: BSD-3-Clause
import { modelText } from "./report-marks.js";
import {
  parseJudgeProbabilities,
  type ConversationTranscript,
  type ReportState,
} from "@action-state-group/agent-action-capsule";
import type { Words } from "./contract-report-wording.js";
import { tagSource } from "./report-legend.js";
import {
  judgeNote,
  isJudgeLine,
  conversationRecordBar,
  recordAddress,
  renderChat,
  wordPill,
  type Worded,
} from "./report-levels.js";

/**
 * Spot check, side by side (Terms Pack canvas: Outcomes frame 3, EU AI Act
 * frame 10). One card per conversation, always three columns, read-only; the
 * conversation is drawn once, in the first column, and each rule that has a
 * claim is one row of the other two:
 *
 *   what happened     the conversation, who said what and each tool call
 *   the criterion     the rule as the judge was given it (the sealed
 *                     `clause_claim`)
 *   the verdict, why  the verdict, the judge's words, the judge pin and
 *                     confidence
 *
 * Drawn only from what the verified bundle carries. Three things the canvas
 * shows are not in what the bundle's Result reader returns -- who produced
 * each turn, the "met when / not evaluable when" lines, and the blind
 * adjudication -- and the card says so in locked lines instead of drawing a
 * stand-in (capsule-viewer#184 names each producer gap).
 *
 * The card is a level-2 toggle, so it holds no other toggle: depth L1 leaves
 * it closed and depth L2 opens it with the rest of the conversation. On a
 * page that runs no script its conversation becomes a link to the core's
 * record (`linkConversations`), so the page keeps each conversation once.
 */

/** One rule of the conversation, as the two cards already read it. */
export interface SpotCheckRule {
  /** The rule's name as the page's own rows print it. */
  readonly name: string;
  /** The rule's id, for `data-spot-rule`. */
  readonly ref: string;
  /** The verdict as the card words it, and the sealed verdict it comes from. */
  readonly worded: Worded;
  readonly verdict: string;
  /** The verdict the judge's probability is read for (a claim's own). */
  readonly drawnVerdict: string;
  /** The rule's wording as the page reads it from the sealed reports. */
  readonly wording: {
    readonly text: string;
    readonly source: "sealed" | "unstated" | "mixed";
  };
  readonly rationale?: string | undefined;
  /** The card's model object holding `rationale` (and the rule's `wording` object): the values name them (#533). */
  readonly rationaleFrom?: object | undefined;
  /** Why there is no rationale, said by the card that knows the report's state. */
  readonly noNote: string;
  readonly judgePinDigest?: string | undefined;
  readonly reportState?: ReportState | undefined;
  /** The claim was judged on text this copy withholds (case-text-withheld.ts): a wording no report states is in reports this copy does not carry (#889). */
  readonly wordingWithheld?: boolean;
  /** A rule the verifier recomputed: no judge, so no judge wording or notes (#1353). */
  readonly recomputed?: boolean;
}

export interface SpotCheck {
  readonly transcript: ConversationTranscript;
  readonly caseRecord?: string | undefined;
  /** The case record this copy withholds the contents of, when no report names one (`renderChat`). */
  readonly withheldCaseRecord?: string | undefined;
  readonly rules: readonly SpotCheckRule[];
  /**
   * The card draws no separate conversation block (a case-set page), so the
   * first column carries the link to the conversation's record in the
   * records section that block would have carried.
   */
  readonly recordLink?: boolean | undefined;
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const value = document.createElement(tag);
  value.className = className;
  if (text !== undefined) value.textContent = text;
  return value;
}

function cell(kind: string, heading: string, rule?: string): HTMLElement {
  const col = el("div", `sc-col sc-${kind}`);
  col.dataset.column = kind;
  if (rule !== undefined) col.dataset.spotRule = rule;
  col.append(el("h5", "sc-h", heading));
  return col;
}

function happened(s: SpotCheck, w: Words): HTMLElement {
  const turns = s.transcript.turns;
  const shown =
    s.transcript.state === "verified" || s.transcript.state === "cited";
  const calls = turns?.reduce((n, t) => n + t.toolCalls.length, 0) ?? 0;
  const col = cell(
    "happened",
    shown && turns !== undefined
      ? w.t("spot.col.happened.counted", {
          turns: w.p("spot.turns", turns.length, { n: String(turns.length) }),
          calls: w.p("chat.calls", calls, { n: String(calls) }),
        })
      : w.t("spot.col.happened"),
  );
  col.style.setProperty("--span", String(s.rules.length));
  const bar = () =>
    s.recordLink === true ? conversationRecordBar(s.transcript, w) : undefined;
  const top = bar();
  if (top !== undefined) col.append(top);
  col.append(renderChat(s.transcript, s.caseRecord, w, s.withheldCaseRecord));
  const bottom = bar();
  if (bottom !== undefined) col.append(bottom);
  if (shown) {
    const record = s.transcript.transcriptRecordId;
    if (record !== undefined) {
      // a page that runs no script keeps the conversation once, in the
      // core's records section: this link replaces the chat there
      col.dataset.record = record;
      const link = el("a", "chat-static", w.t("chat.read"));
      link.setAttribute("href", `#${recordAddress(record)}`);
      link.hidden = true;
      col.append(link);
    }
  }
  return col;
}

function criterion(
  r: SpotCheckRule,
  w: Words,
  first: boolean,
  allWithheld: boolean,
): HTMLElement {
  const col = cell("criterion", w.t("spot.col.criterion"), r.ref);
  col.append(el("div", "sc-name", r.name));
  const term = el("div", "sc-box");
  term.dataset.wording = r.wording.source;
  if (r.wording.source === "sealed") {
    // The label says what every rule's box on the card is, so the card's
    // first box carries it (#1281).
    if (first)
      term.append(tagSource(el("div", "sc-k", w.t("spot.term")), "pack"));
    term.append(
      el("blockquote", "sc-q", modelText(w, r.wording, "text", r.wording.text)),
    );
  } else if (!allWithheld && r.recomputed !== true)
    term.append(
      el(
        "p",
        "sc-gap",
        w.t(
          r.wording.source === "mixed"
            ? "spot.term.mixed"
            : r.wordingWithheld === true
              ? "spot.term.withheld"
              : "spot.term.unstated",
        ),
      ),
    );
  col.append(term);
  return col;
}

/**
 * Whether the text under the label is the page's own summary of a Jev line
 * (`judge.note.sure`), which is not the judge's words (actionstate#3220).
 */
function summed(r: SpotCheckRule, w: Words): boolean {
  if (r.rationale === undefined || !isJudgeLine(r.rationale)) return false;
  if (r.judgePinDigest !== undefined && w.mockPins?.has(r.judgePinDigest))
    return false;
  if (!/^jev choice:/u.test(r.rationale)) return true;
  const p = parseJudgeProbabilities(r.rationale).probabilities ?? {};
  return Object.hasOwn(p, r.drawnVerdict);
}

function verdictCell(r: SpotCheckRule, w: Words): HTMLElement {
  const col = cell("verdict", w.t("spot.col.verdict"), r.ref);
  const head = el("div", `sc-box sc-v ${r.worded.tone}`);
  head.append(wordPill(r.worded, r.verdict));
  if (r.rationale !== undefined) {
    // A recomputed rule's reason is the verifier's, not a judge's words (#1353).
    if (r.recomputed !== true)
      head.append(
        tagSource(
          el(
            "div",
            "sc-k",
            w.t(summed(r, w) ? "spot.says.confidence" : "spot.says"),
          ),
          "pack",
        ),
      );
    head.append(
      el(
        "p",
        "sc-q",
        judgeNote(r.rationale, r.drawnVerdict, w, r.rationaleFrom),
      ),
    );
  } else if (r.noNote !== "") head.append(el("p", "sc-gap", r.noNote));
  col.append(head);
  // A mock judge's confidence is not a reading either (#1353).
  const parsed =
    r.rationale === undefined ||
    (r.judgePinDigest !== undefined && w.mockPins?.has(r.judgePinDigest))
      ? {}
      : parseJudgeProbabilities(r.rationale);
  // The judge pin's digest is not drawn here: a digest is printed only in the
  // trust section's "Judged by" row and the proofs below it (#594, V5).
  const facts: HTMLElement[] = [];
  if (parsed.confidence !== undefined)
    // Parsed out of the judge's words, not a stored field: pack words.
    facts.push(
      tagSource(
        el(
          "span",
          "",
          w.t("spot.confidence", {
            c:
              r.rationaleFrom === undefined
                ? parsed.confidence.toFixed(2)
                : modelText(
                    w,
                    r.rationaleFrom,
                    "rationale",
                    parsed.confidence.toFixed(2),
                    "judgeconfidence",
                  ),
          }),
        ),
        "pack",
      ),
    );
  if (facts.length > 0) {
    const line = el("p", "sc-facts");
    facts.forEach((fact, i) =>
      line.append(...(i > 0 ? [" · ", fact] : [fact])),
    );
    line.dataset.judge = "";
    col.append(line);
  }
  return col;
}

/**
 * Whether a case has nothing for its card to draw: no conversation (not
 * carried, no case record named, none withheld), no rule's wording stated
 * (none withheld or mixed) and no judge note, the judge's reports simply not
 * carried. The card then says so in one line (`spot.empty`), not once under
 * each of its parts (#1281). Any other absence keeps its own line, which says
 * why.
 */
export function spotCheckEmpty(s: SpotCheck): boolean {
  return (
    s.transcript.state === "absent" &&
    s.caseRecord === undefined &&
    s.withheldCaseRecord === undefined &&
    s.rules.every(
      (r) =>
        r.wording.source === "unstated" &&
        r.wordingWithheld !== true &&
        r.rationale === undefined &&
        (r.reportState === undefined ||
          r.reportState === "not_carried" ||
          r.reportState === "disclosed"),
    )
  );
}

/**
 * What no card shows, said once above the cards (#1281): who produced each
 * message, when a rule counts as met, and whether a second, blind judge
 * checked the verdicts. The bundle never carries them, so no card does.
 */
export function spotCheckGaps(w: Words, regraded = false): HTMLElement {
  const gaps = el("div", "sc-gaps");
  gaps.dataset.spotGaps = "";
  gaps.append(el("p", "sc-gap", w.t("spot.gap.produced")));
  // The EU page defines "met" itself, and a line about what the cards leave out tells its reader nothing (actionstate#3614).
  if (w.grouping !== "groups")
    gaps.append(el("p", "sc-gap", w.t("spot.gap.when")));
  // Said only where the page shows no re-grade: beside counted re-grades it
  // read as denying them (capsule-viewer#1346).
  if (!regraded) gaps.append(el("p", "sc-gap", w.t("spot.gap.adjudication")));
  return gaps;
}

/** Every judged rule these rows open has its wording withheld by this copy: said once for them all (#1332). */
export function allWordingWithheld(rules: readonly SpotCheckRule[]): boolean {
  const judged = rules.filter((r) => r.recomputed !== true);
  return (
    judged.length > 0 &&
    judged.every(
      (r) => r.wording.source === "unstated" && r.wordingWithheld === true,
    )
  );
}

/** The card: the conversation once, and one row of criterion and verdict per rule. */
export function spotCheckCard(s: SpotCheck, w: Words): HTMLElement {
  const card = el("article", "sc-card");
  card.dataset.spotCheck = "";
  const grid = el("div", "sc-grid");
  // Every rule this card opens has its wording withheld: say it once, above
  // the first box, not in each (capsule-viewer#1332).
  const allWithheld = allWordingWithheld(s.rules);
  if (allWithheld) {
    const line = el("p", "sc-gap", w.t("spot.term.withheld-all"));
    line.dataset.withheldAll = "";
    card.append(line);
  }
  grid.append(happened(s, w));
  s.rules.forEach((rule, index) => {
    const row = index + 1;
    const c = criterion(rule, w, index === 0, allWithheld);
    const v = verdictCell(rule, w);
    c.style.setProperty("--row", String(row));
    v.style.setProperty("--row", String(row));
    grid.append(c, v);
  });
  card.append(grid);
  return card;
}

/**
 * The spot check in place in a case's card, under its heading
 * (capsule-viewer#963: the card is the level-2 toggle, so the spot check is
 * not a toggle of its own). Undefined when no rule has a claim behind it.
 */
export function spotCheckToggle(
  s: SpotCheck,
  w: Words,
): HTMLElement | undefined {
  if (s.rules.length === 0) return undefined;
  const block = el("div", "sc-in-place");
  block.dataset.section = "spot-check";
  const body = el("div", "sc-body");
  body.append(spotCheckCard(s, w));
  block.append(el("h4", "sc-h", w.t("spot.toggle")), body);
  return block;
}
