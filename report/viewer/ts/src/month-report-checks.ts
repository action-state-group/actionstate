// SPDX-License-Identifier: Apache-2.0
/**
 * The month page's blind checks and case panel (actionstate#3655): the judge
 * against the person who graded without seeing its verdict, and one
 * conversation beside the rule checked in it. A grade, a rationale or a
 * transcript the report does not hold is said to be absent.
 */
import type { ConversationTranscript } from "@action-state-group/agent-action-capsule";
import type { ComplianceModel } from "./compliance.js";
import { monthWord } from "./month-report-wording.js";
import type { State } from "./month-report-rows.js";

/** One accepted re-grade pair: the judge's verdict and the person's, on one claim. */
export interface BlindPair {
  readonly claimId: string;
  readonly judge: string;
  readonly person?: string;
  readonly rater?: string;
  /** Why the pair is not compared, as the report's reading says it (compliance.ts `RegradePair`). */
  readonly uncompared?: string;
  /** False when only the producer says which report the judged claim rests on (a case set). */
  readonly checked?: boolean;
}

export function pairsOfObligations(
  model: ComplianceModel,
): readonly BlindPair[] {
  return model.statements.regrades?.pairs ?? [];
}

export interface PanelCheck {
  readonly claimId?: string;
  readonly rule: string;
  readonly tier: string;
  readonly state: State;
  readonly rationale?: string;
}

export interface PanelCase {
  readonly label: string;
  readonly day: string;
  readonly transcript?: ConversationTranscript;
  readonly checks: readonly PanelCheck[];
}

const decided = (v: string | undefined) => v === "met" || v === "not_met";

/** The four cells, in the order they are drawn: what the judge said, and whether the person agreed. */
const CELLS = [
  ["both-met", "met", "met"],
  ["stricter", "not_met", "met"],
  ["more-lenient", "met", "not_met"],
  ["both-not-met", "not_met", "not_met"],
] as const;

export function matrixOf(pairs: readonly BlindPair[]) {
  const compared = pairs.filter((p) => decided(p.judge) && decided(p.person));
  return {
    cells: CELLS.map(([key, judge, person]) => ({
      key,
      agree: judge === person,
      n: compared.filter((p) => p.judge === judge && p.person === person)
        .length,
    })),
    compared,
    agreed: compared.filter((p) => p.judge === p.person).length,
    notCompared: pairs.length - compared.length,
  };
}

/**
 * Why pairs are not compared, a sentence for each side, so none says of one
 * what is true of the other. The judge's two answers are named only where they
 * account for every pair it gave none on; "more" counts only pairs the sentence
 * before does not claim. A rating this copy cannot read is not the grader
 * giving no result.
 */
function notComparedLines(pairs: readonly BlindPair[]): readonly string[] {
  const left = pairs.filter((p) => !(decided(p.judge) && decided(p.person)));
  const lines: string[] = [];
  const say = (key: string, n: number) =>
    n === 1 ? monthWord(`${key}.one`) : monthWord(key, { n: String(n) });

  // A result that did not verify is not the judge giving no answer.
  // Whatever else holds it from comparison: a rating this copy cannot read
  // says nothing about the judge.
  const failed = (p: BlindPair) =>
    p.judge === "failed" || p.judge === "unsupported";
  const unverified = left.filter(failed);
  const rest = left.filter((p) => !failed(p));
  const judgeNone = rest.filter((p) => !decided(p.judge));
  const n = judgeNone.length;
  const undecided = judgeNone.filter((p) => p.judge === "not_evaluable").length;
  const scope = judgeNone.filter((p) => p.judge === "out_of_scope").length;
  if (undecided > 0 && scope > 0 && undecided + scope === n)
    lines.push(
      monthWord("blind.not-compared", {
        n: String(n),
        undecided: String(undecided),
        scope: String(scope),
      }),
    );
  else if (n > 0) lines.push(say("blind.not-compared.no-answer", n));

  const answered = rest.filter((p) => decided(p.judge));
  const graderNone = answered.filter((p) => p.person !== undefined).length;
  if (graderNone > 0)
    lines.push(
      say(
        lines.length > 0
          ? "blind.not-compared.grader-more"
          : "blind.not-compared.grader",
        graderNone,
      ),
    );
  const unread = answered.length - graderNone;
  if (unread > 0) lines.push(say("blind.not-compared.unread", unread));
  if (unverified.length > 0)
    lines.push(say("blind.not-compared.unverified", unverified.length));
  return lines;
}

