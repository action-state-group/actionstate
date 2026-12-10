// SPDX-License-Identifier: Apache-2.0

// capsule-viewer#1044: a conversation whose only rules that applied are
// informational reads `none-counted` ("only informational rules applied"),
// never "no rule applied" and never resolved or missed; an informational rule
// not met changes no deciding count; a contract whose drawn rules are all
// must-have draws no tier; a rule with no claim reads the given contract's
// tier when every claim but the calibration ones cites it.
//
// Page-level tests over evidencebook's monthly outcome bundle
// (testdata/show-evidence/monthly-outcome.bundle.json, rules
// resolution.done_in_full, policy.confirmed_before_acting and
// communication.no_invented_terms must-have or not stated, and
// resolution.right_change informational under example-support-outcomes).

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { tierReader } from "../src/contract-report.js";
import {
  contractReportWords,
  DEFAULT_WORDS,
} from "../src/contract-report-wording.js";
import type { CheckedContract } from "../src/evidence-contract.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

type Obj = Record<string, unknown>;
const testdata = (...parts: string[]): string =>
  resolve(process.cwd(), "test", "testdata", ...parts);
const source = (): Obj =>
  JSON.parse(
    readFileSync(
      testdata("show-evidence", "monthly-outcome.bundle.json"),
      "utf8",
    ),
  ) as Obj;
const contractOf = (text: string) => ({
  text,
  sha256: createHash("sha256").update(text).digest("hex"),
});
const exampleText = readFileSync(
  testdata("contracts", "example-support-outcomes.json"),
  "utf8",
);
const example = contractOf(exampleText);
/** The example contract with every requirement given `tier`. */
const allTier = (tier: string) => {
  const base = JSON.parse(exampleText) as { requirements: Obj[] };
  return contractOf(
    JSON.stringify({
      ...base,
      requirements: base.requirements.map((r) => ({ ...r, tier })),
    }),
  );
};

/** The bundle with its Result's claims edited and the sealed buckets rebuilt from them. */
async function variant(
  edit: (claims: Obj[]) => Obj[],
  input: Obj = source(),
): Promise<unknown> {
  const disclosed = Object.values(input.disclosures as Obj).find(
    (d) => ((d as Obj).agent_input as Obj | undefined)?.claims !== undefined,
  ) as Obj;
  const doc = disclosed.agent_input as Obj;
  const claims = edit(doc.claims as Obj[]);
  doc.claims = claims;
  const aggregate = doc.aggregate as Obj;
  const buckets: Record<string, string[]> = {};
  for (const key of Object.keys(aggregate.buckets as Obj)) buckets[key] = [];
  for (const c of claims)
    (buckets[c.verdict as string] ??= []).push(c.id as string);
  aggregate.buckets = buckets;
  ((aggregate.coverage as Obj).evaluated_population as number) = claims.length;
  return (await sealEvidenceBundle(input)).bundle;
}

const caseOf = (c: Obj): string => (c.id as string).split("::")[0]!;
const CASE1 = "example:support:case-1:trial-0";

/**
 * Case 1's must-have and not-stated rules did not arise, and its informational
 * one was `verdict`. Every claim says an out-of-scope verdict is allowed (a
 * Result states it once per rule).
 */
const caseOneInformational =
  (verdict: string) =>
  (claims: Obj[]): Obj[] =>
    claims.map((c) => {
      const informational = c.requirement_ref === "resolution.right_change";
      const allowed = { ...c, out_of_scope_allowed: true };
      if (caseOf(c) !== CASE1) return allowed;
      const open = verdict === "not_evaluable";
      return {
        ...allowed,
        verdict: informational ? verdict : "out_of_scope",
        sufficiency: informational && open ? "INSUFFICIENT" : "SATISFIED",
        presentation: {
          ...(c.presentation as Obj),
          status: informational && open ? "INSUFFICIENT" : "SATISFIED",
        },
      };
    });

async function render(
  bundle: unknown,
  contract?: { text: string; sha256: string },
): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, {
    depth: "L2",
    ...(contract === undefined ? {} : { contract }),
  });
  return root;
}

