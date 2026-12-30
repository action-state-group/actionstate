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
import {
  addCalibration,
  MIXED_SUMMARY,
  ratedPair,
  SUMMARY,
} from "./helpers/calibration-bundle.js";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { packifyEuWith, renderEvidenceGraph } from "./helpers/eu-pack.js";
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
import { complianceGiven } from "../src/compliance-view.js";
import { outcomeModelOf } from "../src/outcome-report-view.js";
import { registerCaseDays } from "../src/case-day.js";
import { markCaseTextWithheld } from "../src/case-text-withheld.js";
import { conversationsOf, makeCaseSet } from "./helpers/case-set.js";
import { judgedSplit, totalsCaveats } from "../src/contract-report.js";
import { readCompliancePresentation } from "./helpers/compliance-alias-reader.js";
import { check } from "./helpers/receipt-anti-hardcode.js";
import FIRST_SCREEN from "../src/wording/first-screen.en.json" with { type: "json" };
import {
  jsonDigest,
  buildResultRoot,
  type Conversation,
  bundleDigest,
} from "@action-state-group/agent-action-capsule";
import { conversationStatus } from "../src/outcome-report-view.js";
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
  root: HTMLElement;
  regions: Element[];
  inputs: ReportInputs;
};

type Obj = Record<string, unknown>;

/**
 * capsule-viewer#889, #905: case-set pages sealed --payloads none, drawn with
 * the `caseDays` setting, so the case record and sealed day a none page reads
 * from its case_bundle headers are checked against their sources. Each case
 * record is committed on its own day and dated on another, so a value read
 * from the wrong case names the wrong source.
 */
const CASE_SET_CASES: readonly Case[] = [
  ["outcome-case-set-none", "outcome-report-bundle.json", "outcome-report"],
  ["eu-case-set-none", "compliance-bundle.json", "compliance"],
].map(([name, file, page]) => ({
  name: name!,
  file: file!,
  page: page!,
  mutate: (source: Obj) => {
    const order = conversationsOf(source);
    makeCaseSet(
      source,
      { from: "2025-06-01", to: "2025-06-30" },
      (c) =>
        `2025-07-${String(1 + (order.indexOf(c) % 28)).padStart(2, "0")}T08:00:00Z`,
    );
  },
}));
const caseSetNames = new Set(CASE_SET_CASES.map((c) => c.name));
/**
 * What a case-set page draws without a mark on main, before this check drew
 * one: tolerated on the case-set cases only, until capsule-viewer#927 marks
 * them. Every other problem on these cases fails.
 */
const CASE_SET_KNOWN = [
  /^unmarked text "The holder withheld the text of this conversation, so it is not in this copy\." @ /u,
  /^card\.span: \{(from|to)\} has no source @ div\[data-period=case-set\]/u,
  /^unmarked text " \(2\)" @ div\[class=cv-ev-body\] > ul\[class=cv-ev-list\] > li\[data-cited=[0-9a-f]+\] > a\[\]$/u,
];
/** How many of each CASE_SET_KNOWN problem main draws on each case-set fixture. */
const CASE_SET_KNOWN_COUNTS: Readonly<Record<string, readonly number[]>> = {
  // 50, one per conversation: each card is drawn once on the page
  // (capsule-viewer#801), where the drawers and days drew copies (336).
  "outcome-case-set-none": [50, 2, 0],
  "eu-case-set-none": [2, 0, 0],
};

/** The caseDays a case-set case is drawn with: each case_bundle record on its own day, 2025-06-02 left empty so Day by day draws a day with no cases (#931). */
function caseDaysOf(bundle: Obj): Record<string, string> | undefined {
  const disclosures = bundle.disclosures as Record<string, Obj>;
  const ids = Object.keys(disclosures)
    .filter(
      (id) =>
        (disclosures[id]!.agent_input as Obj | undefined)?.record_type ===
        "case_bundle",
    )
    .sort();
  return Object.fromEntries(
    ids.map((id, i) => [
      id,
      `2025-06-${String(1 + (i % 28) + (i % 28 >= 1 ? 1 : 0)).padStart(2, "0")}`,
    ]),
  );
}

