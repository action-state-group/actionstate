// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
import { citedCase, evidenceAction } from "../src/report-levels.js";
import { onlyWitnessMissing } from "../src/evidence-graph-view.js";
import { VERIFICATION_BANNER_LINES } from "@action-state-group/agent-action-capsule";
import { sign } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import {
  bundleDigest,
  countersignV1SigningInput,
  createEd25519Identity,
} from "@action-state-group/agent-action-capsule";
import { packifyEu, renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  sealEvidenceBundle,
  TEST_KEYS,
  type SealOptions,
} from "./helpers/sealed-bundle.js";
import {
  renderFirstScreen,
  ruleHeadline,
  withUnreadable,
  stripTiles,
  type FirstScreenModel,
} from "../src/first-screen.js";

// A receipt AAC fails refuses the whole page (report-witness-status.test.ts), so
// no bundle reaches the first screen with a failed one: one test states it.
const approval = vi.hoisted(() => ({
  forced: undefined as "criteria_only" | "approved" | undefined,
}));
const witness = vi.hoisted(() => ({
  forced: undefined as "invalid" | undefined,
}));
vi.mock("../src/report-provenance.js", async (original) => {
  const real = await original<typeof import("../src/report-provenance.js")>();
  return {
    ...real,
    witnessStatus: (...args: Parameters<typeof real.witnessStatus>) =>
      witness.forced ?? real.witnessStatus(...args),
    tallyJudges: async (...args: Parameters<typeof real.tallyJudges>) => ({
      ...(await real.tallyJudges(...args)),
      ...(approval.forced === undefined ? {} : { approval: approval.forced }),
    }),
  };
});

const model: FirstScreenModel = {
  subject: "rules · v1",
  headline: "Of 2 rule checks: 1 not met, 1 met.",
  limits: [
    { kind: "missing", text: "witness" },
    { kind: "not-run", text: "judge" },
  ],
  counts: [{ value: "1", label: "Met" }],
  check: { line: "10 report checks passed", failed: false },
  seal: "incomplete",
  witnessOnly: true,
};

const order = (screen: HTMLElement): string[] =>
  [...screen.children].map((n) => n.className).filter((c) => c !== "");