const statusOf = (root: HTMLElement, id: string): string | undefined =>
  root.querySelector<HTMLElement>(`details.conv[data-conversation="${id}"]`)
    ?.dataset.status;
const counts = (root: HTMLElement): Record<string, number> =>
  Object.fromEntries(
    [...root.querySelectorAll<HTMLElement>("tr[data-line][data-count]")].map(
      (tr) => [tr.dataset.line!, Number(tr.dataset.count)],
    ),
  );
const headline = (root: HTMLElement): string =>
  root.querySelector('[data-headline="lines"]')?.textContent ?? "";

describe("a conversation with only informational rules that applied", () => {
  it.each(["met", "not_met", "not_evaluable"])(
    "reads none-counted when its informational rule is %s: its own status, line and headline, never no-rule-applied",
    async (verdict) => {
      const root = await render(
        await variant(caseOneInformational(verdict)),
        example,
      );
      expect(statusOf(root, CASE1)).toBe("none-counted");
      const card = root.querySelector<HTMLElement>(
        `details.conv[data-conversation="${CASE1}"]`,
      )!;
      expect(card.querySelector(".cwhy")?.textContent).toBe(
        "only informational rules applied; they never decide the result",
      );
      expect(card.textContent).toContain("only informational rules applied");
      expect(card.textContent).not.toContain("no rule applied");
      expect(card.querySelector('[data-why="none-counted"]')?.textContent).toBe(
        "Only informational rules applied to this conversation, so it counts as neither resolved nor missed.",
      );
      // Its own line of the result table, with the words Sherlock2 gave it.
      const line = root.querySelector<HTMLElement>(
        'tr[data-line="none-counted"]',
      )!;
      expect(line.dataset.count).toBe("1");
      expect(line.querySelector("b")?.textContent).toBe("Informational only");
      expect(line.querySelector("small")?.textContent).toBe(
        "Only informational rules applied; they are shown but never decide the result.",
      );
      expect(headline(root)).toContain(
        "1 had only informational rules that applied.",
      );
      // The table lines sum to the total: neither resolved nor missed.
      const all = counts(root);
      const total = Object.entries(all)
        .filter(([k]) => !["held", "added"].includes(k))
        .reduce((n, [, v]) => n + v, 0);
      expect(total).toBe(8);
      // Its rule table still shows the rule under the Informational chip.
      expect(
        card.querySelector('tr[data-crit="resolution.right_change"] .rtier')
          ?.textContent,
      ).toBe("Informational");
    },
  );

  it("is not counted resolved or missed: the deciding counts equal the same Result with the informational claims removed", async () => {
    const informational = (c: Obj): boolean =>
      c.requirement_ref === "resolution.right_change";
    const withIt = await render(
      await variant(caseOneInformational("not_met")),
      example,
    );
    const without = await render(
      await variant((claims) =>
        caseOneInformational("not_met")(claims).filter(
          (c) => !informational(c),
        ),
      ),
      example,
    );
    const a = counts(withIt);
    const b = counts(without);
    // The same case reads nothing-applied once its informational claim is gone,
    // and neither run adds it to resolved or missed.
    expect(statusOf(without, CASE1)).toBe("nothing-applied");
    expect(a.resolved).toBe(b.resolved);
    expect(a.missed).toBe(b.missed);
  });

  it("reads nothing-applied when its informational rule has no claim, or did not arise", async () => {
    const root = await render(
      await variant((claims) =>
        caseOneInformational("met")(claims).filter(
          (c) =>
            caseOf(c) !== CASE1 ||
            c.requirement_ref !== "resolution.right_change",
        ),
      ),
      example,
    );
    expect(statusOf(root, CASE1)).toBe("nothing-applied");
    expect(root.querySelector('tr[data-line="none-counted"]')).toBeNull();
    const out = await render(
      await variant((claims) => caseOneInformational("out_of_scope")(claims)),
      example,
    );
    expect(statusOf(out, CASE1)).toBe("nothing-applied");
  });

  it("is counted in L0's informational figure, reported apart", async () => {
    const root = await render(
      await variant(caseOneInformational("not_met")),
      example,
    );
    const note = root.querySelector<HTMLElement>("[data-must-have-totals]")!;
    const informational = (
      (
        Object.values(source().disclosures as Obj).find(
          (d) => ((d as Obj).agent_input as Obj | undefined)?.claims,
        ) as Obj
      ).agent_input as Obj
    ).claims as Obj[];
    const n = informational.filter(
      (c) => c.requirement_ref === "resolution.right_change",
    ).length;
    expect(note.textContent).toContain(
      `${n} informational rule checks are reported apart`,
    );
  });
});

