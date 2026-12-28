import type { SpecApproval } from "./report-provenance.js";
// SPDX-License-Identifier: Apache-2.0
/**
 * The month page (actionstate#3655): the header, tiles, limits, counts and
 * rule list both reports share, with the page as it was kept in a closed
 * "Full record" fold. It draws from facts its caller read
 * (month-report-rows.ts); a fact no record holds is left out or shown absent.
 */

import {
  inForce,
  ruleCounts,
  STATES,
  total,
  wholeLater,
  wholeUnchecked,
  type Counts,
  type Group,
  type Period,
  type Rule,
  type State,
} from "./month-report-rows.js";
import { monthWord } from "./month-report-wording.js";
import { firstScreenWord } from "./first-screen-wording.js";
import type { WitnessStatus } from "./report-provenance.js";

export { MONTH_REPORT_CSS } from "./month-report-styles.js";

/** The report's own checks, with the failed and unrun ones named. */
export interface ReportChecks {
  readonly passed: number;
  readonly failed: number;
  readonly notChecked: number;
  readonly failedNames: readonly string[];
  readonly notRunNames: readonly string[];
  /** Ran, but hold only against a checkpoint the page could not authenticate. */
  readonly unanchoredNames?: readonly string[];
  /** Passed for only some of what they cover. */
  readonly partialNames?: readonly string[];
}

export interface MonthReportModel {
  readonly title: string;
  readonly period: Period;
  /** Obligations cite articles and count requirements; rules do not. */
  readonly kind: "obligations" | "rules";
  /** `x-deployment`'s deployer, the producer's own statement. */
  readonly deployer?: string;
  readonly evaluation?: string;
  readonly frozenRules?: string;
  readonly judge?: string;
  /** `judge` rests in part on the producer's own `x-judge-pin`. */
  readonly judgeStated?: boolean;
  /** `x-spec-approval` of the judged claims; anything short of "approved" is said beside the judge. */
  readonly judgeApproval?: SpecApproval;
  readonly cases: number;
  readonly records: number;
  readonly checks?: ReportChecks;
  /** The page's own check of this file passed (the seal's state): without it nothing here says the records are unchanged. */
  readonly passed: boolean;
  /** The outside witness's receipt on this file, as the seal reads it (report-provenance.ts witnessStatus). */
  readonly witness: WitnessStatus;
  /** The sentence that nobody but the record holder stands behind the file (#3440), in the first screen's words. */
  readonly alone?: string;
  /** "Mock judge:" and its like, where every counted judged verdict is a placeholder's. */
  readonly qualifier?: string;
  readonly groups: readonly Group[];
}

type Child = Node | string | undefined;

function make(
  doc: Document,
  tag: string,
  className: string,
  ...children: Child[]
): HTMLElement {
  const node = doc.createElement(tag);
  if (className !== "") node.className = className;
  node.append(...children.filter((c): c is Node | string => c !== undefined));
  return node;
}

/** The order the count line reads in. */
const COUNT_ORDER: readonly State[] = [
  "met",
  "not-met",
  "undecided",
  "unchecked",
  "unverified",
  "out-of-scope",
  "later",
];

function countLine(
  doc: Document,
  model: MonthReportModel,
  counts: Counts,
): HTMLElement {
  const requirements = model.groups
    .flatMap((g) => g.rules)
    .filter((rule) => !wholeLater(rule)).length;
  const line = make(
    doc,
    "div",
    "cv-month-counts",
    make(
      doc,
      "span",
      "",
      model.kind === "obligations"
        ? monthWord("count.in-force-requirements", {
            total: inForce(counts),
            requirements,
          })
        : monthWord("count.in-force", { total: inForce(counts) }),
    ),
  );
  for (const state of COUNT_ORDER) {
    const n = counts[state];
    if (n === 0) continue;
    const item = make(
      doc,
      "span",
      "",
      make(doc, "b", "", String(n)),
      " ",
      monthWord(state === "later" ? "state.later-count" : `state.${state}`),
    );
    item.dataset.state = state;
    line.append(item);
  }
  return line;
}

/** With four or more states in force, one short sentence (actionstate#3647). */
/** The judge's value, followed by what is short of a yes to its criteria. */
function approvalNoted(
  model: { readonly judgeApproval?: SpecApproval },
  judge: string | undefined,
): string | undefined {
  const approval = model.judgeApproval;

  if (approval === undefined || approval === "approved") return judge;
  const note = monthWord(`meta.judge.approval.${approval}`);
  // No one model to name (two judge pins) still says it.
  return judge === undefined ? note : `${judge}. ${note}`;
}

