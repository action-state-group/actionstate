// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Why a claim could not be checked (actionstate#2110): the producer's
// `x-not-evaluable` member on the plain Evidence result page and on the
// generic report. The value is shown only from a disclosed payload of the
// record the member names.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { withCarriedCapsule } from "./helpers/carried-capsule.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const MARKER = "zz-hidden-marker-2110";

// claim-3 is not_evaluable and cites day-2; claim-1 also cites day-1 and day-2.
function source(member: Obj, day?: Obj, claim?: Obj, optIn = false): Obj {
  const bundle = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  if (optIn)
    bundle.extensions = {
      ...((bundle.extensions as Obj | undefined) ?? {}),
      "contract-report/v1": {},
    };
  const disclosures = bundle.disclosures as Obj;
  if (day !== undefined)
    Object.assign((disclosures["day-2"] as Obj).agent_input as Obj, day);
  const claims = ((disclosures.result as Obj).agent_input as Obj)
    .claims as Obj[];
  claims[2]!.presentation = {
    kind: "analysis",
    status: "INSUFFICIENT",
    summary: "the rule could not be checked",
  };
  claims[2]!["x-not-evaluable"] = member;
  Object.assign(claims[2]!, claim);
  return bundle;
}

const MEMBER: Obj = {
  kind: "unusable_value",
  field: "domain",
  record: "day-2",
  path: "facts.domain",
};
const DAY: Obj = { facts: { domain: "airline" } };

async function draw(
  bundle: Obj,
  withhold: readonly string[] = [],
): Promise<{ root: HTMLElement; data: string }> {
  const sealed = await sealEvidenceBundle(bundle);
  for (const alias of withhold)
    delete (sealed.bundle.disclosures as Obj)[sealed.ids[alias] ?? alias];
  const root = document.createElement("main");
  await renderEvidenceGraph(sealed.bundle, root, undefined, { depth: "L2" });
  return { root, data: JSON.stringify(sealed.bundle) };
}

const lines = (root: HTMLElement): string[] => [
  ...[...root.querySelectorAll("[data-unusable]")].map(
    (line) => line.textContent ?? "",
  ),
];

const SHOWN =
  "Could not be checked: the field 'domain' holds 'airline', which this check can't use.";
const ABSENT =
  "Could not be checked: the field 'domain' holds a value this check can't use. The value is not in this copy.";
const UNKNOWN =
  "Could not be checked: the field 'domain' holds a value this check can't use.";

