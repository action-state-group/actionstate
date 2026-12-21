// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
/**
 * capsule-viewer#801: the measurement the PR body reports, per fixture and
 * per view, as a reader first sees the page (every drawer closed): the words
 * on the page and above its trust section, and how many times each
 * conversation is named; then with every drawer of the shown view opened,
 * the names again and how many cards each case has there (at most one). Run
 * with MEASURE_OUT=<file> to write the figures as JSON; without it the test
 * checks that every fixture renders and that no view draws a case's card
 * twice.
 */
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  CASES,
  audiencePack,
  inlinePack,
  sealed,
} from "./helpers/contract-report-cases.js";
import { FIXED_TRUST } from "./helpers/contract-report-page-vectors.js";

/** The text a reader sees with every drawer closed: no style, nothing hidden, a closed drawer only its summary. */
function visibleText(node: Node): string {
  if (node.nodeType === 3) return node.textContent ?? "";
  if (!(node instanceof HTMLElement)) return "";
  const tag = node.tagName;
  if (tag === "STYLE" || tag === "SCRIPT" || tag === "TEMPLATE") return "";
  if (node.hidden || node.getAttribute("aria-hidden") === "true") return "";
  const kids =
    tag === "DETAILS" && !(node as HTMLDetailsElement).open
      ? [...node.children].filter((c) => c.tagName === "SUMMARY")
      : [...node.childNodes];
  const inner = kids.map(visibleText).join("");
  return INLINE.has(tag) ? inner : ` ${inner} `;
}

/** Elements that do not break a line, so their text joins its neighbours'. */
const INLINE = new Set([
  "A",
  "ABBR",
  "B",
  "CODE",
  "EM",
  "I",
  "LABEL",
  "MARK",
  "SMALL",
  "SPAN",
  "STRONG",
  "SUB",
  "SUP",
  "TIME",
  "Q",
  "S",
  "U",
]);

const words = (text: string): number =>
  text.split(/\s+/u).filter((w) => /[\p{L}\p{N}]/u.test(w)).length;

/** Each conversation's name as the pages print it, "Conversation 29" or "Conversation 29, trial 1", counted. */
function names(text: string): Record<string, number> {
  const out: Record<string, number> = {};
  for (const m of text.matchAll(
    /\bConversation\s+(\d+)(?:\s*,\s*trial\s+(\d+))?/gu,
  )) {
    const key =
      m[2] === undefined
        ? `Conversation ${m[1]}`
        : `Conversation ${m[1]}, trial ${m[2]}`;
    out[key] = (out[key] ?? 0) + 1;
  }
  return out;
}

/**
 * capsule-viewer#1281: the share of the opened page that says again what it
 * already said. The page text is split into its leaf block elements (a
 * block with no block child, as `visibleText` sees them); a block of 8 or
 * more words whose whitespace-normalised, lower-cased text appeared in an
 * earlier block counts all its words as repeated. Share = repeated words /
 * all words in those blocks.
 */
export function repeatedShare(root: HTMLElement): {
  words: number;
  repeated: number;
  share: number;
} {
  const blocks: string[] = [];
  const walk = (node: Element): void => {
    const tag = node.tagName;
    if (tag === "STYLE" || tag === "SCRIPT" || tag === "TEMPLATE") return;
    if ((node as HTMLElement).hidden) return;
    if (node.getAttribute("aria-hidden") === "true") return;
    const kids =
      tag === "DETAILS" && !(node as HTMLDetailsElement).open
        ? [...node.children].filter((c) => c.tagName === "SUMMARY")
        : [...node.children];
    const nested = kids.filter((c) => !INLINE.has(c.tagName));
    if (nested.length === 0) {
      blocks.push(visibleText(node));
      return;
    }
    for (const kid of nested) walk(kid);
  };
  walk(root);
  const seen = new Set<string>();
  const times = new Map<string, number>();
  let total = 0;
  let repeated = 0;
  for (const block of blocks) {
    const n = words(block);
    total += n;
    if (n < 8) continue;
    const key = block.replace(/\s+/gu, " ").trim().toLowerCase();
    times.set(key, (times.get(key) ?? 0) + 1);
    if (seen.has(key)) repeated += n;
    else seen.add(key);
  }
  if (process.env.MEASURE_REPEATS !== undefined)
    writeFileSync(
      process.env.MEASURE_REPEATS,
      [...times]
        .filter(([, t]) => t > 1)
        .sort((a, b) => b[1] * words(b[0]) - a[1] * words(a[0]))
        .map(([k, t]) => `${t}x ${words(k)}w: ${k.slice(0, 140)}`)
        .join("\n"),
    );
  return { words: total, repeated, share: total === 0 ? 0 : repeated / total };
}

const figures: Record<string, unknown> = {};

/** Open every toggle, again and again, until none is left closed (as contract-report-golden.test.ts does). */
function openAll(root: HTMLElement): void {
  for (;;) {
    const closed = [
      ...root.querySelectorAll<HTMLDetailsElement>("details"),
    ].filter((d) => !d.open);
    if (closed.length === 0) return;
    for (const details of closed) {
      details.open = true;
      details.dispatchEvent(new Event("toggle"));
    }
  }
}

/** Shows a view as a reader does: checks its radio (none on a page with no switcher). */
function show(root: HTMLElement, view: string): boolean {
  const input = root.querySelector<HTMLInputElement>(
    `[data-viewset] [data-view-pick] input[value="${view}"]`,
  );
  if (input === null) return false;
  input.checked = true;
  input.dispatchEvent(new Event("change"));
  return true;
}