describe("a contract whose drawn rules are all must-have", () => {
  const sealed = async () => (await variant((c) => c)) as unknown;

  it("draws no tier chips, no tier sections, the untiered footnote and the every-must-have line", async () => {
    const root = await render(await sealed(), allTier("must_have"));
    expect(root.querySelector("tr.tier")).toBeNull();
    expect(root.querySelector(".rtier[data-requirement-tier]")).toBeNull();
    expect(root.querySelector("[data-requirement-tier]")).toBeNull();
    expect(root.querySelector('[data-footnote="resolved"]')?.textContent).toBe(
      "² Resolved means every rule that applied was met, and at least one applied.",
    );
    expect(
      root.querySelector<HTMLElement>("[data-must-have-totals]")?.textContent,
    ).toBe("Every rule here is must-have.");
  });

  it("draws chips, sections and the split totals for any other mix, all-informational included", async () => {
    for (const contract of [example, allTier("informational")]) {
      const root = await render(await sealed(), contract);
      expect(root.querySelector("tr.tier")).not.toBeNull();
      expect(
        root.querySelector(".rtier[data-requirement-tier]"),
      ).not.toBeNull();
      expect(
        root.querySelector<HTMLElement>("[data-must-have-totals]")?.textContent,
      ).toContain("Must-have only, under contract");
    }
  });

  it("is not single-tier when one rule's claims cite a contract that states no tier for it", async () => {
    const root = await render(
      await variant((claims) =>
        claims.map((c, i) =>
          i === 0 ? { ...c, contract_ref: "other-contract@1" } : c,
        ),
      ),
      allTier("must_have"),
    );
    expect(
      root.querySelector(".rtier[data-requirement-tier='unstated']"),
    ).not.toBeNull();
  });
});

describe("a rule with no claim", () => {
  const contract = (tiers: [string, "must_have" | "informational"][]) =>
    ({
      id: "c",
      version: "1",
      ref: "c@1",
      sha256: "0".repeat(64),
      tiers: new Map(tiers),
    }) as unknown as CheckedContract;
  const claim = (contractRef: string, type?: string) => ({
    contractRef,
    ...(type === undefined ? {} : { type }),
  });
  const result = (...claims: ReturnType<typeof claim>[]) =>
    ({ claims }) as never;
  const given = contract([
    ["must", "must_have"],
    ["info", "informational"],
  ]);

  it("reads the given contract's tier beside a calibration claim of another ref", () => {
    const tierOf = tierReader(
      result(claim("c@1"), claim("c-calibration@1", "calibration")),
      given,
    )!;
    expect(tierOf(undefined, "info")).toBe("informational");
    expect(tierOf(undefined, "must")).toBe("must_have");
  });

  it("stays not stated when two business contracts share a requirement id: neither's must-have rule becomes informational", () => {
    const shared = contract([["shared", "informational"]]);
    const tierOf = tierReader(
      result(
        claim("c@1"),
        claim("d@1"),
        claim("c-calibration@1", "calibration"),
      ),
      shared,
    )!;
    // A claimless row has no contract to read: not stated, kept in the answer.
    expect(tierOf(undefined, "shared")).toBe("unstated");
    // The other contract's own claim for the same id is not read under this one.
    expect(tierOf("d@1", "shared")).toBe("unstated");
    expect(tierOf("c@1", "shared")).toBe("informational");
  });

  it("stays not stated with only calibration claims, or when the one business contract is another", () => {
    expect(
      tierReader(result(claim("c-calibration@1", "calibration")), given)!(
        undefined,
        "info",
      ),
    ).toBe("unstated");
    expect(tierReader(result(claim("d@1")), given)!(undefined, "info")).toBe(
      "unstated",
    );
  });
});