for (const [page, optIn] of [
  ["plain Evidence result page", false],
  ["generic report", true],
] as const) {
  const one = async (
    member: Obj,
    day?: Obj,
    claim?: Obj,
    withhold?: readonly string[],
  ) => draw(source(member, day, claim, optIn), withhold);

  it(`${page}: a disclosed value is named`, async () => {
    const { root } = await one(MEMBER, DAY);
    expect(lines(root)).toEqual([SHOWN]);
  });

  it(`${page}: a withheld value appears nowhere, in the page or its data`, async () => {
    const { root, data } = await one(
      MEMBER,
      { facts: { domain: MARKER } },
      undefined,
      ["day-2"],
    );
    expect(lines(root)).toEqual([ABSENT]);
    expect(root.outerHTML).not.toContain(MARKER);
    expect(data).not.toContain(MARKER);
  });

  it(`${page}: a zero divisor names the field alone`, async () => {
    const { root } = await one(
      { kind: "zero_divisor", field: "n", record: "day-2", path: "facts.n" },
      { facts: { n: 0 } },
    );
    expect(lines(root)).toEqual([
      "Could not be checked: the field 'n' makes this check divide by zero.",
    ]);
  });

  it(`${page}: the value comes from the named record only`, async () => {
    const bundle = source(
      MEMBER,
      DAY,
      {
        evidence: [
          { digest_alg: "SHA-256", digest: "day-1" },
          { digest_alg: "SHA-256", digest: "day-2" },
        ],
      },
      optIn,
    );
    (((bundle.disclosures as Obj)["day-1"] as Obj).agent_input as Obj).facts = {
      domain: "retail",
    };
    const { root } = await draw(bundle, ["day-2"]);
    expect(lines(root)).toEqual([ABSENT]);
    expect(root.textContent).not.toContain("'retail'");
  });

  it(`${page}: a case bundle that leaves the case's payloads out says the value is not here`, async () => {
    const bundled = (statement?: Obj): Obj => ({
      record_type: "case_bundle",
      ...(statement === undefined ? {} : { statement }),
    });
    const member = { ...MEMBER, path: "case.domain" };
    const { root } = await one(member, bundled({ payloads: "none" }));
    expect(lines(root)).toEqual([ABSENT]);
    // Anything that does not say so, or a record the claim does not cite, stays unknown.
    for (const [m, day] of [
      [member, bundled({ payloads: "selected" })],
      [member, bundled()],
      [{ ...member, record: "day-1" }, bundled({ payloads: "none" })],
      // a path that happens to name a member of the header is still not the case's value
      [{ ...member, path: "statement.case" }, bundled({ case: "case-1" })],
    ] as [Obj, Obj][])
      expect(lines((await one(m, day)).root)).toEqual([UNKNOWN]);
  });

  it(`${page}: anything not proven gets the sentence without a value`, async () => {
    const cases: [Obj, Obj?][] = [
      [{ kind: "unusable_value", field: "domain" }],
      [{ ...MEMBER, path: undefined }, DAY],
      // a record the claim does not cite
      [{ ...MEMBER, record: "day-1" }, DAY],
      [{ ...MEMBER, path: "facts.missing" }, DAY],
      [{ ...MEMBER, path: "facts.constructor" }, DAY],
      [{ ...MEMBER, path: "facts.0" }, { facts: ["airline"] }],
      [{ ...MEMBER, path: "facts" }, DAY],
    ];
    for (const [member, day] of cases) {
      const clean = JSON.parse(JSON.stringify(member)) as Obj;
      const { root } = await one(clean, day);
      expect(lines(root), JSON.stringify(clean)).toEqual([UNKNOWN]);
    }
  });

  it(`${page}: markup in a value stays text`, async () => {
    const { root } = await one(MEMBER, { facts: { domain: "<img src=x>" } });
    expect(lines(root)[0]).toContain("holds '<img src=x>'");
    expect(root.querySelector("img[src=x]")).toBeNull();
  });

  it(`${page}: no line for a malformed member, a decided claim or a withheld claim`, async () => {
    const cases: [Obj, Obj?][] = [
      [{ kind: "something_else", field: "domain" }],
      [{ kind: "unusable_value" }],
      [
        MEMBER,
        {
          presentation: {
            kind: "analysis",
            status: "WITHHELD",
            summary: "the holder declined",
          },
        },
      ],
    ];
    for (const [member, claim] of cases) {
      const { root } = await one(member, DAY, claim);
      expect(lines(root), JSON.stringify([member, claim])).toEqual([]);
    }
  });

  it(`${page}: a published capsule's value is read from what the capsule sealed, not the book's header`, async () => {
    for (const withOriginal of [true, false]) {
      const bundle = source(MEMBER, undefined, undefined, optIn);
      const { carriedId } = await withCarriedCapsule(
        bundle,
        { record_type: "case" },
        { withOriginal },
      );
      const claim = (
        ((bundle.disclosures as Obj).result as Obj).agent_input as Obj
      ).claims as Obj[];
      claim[2]!.evidence = [{ digest_alg: "SHA-256", digest: carriedId }];
      claim[2]!["x-not-evaluable"] = {
        ...MEMBER,
        record: carriedId,
        path: "record_type",
      };
      const { root } = await draw(bundle);
      expect(lines(root)).toEqual([
        withOriginal
          ? "Could not be checked: the field 'domain' holds 'case', which this check can't use."
          : ABSENT,
      ]);
    }
  });

  it(`${page}: a capsule whose own payload reads like a case bundle still shows its value`, async () => {
    for (const withOriginal of [true, false]) {
      const bundle = source(MEMBER, undefined, undefined, optIn);
      const { carriedId } = await withCarriedCapsule(
        bundle,
        { record_type: "case_bundle", statement: { payloads: "none" } },
        { withOriginal },
      );
      const claim = (
        ((bundle.disclosures as Obj).result as Obj).agent_input as Obj
      ).claims as Obj[];
      claim[2]!.evidence = [{ digest_alg: "SHA-256", digest: carriedId }];
      claim[2]!["x-not-evaluable"] = {
        ...MEMBER,
        record: carriedId,
        path: "record_type",
      };
      const { root } = await draw(bundle);
      expect(lines(root)).toEqual([
        withOriginal
          ? "Could not be checked: the field 'domain' holds 'case_bundle', which this check can't use."
          : ABSENT,
      ]);
    }
  });

  it(`${page}: a decided claim gets no line`, async () => {
    const bundle = source({ kind: "none" }, DAY, undefined, optIn);
    const claims = (
      ((bundle.disclosures as Obj).result as Obj).agent_input as Obj
    ).claims as Obj[];
    claims[1]!["x-not-evaluable"] = MEMBER;
    const { root } = await draw(bundle);
    expect(lines(root)).toEqual([]);
  });

  it(`${page}: a member with a mistyped optional part draws nothing`, async () => {
    for (const member of [
      { ...MEMBER, record: 123 },
      { ...MEMBER, path: [] },
      { kind: "zero_divisor", field: "n", record: "" },
    ]) {
      const { root } = await one(member, DAY);
      expect(lines(root), JSON.stringify(member)).toEqual([]);
    }
  });

  it(`${page}: a long value is cut between characters`, async () => {
    const { root } = await one(MEMBER, {
      facts: { domain: `${"a".repeat(199)}😀tail` },
    });
    expect(lines(root)[0]).toContain(`${"a".repeat(199)}😀…'`);
  });

  it(`${page}: a claim not yet in force keeps its readiness label`, async () => {
    const bundle = source(MEMBER, DAY, { applies_from: "2099-01-01" }, optIn);
    const doc = ((bundle.disclosures as Obj).result as Obj).agent_input as Obj;
    const aggregate = doc.aggregate as Obj;
    (aggregate.buckets as Obj).not_evaluable = [];
    (aggregate.coverage as Obj).evaluated_population = 2;
    (aggregate.coverage as Obj).not_yet_in_force = 1;
    const { root } = await draw(bundle);
    expect(lines(root)).toEqual([`readiness ${SHOWN}`]);
  });

  it(`${page}: an empty path names the member called ""`, async () => {
    const { root } = await one({ ...MEMBER, path: "" }, { "": "airline" });
    expect(lines(root)).toEqual([SHOWN]);
  });

  it(`${page}: the line stands beside the producer's own reason`, async () => {
    const { root } = await one(MEMBER, DAY, {
      reason: "capsule_signature_did_not_verify",
    });
    expect(lines(root)).toEqual([SHOWN]);
    expect(root.querySelector("[data-reason-code]") === null).toBe(!optIn);
  });
}

