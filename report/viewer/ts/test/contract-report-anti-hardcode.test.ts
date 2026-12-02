// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
/**
 * The anti-hardcode test of the receipt view-model note's section 5 (docs/design/receipt-view-model.md) for the
 * contract report (capsule-viewer#533, family 3; docs/design/one-viewer.md section 2.2, point 3): on every golden
 * case of the report, every toggle open, each visible text node of the card's regions is a wording-pack word or
 * a value read from its source, and each value resolves (helpers/contract-report-adapter.ts). The traversal is
 * receipt-anti-hardcode.ts's.
 *
 * Phrases the card picks by a state (a conversation's status, a criterion's verdict, where the wording comes
 * from, a rule's kind) carry `data-when` naming that state, and the adapter holds each key's rule over it.
 */
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import {
  DEFAULT_PACKS,
  contractReportWords,
  markWords,
  wordsOf,
  type ContractReportGrouping,
  type Words,
} from "../src/contract-report-wording.js";
import {
  claimPointer,
  expandMarksIn,
  modelPointer,
  plainModel,
  registerClaims,
  registerModel,
} from "../src/report-marks.js";
import { withheldCitations } from "../src/report-levels.js";
import { buildComplianceModel } from "../src/compliance.js";
import { totalsCaveats } from "../src/contract-report.js";
import { readCompliancePresentation } from "../src/compliance-presentation.js";
import { check } from "./helpers/receipt-anti-hardcode.js";
import {
  buildOutcomeReportModel,
  buildResultRoot,
  type Conversation,
  bundleDigest,
} from "@action-state-group/agent-action-capsule";
import { conversationStatus } from "../src/outcome-report-view.js";
import { readOutcomeReportPresentation } from "../src/outcome-report-presentation.js";
import {
  deriveReport,
  reportAdapter,
  tallyFor,
  type ReportInputs,
} from "./helpers/contract-report-adapter.js";
import {
  CASES,
  audiencePack,
  inlinePack,
  sealed,
  type Case,
} from "./helpers/contract-report-cases.js";
import { FIXED_TRUST } from "./helpers/contract-report-page-vectors.js";

const GROUPING: Readonly<Record<string, ContractReportGrouping>> = {
  "outcome-report": "lines",
  compliance: "groups",
  "contract-report": "generic",
};
type Drawn = {
  regions: Element[];
  inputs: ReportInputs;
};

async function drawn(c: Case): Promise<Drawn> {
  const wording =
    c.audience !== undefined
      ? audiencePack(c.audience)
      : c.layer !== undefined
        ? inlinePack(c.layer)
        : undefined;
  const bundle = await sealed(c);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, {
    trust: FIXED_TRUST,
    ...(wording !== undefined ? { wording } : {}),
  });
  for (;;) {
    const closed = [...root.querySelectorAll("details")].filter((d) => !d.open);
    if (closed.length === 0) break;
    for (const d of closed) {
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
  }
  const words = await contractReportWords(GROUPING[c.page]!, wording, {
    singleContract: true,
  });
  return {
    // The card, and the one line before the banner that states the Result (#769).
    regions: [
      ...root.querySelectorAll(`[data-opening], [data-page="${c.page}"]`),
    ],
    inputs: await (async () => {
      const result = await buildResultRoot(bundle);
      const presentation = readCompliancePresentation(bundle);
      const outcomeOptions = readOutcomeReportPresentation(bundle);
      const inputs: ReportInputs = {
        bundle,
        words,
        claims: new Map(result.claims.map((cl) => [cl.id, cl])),
        digest: await bundleDigest(bundle),
        ...(c.page === "compliance" && presentation !== undefined
          ? {
              model: plainModel(buildComplianceModel(result, presentation)),
              caveats: totalsCaveats(result, presentation),
            }
          : {}),
        ...(c.page === "outcome-report" && outcomeOptions !== undefined
          ? {
              model: plainModel(
                buildOutcomeReportModel(result, outcomeOptions),
              ),
            }
          : {}),
      };
      return {
        ...inputs,
        tallies: await tallyFor(root, inputs, result.records),
      };
    })(),
  };
}