function refusedLine(n: number): string | undefined {
  if (n === 0) return undefined;
  return n === 1
    ? monthWord("blind.refused.one")
    : monthWord("blind.refused", { n: String(n) });
}

function make<K extends keyof HTMLElementTagNameMap>(
  doc: Document,
  tag: K,
  className = "",
  ...kids: (Node | string | undefined)[]
): HTMLElementTagNameMap[K] {
  const e = doc.createElement(tag);
  if (className !== "") e.className = className;
  for (const kid of kids) if (kid !== undefined) e.append(kid);
  return e;
}

function button(doc: Document, text: string, act: () => void) {
  const b = make(doc, "button", "cv-month-link", text);
  b.type = "button";
  b.addEventListener("click", act);
  return b;
}

const said = (verdict: string | undefined): string =>
  verdict === "met"
    ? monthWord("state.met")
    : verdict === "not_met"
      ? monthWord("state.not-met")
      : monthWord("blind.no-grade");

function transcriptOf(
  doc: Document,
  transcript: ConversationTranscript | undefined,
): HTMLElement {
  const box = make(doc, "div", "cv-month-turns");
  const state = transcript?.state ?? "absent";
  if (state === "mismatch") {
    box.append(make(doc, "p", "", monthWord("case.mismatch")));
    return box;
  }
  if (state === "absent" || transcript?.turns === undefined) {
    box.append(make(doc, "p", "", monthWord("case.no-text")));
    return box;
  }
  if (state === "cited")
    box.append(make(doc, "p", "", monthWord("case.cited")));
  for (const turn of transcript.turns) {
    const line = make(doc, "div", "", make(doc, "small", "", turn.role));
    if (turn.content !== undefined && turn.content !== "")
      line.append(make(doc, "p", "", turn.content));
    for (const call of turn.toolCalls)
      line.append(make(doc, "code", "", `${call.name} ${call.arguments}`));
    box.append(line);
  }
  return box;
}

/** One conversation: a rule picked from those checked in it, its grades, and what was said. */
export function renderCasePanel(
  doc: Document,
  entry: PanelCase,
  pairs: readonly BlindPair[],
  onBack: () => void,
  claimId?: string,
  /** The checks the reader came for (the calendar's picked group): listed first. */
  focus: (check: PanelCheck) => boolean = () => false,
): HTMLElement {
  const root = make(doc, "div", "cv-month-case");
  const tools = make(
    doc,
    "div",
    "cv-month-counts",
    button(doc, monthWord("case.back"), onBack),
    make(doc, "b", "", entry.label),
    make(doc, "span", "", entry.day),
  );
  // The checks not met first: they are what a reader opens a conversation for.
  const checks = [...entry.checks].sort(
    (a, b) =>
      Number(focus(b)) - Number(focus(a)) ||
      Number(b.state === "not-met") - Number(a.state === "not-met"),
  );
  const menu = make(doc, "select");
  menu.setAttribute("aria-label", monthWord("case.rule"));
  for (const check of checks)
    menu.append(
      make(
        doc,
        "option",
        "",
        `${monthWord(`state.${check.state}`)} · ${check.rule}`,
      ),
    );
  const decision = make(doc, "div", "cv-month-decision");
  const show = () => {
    const check = checks[menu.selectedIndex];
    if (check === undefined) return decision.replaceChildren();
    const reviews = pairs.filter(
      (p) => check.claimId !== undefined && p.claimId === check.claimId,
    );
    decision.replaceChildren(
      // A rule with no claim has no tier to name.
      ...(check.tier === "judged" || check.tier === "recomputed"
        ? [make(doc, "small", "", monthWord(`tier.${check.tier}`))]
        : []),
      make(doc, "h3", "", check.rule),
      make(doc, "strong", "", monthWord(`state.${check.state}`)),
      ...reviews.map((p) =>
        make(
          doc,
          "p",
          "cv-month-opinion",
          [
            `${monthWord("blind.judge")}: ${said(p.judge)}`,
            `${monthWord("blind.person")}: ${said(p.person)}`,
            p.rater,
          ]
            .filter((part) => part !== undefined)
            .join(" · "),
        ),
      ),
      make(doc, "p", "", check.rationale ?? monthWord("case.no-reason")),
    );
  };
  menu.addEventListener("change", show);
  const at = checks.findIndex((c) => c.claimId === claimId);
  if (claimId !== undefined && at >= 0) menu.selectedIndex = at;
  show();
  root.append(
    tools,
    menu,
    make(
      doc,
      "div",
      "cv-month-split",
      decision,
      transcriptOf(doc, entry.transcript),
    ),
  );
  return root;
}