describe("the first screen's drawing (actionstate#3307)", () => {
  it("labels each limit by its type, one line each", () => {
    const screen = renderFirstScreen(document, model);
    expect(
      [...screen.querySelectorAll<HTMLElement>("[data-limit]")].map(
        (p) => p.textContent,
      ),
    ).toEqual(["Not in this file · witness", "Not checked here · judge"]);
    expect(order(screen).indexOf("cv-first-limits")).toBeLessThan(
      order(screen).indexOf("cv-first-check"),
    );
  });

  it("leads with the failure where a part cannot be read (#3541)", () => {
    const unreadable = withUnreadable(
      { ...model, notes: ["26 of 190 rule checks"] },
      { passed: 10, failed: 0 },
    );
    const screen = renderFirstScreen(document, unreadable);
    expect(screen.querySelector(".cv-first-headline")).toBeNull();
    expect(screen.querySelector(".cv-first-counts")).toBeNull();
    expect(screen.querySelector(".cv-first-note")).toBeNull();
    expect(screen.querySelector("[data-limit]")!.textContent).toBe(
      "Failed · This part of the report cannot be read, so its numbers are not shown.",
    );
    const check = screen.querySelector<HTMLElement>(".cv-first-check")!;
    expect(check.dataset["failed"]).toBe("true");
    expect(check.querySelector(".cv-first-mark")).toBeNull();
    expect(check.textContent).toContain("1 report check failed, 10 passed");
    expect(unreadable.seal).toBe("conflicting");
    expect(order(screen).indexOf("cv-first-check")).toBeLessThan(
      order(screen).indexOf("cv-first-limits"),
    );
    // A check that already failed for it is not counted twice.
    expect(
      withUnreadable(model, { passed: 9, failed: 2 }).check.line,
    ).toContain("2 report checks failed, 9 passed");
  });

  it("puts a failure before any limit", () => {
    const screen = renderFirstScreen(document, {
      ...model,
      check: { line: "1 report checks failed, 9 passed", failed: true },
    });
    expect(order(screen).indexOf("cv-first-check")).toBeLessThan(
      order(screen).indexOf("cv-first-limits"),
    );
  });

  it("says beside the pause mark what it means, and only there", () => {
    const mark = (over: Partial<FirstScreenModel>): string | undefined =>
      renderFirstScreen(document, { ...model, ...over }).querySelector(
        ".cv-first-check .cv-first-mark",
      )?.textContent ?? undefined;
    expect(mark({})).toBe("Passed, with limits");
    expect(mark({ witnessOnly: false })).toBe("Incomplete");
    expect(mark({ seal: "sealed" })).toBeUndefined();
    expect(
      mark({
        check: { line: "1 report check failed, 9 passed", failed: true },
      }),
    ).toBeUndefined();
  });

  it("fills the headline from the tiles, every state in one sentence (#3307)", () => {
    const tile = (bucket: string, value: string) => ({
      bucket,
      value,
      label: bucket,
    });
    const said = (...tiles: [string, string][]): string | undefined =>
      ruleHeadline(tiles.map(([bucket, value]) => tile(bucket, value)));
    expect(
      said(["met", "1,162"], ["not_met", "26"], ["not_evaluable", "2"]),
    ).toBe(
      "Of 1,190 rule checks: 26 not met, 2 could not be decided, 1,162 met.",
    );
    // A state with none is left out, and each state has its own place: the
    // rows the page could not check are not said to be undecided.
    expect(
      said(
        ["met", "3"],
        ["not_met", "0"],
        ["not_evaluable", "1"],
        ["not_checked", "1"],
        ["out_of_scope", "1"],
      ),
    ).toBe(
      "Of 6 rule checks: 1 could not be decided, 1 could not be checked, 1 out of scope, 3 met.",
    );
    expect(
      said(
        ["met", "5"],
        ["not_met", "2"],
        ["not_evaluable", "0"],
        ["not_checked", "2"],
      ),
    ).toBe("Of 9 rule checks: 2 not met, 2 could not be checked, 5 met.");
    expect(said(["not_checked", "1"])).toBe(
      "The one rule check could not be checked.",
    );
    expect(said(["met", "190"], ["not_met", "0"])).toBe(
      "All 190 rule checks were met.",
    );
    expect(said(["met", "1"], ["not_met", "0"])).toBe(
      "The one rule check was met.",
    );
    expect(said(["not_met", "1"])).toBe("The one rule check was not met.");
    expect(said(["not_evaluable", "1"])).toBe(
      "The one rule check could not be decided.",
    );
    // Sealed totals the claims give otherwise make no sentence.
    expect(
      ruleHeadline([{ ...tile("met", "2"), mismatch: "claims give 1" }]),
    ).toBeUndefined();
    expect(said(["met", "0"])).toBeUndefined();
    expect(said()).toBeUndefined();
  });
});