export function monthHeadline(counts: Counts): string | undefined {
  const present = STATES.filter((s) => s !== "later" && counts[s] > 0);
  if (present.length < 4) return undefined;
  return monthWord("headline", {
    total: inForce(counts),
    not_met: counts["not-met"],
    met: counts.met,
    none: inForce(counts) - counts["not-met"] - counts.met,
  });
}

/**
 * The limits every month page states. What is said of the outside witness
 * follows the file's receipt: nothing when this page verified one, and nothing
 * for a missing one where `alone` already says it.
 */
function limitsLine(model: MonthReportModel): string {
  const witness =
    model.witness === "absent"
      ? model.alone === undefined
        ? monthWord("limits.no-witness")
        : undefined
      : model.witness === "verified"
        ? undefined
        : firstScreenWord(
            `limit.witness.${model.witness === "invalid" ? "failed" : "not-run"}`,
          );
  const line = [
    ...(model.passed
      ? [monthWord("limits.unchanged"), monthWord("limits.not-confirmed")]
      : []),
    witness,
  ]
    .filter((part) => part !== undefined)
    .join(" · ");
  return line === "" || line.endsWith(".") ? line : `${line}.`;
}

/** The longer words for the short state names on the page, once, in sight. */
function stateLegend(doc: Document, counts: Counts): HTMLElement | undefined {
  const parts = (["undecided", "unchecked", "unverified"] as const)
    .filter((state) => counts[state] > 0)
    .map((state) => monthWord(`legend.${state}`));
  if (parts.length === 0) return undefined;
  return make(doc, "div", "cv-month-legend", parts.join(" · "));
}

function checkLines(
  doc: Document,
  checks: ReportChecks | undefined,
): HTMLElement | undefined {
  if (checks === undefined) return undefined;
  const all = checks.passed + checks.failed + checks.notChecked;
  const box = make(
    doc,
    "div",
    "cv-month-check",
    make(
      doc,
      "div",
      "",
      monthWord("check.passed", { passed: checks.passed, total: all }),
    ),
  );
  for (const [key, names] of [
    ["check.failed", checks.failedNames],
    ["check.not-run", checks.notRunNames],
    ["check.unanchored", checks.unanchoredNames ?? []],
    ["check.in-part", checks.partialNames ?? []],
  ] as const)
    if (names.length > 0)
      box.append(
        make(doc, "div", "", monthWord(key, { names: names.join(", ") })),
      );
  return box;
}

function tierLine(doc: Document, tier: string, counts: Counts): HTMLElement {
  const all = STATES.reduce((n, s) => n + counts[s], 0);
  const state = STATES.find((s) => counts[s] > 0) ?? "met";
  const n = counts[state];
  const figure = make(
    doc,
    "strong",
    "",
    state === "unchecked" && n === all && all > 1
      ? monthWord("row.all", { n })
      : monthWord("row.of", { n, total: all }),
  );
  figure.dataset.state = state;
  return make(
    doc,
    "span",
    "cv-month-tier",
    tier === "judged" || tier === "recomputed"
      ? make(doc, "small", "", monthWord(`tier.${tier}`))
      : undefined,
    figure,
    make(doc, "span", "", monthWord(`state.${state}`)),
  );
}

function ruleRow(doc: Document, rule: Rule, named: boolean): HTMLElement {
  const row = make(
    doc,
    "div",
    "cv-month-rule",
    named ? make(doc, "span", "", rule.label) : make(doc, "span", ""),
    ...rule.tiers.map((t) => tierLine(doc, t.tier, t.counts)),
  );
  row.dataset.rule = rule.id;
  return row;
}

/** The longest citation drawn as a chip; a longer one is cut to its article, or left to the fold. */
const CITE_MAX = 35;

export function shortCite(cite: string | undefined): string | undefined {
  if (cite === undefined || cite.length <= CITE_MAX) return cite;
  return /^Art \d+(\([0-9a-z]+\))*/.exec(cite)?.[0];
}

/** A group with a result of its own to show; the rest are listed by name only. */
function decided(group: Group): boolean {
  const c = total(group.rules);
  return c.met + c["not-met"] > 0;
}

function groupCard(doc: Document, group: Group): HTMLElement {
  const title =
    group.title || (group.rules.length === 1 ? group.rules[0]!.label : "");
  const cite = shortCite(group.cite);
  const card = make(
    doc,
    "section",
    "cv-month-card",
    cite === undefined ? undefined : make(doc, "span", "cv-month-chip", cite),
    " ",
    make(doc, "b", "", title),
    ...group.rules.map((rule) =>
      ruleRow(doc, rule, group.rules.length > 1 || rule.label !== title),
    ),
  );
  card.dataset.group = group.key;
  return card;
}