/** The blind-check matrix and each compared pair, which opens its conversation. */
export function renderBlindChecks(
  doc: Document,
  pairs: readonly BlindPair[],
  cases: readonly PanelCase[],
  /** Pairs the report states that do not check against its records: counted, never drawn. */
  refused = 0,
  /** The report's `x-human-regrades` state: absent when it states none. */
  state?: string,
): HTMLElement {
  const root = make(
    doc,
    "section",
    "cv-month-blind-checks",
    make(doc, "h2", "", monthWord("blind.title")),
  );
  if (pairs.length === 0 && refused === 0) {
    // "None sealed" only where the report says so: no statement is not one,
    // and a week rated and awaiting its summary has sealed ratings and no
    // pairs yet (#1004).
    const key =
      state === undefined
        ? "blind.not-stated"
        : state === "none" || state === "sampled_none_rated"
          ? "blind.none"
          : "blind.not-counted";
    root.append(make(doc, "p", "", monthWord(key)));
    return root;
  }
  const matrix = matrixOf(pairs);
  if (matrix.compared.length > 0) {
    root.append(
      make(
        doc,
        "div",
        "cv-month-matrix",
        ...matrix.cells.map((cell) =>
          make(
            doc,
            "div",
            cell.agree ? "agree" : "differ",
            make(doc, "strong", "", String(cell.n)),
            monthWord(`blind.${cell.key}`),
          ),
        ),
      ),
      make(
        doc,
        "p",
        "cv-month-headline",
        monthWord("blind.agreed", {
          agreed: String(matrix.agreed),
          n: String(matrix.compared.length),
        }),
      ),
    );
    const raters = [...new Set(matrix.compared.flatMap((p) => p.rater ?? []))];
    if (raters.length > 0)
      root.append(
        make(
          doc,
          "p",
          "",
          monthWord("blind.raters", { names: raters.join(" / ") }),
        ),
      );
  }
  for (const line of [...notComparedLines(pairs), refusedLine(refused)])
    if (line !== undefined) root.append(make(doc, "p", "", line));
  if (matrix.compared.length === 0) return root;
  // Counts over a pair only the producer links to its report are the
  // producer's statement (#1193).
  if (matrix.compared.some((p) => p.checked === false))
    root.append(make(doc, "p", "", monthWord("blind.stated")));

  const slot = make(doc, "div");
  const list = make(doc, "ul");
  // Disagreements first.
  for (const pair of [...matrix.compared].sort(
    (a, b) => Number(a.judge === a.person) - Number(b.judge === b.person),
  )) {
    const entry = cases.find((c) =>
      c.checks.some((k) => k.claimId === pair.claimId),
    );
    const check = entry?.checks.find((k) => k.claimId === pair.claimId);
    const line = [
      check?.rule,
      `${monthWord("blind.judge")}: ${said(pair.judge)}`,
      `${monthWord("blind.person")}: ${said(pair.person)}`,
      monthWord(
        pair.judge === pair.person ? "blind.pair.agreed" : "blind.pair.differs",
      ),
    ]
      .filter((part) => part !== undefined)
      .join(" · ");
    const item = make(doc, "li");
    if (entry === undefined) item.append(line);
    else {
      const open = button(doc, entry.label, () => {
        slot.replaceChildren(
          renderCasePanel(
            doc,
            entry,
            pairs,
            () => {
              slot.replaceChildren();
              open.focus();
            },
            pair.claimId,
          ),
        );
      });
      item.append(open, ` ${line}`);
    }
    list.append(item);
  }
  root.append(
    make(
      doc,
      "details",
      "",
      make(doc, "summary", "", monthWord("blind.list")),
      list,
      slot,
    ),
  );
  return root;
}
