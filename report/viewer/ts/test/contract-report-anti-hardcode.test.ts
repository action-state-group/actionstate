// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
/**
 * The anti-hardcode test of the receipt view-model note's section 5 (docs/design/receipt-view-model.md) for the
 * contract report (capsule-viewer#533, family 3; docs/design/one-viewer.md section 2.2, point 3): on every golden
 * case of the report, every toggle open, each visible text node of the card's regions is a wording-pack word or
 * a value read from its source, and each value resolves (helpers/contract-report-adapter.ts). The traversal is
 * receipt-anti-hardcode.ts's.
 *
 * While the tagging is under way the cases still hold untagged values: contract-report-anti-hardcode.known.json
 * holds, for each case, each value problem the check reports (its message, without the node's place) and how often.
 * The set must be exact: a fix removes an entry, and any new problem, or a word that loses its key in place of a
 * value that had none, changes the set and fails. Every problem that is not a value's fails at once. UPDATE_KNOWN=1
 * rewrites it.
 */
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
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
  registerClaims,
  registerModel,
} from "../src/report-marks.js";
import { withheldCitations } from "../src/report-levels.js";
import { buildComplianceModel } from "../src/compliance.js";
import { totalsCaveats } from "../src/contract-report.js";
import { readCompliancePresentation } from "../src/compliance-presentation.js";
import { check } from "./helpers/receipt-anti-hardcode.js";
import {
  buildResultRoot,
  bundleDigest,
} from "@action-state-group/agent-action-capsule";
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
const KNOWN = resolve(
  process.cwd(),
  "test",
  "contract-report-anti-hardcode.known.json",
);
const write = process.env.UPDATE_KNOWN === "1";

/** A problem with a value's source: what part 3b tags (the known counts). Any other is a word's, and fails at once. */
const VALUE_PROBLEM = /has no source|^unmarked text|^unresolved|^a value node/u;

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
    regions: [...root.querySelectorAll(`[data-page="${c.page}"]`)],
    inputs: await (async () => {
      const result = await buildResultRoot(bundle);
      const presentation = readCompliancePresentation(bundle);
      const inputs: ReportInputs = {
        bundle,
        words,
        claims: new Map(result.claims.map((cl) => [cl.id, cl])),
        digest: await bundleDigest(bundle),
        ...(c.page === "compliance" && presentation !== undefined
          ? {
              model: buildComplianceModel(result, presentation),
              caveats: totalsCaveats(result, presentation),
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
  const counts: Record<string, Record<string, number>> = {};
  for (const c of cases)
    it(
      c.name,
      async () => {
        const problems = problemsIn(await drawn(c));
        // Every word carries its key and its template already: only values wait for their sources (3b).
        expect(problems.filter((p) => !VALUE_PROBLEM.test(p))).toEqual([]);
        const byMessage: Record<string, number> = {};
        for (const p of problems) {
          // The message, cut short: a long sealed text it quotes is named by its start.
          const what = p.slice(0, p.lastIndexOf(" @ ")).slice(0, 120);
          byMessage[what] = (byMessage[what] ?? 0) + 1;
        }
        counts[c.name] = Object.fromEntries(
          Object.entries(byMessage).sort(([a], [b]) => (a < b ? -1 : 1)),
        );
        if (write) return;
        const known = JSON.parse(readFileSync(KNOWN, "utf8")) as Record<
          string,
          Record<string, number>
        >;
        expect(counts[c.name]).toEqual(known[c.name] ?? {});
      },
      120_000,
    );
  if (write)
    it("writes the known counts", () => {
      writeFileSync(
        KNOWN,
        JSON.stringify(
          Object.fromEntries(
            Object.entries(counts).filter(([, m]) => Object.keys(m).length > 0),
          ),
          null,
          2,
        ) + "\n",
      );
    });
});

describe("the check refuses a word that is not the pack's", () => {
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
    expect(
      problemsIn(d).filter((p) => !VALUE_PROBLEM.test(p)).length,
    ).toBeGreaterThan(0);
  });

  it("a word under a key the pack does not hold", async () => {
    const d = await drawn(c);
    pack(d)[0]!.setAttribute("data-key", "no.such.key");
    expect(problemsIn(d).join("\n")).toContain("is not in the pack");
  });

  it("a word whose placeholder has no source, replaced by its plain text, fails the gate", async () => {
    // A case that still holds unsourced values (3b-2 and 3b-3 tag them).
    const d = await drawn(cases.find((x) => x.name === "outcome")!);
    const word = pack(d).find((n) =>
      [...n.children].some(
        (k) => k.hasAttribute("data-ph") && !k.hasAttribute("data-src"),
      ),
    )!;
    const before = problemsIn(d).map((p) => p.slice(0, p.lastIndexOf(" @ ")));
    word.replaceWith(word.ownerDocument.createTextNode(word.textContent ?? ""));
    const after = problemsIn(d).map((p) => p.slice(0, p.lastIndexOf(" @ ")));
    // The count may stay the same; the set does not.
    expect(after.sort()).not.toEqual(before.sort());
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