describe("a rule report's page (actionstate#3307)", () => {
  type Obj = Record<string, unknown>;
  async function page(
    source: (bundle: Obj) => void = () => undefined,
    sealed: (bundle: Obj) => unknown = () => undefined,
    options: (bundle: Obj) => SealOptions = () => ({}),
  ): Promise<HTMLElement> {
    const input = JSON.parse(
      readFileSync(
        resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
        "utf8",
      ),
    ) as Obj;
    source(input);
    const { bundle } = await sealEvidenceBundle(input, options(input));
    await sealed(bundle);
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, {
      verifierHint: "example-verifier check.json",
    });
    return root;
  }

  it("says a failed outside-witness receipt as a failed limit", async () => {
    witness.forced = "invalid";
    try {
      const root = await page();
      const limit = root.querySelector('.cv-first [data-limit="failed"]')!;
      expect(limit.textContent).toBe(
        "Failed · Outside witness: its receipt failed this page's check",
      );
    } finally {
      witness.forced = undefined;
    }
  });

  it("says on the first screen what is short of a yes to the judge's criteria (#3944)", async () => {
    try {
      approval.forced = "criteria_only";
      const short = await page();
      expect(short.querySelector(".cv-first")!.textContent).toContain(
        "Judge criteria · The approval covers the criteria only",
      );
      approval.forced = "approved";
      const yes = await page();
      expect(yes.querySelector(".cv-first")!.textContent).not.toContain(
        "approv",
      );
    } finally {
      approval.forced = undefined;
    }
  });

  it("names the judge once: by its model, or else as a limit", async () => {
    const data = (name: string): Obj =>
      JSON.parse(
        readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
      ) as Obj;
    const named = document.createElement("main");
    await renderEvidenceGraph(
      data("eu-case-set-week.bundle.json"),
      named,
      undefined,
      data("eu-case-set-week.options.json"),
    );
    const screen = named.querySelector(".cv-first")!;
    expect(screen.querySelector(".cv-first-facts")!.textContent).toMatch(
      /^Judge model: .+, as reported by the producer\. This page did not check it\.$/u,
    );
    expect(screen.textContent).not.toContain("Judge identity");

    const unnamed = await page();
    expect(unnamed.querySelector(".cv-first-facts")).toBeNull();
    expect(unnamed.querySelector(".cv-first")!.textContent).toContain(
      "Judge identity: reported by the producer",
    );
  });

  const week = async (
    change: (result: Obj) => void = () => undefined,
  ): Promise<HTMLElement> => {
    const data = (name: string): Obj =>
      JSON.parse(
        readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
      ) as Obj;
    const bundle = data("eu-case-set-week.bundle.json");
    change(bundle);
    const root = document.createElement("main");
    await renderEvidenceGraph(
      bundle,
      root,
      undefined,
      data("eu-case-set-week.options.json"),
    );
    return root;
  };

  it("counts a number's own records, and names the case list apart (#3307)", async () => {
    const root = await week();
    // Where the list's link lands, the words lead and the type follows.
    const named = root.querySelector<HTMLAnchorElement>(
      "li[data-case-list] a",
    )!;
    const anchor = root.querySelector(`[id="${named.hash.slice(1)}"]`)!;
    expect(
      anchor.closest("details.cv-record")!.querySelector("summary")!
        .textContent,
    ).toMatch(/^The case list · case_set ·/u);
    const lists = [...root.querySelectorAll("details.cv-ev")].filter((d) =>
      d.querySelector("summary")!.textContent!.includes("the case list"),
    );
    expect(lists.length).toBeGreaterThan(0);
    for (const list of lists) {
      const said = Number(
        /Show (\d+) record/u.exec(
          list.querySelector("summary")!.textContent!,
        )![1],
      );
      const items = [...list.querySelectorAll(".cv-ev-list li")].map(
        (li) => li.textContent,
      );
      expect(items.at(-1)).toBe("The case list");
      expect(items.length).toBe(said + 1);
    }
  });

  it("never names a withheld case list as a conversation (#3307)", async () => {
    let list = "";
    const root = await week((bundle) => {
      const disclosures = bundle.disclosures as Record<string, Obj>;
      list = Object.keys(disclosures).find(
        (id) =>
          (disclosures[id]!.agent_input as Obj | undefined)?.record_type ===
          "case_set",
      )!;
      delete disclosures[list];
    });
    const items = [
      ...root.querySelectorAll<HTMLAnchorElement>(
        `.cv-ev-list a[href="#record-${list}"]`,
      ),
    ];
    expect(items.length).toBeGreaterThan(0);
    for (const item of items) {
      // Last in the whole list, after every record the number counts.
      const all = item.closest("ul")!.querySelectorAll("li").length;
      expect(item.textContent).toBe(
        `Record ${all} of ${all} · ${list.slice(0, 4)}…${list.slice(-4)}: content withheld`,
      );
      const toggle = item.closest("details.cv-ev")!;
      const summary = toggle.querySelector("summary")!.textContent!;
      expect(summary).toMatch(/, and a record whose content is withheld$/u);
      expect(Number(/^Show (\d+)/u.exec(summary)![1])).toBe(
        toggle.querySelectorAll(".cv-ev-list li").length - 1,
      );
    }
  });

  it("never names a withheld case list as the only conversation's (#3307)", () => {
    const record = (agentInput: unknown) => ({ agentInput });
    const result = {
      records: new Map([
        [
          "a",
          record({
            state: "disclosed",
            payload: { record_type: "case_bundle" },
          }),
        ],
        ["b", record({ state: "withheld" })],
      ]),
      claims: [],
    } as unknown as Parameters<typeof evidenceAction>[3];
    const claim = {
      id: "tau2:airline:task-3:trial-0::rule",
      evidence: [
        { digest: "a", resolved: true },
        { digest: "b", resolved: true },
      ],
    } as unknown as NonNullable<Parameters<typeof evidenceAction>[2][number]>;
    const words = {
      t: (key: string) => key,
      p: (_: string, n: number) => `Show ${n} record`,
    } as unknown as Parameters<typeof evidenceAction>[4];
    const toggle = evidenceAction("k", "rule", [claim], result, words)!;
    expect(toggle.querySelector("summary")!.textContent).toBe(
      "Show 1 record, and a record whose content is withheld",
    );
    expect(toggle.querySelectorAll(".cv-ev-list li")[1]!.textContent).toBe(
      "Record 2 of 2 · b: content withheld",
    );
  });

  it("places each withheld record among the records its number counts (#3307)", () => {
    const withheld = { agentInput: { state: "withheld" } };
    const read = {
      agentInput: {
        state: "disclosed",
        payload: { record_type: "case_bundle" },
      },
    };
    const words = {
      t: (key: string) => key,
      p: (_: string, n: number) => `Show ${n} record${n === 1 ? "" : "s"}`,
    } as unknown as Parameters<typeof evidenceAction>[4];
    const lines = (records: Record<string, unknown>): string[] => {
      const result = {
        records: new Map(Object.entries(records)),
        claims: [],
      } as unknown as Parameters<typeof evidenceAction>[3];
      const claim = {
        id: "rule",
        evidence: Object.keys(records).map((digest) => ({
          digest,
          resolved: true,
        })),
      } as unknown as NonNullable<Parameters<typeof evidenceAction>[2][number]>;
      const toggle = evidenceAction("k", "rule", [claim], result, words)!;
      return [
        toggle.querySelector("summary")!.textContent!,
        ...[...toggle.querySelectorAll(".cv-ev-list li")].map(
          (li) => li.textContent!,
        ),
      ];
    };
    // Some withheld beside one that can be read: counted on their own.
    expect(lines({ a: read, b: withheld, c: withheld })).toEqual([
      "Show 1 record, and 2 records whose content is withheld",
      expect.any(String),
      "Record 2 of 3 · b: content withheld",
      "Record 3 of 3 · c: content withheld",
    ]);
    // All withheld: they are what the number counts.
    expect(lines({ b: withheld, c: withheld })).toEqual([
      "Show 2 records behind 1 check",
      "Record 1 of 2 · b: content withheld",
      "Record 2 of 2 · c: content withheld",
    ]);
  });

  it("counts only the checks that cite a record, with no DOM globals but a document (#3307)", () => {
    const result = {
      records: new Map([["b", { agentInput: { state: "withheld" } }]]),
      claims: [],
    } as unknown as Parameters<typeof evidenceAction>[3];
    const words = {
      t: (key: string) => key,
      p: (_: string, n: number) => `Show ${n} record`,
    } as unknown as Parameters<typeof evidenceAction>[4];
    const claim = (evidence: object[]) =>
      ({ id: "rule", evidence }) as unknown as NonNullable<
        Parameters<typeof evidenceAction>[2][number]
      >;
    vi.stubGlobal("Node", undefined);
    try {
      const toggle = evidenceAction(
        "k",
        "rule",
        [claim([{ digest: "b", resolved: true }]), claim([])],
        result,
        words,
        undefined,
        undefined,
        false,
        "not met",
      )!;
      expect(toggle.querySelector("summary")!.textContent).toBe(
        "Show 1 record behind 1 check not met",
      );
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("reads no one case where a cited record cannot be read (#3307)", () => {
    const record = (payload: unknown) => ({
      agentInput: { state: "disclosed", payload },
    });
    const result = {
      records: new Map([
        ["a", record({ record_type: "case_bundle", statement: { case: "1" } })],
        ["b", { agentInput: { state: "withheld", payload: undefined } }],
        ["c", record({ record_type: "case_bundle", statement: {} })],
        ["d", record({ record_type: "case_bundle", statement: { case: " " } })],
      ]),
    } as unknown as Parameters<typeof citedCase>[1];
    const claim = (...digests: string[]) =>
      ({
        evidence: digests.map((digest) => ({ digest })),
      }) as unknown as Parameters<typeof citedCase>[0];
    expect(citedCase(claim("a"), result)).toBe("1");
    expect(citedCase(claim("a", "b"), result)).toBeUndefined();
    expect(citedCase(claim("a", "not-in-bundle"), result)).toBeUndefined();
    expect(citedCase(claim("a", "c"), result)).toBeUndefined();
    expect(citedCase(claim("a", "d"), result)).toBeUndefined();
  });

  it("says passed only where the missing witness is all that is missing (#3307)", async () => {
    const mark = (root: HTMLElement): string | undefined =>
      root.querySelector(".cv-first-mark")?.textContent ?? undefined;
    // A signed checkpoint and no outside witness.
    expect(mark(await week())).toBe("Passed, with limits");
    // A checkpoint nobody signed, then records outside it too.
    expect(mark(await page())).toBe("Incomplete");
    const outside = await page(undefined, undefined, (input) => ({
      uncheckpointed: [(input.records as Obj[]).at(-1)!.capsule_id as string],
    }));
    expect(outside.querySelector("[data-uncheckpointed-note]")).not.toBeNull();
    expect(mark(outside)).toBe("Incomplete");

    // Each reason on its own; a refused page draws no first screen.
    const line = VERIFICATION_BANNER_LINES.noWitness;
    expect(onlyWitnessMissing({ line }, 0)).toBe(true);
    expect(onlyWitnessMissing({ line }, 1)).toBe(false);
    expect(onlyWitnessMissing({ line, refusal: "refused" }, 0)).toBe(false);
    expect(onlyWitnessMissing({ line: "another reason" }, 0)).toBe(false);
  });

  it("opens on the first screen with the whole page behind a fold", async () => {
    const root = await page();
    expect([...root.children].map((n) => n.className)).toEqual([
      "cv-first-card",
    ]);
    const card = root.querySelector(".cv-first-card")!;
    expect([...card.children].map((n) => n.className)).toEqual([
      "cv-first",
      "cv-first-fold",
      "cv-first-receipt cv-first-print",
      "cv-first-fold",
    ]);
    const [evidence, full] = [
      ...root.querySelectorAll("details.cv-first-fold"),
    ];
    expect((evidence as HTMLDetailsElement).open).toBe(false);
    expect((full as HTMLDetailsElement).open).toBe(false);
    expect(full!.querySelector("[data-technical-details]")).not.toBeNull();
    expect(full!.querySelector(".cv-strip")).not.toBeNull();
    expect(evidence!.textContent).toContain("example-verifier check.json");
    // The "Not met" count opens the fold and leads to what was not met.
    const notMet = root.querySelector<HTMLAnchorElement>(
      '.cv-first-counts li[data-bucket="not_met"] a',
    )!;
    const rows = full!.querySelectorAll<HTMLAnchorElement>(
      "[data-core-counts] [data-failed-rows] a",
    );
    expect(rows.length).toBeGreaterThan(0);
    expect(notMet.getAttribute("href")).toBe(rows[0]!.getAttribute("href"));
    notMet.click();
    expect((full as HTMLDetailsElement).open).toBe(true);
    (full as HTMLDetailsElement).open = false;
    // The counts are the strip's own figures.
    const counts = [...root.querySelectorAll(".cv-first-counts strong")].map(
      (n) => n.textContent,
    );
    expect(counts).toEqual(stripTiles(root).map((t) => t.value));
  });

  const ALONE =
    "Only the record holder signed these records, and this file carries no outside witness receipt. What they say rests on the record holder's word.";
  const said = (root: HTMLElement): string | undefined =>
    root.querySelector(".cv-first-alone")?.textContent ?? undefined;

  it("says beside the counts that only the holder stands behind the file (#3440)", async () => {
    const root = await page();
    expect(said(root)).toBe(ALONE);
    expect(
      order(root.querySelector<HTMLElement>(".cv-first")!).indexOf(
        "cv-first-alone",
      ),
    ).toBeGreaterThan(
      order(root.querySelector<HTMLElement>(".cv-first")!).indexOf(
        "cv-first-counts",
      ),
    );
  });

  const regrades = (state: string) => (input: Obj) => {
    const disclosed = (input["disclosures"] as Record<string, Obj>)["result"]!;
    (disclosed["agent_input"] as Obj)["x-human-regrades"] = { state };
  };

  /** A countersign/v1 entry over the sealed bundle, by a key that signed no record of it. */
  async function countersignature(bundle: Obj): Promise<Obj> {
    const identity = createEd25519Identity(new Uint8Array(32).fill(99));
    const unsigned = {
      type: "countersign/v1",
      signer: { id: "checker", key_id: TEST_KEYS.c },
      // The digest of the bundle the page is given (the helper re-words it).
      over: await bundleDigest(packifyEu(bundle).bundle as Obj),
      statement: {
        checks: [{ name: "chain consistency", result: "established" }],
        recomputed_at: "2026-09-15T00:00:00Z",
        scope: { ledger_id: "sealed-fixture-log", closure_depth: 2 },
      },
    };
    const signature = Buffer.from(
      sign(null, countersignV1SigningInput(unsigned), identity.privateKey),
    ).toString("hex");
    return { ...unsigned, signature };
  }

  const none = (): void => undefined;

  it.each([
    ["a person's re-grade", regrades("rated"), () => undefined],
    ["an empty countersignature", none, (b: Obj) => [{}]],
    [
      "a countersignature that does not verify",
      none,
      async (b: Obj) => [
        { ...(await countersignature(b)), signature: "00".repeat(64) },
      ],
    ],
    [
      "a countersignature this page cannot check",
      none,
      async (b: Obj) => [
        { ...(await countersignature(b)), type: "countersign/v9" },
      ],
    ],
  ])("still says it of a file with %s", async (_, source, entries) => {
    const root = await page(source, async (bundle) => {
      const added = await entries(bundle);
      if (added !== undefined) bundle["countersignatures"] = added;
    });
    expect(said(root)).toBe(ALONE);
  });

  it("says the keys cannot be told apart where records are signed by two", async () => {
    const root = await page((input) => {
      const records = input["records"] as Obj[];
      records[0]!["key_id"] = TEST_KEYS.a;
      records[1]!["key_id"] = TEST_KEYS.b;
    });
    expect(said(root)).toBe(
      "These records are signed by 2 keys; this page cannot tell whether they belong to different parties. This file carries no outside witness's receipt.",
    );
  });

  it.each([
    [
      "a witness receipt",
      (bundle: Obj) => {
        (bundle["checkpoint"] as Obj)["witnesses"] = [
          {
            ts_url: "https://witness.example",
            entry_hash: "00",
            receipt_b64: "",
            leaf_index: 0,
            tree_size: 1,
          },
        ];
      },
    ],
    [
      "a countersignature this page verified",
      async (bundle: Obj) => {
        bundle["countersignatures"] = [await countersignature(bundle)];
      },
    ],
  ])("does not say it of a file with %s", async (_, sealed) => {
    const root = await page(none, sealed);
    expect(root.querySelector(".cv-first")).not.toBeNull();
    expect(said(root)).toBeUndefined();
  });

  const resultDoc = (input: Obj): Obj =>
    (input["disclosures"] as Record<string, Obj>)["result"]![
      "agent_input"
    ] as Obj;

  it("marks a count the claims give otherwise, under that count", async () => {
    const source = JSON.parse(
      readFileSync(
        resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
        "utf8",
      ),
    ) as Obj;
    // A Close the claim's evidence does not list fails verification (#1383).
    const claim = (resultOf(source)["claims"] as Obj[])[2]!;
    claim["type"] = "close";
    claim["close"] = {
      close_state: "AGREED",
      close_ref: { digest: "a".repeat(64) },
    };
    const { bundle } = await sealEvidenceBundle(source);
    const root = document.createElement("main");
    await renderEvidenceGraph(
      {
        ...bundle,
        extensions: {
          ...(bundle["extensions"] as Obj),
          "contract-report/v1": {},
        },
      },
      root,
    );
    expect(root.querySelector(".cv-first")).not.toBeNull();
    const marks = [...root.querySelectorAll(".cv-first-mismatch")];
    expect(marks.map((m) => m.textContent)).toEqual([
      expect.stringContaining("count mismatch"),
    ]);
  });

  /** The Result document wherever the bundle carries it. */
  function resultOf(source: Obj): Obj {
    const seen: unknown[] = [source];
    while (seen.length > 0) {
      const at = seen.pop();
      if (typeof at !== "object" || at === null) continue;
      if ("aggregate" in at && "claims" in at) return at as Obj;
      seen.push(...Object.values(at));
    }
    throw new Error("no Result document");
  }

  it("says the records were all backfilled, before the counts", async () => {
    const root = await page((input) => {
      resultDoc(input)["coverage_report"] = {
        contract_ref: "ec:example:2026-09-21@1",
        requirements: [
          {
            requirement_ref: "req-0",
            claim_ids: [],
            gaps: [],
            sources: [
              {
                backfilled_count: 2,
                contemporaneous_count: 0,
                duplicates_collapsed: 0,
                record_count: 2,
              },
            ],
          },
        ],
      };
    });
    expect(root.querySelector(".cv-first")!.textContent).toContain(
      "all backfilled after the fact",
    );
  });

  it("opens a mock judge's headline with that", async () => {
    const data = (name: string): Obj =>
      JSON.parse(
        readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
      ) as Obj;
    const root = document.createElement("main");
    await renderEvidenceGraph(
      data("eu-case-set-week.bundle.json"),
      root,
      undefined,
      data("eu-case-set-week.options.json"),
    );
    expect(root.querySelector(".cv-first-headline")!.textContent).toMatch(
      /^Mock judge: (of [\d,]+ rule checks:|all [\d,]+ rule checks were met)/u,
    );
  });
});