const cell = (root: HTMLElement): HTMLElement =>
  root.querySelector<HTMLElement>('[data-claim-row="claim-3"] [data-verdict]')!;

const heading = (root: HTMLElement): string =>
  root.querySelector('h3[data-bucket-of="notEvaluable"]')!.textContent ?? "";

it("plain Evidence result page: the reason sentence stands alone in its cell", async () => {
  const { root } = await draw(source(MEMBER, DAY));
  expect(cell(root).textContent).toBe(SHOWN);
  expect(cell(root).dataset.verdict).toBe("not_evaluable");
});

it("plain Evidence result page: a row with no reason keeps the short status", async () => {
  const { root } = await draw(source({ kind: "none" }, DAY));
  expect(cell(root).textContent).toBe("could not be checked");
});

it("plain Evidence result page: a judged claim keeps its status beside the sentence", async () => {
  const { root } = await draw(source(MEMBER, DAY, { tier: "judged" }));
  expect(cell(root).textContent).toBe(`could not decide${SHOWN}`);
});

it("plain Evidence result page: the group heading follows its claims' tiers", async () => {
  const code = await draw(source(MEMBER, DAY));
  expect(heading(code.root)).toBe("could not be checked: 1");
  const judged = await draw(source(MEMBER, DAY, { tier: "judged" }));
  expect(heading(judged.root)).toBe("could not decide: 1");
});

it("plain Evidence result page: a mixed group and an empty one are named both ways", async () => {
  const bundle = source(MEMBER, DAY);
  const doc = ((bundle.disclosures as Obj).result as Obj).agent_input as Obj;
  const claims = doc.claims as Obj[];
  claims[1]!.verdict = "not_evaluable";
  claims[1]!.tier = "judged";
  claims[1]!.sufficiency = "GAP";
  claims[1]!.presentation = {
    kind: "analysis",
    status: "INSUFFICIENT",
    summary: "the judge did not decide",
  };
  const buckets = (doc.aggregate as Obj).buckets as Obj;
  buckets.not_met = [];
  buckets.not_evaluable = ["claim-2", "claim-3"];
  const mixed = await draw(bundle);
  expect(heading(mixed.root)).toBe(
    "could not decide or could not be checked: 2",
  );

  const none = source({ kind: "none" }, DAY, {
    verdict: "met",
    sufficiency: "SATISFIED",
    presentation: {
      kind: "analysis",
      status: "SATISFIED",
      summary: "the rule was checked",
    },
  });
  const after = (((none.disclosures as Obj).result as Obj).agent_input as Obj)
    .aggregate as Obj;
  (after.buckets as Obj).met = ["claim-1", "claim-3"];
  (after.buckets as Obj).not_evaluable = [];
  const empty = await draw(none);
  expect(heading(empty.root)).toBe(
    "could not decide or could not be checked: none",
  );
});

it("plain Evidence result page: a failed claim does not name the group it is not counted in", async () => {
  const bundle = source(MEMBER, DAY);
  const doc = ((bundle.disclosures as Obj).result as Obj).agent_input as Obj;
  const claims = doc.claims as Obj[];
  // A calibration claim citing no calibration summary fails verification.
  Object.assign(claims[1]!, {
    type: "calibration",
    verdict: "not_evaluable",
    tier: "judged",
    sufficiency: "GAP",
    presentation: {
      kind: "analysis",
      status: "INSUFFICIENT",
      summary: "the judge did not decide",
    },
  });
  const aggregate = doc.aggregate as Obj;
  const buckets = aggregate.buckets as Obj;
  buckets.not_met = [];
  buckets.not_evaluable = ["claim-2", "claim-3"];
  const { root } = await draw(bundle);
  expect(
    root.querySelector('[data-claim-row="claim-2"][data-failed]'),
  ).not.toBeNull();
  expect(heading(root)).toMatch(/^could not be checked: 1\b/u);
});