const VIEWS = ["all", "day", "contact", "obligation"];

async function measure(
  name: string,
  bundle: unknown,
  options: Record<string, unknown>,
): Promise<void> {
  for (const view of VIEWS) {
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, {
      trust: FIXED_TRUST,
      ...options,
    });
    if (!show(root, view) && view !== "all") continue;
    await measureShown(view === "all" ? name : `${name}#${view}`, root);
    // The whole page, trust section included, every drawer opened (#1281).
    const whole = document.createElement("main");
    await renderEvidenceGraph(bundle, whole, undefined, {
      trust: FIXED_TRUST,
      ...options,
    });
    show(whole, view);
    openAll(whole);
    const rep = repeatedShare(whole);
    const key = view === "all" ? name : `${name}#${view}`;
    (figures[key] as Record<string, unknown>).wholePageRepeatedShare =
      Math.round(rep.share * 10000) / 10000;
    (figures[key] as Record<string, unknown>).wholePageWords = rep.words;
    if (process.env.MEASURE_OUT !== undefined)
      writeFileSync(process.env.MEASURE_OUT, JSON.stringify(figures, null, 2));
  }
}

async function measureShown(name: string, root: HTMLElement): Promise<void> {
  const page = visibleText(root);
  // Above the trust section: the text before it in document order.
  const trust = root.querySelector('[data-section="trust"]');
  let above = page;
  if (trust !== null) {
    const marker = "\u0000TRUST\u0000";
    trust.replaceWith(document.createTextNode(marker));
    const cut = visibleText(root);
    above = cut.slice(0, cut.indexOf(marker));
  }
  const named = names(above);
  // Every drawer opened, every lazily built body built: the full text a
  // reader can reach above the trust section.
  openAll(root);
  const opened = visibleText(root);
  const openAbove = opened.slice(
    0,
    Math.max(0, opened.indexOf("\u0000TRUST\u0000")) || opened.length,
  );
  const namedOpen = names(openAbove);
  // Cards per case in the shown view (each view draws a case's card once).
  const shown = root.querySelector<HTMLElement>(
    "[data-view-panel]:not([hidden])",
  );
  const cards = new Map<string, number>();
  for (const card of (shown ?? root).querySelectorAll<HTMLElement>(
    "[data-case-card]",
  ))
    cards.set(card.dataset.case!, (cards.get(card.dataset.case!) ?? 0) + 1);
  expect(Math.max(0, ...cards.values())).toBeLessThanOrEqual(1);
  // capsule-viewer#1281: and on the whole page, every view built, a case has
  // one card.
  const pageCards = new Map<string, number>();
  for (const card of root.querySelectorAll<HTMLElement>("[data-case-card]"))
    pageCards.set(
      card.dataset.case!,
      (pageCards.get(card.dataset.case!) ?? 0) + 1,
    );
  if (process.env.MEASURE_SECTIONS !== undefined) {
    const rows: string[] = [];
    for (const sec of root.querySelectorAll<HTMLElement>(
      "[data-section], [data-charts-slot], .l0-card, .sheet, [data-core-strip]",
    )) {
      if (
        sec.parentElement?.closest(
          "[data-section], [data-charts-slot], .l0-card, .sheet",
        ) != null
      )
        continue;
      const t = visibleText(sec);
      const n = Object.values(names(t)).reduce((a, b) => a + b, 0);
      rows.push(
        `${name}\t${sec.dataset.section ?? sec.className}\t${words(t)}\t${n}`,
      );
    }
    writeFileSync(
      `${process.env.MEASURE_SECTIONS}.${name}.tsv`,
      rows.join("\n"),
    );
  }
  figures[name] = {
    openWordsAboveTrust: words(openAbove),
    openNamesAboveTrust: Object.values(namedOpen).reduce((a, b) => a + b, 0),
    openMaxNamesOfOne: Math.max(0, ...Object.values(namedOpen)),
    openMaxCardsOfOne: Math.max(0, ...cards.values()),
    pageMaxCardsOfOne: Math.max(0, ...pageCards.values()),
    perConversationOpen: namedOpen,
    words: words(page),
    wordsAboveTrust: words(above),
    conversationsNamed: Object.keys(named).length,
    namesAboveTrust: Object.values(named).reduce((a, b) => a + b, 0),
    maxNamesOfOne: Math.max(0, ...Object.values(named)),
    perConversation: named,
  };
  expect(words(page)).toBeGreaterThan(0);
  if (process.env.MEASURE_OUT !== undefined)
    writeFileSync(process.env.MEASURE_OUT, JSON.stringify(figures, null, 2));
}

for (const c of CASES)
  it(`measure: ${c.name}`, async () => {
    await measure(
      c.name,
      await sealed(c),
      c.audience !== undefined
        ? { wording: audiencePack(c.audience) }
        : c.layer !== undefined
          ? { wording: inlinePack(c.layer) }
          : {},
    );
  });

// The quickstart week pages (the airline and EU week pages Steven read on
// 2026-12-04 are built the same way): the bundle and its page settings.
const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Record<string, unknown>;
for (const fixture of [
  "airline-case-set-week",
  "eu-case-set-week",
  "eu-case-set-week-days",
  "eu-case-set-week-rated",
])
  it(`measure: ${fixture}`, async () => {
    await measure(
      fixture,
      testdata(`${fixture}.bundle.json`),
      testdata(`${fixture}.options.json`),
    );
  });