/** The requirements no card shows a result for, by citation, so none is hidden behind a fold. */
function heldList(
  doc: Document,
  groups: readonly Group[],
  key: "held.unchecked" | "held.later",
  test: (rule: Rule) => boolean,
): HTMLElement | undefined {
  const named = new Map<string, { title: string; count: number }>();
  let n = 0;
  for (const group of groups)
    for (const rule of group.rules.filter(test)) {
      n += 1;
      const name = shortCite(group.cite) ?? rule.label;
      const at = named.get(name);
      if (at === undefined)
        named.set(name, { title: group.title || rule.label, count: 1 });
      else at.count += 1;
    }
  if (n === 0) return undefined;
  const box = make(
    doc,
    "div",
    "cv-month-held",
    make(doc, "b", "", monthWord(key, { n })),
  );
  for (const [name, at] of named) {
    const chip = make(
      doc,
      "span",
      "cv-month-chip",
      at.count > 1
        ? `${name} ${monthWord("held.times", { n: at.count })}`
        : name,
    );
    chip.title = at.title;
    box.append(chip);
  }
  box.dataset.held = key;
  return box;
}

/**
 * The page. `full` is the report as it was drawn before; it moves into the
 * closed "Full record" fold, so nothing on it is lost.
 */
export function renderMonthReport(
  doc: Document,
  model: MonthReportModel,
  full?: Node,
): HTMLElement {
  const counts = total(model.groups.flatMap((g) => g.rules));
  const meta = make(doc, "div", "cv-month-meta");
  for (const [key, value] of [
    ["meta.evaluation", model.evaluation],
    ["meta.rules", model.frozenRules],
    [
      "meta.judge",
      approvalNoted(
        model,
        model.judge !== undefined && model.judgeStated === true
          ? monthWord("meta.judge.stated", { model: model.judge })
          : model.judge,
      ),
    ],
  ] as const)
    if (value !== undefined)
      meta.append(
        make(
          doc,
          "span",
          "",
          make(doc, "small", "", monthWord(key)),
          make(doc, "b", "", value),
        ),
      );
  const tiles = make(doc, "div", "cv-month-tiles");
  for (const [key, value] of [
    ["tile.cases", model.cases],
    ["tile.in-force", inForce(counts)],
    ["tile.not-met", counts["not-met"]],
    ["tile.records", model.records],
  ] as const)
    tiles.append(
      make(
        doc,
        "div",
        "",
        make(doc, "strong", "", String(value)),
        monthWord(key),
      ),
    );
  const headline = monthHeadline(counts);
  const root = make(
    doc,
    "div",
    "cv-month",
    make(
      doc,
      "header",
      "cv-month-card",
      make(
        doc,
        "div",
        "cv-month-head",
        make(doc, "h1", "", model.title),
        make(
          doc,
          "div",
          "cv-month-period",
          make(doc, "b", "", `${model.period.from} – ${model.period.to} UTC`),
          make(
            doc,
            "div",
            "",
            model.deployer === undefined
              ? monthWord("deployer.absent")
              : monthWord("deployer.stated", { name: model.deployer }),
          ),
        ),
      ),
      meta,
    ),
    model.qualifier === undefined
      ? undefined
      : make(doc, "p", "cv-month-headline", model.qualifier),
    tiles,
    limitsLine(model) === ""
      ? undefined
      : make(doc, "p", "cv-month-limits", limitsLine(model)),
    model.alone === undefined
      ? undefined
      : make(doc, "p", "cv-month-check", model.alone),
    checkLines(doc, model.checks),
    headline === undefined
      ? undefined
      : make(doc, "p", "cv-month-headline", headline),
    make(doc, "h2", "", monthWord(`rows.title.${model.kind}`)),
    countLine(doc, model, counts),
    stateLegend(doc, counts),
  );
  // Each rule is in exactly one place: a card, or the held list it wholly
  // belongs to. None is dropped. Cards with a result come first.
  for (const group of [...model.groups].sort(
    (a, b) => Number(decided(b)) - Number(decided(a)),
  )) {
    const rules = group.rules.filter(
      (rule) =>
        !wholeUnchecked(rule) &&
        !wholeLater(rule) &&
        STATES.some((s) => ruleCounts(rule)[s] > 0),
    );
    if (rules.length > 0) root.append(groupCard(doc, { ...group, rules }));
  }
  for (const list of [
    heldList(doc, model.groups, "held.unchecked", wholeUnchecked),
    heldList(doc, model.groups, "held.later", wholeLater),
  ])
    if (list !== undefined) root.append(list);
  if (full !== undefined) {
    const fold = make(
      doc,
      "details",
      "cv-month-full",
      make(doc, "summary", "", monthWord("full-record")),
      full,
    );
    fold.dataset.firstFold = "full";
    root.append(fold);
  }
  return root;
}