const problemsIn = (d: Drawn): string[] =>
  d.regions.flatMap((region) =>
    check(
      region,
      d.inputs,
      { ...d.inputs.words.entries },
      reportAdapter(d.inputs),
    ).map((p) => `${p.what} @ ${p.at}`),
  );

const cases = CASES.filter((c) => c.page in GROUPING);
const DEFAULT_WORDS_FOR_TEST = wordsOf(DEFAULT_PACKS.groups);

describe("every contract report case: each text node is a pack word or a value read from its source", () => {
  for (const c of cases)
    it(
      c.name,
      async () => {
        expect(problemsIn(await drawn(c))).toEqual([]);
      },
      120_000,
    );
});

describe("the check refuses text that is not the pack's or the copy's, on the contract report", () => {
  const c = cases.find((x) => x.name === "generic")!;
  const pack = (d: Drawn): Element[] =>
    d.regions.flatMap((r) => [
      ...r.querySelectorAll('[data-src="pack"]:not([data-ph])'),
    ]);

  it("a word under another key of the pack", async () => {
    const d = await drawn(c);
    const nodes = pack(d);
    const a = nodes[0]!;
    const b = nodes.find(
      (n) =>
        n.getAttribute("data-key") !== a.getAttribute("data-key") &&
        n.textContent !== a.textContent,
    )!;
    a.setAttribute("data-key", b.getAttribute("data-key")!);
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("a word under a key the pack does not hold", async () => {
    const d = await drawn(c);
    pack(d)[0]!.setAttribute("data-key", "no.such.key");
    expect(problemsIn(d).join("\n")).toContain("is not in the pack");
  });

  it("a word holding a sourced value, replaced by its plain text, fails the gate", async () => {
    const d = await drawn(cases.find((x) => x.name === "outcome")!);
    const word = pack(d).find((n) =>
      [...n.children].some((k) => k.getAttribute("data-src") === "value"),
    )!;
    expect(problemsIn(d)).toEqual([]);
    word.replaceWith(word.ownerDocument.createTextNode(word.textContent ?? ""));
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("a word replaced by its own text, unmarked", async () => {
    const d = await drawn(c);
    const node = pack(d)[0]!;
    const text = node.textContent ?? "";
    node.replaceWith(node.ownerDocument.createTextNode(text));
    expect(problemsIn(d).join("\n")).toContain(
      `unmarked text ${JSON.stringify(text)}`,
    );
  });
});

describe("a section 3 word is shown as its layer wrote it, with its key", () => {
  it("braces in a host's row label are text, and the word keeps its key", () => {
    const w: Words = markWords(
      wordsOf(
        DEFAULT_PACKS.generic,
        {
          pack: {
            ...DEFAULT_PACKS.generic,
            id: "test/braces@1",
            entries: {
              ...DEFAULT_PACKS.generic.entries,
              "row.req-1.label": "Check {customer}",
            },
          },
        },
        { singleContract: true },
      ),
    );
    const p = document.createElement("p");
    p.textContent = w.row("req-1", "label") ?? "";
    expandMarksIn(p);
    expect(p.querySelector('[data-src="pack"]')?.getAttribute("data-key")).toBe(
      "row.req-1.label",
    );
    expect(p.textContent).toBe("Check {customer}");
    expect(
      check(p, { bundle: {}, words: w }, { ...w.entries }, reportAdapter()),
    ).toEqual([]);
  });
});

describe("a value's sources are the population its figure counts", () => {
  const c = cases.find((x) => x.name === "generic")!;

  it("a row tally that names fewer claims than its row, with the smaller figure, fails", async () => {
    const d = await drawn(c);
    const node = d.regions
      .flatMap((r) => [...r.querySelectorAll('[data-derive="count"]')])
      .find((n) => (n.getAttribute("data-ptr") ?? "").includes(" "));
    if (node === undefined) {
      // Every row holds one claim: drop the only one and say 0.
      const one = d.regions
        .flatMap((r) => [...r.querySelectorAll('[data-derive="count"]')])
        .at(0)!;
      one.setAttribute("data-ptr", "bundle:");
      one.textContent = "0";
    } else {
      const refs = (node.getAttribute("data-ptr") ?? "").split(" ");
      node.setAttribute("data-ptr", refs.slice(1).join(" "));
      node.textContent = String(refs.length - 1);
    }
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("the page count of claims, given one claim fewer and that figure, fails", async () => {
    const d = await drawn(c);
    const node = d.regions
      .flatMap((r) => [...r.querySelectorAll('[data-derive="counted"]')])
      .at(0)!;
    const refs = (node.getAttribute("data-ptr") ?? "").split(" ");
    node.setAttribute("data-ptr", refs.slice(1).join(" "));
    node.textContent = String(refs.length - 1);
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("a judge figure over one claim instead of the Result's, fails", async () => {
    const d = await drawn(c);
    const node = d.regions
      .flatMap((r) => [...r.querySelectorAll('[data-derive^="judge@"]')])
      .at(0)!;
    node.setAttribute(
      "data-ptr",
      (node.getAttribute("data-ptr") ?? "").split(" ")[0]!,
    );
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });
});

describe("values next to plain words stay plain", () => {
  it("registered claims drawn with plain words carry no marks", async () => {
    const c = cases.find((x) => x.name === "generic")!;
    const bundle = await sealed(c);
    const claims = (await buildResultRoot(bundle)).claims;
    registerClaims(claims, bundle);
    expect(claims.every((cl) => claimPointer(cl) !== undefined)).toBe(true);
    const plainWords = await contractReportWords("generic", undefined, {
      singleContract: true,
    });
    const node = withheldCitations(claims, plainWords);
    expect(node).toBeDefined();
    expect(node!.textContent ?? "").not.toMatch(/[\ufdd0-\ufdda]/u);
    // The same objects with marked words do carry their sources.
    const marked = withheldCitations(claims, markWords(plainWords))!;
    expect(marked.textContent ?? "").toMatch(/[\ufdd0-\ufdda]/u);
  });
});

describe("a row's tally names its own row", () => {
  it("a tally given another row's claims and figures fails", async () => {
    const d = await drawn(cases.find((x) => x.name === "generic")!);
    const tallies = d.regions.flatMap((r) => [
      ...r.querySelectorAll('[data-derive="count"]'),
    ]);
    const [a, b] = [tallies[0]!, tallies[1]!];
    a.setAttribute("data-ptr", b.getAttribute("data-ptr")!);
    a.textContent = b.textContent;
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });
});

describe("the adapter's formats follow the page's", () => {
  it("a checker reference longer than 120 characters is cut as the page cuts it", () => {
    const ref = "x".repeat(130);
    expect(deriveReport("quoted", [ref])).toBe(
      JSON.stringify(`${"x".repeat(120)}…`),
    );
  });
  it("the check-yourself numbers read in US format whatever the locale", () => {
    expect(deriveReport("number-en", [1234567])).toBe("1,234,567");
    expect(deriveReport("len-en", [new Array(1000).fill(0)])).toBe("1,000");
  });
});

describe("the EU page's derived figures name their own test and session", () => {
  const eu = () => cases.find((x) => x.name === "eu")!;
  const swapFirstTwo = (d: Drawn, selector: string): void => {
    const nodes = d.regions.flatMap((r) => [...r.querySelectorAll(selector)]);
    const a = nodes[0]!;
    const b = nodes.find(
      (n) => n.getAttribute("data-ptr") !== a.getAttribute("data-ptr"),
    )!;
    a.setAttribute("data-ptr", b.getAttribute("data-ptr")!);
    a.textContent = b.textContent;
  };

  it("a test's population given another test's sources and figure fails", async () => {
    const d = await drawn(eu());
    swapFirstTwo(d, 'tr[data-criterion] [data-derive="population"]');
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("a session's exceptions given another session's source and figure fails", async () => {
    const d = await drawn(eu());
    const nodes = d.regions.flatMap((r) => [
      ...r.querySelectorAll('[data-derive="sessionexceptions"]'),
    ]);
    if (nodes.length < 2) {
      // One session with exceptions: point it at another session instead.
      const sessions = (d.inputs.model as { sessions: unknown[] }).sessions;
      const node = nodes[0]!;
      const other = node
        .getAttribute("data-ptr")!
        .replace(
          /\/sessions\/(\d+)$/u,
          (_, i: string) => `/sessions/${(Number(i) + 1) % sessions.length}`,
        );
      node.setAttribute("data-ptr", other);
    } else swapFirstTwo(d, '[data-derive="sessionexceptions"]');
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });
});

describe("the model registry", () => {
  it("names each object by its place in the model last drawn, and the EU builder holds its own copies", async () => {
    const c = cases.find((x) => x.name === "eu")!;
    const bundle = await sealed(c);
    const result = await buildResultRoot(bundle);
    const presentation = readCompliancePresentation(bundle)!;
    const a = buildComplianceModel(result, presentation);
    const b = buildComplianceModel(result, presentation);
    // No object of one model is another's.
    expect(a.obligations[0]!.applicability).not.toBe(
      b.obligations[0]!.applicability,
    );
    expect(a.obligations[0]!.judgedTerms).not.toBe(
      b.obligations[0]!.judgedTerms,
    );
    // An object shared by two models is named by the later one's place.
    const shared = { note: "x" };
    registerModel({ items: [{}, shared] });
    expect(modelPointer(shared)).toBe("/items/1");
    registerModel({ first: shared });
    expect(modelPointer(shared)).toBe("/first");
  });
});

describe("the population rule binds every operand and the page's own pick", () => {
  it("a population with one operand from another test fails", async () => {
    const d = await drawn(cases.find((x) => x.name === "eu")!);
    const nodes = d.regions.flatMap((r) => [
      ...r.querySelectorAll('tr[data-criterion] [data-derive="population"]'),
    ]);
    const a = nodes[0]!;
    const b = nodes.find(
      (n) => n.getAttribute("data-ptr") !== a.getAttribute("data-ptr"),
    )!;
    const [total, na] = a.getAttribute("data-ptr")!.split(" ");
    const [, , notYet] = b.getAttribute("data-ptr")!.split(" ");
    a.setAttribute("data-ptr", [total, na, notYet].join(" "));
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("an obligation's worst line is picked among its own section's tests", () => {
    // Two tests of one obligation, the section drawing only the first: its one exception is the section's worst,
    // although the other test (another tier's section) has two.
    const model = {
      totalSessions: 3,
      obligations: [
        {
          key: "art5",
          rows: [
            {
              criterionId: "a",
              notMetCount: 1,
              notApplicableCount: 0,
              notYetInForceCount: 0,
            },
            {
              criterionId: "b",
              notMetCount: 2,
              notApplicableCount: 0,
              notYetInForceCount: 0,
            },
          ],
        },
      ],
    };
    const tbody = document.createElement("tbody");
    tbody.innerHTML =
      '<tr data-obligation="art5"><td><div data-worst="not_met"><data id="n">3</data></div></td></tr>' +
      '<tr data-criterion="a"><td></td></tr>';
    const node = tbody.querySelector("#n")!;
    const at = "/obligations/0/rows/0";
    const refs = [
      "model:/totalSessions",
      `model:${at}/notApplicableCount`,
      `model:${at}/notYetInForceCount`,
    ];
    expect(
      deriveReport(
        "population",
        [3, 0, 0],
        refs,
        { bundle: {}, words: DEFAULT_WORDS_FOR_TEST, model },
        node,
      ),
    ).toBe("3");
    // Naming the other test, which the section does not draw, fails.
    const other = "/obligations/0/rows/1";
    expect(
      deriveReport(
        "population",
        [3, 0, 0],
        [
          "model:/totalSessions",
          `model:${other}/notApplicableCount`,
          `model:${other}/notYetInForceCount`,
        ],
        { bundle: {}, words: DEFAULT_WORDS_FOR_TEST, model },
        node,
      ),
    ).toBeNull();
  });
});

describe("a phrase picked by a state is bound to that state", () => {
  const outcome = () => cases.find((x) => x.name === "outcome")!;
  const first = (d: Drawn, selector: string): Element =>
    d.regions.flatMap((r) => [...r.querySelectorAll(selector)])[0]!;

  it("a conversation's status word, text and key both replaced by another status's, fails", async () => {
    const d = await drawn(outcome());
    const node = first(
      d,
      '[data-src="pack"][data-key^="lines.status."][data-when]',
    );
    const other =
      node.getAttribute("data-key") === "lines.status.missed"
        ? "lines.status.resolved"
        : "lines.status.missed";
    node.setAttribute("data-key", other);
    node.textContent = d.inputs.words.entries[other]!;
    expect(problemsIn(d).join("\n")).toContain("is not what the state");
  });

  it("a criterion's raw verdict word replaced by another verdict's, fails", async () => {
    const d = await drawn(outcome());
    const node = first(
      d,
      '[data-src="pack"][data-key^="lines.pf.verdict."][data-when]',
    );
    const other =
      node.getAttribute("data-key") === "lines.pf.verdict.met"
        ? "lines.pf.verdict.not_met"
        : "lines.pf.verdict.met";
    node.setAttribute("data-key", other);
    node.textContent = d.inputs.words.entries[other]!;
    expect(problemsIn(d).join("\n")).toContain("is not what the state");
  });

  it("the wording note, said as another source, fails", async () => {
    const d = await drawn(outcome());
    const node = first(d, '[data-src="pack"][data-key^="lines.wording-note."]');
    const other =
      node.getAttribute("data-key") === "lines.wording-note.unstated"
        ? "lines.wording-note.sealed"
        : "lines.wording-note.unstated";
    node.setAttribute("data-key", other);
    node.textContent = d.inputs.words.entries[other]!;
    expect(problemsIn(d).join("\n")).toContain("is not what the state");
  });

  it("a rule's kind chip given another rule's state, fails", async () => {
    const d = await drawn(outcome());
    const chips = d.regions.flatMap((r) => [
      ...r.querySelectorAll('[data-src="pack"][data-key^="lines.rules.kind."]'),
    ]);
    const a = chips.find(
      (c) => c.getAttribute("data-key") === "lines.rules.kind.judged",
    );
    const b = chips.find(
      (c) => c.getAttribute("data-key") === "lines.rules.kind.recomputed",
    );
    if (a !== undefined && b !== undefined)
      a.setAttribute("data-when", b.getAttribute("data-when")!);
    else a!.setAttribute("data-key", "lines.rules.kind.recomputed");
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("a status word with no state named, fails", async () => {
    const d = await drawn(outcome());
    first(
      d,
      '[data-src="pack"][data-key^="lines.status."][data-when]',
    ).removeAttribute("data-when");
    expect(problemsIn(d).join("\n")).toContain("names none");
  });
});

describe("a picked phrase and a count are bound to the element that holds them", () => {
  const outcome = () => cases.find((x) => x.name === "outcome")!;
  const all = (d: Drawn, selector: string): Element[] =>
    d.regions.flatMap((r) => [...r.querySelectorAll(selector)]);

  it("a status word given another conversation's key, text and state, fails", async () => {
    const d = await drawn(outcome());
    const words = all(
      d,
      '[data-src="pack"][data-key^="lines.status."][data-when]',
    );
    const a = words[0]!;
    const b = words.find(
      (n) => n.getAttribute("data-key") !== a.getAttribute("data-key"),
    )!;
    expect(problemsIn(d)).toEqual([]);
    a.setAttribute("data-key", b.getAttribute("data-key")!);
    a.setAttribute("data-when", b.getAttribute("data-when")!);
    a.textContent = b.textContent;
    expect(problemsIn(d).join("\n")).toContain("is not what the state");
  });

  it("an undecided conversation's sentence given the variant for none, fails", async () => {
    const d = await drawn(outcome());
    const node = all(
      d,
      '[data-src="pack"][data-key="lines.sentence.undecided"]',
    )[0];
    if (node === undefined) return; // no conversation of this case could not be decided with a result
    node.setAttribute("data-key", "lines.sentence.undecided.none");
    node.textContent = d.inputs.words.entries["lines.sentence.undecided.none"]!;
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("a report-wide count pointed at one day's conversations, with the count that day's give, fails", async () => {
    const d = await drawn(outcome());
    const model = d.inputs.model as {
      days: { conversations: Conversation[] }[];
    };
    const node = all(d, '.headline [data-derive^="convstatus:"]')[0]!;
    // The count the node's own statuses give over one day's conversations: right for that population, wrong for this node.
    const kinds = node
      .getAttribute("data-derive")!
      .slice("convstatus:".length)
      .split("+");
    const day = model.days.find((x) => x.conversations.length > 0)!;
    const counted = day.conversations.filter((c) =>
      kinds.includes(conversationStatus(c, undefined)),
    ).length;
    expect(problemsIn(d)).toEqual([]);
    const index = model.days.indexOf(day);
    node.setAttribute("data-ptr", `model:/days/${index}/conversations`);
    node.textContent = counted.toLocaleString();
    expect(problemsIn(d).join("\n")).toContain("its sources give null");
  });

  it("a rule's met count copied into its not-met cell, fails", async () => {
    const d = await drawn(outcome());
    const cells = all(
      d,
      "tr[data-rule] td[data-column] [data-derive^='rulecount:']",
    );
    const met = cells.find(
      (n) => n.closest("td")?.getAttribute("data-column") === "met",
    )!;
    const notMet = cells.find(
      (n) =>
        n.closest("td")?.getAttribute("data-column") === "not_met" &&
        n.closest("tr") === met.closest("tr"),
    )!;
    notMet.setAttribute("data-derive", met.getAttribute("data-derive")!);
    notMet.textContent = met.textContent;
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("a missed reason's count given another reason's, fails", async () => {
    const d = await drawn(outcome());
    const counts = all(d, '[data-derive^="missedreason:"]');
    const a = counts[0]!;
    const b = counts.find(
      (n) => n.getAttribute("data-derive") !== a.getAttribute("data-derive"),
    );
    if (b === undefined) return;
    a.setAttribute("data-derive", b.getAttribute("data-derive")!);
    a.textContent = b.textContent;
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });

  it("the wording note given a state that does not resolve, fails", async () => {
    const d = await drawn(outcome());
    const note = all(d, '[data-key^="lines.wording-note."]')[0]!;
    note.setAttribute("data-key", "lines.wording-note.unstated");
    note.textContent = d.inputs.words.entries["lines.wording-note.unstated"]!;
    note.setAttribute("data-when", "model:/nonexistent");
    expect(problemsIn(d).length).toBeGreaterThan(0);
  });
});

describe("each adapter holds its own model", () => {
  it("two adapters made before either is used each check their own page", async () => {
    const a = await drawn(cases.find((x) => x.name === "outcome")!);
    const b = await drawn(cases.find((x) => x.name === "outcome-consumer")!);
    const adapterA = reportAdapter(a.inputs);
    const adapterB = reportAdapter(b.inputs);
    for (const [d, adapter] of [
      [a, adapterA],
      [b, adapterB],
    ] as const)
      expect(
        d.regions.flatMap((r) =>
          check(r, d.inputs, { ...d.inputs.words.entries }, adapter),
        ),
      ).toEqual([]);
  });
});