// capsule-viewer#1201: the totals line's two counts each take a singular, and
// the banner's parts read apart in the page's text.
describe("the totals line and the banner's text", () => {
  it.each(["lines", "groups", "generic"] as const)(
    "%s: each count is singular at 1 only",
    (grouping) => {
      const say = (kind: string, n: number): string =>
        DEFAULT_WORDS[grouping].p(`${grouping}.rtier.totals.${kind}`, n, {
          n: String(n),
        });
      // Each grouping counts its own unit.
      const unit = grouping === "lines" ? "rule check" : "evaluation";
      expect(say("must-have", 1)).toBe(`1 must-have ${unit}`);
      expect(say("informational", 1)).toBe(
        `1 informational ${unit} is reported apart.`,
      );
      for (const n of [0, 2]) {
        expect(say("must-have", n)).toBe(`${n} must-have ${unit}s`);
        expect(say("informational", n)).toBe(
          `${n} informational ${unit}s are reported apart.`,
        );
      }
    },
  );

  it.each([
    ["monthly-outcome", "example-support-outcomes", "resolution.right_change"],
    [
      "monthly-compliance",
      "example-ai-act-obligations",
      "art50.disclosure_before_first_turn",
    ],
  ])(
    "%s draws one informational evaluation in the singular",
    async (bundle, name, informational) => {
      let kept = false;
      const root = await render(
        await variant(
          (claims) =>
            claims.filter((c) => {
              if (c.requirement_ref !== informational) return true;
              const first = !kept;
              kept = true;
              return first;
            }),
          JSON.parse(
            readFileSync(
              testdata("show-evidence", `${bundle}.bundle.json`),
              "utf8",
            ),
          ) as Obj,
        ),
        contractOf(readFileSync(testdata("contracts", `${name}.json`), "utf8")),
      );
      expect(
        root.querySelector("[data-must-have-totals]")?.textContent,
      ).toMatch(
        name === "example-support-outcomes"
          ? /, of \d+ must-have rule checks\. 1 informational rule check is reported apart\./u
          : /, of \d+ must-have evaluations\. 1 informational evaluation is reported apart\./u,
      );
    },
  );

  const readsApart = (root: HTMLElement): void => {
    const bar = root.querySelector(".cv-shell-bar")!;
    expect(bar.children.length).toBeGreaterThanOrEqual(3);
    expect(bar.textContent).toBe(
      [...bar.children].map((part) => part.textContent).join(" "),
    );
  };

  it("puts a space between the banner's parts", async () => {
    readsApart(await render(source(), example));
  });

  it("puts a space around the banner's checkpoint note", async () => {
    const input = source();
    const last = (input.records as Obj[]).at(-1)!.capsule_id as string;
    const { bundle } = await sealEvidenceBundle(input, {
      uncheckpointed: [last],
    });
    const root = await render(bundle, example);
    expect(root.querySelector("[data-uncheckpointed-note]")).not.toBeNull();
    readsApart(root);
  });

  it("keeps a supplied pack that copied the replaced totals entry", async () => {
    const pack = JSON.stringify({
      id: "copied-totals",
      locale: "en",
      wording_pack_version: "aac.wording-pack/v0",
      entries: {
        // The replaced entry's own default, as a copied pack carries it.
        "lines.rtier.totals":
          "Must-have only, under contract {contract}: {met} Met · {not_met} Not met · {undecided} Could not decide{out_of_scope}, of {n} must-have evaluations. {informational} informational evaluations are reported apart.{unstated}{failed}",
        "lines.rtier.informational.title": "For information · {n}",
      },
    });
    const words = await contractReportWords("lines", {
      pack,
      sha256: createHash("sha256").update(pack).digest("hex"),
    });
    expect(words.source.refused).toBeUndefined();
    expect(words.t("lines.rtier.informational.title", { n: 1 })).toBe(
      "For information · 1",
    );
  });
});