/**
 * The real eu-week case set evidencebook-skills#854 seals (#943), drawn with
 * its own calendar: already sealed, so drawn as given. The core's calendar is
 * the core's (chart-view.ts, its own checks); only what the EU card adds is
 * checked here: its blocks, and the marks and note it adds to that calendar.
 */
const EU_WEEK = {
  name: "eu-case-set-week",
  file: "eu-case-set-week.bundle.json",
  page: "compliance",
} as Case;
const EU_BLOCKS =
  '[data-opening], [data-section="header"], [data-section="pins"], [data-section="reports"], [data-section="tiles"], [data-section="obligation-cards"], [data-section="human-checks"], .eu-dm, [data-eu-day-obligations], .eu-legend, [data-weekly-human-check]';

async function drawn(c: Case): Promise<Drawn> {
  const given =
    c.audience !== undefined
      ? audiencePack(c.audience)
      : c.layer !== undefined
        ? inlinePack(c.layer)
        : undefined;
  const prebuilt = c.name === EU_WEEK.name;
  const source = prebuilt
    ? (JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test", "testdata", c.file),
          "utf8",
        ),
      ) as Obj)
    : await sealed(c);
  // An alias-era EU fixture's block words reach the page as a wording pack (#97).
  const { bundle, wording } = packifyEuWith(source, given as never) as {
    bundle: Obj;
    wording: typeof given;
  };
  const charts = prebuilt
    ? ((
        JSON.parse(
          readFileSync(
            resolve(
              process.cwd(),
              "test",
              "testdata",
              "eu-case-set-week.options.json",
            ),
            "utf8",
          ),
        ) as Obj
      ).charts as unknown[])
    : undefined;
  const caseDays = caseSetNames.has(c.name)
    ? caseDaysOf(bundle as Obj)
    : undefined;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, {
    trust: FIXED_TRUST,
    ...(wording !== undefined ? { wording } : {}),
    ...(caseDays !== undefined ? { caseDays } : {}),
    ...(charts !== undefined ? { charts } : {}),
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
    root,
    // The card, and the one line before the banner that states the Result (#769).
    regions: [
      ...root.querySelectorAll(
        prebuilt ? EU_BLOCKS : `[data-opening], [data-page="${c.page}"]`,
      ),
    ],
    inputs: await (async () => {
      const result = await buildResultRoot(bundle);
      // The model is rebuilt as the page builds it: the claims judged on
      // withheld text marked, and the same case days the page was given.
      markCaseTextWithheld(result);
      registerCaseDays(
        result,
        caseDays === undefined ? undefined : new Map(Object.entries(caseDays)),
      );
      const presentation = readCompliancePresentation(source);
      const outcomeOptions =
        c.page === "outcome-report" ? { percentages: false } : undefined;
      const inputs: ReportInputs = {
        bundle,
        words,
        claims: new Map(result.claims.map((cl) => [cl.id, cl])),
        digest: await bundleDigest(bundle),
        ...(c.page === "compliance" && presentation !== undefined
          ? {
              model: plainModel(
                buildComplianceModel(
                  result,
                  presentation,
                  await complianceGiven(
                    result,
                    bundle,
                    resultDocumentOf(bundle),
                  ),
                ),
              ),
              caveats: {
                ...totalsCaveats(result, presentation),
                judgedBy: await judgedSplit(result, undefined),
              },
            }
          : {}),
        ...(c.page === "outcome-report" && outcomeOptions !== undefined
          ? {
              model: plainModel(
                // The page's own model: agent-action-capsule's, with what a
                // --payloads none case record says (#889).
                outcomeModelOf(result, outcomeOptions),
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
      { ...d.inputs.words.entries, ...FIRST_SCREEN.entries },
      reportAdapter(d.inputs),
    ).map((p) => `${p.what} @ ${p.at}`),
  );

/** The EU page with one judged report from a mock judge and the rest from a model (#1143): the line's two figures. */
const EU_MIXED_JUDGES = {
  name: "eu-mixed-judges",
  file: "compliance-bundle.json",
  page: "compliance",
  mutate: async (source: Obj): Promise<void> => {
    const reports = Object.values(source.disclosures as Record<string, Obj>)
      .map((d) => d.agent_input as Obj | undefined)
      .filter((r) => r?.judge_pin_digest !== undefined) as Obj[];
    for (const [i, report] of reports.entries()) {
      const pin = {
        model_id: i === 0 ? "judge (mock backend)" : "judge-model-1.2.3",
        prompt_digest: "aa".repeat(32),
        axes_digest: "bb".repeat(32),
      };
      report.judge_pin = pin;
      report.judge_pin_digest = await jsonDigest({
        ...pin,
        model_version: null,
        sampling_params: null,
      });
    }
  },
} as Case;

it("recomputes both figures of the mock and model split, and refuses either one changed (#1143)", async () => {
  const d = await drawn(EU_MIXED_JUDGES);
  expect(problemsIn(d)).toEqual([]);
  for (const figure of ["model", "mock"]) {
    const node = d.regions
      .map((r) => r.querySelector(`[data-derive="caveat:judgedBy.${figure}"]`))
      .find((n) => n !== null)!;
    const was = node.textContent;
    node.textContent = "999";
    expect(problemsIn(d), figure).not.toEqual([]);
    node.textContent = was;
  }
}, 120_000);

it("a case-set page draws one navigation of four parts, and a page that is not a case set draws none (#2416 F)", async () => {
  const navOf = async (c: Case): Promise<string[]> => {
    const d = await drawn(c);
    const nav = d.root.querySelector("nav.cv-nav");
    return nav === null
      ? []
      : [...nav.querySelectorAll("a")].map((a) => a.textContent ?? "");
  };
  const caseSet = CASE_SET_CASES.find(
    (c) => c.name === "outcome-case-set-none",
  )!;
  expect(await navOf(caseSet)).toEqual([
    "Overview",
    "Conversations",
    "Rules",
    "Evidence",
  ]);
  expect(await navOf(CASES[0]!)).toEqual([]);
  // The conversation list sits behind its own heading on a case-set page (#2416 H), open where there is no phone media query.
  const folded = await drawn(caseSet);
  const fold = folded.root.querySelector<HTMLDetailsElement>(
    "details.cv-convs-fold",
  );
  expect(fold?.querySelector("summary")?.textContent).toContain("conversation");
  expect(fold?.querySelectorAll("[data-conversation]").length).toBeGreaterThan(
    0,
  );
  expect(
    (await drawn(CASES[0]!)).root.querySelector("details.cv-convs-fold"),
  ).toBeNull();
  // Other pages keep their old layout (#2416): no per-conversation counts on a
  // report that is not a case set, and none of the case-set parts on the EU week.
  const plain = (await drawn(CASES[0]!)).root;
  expect(plain.querySelector(".ccounts")).toBeNull();
  const eu = (await drawn(EU_WEEK)).root;
  for (const part of [
    ".cv-nav",
    ".evidence-status",
    ".cv-counts[data-exceptions]",
    ".cv-convs-fold",
    ".ccounts",
  ])
    expect(eu.querySelector(part), part).toBeNull();
  // A rule cell's drill lists each conversation with that rule's own result,
  // not the conversation's status (the key ends in its column).
  const outcome = (await drawn(caseSet)).root;
  const cell = outcome.querySelector<HTMLDetailsElement>(
    'details[data-drill^="rule:"][data-drill$=":met"]',
  )!;
  cell.open = true;
  cell.dispatchEvent(new Event("toggle"));
  const row = cell.querySelector<HTMLElement>("[data-rule-result]");
  expect(row?.dataset.ruleResult).toMatch(/^[^:]+$/u);
}, 120_000);

const cases = [...CASES, ...CASE_SET_CASES, EU_WEEK, EU_MIXED_JUDGES].filter(
  (c) => c.page in GROUPING,
);
const DEFAULT_WORDS_FOR_TEST = wordsOf(DEFAULT_PACKS.groups);

describe("every contract report case: each text node is a pack word or a value read from its source", () => {
  for (const c of cases)
    it(
      c.name,
      async () => {
        const problems = problemsIn(await drawn(c));
        if (!caseSetNames.has(c.name)) {
          expect(problems).toEqual([]);
          return;
        }
        // Each known problem is tolerated only as many times as main draws
        // it on this fixture: one more copy anywhere fails.
        const counts = CASE_SET_KNOWN.map(
          (known) => problems.filter((p) => known.test(p)).length,
        );
        expect(counts).toEqual(CASE_SET_KNOWN_COUNTS[c.name]);
        expect(
          problems.filter((p) => !CASE_SET_KNOWN.some((k) => k.test(p))),
        ).toEqual([]);
      },
      120_000,
    );
});

describe("a case-set page's proofs name their own conversation's case record and day (#889)", () => {
  /** The model object a `model:` pointer's field belongs to. */
  const owner = (model: unknown, ptr: string): unknown =>
    ptr
      .slice("model:".length)
      .split("/")
      .slice(1, -1)
      .reduce<unknown>(
        (at, k) =>
          at === null || typeof at !== "object"
            ? undefined
            : (at as Record<string, unknown>)[
                k.replace(/~1/gu, "/").replace(/~0/gu, "~")
              ],
        model,
      );
  /** Each proof value's owner, against the conversation its proofs are for. */
  const bindings = (d: Drawn): [Element, string, unknown, string][] =>
    d.regions.flatMap((region) =>
      [...region.querySelectorAll<HTMLElement>("[data-proofs-for]")].flatMap(
        (proofs) =>
          [
            ...proofs.querySelectorAll<HTMLElement>(
              '[data-ptr$="/withheldCaseId"], [data-ptr$="/judgedDay"]',
            ),
          ].map(
            (v) =>
              [
                v,
                v.dataset.ptr!,
                (
                  owner(d.inputs.model, v.dataset.ptr!) as
                    | { conversationId?: unknown }
                    | undefined
                )?.conversationId,
                proofs.dataset.proofsFor!,
              ] as [Element, string, unknown, string],
          ),
      ),
    );
  for (const c of CASE_SET_CASES)
    it(c.name, async () => {
      const d = await drawn(c);
      const all = bindings(d);
      // Every conversation's proofs name its record and its day.
      expect(all.length).toBeGreaterThan(
        d.regions.flatMap((r) => [...r.querySelectorAll("[data-proofs-for]")])
          .length,
      );
      expect(all.filter(([, , got, want]) => got !== want)).toEqual([]);
      // A value bound to another conversation's model object is caught.
      const [first, ptr] = all[0]!;
      const other = all.find(
        ([, p, got]) =>
          got !== all[0]![2] && p.endsWith(ptr.slice(ptr.lastIndexOf("/"))),
      )!;
      first.setAttribute("data-ptr", other[1]);
      expect(
        bindings(d).filter(([, , got, want]) => got !== want),
      ).toHaveLength(1);
    });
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

/**
 * The root Result document as the bundle discloses it (the member itself, or
 * a book header's statement): what chart-dataset.ts `resultDocument` reads
 * from the verified context, read here straight from the test's own bundle.
 */
function resultDocumentOf(bundle: unknown): unknown {
  const b = bundle as {
    root?: string;
    disclosures?: Record<string, { agent_input?: Record<string, unknown> }>;
  };
  const input =
    b.root === undefined ? undefined : b.disclosures?.[b.root]?.agent_input;
  if (input === undefined) return undefined;
  return "statement" in input && "book_id" in input ? input.statement : input;
}

describe("a book-form Result's claims carry their source pointers (#950)", () => {
  const resolvePointer = (doc: unknown, ptr: string): unknown =>
    ptr
      .split("/")
      .slice(1)
      .map((k) => k.replace(/~1/gu, "/").replace(/~0/gu, "~"))
      .reduce<unknown>(
        (at, k) =>
          at !== null && typeof at === "object"
            ? (at as Record<string, unknown>)[k]
            : undefined,
        doc,
      );

  it("each claim of the real eu-week case set points at its claim in the book header's statement", async () => {
    const bundle = JSON.parse(
      readFileSync(
        resolve(process.cwd(), "test/testdata/eu-case-set-week.bundle.json"),
        "utf8",
      ),
    ) as Record<string, unknown>;
    const result = await buildResultRoot(bundle);
    expect(result.form).toBe("book");
    registerClaims(result.claims, bundle, result);
    for (const claim of result.claims) {
      const ptr = claimPointer(claim)!;
      expect(ptr, claim.id).toMatch(
        new RegExp(
          `^/disclosures/${String(bundle.root)}/agent_input/statement/claims/\\d+$`,
          "u",
        ),
      );
      expect(
        (resolvePointer(bundle, ptr) as { id?: unknown } | undefined)?.id,
      ).toBe(claim.id);
    }
  });

  it("the drawn page's claim values point into the statement's claims", async () => {
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(
      JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test/testdata/eu-case-set-week.bundle.json"),
          "utf8",
        ),
      ),
      root,
      undefined,
      {},
    );
    const ptrs = [...root.querySelectorAll("[data-ptr]")].flatMap((n) =>
      (n.getAttribute("data-ptr") ?? "").split(" "),
    );
    expect(ptrs.some((p) => p.includes("/agent_input/statement/claims/"))).toBe(
      true,
    );
    expect(ptrs.some((p) => /\/agent_input\/claims\//u.test(p))).toBe(false);
  });

  it("a payload-form Result keeps its pointers at agent_input/claims", async () => {
    const c = cases.find((x) => x.name === "generic")!;
    const bundle = await sealed(c);
    const result = await buildResultRoot(bundle);
    expect(result.form).toBe("payload");
    registerClaims(result.claims, bundle, result);
    for (const claim of result.claims)
      expect(claimPointer(claim)).toMatch(/\/agent_input\/claims\/\d+$/u);
  });
});

it("a report with a held conversation and a blind-check table has no unmarked text (#1457)", async () => {
  const held: Case = {
    name: "outcome-held",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: (source) =>
      addCalibration(source, MIXED_SUMMARY, ratedPair("not_met")),
  };
  const page = await drawn(held);
  expect(page.regions.some((r) => r.querySelector(".pill.held") !== null)).toBe(
    true,
  );
  expect(problemsIn(page)).toEqual([]);
}, 60_000);

it("a wrong uncited count in the evidence list fails the gate (#1597)", async () => {
  const held: Case = {
    name: "outcome-held",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: (source) =>
      addCalibration(source, MIXED_SUMMARY, ratedPair("not_met")),
  };
  const page = await drawn(held);
  const word = page.regions
    .flatMap((r) => [
      ...r.querySelectorAll("li[data-uncited] data[data-derive^=ruleuncited]"),
    ])
    .at(0)!;
  expect(problemsIn(page)).toEqual([]);
  word.textContent = "99";
  expect(problemsIn(page).join("\n")).toContain("ruleuncited");
}, 60_000);

it("a generic report's blind-check table marks a rule it has no name for (#1457)", async () => {
  const page = await drawn({
    name: "generic-calibration",
    file: "outcome-report-bundle.json",
    page: "contract-report",
    mutate: (source) => {
      source.extensions = { "contract-report/v1": {} };
      addCalibration(source, SUMMARY);
    },
  });
  expect(
    page.regions.some((r) => r.querySelector('table[data-calibration="read"]')),
  ).toBe(true);
  expect(
    problemsIn(page).filter((p) => p.includes("data-calibration")),
  ).toEqual([]);
}, 60_000);

it("an Outcomes report with a requirement not yet in force marks a judge line that counts its claims (#1602)", async () => {
  const later: Case = {
    name: "outcome-later",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: (source) => {
      const doc = (
        (source.disclosures as Record<string, unknown>).result as Record<
          string,
          unknown
        >
      ).agent_input as {
        claims: Record<string, unknown>[];
        aggregate: Record<string, unknown>;
      };
      const ref = doc.claims[0]!.requirement_ref;
      const gone = new Set<string>();
      for (const claim of doc.claims)
        if (claim.requirement_ref === ref) {
          claim.applies_from = "2999-01-01";
          gone.add(String(claim.id));
        }
      const buckets = doc.aggregate.buckets as Record<string, string[]>;
      for (const k of Object.keys(buckets))
        buckets[k] = buckets[k]!.filter((id) => !gone.has(id));
      const coverage = doc.aggregate.coverage as Record<string, number>;
      coverage.evaluated_population =
        coverage.evaluated_population! - gone.size;
      coverage.not_yet_in_force = gone.size;
    },
  };
  const page = await drawn(later);
  expect(page.regions.length).toBeGreaterThan(0);
  expect(problemsIn(page)).toEqual([]);
}, 60_000);

it("the EU readiness line for a later calibration claim marks its count, and a wrong count fails the gate (#1605)", async () => {
  const later: Case = {
    name: "eu-later-calibration",
    file: "compliance-bundle.json",
    page: "compliance",
    mutate: (source) => {
      addCalibration(source, SUMMARY);
      const doc = (
        (source.disclosures as Record<string, unknown>).result as Record<
          string,
          unknown
        >
      ).agent_input as {
        claims: Record<string, unknown>[];
        aggregate: { coverage: Record<string, number> };
      };
      const cal = doc.claims.find((c) => c.type === "calibration")!;
      cal.applies_from = "2999-01-01";
      // A later claim is in no bucket (ER 4.3).
      const buckets = (
        doc.aggregate as unknown as {
          buckets: Record<string, string[]>;
        }
      ).buckets;
      for (const k of Object.keys(buckets))
        buckets[k] = buckets[k]!.filter((id) => id !== cal.id);
      doc.aggregate.coverage.not_yet_in_force =
        (doc.aggregate.coverage.not_yet_in_force ?? 0) + 1;
    },
  };
  const page = await drawn(later);
  const word = page.regions
    .flatMap((r) => [
      ...r.querySelectorAll(
        "[data-later-calibration] data[data-derive=later-calibration]",
      ),
    ])
    .at(0)!;
  expect(word).toBeDefined();
  expect(
    problemsIn(page).filter((p) => p.includes("later.calibration")),
  ).toEqual([]);
  word.textContent = "99";
  expect(problemsIn(page).join("\n")).toContain(
    "later-calibration says 99, its sources give 1",
  );
}, 60_000);

it("names what each undecided count counts, on both case-set reports (#2995 A)", async () => {
  const unit = "(each is one rule checked on one conversation)";
  const caseSet = CASE_SET_CASES.find(
    (c) => c.name === "outcome-case-set-none",
  )!;
  for (const c of [caseSet, EU_WEEK]) {
    const { root } = await drawn(c);
    // Once, in the line above the rule-check cards.
    const line = root.querySelector(
      "[data-section=aggregate] .agg-line, .agg-line",
    )!;
    expect(line.textContent, c.name).toMatch(
      /rule checks? \(each is one rule /u,
    );
    // On the report itself; its first screen (actionstate#3307) says it again
    // beside its own counts.
    expect(
      (root.querySelector(".cv-first-body") ?? root).textContent!.split(unit),
      c.name,
    ).toHaveLength(2);
    const headline = root.querySelector("[data-headline]")!.textContent!;
    for (const [, n, word] of headline.matchAll(
      /Could not decide: (\d+) (\w+)\./gu,
    ))
      expect(word).toBe(n === "1" ? "conversation" : "conversations");
    for (const row of root.querySelectorAll<HTMLElement>(
      ".ccounts[data-row-counts]",
    )) {
      const n = row.dataset.rowCounts!.split("/")[2];
      expect(row.querySelector(".cc-undecided")!.textContent).toBe(
        `${n} Could not decide (rule check${n === "1" ? "" : "s"})`,
      );
    }
  }
  const outcomes = (await drawn(caseSet)).root;
  expect(outcomes.querySelectorAll(".ccounts").length).toBeGreaterThan(0);
}, 120_000);

it("says the checks not run each say why, and each one does (#2995 B)", async () => {
  const { root } = await drawn(EU_WEEK);
  const why = root.querySelector(".cv-counts .counts-why");
  const n = Number(
    root.querySelector('.cv-counts [data-count="notChecked"]')!.textContent,
  );
  expect(why?.textContent).toBe(" (Technical details says why)");
  // Its first words open the section they name.
  const details = root.querySelector("[data-technical-details]")!;
  // A real fragment, so a page with no script reaches the section too.
  expect(why!.querySelector("a")!.getAttribute("href")).toBe(`#${details.id}`);
  expect(details.id).not.toBe("");
  why!.querySelector("a")!.dispatchEvent(new MouseEvent("click"));
  for (
    let n = details.closest("details");
    n;
    n = n.parentElement!.closest("details")
  )
    expect(n.open).toBe(true);
  expect(why?.parentElement?.className).toBe("counts-line");
  const unrun = [
    ...root.querySelectorAll<HTMLElement>(
      // The rungs that are not checked outright: the ones the first counts line names.
      '[data-technical-details] li[data-rung-status="NOT_CHECKED"]',
    ),
  ];
  const named = root.querySelector(
    '[data-technical-details] [data-count-line="signatures"]',
  )!.textContent!;
  expect(unrun).toHaveLength(Number(/(\d+) not checked/u.exec(named)![1]));
  expect(unrun.length).toBeLessThanOrEqual(n);
  for (const rung of unrun)
    expect(rung.textContent).toMatch(/does not run|not authenticated/u);
}, 120_000);

it("says what a requirement and a rule are, who produced the report, and that no one else checked it (#2995 C, D)", async () => {
  const caseSet = CASE_SET_CASES.find(
    (c) => c.name === "outcome-case-set-none",
  )!;
  for (const c of [caseSet, EU_WEEK]) {
    const { root } = await drawn(c);
    const text = root.textContent!;
    expect(text).toContain(
      "A requirement is one obligation this report covers. A rule is one test under it, checked on one conversation at a time.",
    );
    expect(text).toContain("Other software that can check this file.");
    const line = root.querySelector("[data-headline] + .produced-by");
    expect(line?.textContent).toMatch(
      /^Produced by [^ ]+.*, as the records state, on \d{4}-\d{2}-\d{2}\./u,
    );
    // Only the date is kept on one line (core-strip.ts), so the rest wraps.
    expect(line?.querySelector('[data-ph="date"]')?.textContent).toMatch(
      /^\d{4}-\d{2}-\d{2}$/u,
    );
    // The EU week carries a person's re-grades, so it says nothing of them.
    expect(line?.textContent?.includes("no one else's check")).toBe(
      c !== EU_WEEK,
    );
  }
}, 120_000);
