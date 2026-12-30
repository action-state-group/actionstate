// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";
import {
  jsonDigest,
  verifyBundle,
  type ResultClaim,
} from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  judgeLine,
  registerStatedJudgePins,
  tallyJudges,
  verifierLine,
  witnessLine,
  type JudgeTally,
} from "../src/report-provenance.js";
import { VIEWER_BUILD } from "../src/viewer-build.js";
import { mmrLeafCount } from "../src/evidence-graph-view.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

function fixture(name: string): Obj {
  return JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;
}

async function render(bundle: unknown): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

/** The fixture's report payloads, one per claim, in claim order. */
function reports(source: Obj): Obj[] {
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  return (resultDoc.claims as Obj[]).flatMap((claim) => {
    const digest = (claim.evidence as Obj[])[0]!.digest as string;
    const disclosed = (source.disclosures as Obj)[digest] as Obj | undefined;
    return disclosed === undefined ? [] : [disclosed.agent_input as Obj];
  });
}

function withholdAll(source: Obj): void {
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  for (const claim of resultDoc.claims as Obj[])
    delete (source.disclosures as Obj)[
      (claim.evidence as Obj[])[0]!.digest as string
    ];
}

const PIN = {
  model_id: "judge-model-1.2.3",
  prompt_digest: "aa".repeat(32),
  axes_digest: "bb".repeat(32),
  sampling_params: { temperature: 0 },
};
/** capsule-cli's judge pin digest over the components (absent model_version is null). */
const pinDigest = (pin: Obj): Promise<string> =>
  jsonDigest({
    model_id: pin.model_id,
    model_version: pin.model_version ?? null,
    sampling_params: pin.sampling_params ?? null,
    prompt_digest: pin.prompt_digest,
    axes_digest: pin.axes_digest,
  });

const CARDS = [
  {
    card: "outcome",
    file: "outcome-report-bundle.json",
    page: '[data-page="outcome-report"]',
  },
  {
    card: "EU",
    file: "compliance-bundle.json",
    page: '[data-page="compliance"]',
  },
] as const;

function block(root: HTMLElement, page: string): HTMLElement {
  const found = root.querySelector<HTMLElement>(
    `${page} [data-section="trust"]`,
  );
  expect(found).not.toBeNull();
  return found!;
}
/** The "Verified by" line, in Technical details' About rows (#693). */
const verifier = (root: HTMLElement): HTMLElement =>
  root.querySelector<HTMLElement>(
    '[data-technical-details] [data-prov="verifier"]',
  )!;
const line = (b: HTMLElement, key: string): HTMLElement =>
  b.querySelector<HTMLElement>(`[data-prov="${key}"]`)!;

// ---------------------------------------------------------------------------
// On the front of both cards, at summary level
// ---------------------------------------------------------------------------

for (const { card, file, page } of CARDS) {
  it(`${card} card: the trust section closes L1 with one row per check, the three provenance lines inside`, async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file));
    const root = await render(bundle);
    const b = block(root, page);
    // A section of one-level toggles, one per check: records, witness, judge.
    expect(b.tagName).toBe("SECTION");
    expect(
      [...b.querySelectorAll(":scope .trust-rows > details")].map(
        (d) =>
          (d as HTMLElement).dataset.trustRow ??
          (d as HTMLElement).dataset.trustExtra,
      ),
    ).toEqual(["producer-signatures", "witness-receipts", "judge"]);
    expect(b.querySelectorAll(":scope details details")).toHaveLength(0);
    // The witness and judge provenance lines are inside the trust section, in the module's words; the verifier
    // line (it names the tool) is Technical details' "Verified by" row (#693).
    expect(
      [...b.querySelectorAll("[data-prov]")].map(
        (d) => (d as HTMLElement).dataset.prov,
      ),
    ).toEqual(["witness", "judge"]);
    expect(
      root.querySelectorAll("[data-technical-details] [data-prov=verifier]"),
    ).toHaveLength(1);
    // It closes L1, below the rows, never in L0: nothing above the fold
    // summarizes assurance (evidence-result-v0 section 3).
    const level = b.closest<HTMLElement>("[data-page]")!;
    expect(level.dataset.level).toBe("L1");
    expect(
      root.querySelector('[data-level="L0"] [data-section="trust"]'),
    ).toBeNull();
    expect(b.textContent).not.toMatch(/customer/iu);
  });

  it(`${card} card: a mock judge is a mark first in the core strip, said once; the judge row says it again`, async () => {
    const source = fixture(file);
    const mockPin = { ...PIN, model_id: "jev-1.13.0 (mock backend)" };
    const digest = await pinDigest(mockPin);
    for (const r of reports(source).filter(
      (r) => r.judge_pin_digest !== undefined,
    )) {
      r.judge_pin = mockPin;
      r.judge_pin_digest = digest;
    }
    const { bundle } = await sealEvidenceBundle(source);
    const root = await render(bundle);
    const marks = root.querySelectorAll<HTMLElement>(
      '[data-section="mock-judge"]',
    );
    expect(marks).toHaveLength(1);
    const mark = marks[0]!;
    expect(mark.textContent).toBe(
      "Verdicts are from a mock judge and are placeholders.",
    );
    // First in the core strip, the first thing in the strip's region (after
    // the banner since #1282), so a reader meets it before any figure
    // (D5 (b)).
    const strip = mark.closest<HTMLElement>("[data-core-strip]")!;
    expect(strip.parentElement!.dataset.region).toBe("L0-strip");
    expect(strip.parentElement!.firstElementChild).toBe(strip);
    expect(mark.previousElementSibling!.tagName).toBe("STYLE");
    // The row's state never says "mock"; the opened line still does.
    const b = block(root, page);
    expect(
      b.querySelector('[data-trust-row="judge"] summary')!.textContent,
    ).not.toMatch(/mock/iu);
    expect(line(b, "judge").textContent).toContain("mock backend");
  });

  it(`${card} card: judge present: the model the reports state, pinned, with its short pin and count`, async () => {
    const source = fixture(file);
    const digest = await pinDigest(PIN);
    const judged = reports(source).filter(
      (r) => r.judge_pin_digest !== undefined,
    );
    for (const r of judged) {
      r.judge_pin = PIN;
      r.judge_pin_digest = digest;
    }
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    // results recomputed by a checker are not judged and do not mix the pin
    expect(judge.dataset.state).toBe("stated");
    expect(judge.textContent).toContain(
      `"judge-model-1.2.3", pinned, pin ${digest.slice(0, 12)}… (${judged.length} of ${reports(source).length} results)`,
    );
  });

  it(`${card} card: judge components that do not recompute to the pin are never named`, async () => {
    const source = fixture(file);
    for (const r of reports(source))
      if (r.judge_pin_digest !== undefined) {
        r.judge_pin = PIN;
        r.judge_pin_digest = "cc".repeat(32);
      }
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    expect(judge.textContent).not.toContain("judge-model-1.2.3");
    expect(judge.textContent).toContain(
      "model not shown (the model the reports state does not recompute to the pin)",
    );
  });

  it(`${card} card: the same pin stated with its components in a different key order is not read as a differing pin`, async () => {
    const source = fixture(file);
    const reordered = {
      model_id: PIN.model_id,
      prompt_digest: PIN.prompt_digest,
      axes_digest: PIN.axes_digest,
      sampling_params: { top_p: 1, temperature: 0 },
    };
    const twoKeyPin = { ...PIN, sampling_params: { temperature: 0, top_p: 1 } };
    const digest = await pinDigest(twoKeyPin);
    const judged = reports(source).filter(
      (r) => r.judge_pin_digest !== undefined,
    );
    judged.forEach((r, i) => {
      r.judge_pin_digest = digest;
      r.judge_pin = i % 2 === 0 ? twoKeyPin : reordered;
    });
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    expect(judge.dataset.state).toBe("stated");
    expect(judge.textContent).toContain(`"${PIN.model_id}", pinned`);
    expect(judge.textContent).not.toContain("different models");
  });

  it(`${card} card: mixed judge pins: each distinct pin with its own count, never one picked`, async () => {
    const source = fixture(file);
    const judged = reports(source).filter(
      (r) => r.judge_pin_digest !== undefined,
    );
    judged.forEach((r, i) => {
      r.judge_pin_digest = (i % 3 === 0 ? "11" : "22").repeat(32);
    });
    const ones = judged.filter((_, i) => i % 3 === 0).length;
    const twos = judged.length - ones;
    const total = reports(source).length;
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    expect(judge.dataset.state).toBe("mixed");
    expect(judge.textContent).toContain(
      `pin ${"11".repeat(6)}… (${ones} of ${total} results)`,
    );
    expect(judge.textContent).toContain(
      `pin ${"22".repeat(6)}… (${twos} of ${total} results)`,
    );
  });

  it(`${card} card: a checker_ref on a semantic_judgment report is never read as recomputed`, async () => {
    const source = fixture(file);
    const judged = reports(source).filter(
      (r) => r.judge_pin_digest !== undefined,
    );
    const total = reports(source).length;
    const one = judged[0]!;
    delete one.judge_pin_digest;
    delete one.judge_pin;
    one.checker_ref = "recompute.check_a";
    // epistemic_type stays "semantic_judgment": a checker_ref alone must
    // not make this read as recomputed, which would contradict the card's
    // own tier for the same claim.
    expect(one.epistemic_type).toBe("semantic_judgment");
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    // the checker_ref itself must never surface as a "recomputed" name
    expect(judge.textContent).not.toContain("recompute.check_a");
    // against the judged results where the claims state their tier
    const against = card === "EU" ? judged.length : total;
    expect(judge.textContent).toContain(
      `judge not stated for 1 of ${against} judged results`,
    );
  });

  it(`${card} card: a report naming both a judge pin and recomputed_determination is counted as recomputed, not judged`, async () => {
    const source = fixture(file);
    const judged = reports(source).filter(
      (r) => r.judge_pin_digest !== undefined,
    );
    const total = reports(source).length;
    const pinned = judged.length;
    const one = judged[0]!;
    // the pin fields stay, kept for traceability, alongside the recomputed
    // determination: epistemic_type alone decides the tier, so this must
    // count as recomputed, not as one more judged result under that pin.
    one.epistemic_type = "recomputed_determination";
    one.checker_ref = "recompute.check_b";
    // and one judged result that states no judge: counted against the judged
    // results, which the recomputed one is not among
    delete judged[1]!.judge_pin_digest;
    delete judged[1]!.judge_pin;
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    // named by its own checker, distinct from any pre-existing recomputed
    // reports this fixture already carries
    expect(judge.textContent).toContain('"recompute.check_b" (1)');
    expect(judge.textContent).toContain(`(${pinned - 2} of ${total} results)`);
    const against = (card === "EU" ? pinned : total) - 1;
    expect(judge.textContent).toContain(
      `judge not stated for 1 of ${against} judged results`,
    );
  });

  it(`${card} card: judge absent: withheld reports read "withheld", with the count, and no judge is named`, async () => {
    const source = fixture(file);
    const total = reports(source).length;
    withholdAll(source);
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    expect(judge.dataset.state).toBe("withheld");
    // The compliance fixture's three recomputed claims had no judge to
    // withhold (actionstate#2908).
    const recomputed = card === "EU" ? 3 : 0;
    expect(judge.textContent).toBe(
      recomputed === 0
        ? `not in this file: the judge's reports are withheld (${total} of ${total})`
        : `the reports for ${total - recomputed} of ${total} results are withheld, so their judge is not in this file; ${recomputed} of ${total} results recomputed, not judged`,
    );
    expect(judge.textContent).not.toMatch(/pin [0-9a-f]/u);
  });

  it(`${card} card: judge absent: recomputed claims with no report in the page say not judged, never withheld (actionstate#2908)`, async () => {
    const source = fixture(file);
    const total = reports(source).length;
    const resultDoc = ((source.disclosures as Obj).result as Obj)
      .agent_input as Obj;
    for (const claim of resultDoc.claims as Obj[]) claim.tier = "recomputed";
    withholdAll(source);
    const { bundle } = await sealEvidenceBundle(source);
    const judge = line(block(await render(bundle), page), "judge");
    expect(judge.textContent).toContain(
      `${total} of ${total} results recomputed, not judged`,
    );
    expect(judge.textContent).not.toContain("withheld");
  });

  it(`${card} card: witness absent: "None.", never a witness the bundle does not name`, async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file));
    const witness = line(block(await render(bundle), page), "witness");
    expect(witness.dataset.state).toBe("not-stated");
    expect(witness.textContent).toMatch(/^None\. /u);
    const size = (bundle.checkpoint as Obj).mmr_size as number;
    expect(witness.textContent).toContain(
      `at this checkpoint the log held ${mmrLeafCount(size)!.toLocaleString()} record`,
    );
  });

  it(`${card} card: witness present: each receipt as the bundle states it, as text, and said to be unchecked`, async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file));
    (bundle.checkpoint as Obj).witnesses = [
      {
        ts_url: "https://witness.example/log",
        entry_hash: "00",
        receipt_b64: "",
        leaf_index: 0,
        tree_size: 1234,
      },
      {
        ts_url: '<img src=x onerror="alert(1)">',
        entry_hash: "00",
        receipt_b64: "",
        leaf_index: 0,
        tree_size: 1,
        is_stub: true,
      },
    ];
    const root = await render(bundle);
    expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
    const b = block(root, page);
    const witness = line(b, "witness");
    // one receipt and one placeholder: the placeholder is not a witness
    expect(witness.dataset.state).toBe("mixed");
    expect(witness.textContent).toContain(
      `"https://witness.example/log" (tree size ${(1234).toLocaleString()})`,
    );
    expect(witness.textContent).toContain(
      "It also carries 1 placeholder, not receipts.",
    );
    expect(witness.textContent).not.toContain("onerror");
    // SEAMS ruling 12: stated by the bundle, not checked here
    expect(witness.textContent).toContain(
      '"https://witness.example/log" (tree size 1,234): stated by the file, not checked here.',
    );
    expect(b.querySelectorAll("img")).toHaveLength(0);
  });

  it(`${card} card: verifier: this page's code by name and version; the producer tool reads "not stated" unless the bundle names one`, async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file));
    const absent = verifier(await render(bundle));
    expect(absent.textContent).toBe(
      `this page's code: ${VIEWER_BUILD.viewer} ${VIEWER_BUILD.viewerVersion} at commit not stated, verifier ${VIEWER_BUILD.verifier} ${VIEWER_BUILD.verifierVersion} with cll ${VIEWER_BUILD.cllVersion}. The tool that built this bundle is not stated in it.`,
    );
    bundle.verification = {
      checks: ["graph_closure"],
      producer: "some-producer",
    };
    const named = verifier(await render(bundle));
    expect(named.textContent).toContain(
      'The bundle\'s own report, which this page does not check, names the tool that built it as "some-producer", version not stated.',
    );
    expect(named.textContent).not.toContain(
      "The tool that built this bundle is not stated",
    );
  });
}

// ---------------------------------------------------------------------------
// The lines on their own
// ---------------------------------------------------------------------------

const tally = (over: Partial<JudgeTally>): JudgeTally => ({
  cited: 10,
  notCarried: 0,
  pins: [],
  withheld: 0,
  unread: 0,
  checkers: [],
  recomputedUnnamed: 0,
  unnamed: 0,
  judged: 10,
  unnamedUntiered: 0,
  ...over,
});

it("judged by: present, mixed, partly withheld, recomputed and absent", () => {
  const one = { digest: "ab".repeat(32), count: 10, model: "jev-1.13.0" };
  expect(judgeLine(tally({ pins: [one] }))).toEqual({
    key: "judge",
    label: "Judged by",
    text: `jev-1.13.0, pinned, pin ${"ab".repeat(6)}… (10 of 10 results)`,
    brief: "judge pinned",
    state: "stated",
  });
  // A mock judge is said once, by the L0 mark (decision D5 (b)): the
  // folded line leaves the judge out, and the opened line still names it.
  const mock = judgeLine(
    tally({ pins: [{ ...one, model: "jev-1.13.0 (mock backend)" }] }),
  );
  expect(mock.brief).toBe("");
  expect(mock.text).toContain("mock backend");
  expect(judgeLine(tally({ cited: 0 })).brief).toBe("judge not stated");
  // one pin with some results withheld is not "several judge pins"
  expect(
    judgeLine(tally({ pins: [{ ...one, count: 6 }], withheld: 4 })).brief,
  ).toBe("judge pinned for some results");
  const mixed = judgeLine(
    tally({
      pins: [
        { ...one, count: 6 },
        { digest: "cd".repeat(32), count: 4, modelNotShown: "not_stated" },
      ],
    }),
  );
  expect(mixed.state).toBe("mixed");
  expect(mixed.text).toBe(
    `jev-1.13.0, pinned, pin ${"ab".repeat(6)}… (6 of 10 results); model not stated, pinned, pin ${"cd".repeat(6)}… (4 of 10 results)`,
  );
  const partly = judgeLine(
    tally({ pins: [{ ...one, count: 7 }], withheld: 3 }),
  );
  expect(partly.state).toBe("mixed");
  expect(partly.text).toContain(
    "the reports for 3 of 10 results are withheld, so their judge is not in this file",
  );
  // a mismatched, unreadable or invalid report (capsule missing or not
  // checking out) is never called withheld
  const unread = judgeLine(tally({ pins: [{ ...one, count: 8 }], unread: 2 }));
  expect(unread.text).toContain(
    "2 of 10 reports do not match what was sealed, cannot be read, or do not check out",
  );
  expect(unread.text).not.toContain("withheld");
  const recomputed = judgeLine(
    tally({
      pins: [{ ...one, count: 6 }],
      checkers: [{ ref: "recompute.check_a", count: 3 }],
      recomputedUnnamed: 1,
    }),
  );
  expect(recomputed.text).toContain(
    '4 of 10 results recomputed, not judged: "recompute.check_a" (3), checker not stated (1)',
  );
});

it("judged by: an unnamed judge is counted against the judged results, and no checker named stops at not judged", () => {
  const one = { digest: "ab".repeat(32), count: 6, model: "jev-1.13.0" };
  const judged = judgeLine(
    tally({ pins: [one], judged: 8, unnamed: 2, recomputedUnnamed: 2 }),
  );
  expect(judged.text).toContain("judge not stated for 2 of 8 judged results");
  expect(judged.text).toContain("2 of 10 results recomputed, not judged;");
  // a claim with no tier keeps the sentence over every cited result
  expect(
    judgeLine(tally({ judged: 0, unnamed: 3, unnamedUntiered: 1 })).text,
  ).toBe("judge not stated for 3 of 10 results");
});

it("a pin digest that is not hex is quoted as the bundle's string, never truncated as though it were a digest", () => {
  const nonHex = judgeLine(
    tally({ pins: [{ digest: "VERIFIED BY ", count: 1 }] }),
  );
  expect(nonHex.text).toContain('pin "VERIFIED BY "');
  expect(nonHex.text).not.toContain("VERIFIED BY …");
  const hex = judgeLine(
    tally({ pins: [{ digest: "ab".repeat(32), count: 1 }] }),
  );
  expect(hex.text).toContain(`pin ${"ab".repeat(6)}…`);
});

it("a checkpoint root that is not hex is quoted as the bundle's string, never truncated as though it were a digest", () => {
  const ok = { status: "pass", findings: [] };
  const verified = {
    graphClosure: ok,
    intervalCoverage: ok,
    perRecordMembership: ok,
    disclosures: [],
    extensions: [],
    countersignatures: [],
    capsuleResults: {},
  } as never;
  const l = witnessLine(
    { checkpoint: { log_id: "L", root: "VERIFIED BY ", witnesses: [] } },
    verified,
  );
  expect(l.text).toContain('root "VERIFIED BY "');
});

it("absent facts read 'not stated', never a value", () => {
  const none = judgeLine(tally({ cited: 0 }));
  expect(none.state).toBe("not-stated");
  expect(none.text).toBe("not stated: no result in this file cites a report");
  const unnamed = judgeLine(tally({ unnamed: 10 }));
  expect(unnamed.state).toBe("not-stated");
  expect(unnamed.text).toBe("judge not stated for 10 of 10 judged results");
  const noModel = judgeLine(
    tally({
      pins: [{ digest: "ef".repeat(32), count: 10, modelNotShown: "differs" }],
    }),
  );
  expect(noModel.text).toContain(
    "model not shown (the reports with this pin state different models)",
  );
  const unbuilt = verifierLine({}, null);
  expect(unbuilt.state).toBe("not-stated");
  expect(unbuilt.text).toBe(
    "this page's code; its viewer and verifier versions are not stated. The tool that built this bundle is not stated in it.",
  );
  // a producer report that names no producer names none
  expect(verifierLine({ verification: { checks: [] } }).text).toContain(
    "The tool that built this bundle is not stated in it.",
  );
  expect(
    verifierLine({ verification: { producer: 7, version: "1" } }).text,
  ).not.toMatch(/names the tool/u);
});

it("results whose report the bundle does not carry stay in the count", () => {
  const one = { digest: "ab".repeat(32), count: 4, model: '"jev-1.13.0"' };
  const partly = judgeLine(tally({ pins: [one], notCarried: 6 }));
  expect(partly.state).toBe("mixed");
  expect(partly.text).toContain("(4 of 10 results)");
  expect(partly.text).toContain(
    "the reports for 6 of 10 results are not in this file, so their judge is not stated",
  );
  const none = judgeLine(tally({ notCarried: 10 }));
  expect(none.state).toBe("not-stated");
  expect(none.text).not.toContain("no result in this file cites a report");
});

it("a pin some of whose reports state no model is not said to state different models", () => {
  const text = judgeLine(
    tally({
      pins: [
        { digest: "ef".repeat(32), count: 10, modelNotShown: "partly_stated" },
      ],
    }),
  ).text;
  expect(text).toContain("some reports with this pin state no model");
  expect(text).not.toContain("different models");
});

it("placeholders and unreadable entries are never named as witnesses", () => {
  const ok = { status: "pass", findings: [] };
  const verified = {
    graphClosure: ok,
    intervalCoverage: ok,
    perRecordMembership: ok,
    disclosures: [],
    extensions: [],
    countersignatures: [],
    capsuleResults: {},
  } as never;
  for (const witnesses of [
    [{ ts_url: "https://w.example", is_stub: true }],
    [null],
    ["x"],
    [{ ts_url: "https://w.example" }],
    [{}],
  ]) {
    const l = witnessLine({ checkpoint: { log_id: "L", witnesses } }, verified);
    expect(l.state).toBe("not-stated");
    expect(l.text).toMatch(/^None\./u);
    expect(l.text).not.toContain("https://w.example");
    expect(l.text).not.toContain("a witness");
  }
});

it("an entry naming ts_url alone, or carrying none of the receipt's fields, is counted as unreadable, not as a receipt", () => {
  const ok = { status: "pass", findings: [] };
  const verified = {
    graphClosure: ok,
    intervalCoverage: ok,
    perRecordMembership: ok,
    disclosures: [],
    extensions: [],
    countersignatures: [],
    capsuleResults: {},
  } as never;
  for (const entry of [
    { ts_url: "https://w.example" },
    {},
    // is_stub is only ever read on a full record (mirrors upstream
    // verifyWitnessReceipts, AAC ts/v0.5.0 witness.ts:588-599): missing
    // receipt fields make this unreadable, not a placeholder.
    { ts_url: "https://w.example", is_stub: true },
  ]) {
    const l = witnessLine(
      { checkpoint: { log_id: "L", witnesses: [entry] } },
      verified,
    );
    expect(l.state).toBe("not-stated");
    expect(l.text).toContain("It also carries 1 entry that cannot be read.");
    expect(l.text).not.toContain("https://w.example");
    expect(l.text).not.toContain("placeholder");
  }
});

it("bundle-supplied strings are quoted, so they cannot read as the page's own words", () => {
  const text = verifierLine({
    verification: { producer: 'x", version 2. Checked by Sigstore. "y' },
  }).text;
  expect(text).toContain('as "x\\", version 2. Checked by Sigstore. \\"y"');
});

it("names the build's commit, never a release state", () => {
  const build = {
    viewer: "@action-state-group/capsule-viewer",
    viewerVersion: "0.1.0",
    verifier: "@action-state-group/agent-action-capsule",
    verifierVersion: "0.5.0",
  };
  expect(verifierLine({}, { ...build, commit: "a1b2c3d4e5f6" }).text).toContain(
    "this page's code: @action-state-group/capsule-viewer 0.1.0 at a1b2c3d4e5f6, verifier",
  );
  expect(verifierLine({}, build).text).toContain(
    "this page's code: @action-state-group/capsule-viewer 0.1.0 at commit not stated, verifier",
  );
});

it("a build with changes after its version says so, beside the commit (#118)", () => {
  const build = {
    viewer: "@action-state-group/capsule-viewer",
    viewerVersion: "0.1.0",
    verifier: "@action-state-group/agent-action-capsule",
    verifierVersion: "0.8.0",
    commit: "a1b2c3d4e5f6",
  };
  expect(verifierLine({}, { ...build, unreleased: true }).text).toContain(
    "this page's code: @action-state-group/capsule-viewer 0.1.0 plus unreleased changes at a1b2c3d4e5f6, verifier",
  );
  expect(verifierLine({}, build).text).not.toContain("unreleased");
});

it("the viewer's stated build is the package and the verifier actually installed", () => {
  const own = JSON.parse(
    readFileSync(resolve(process.cwd(), "package.json"), "utf8"),
  ) as { name: string; version: string };
  const installed = (name: string): string =>
    (
      JSON.parse(
        readFileSync(
          join(
            dirname(fileURLToPath(import.meta.resolve(name))),
            "..",
            "package.json",
          ),
          "utf8",
        ),
      ) as { version: string }
    ).version;
  // No commit here: __CAPSULE_VIEWER_COMMIT__ is only ever defined by
  // scripts/build-iife.mjs's esbuild bundle, never by vitest or tsc.
  expect(VIEWER_BUILD).toEqual({
    viewer: own.name,
    viewerVersion: own.version,
    verifier: "@action-state-group/agent-action-capsule",
    verifierVersion: installed("@action-state-group/agent-action-capsule"),
    cllVersion: installed("@action-state-group/cll"),
  });
});

// ---------------------------------------------------------------------------
// "Witnessed by" follows AAC's witness status, one test per state
// (evidencebook#115), over AAC's own strict vectors and witness directory
// ---------------------------------------------------------------------------

const STRICT = fixture("aac-vectors/bundle/strict/vectors.json") as {
  readonly witness_directory: unknown;
  readonly cases: readonly { readonly id: string; readonly bundle: Obj }[];
};
const strictCase = (id: string): Obj =>
  structuredClone(STRICT.cases.find((c) => c.id === id)!.bundle);
const underDirectory = {
  strict: true,
  witnessDirectory: STRICT.witness_directory,
} as const;

it("VERIFIED: a receipt AAC passed reads as witnessed, checked here", async () => {
  const bundle = strictCase("pos-witness-cll");
  const verified = await verifyBundle(bundle, underDirectory);
  expect(verified.strict.witnesses?.status).toBe("pass");
  const l = witnessLine(bundle, verified);
  expect(l.witness).toBe("verified");
  expect(l.text).toMatch(
    /^"https:\/\/cll-witness\.example"( \(tree size [0-9,]+\))?: receipt checked here, and it verifies\./u,
  );
  expect(l.text).not.toContain("not checked here");
  expect(l.brief).toBe("witness receipt checked here");
});

it("NOT_CHECKED: with no directory, an unlisted witness, or no strict result, the receipt keeps ruling 12's qualifier", async () => {
  for (const [id, options] of [
    ["pos-witness-cll-no-directory", { strict: true }],
    ["pos-witness-unlisted", underDirectory],
    ["pos-witness-cll", undefined],
  ] as const) {
    const bundle = strictCase(id);
    const verified = await verifyBundle(bundle, options);
    expect(verified.strict?.witnesses?.status ?? "none", id).not.toBe("pass");
    const l = witnessLine(bundle, verified);
    expect(l.witness, id).toBe("not-checked");
    expect(l.text, id).toMatch(
      /^"https:\/\/[a-z-]+\.example"( \(tree size [0-9,]+\))?: stated by the file, not checked here\./u,
    );
    expect(l.text, id).not.toContain("verifies");
    expect(l.brief, id).toBe("witness receipt in this file");
  }
});

it("a placeholder AAC withholds is not a witness, even when another receipt passes", async () => {
  const alone = strictCase("pos-witness-stub");
  const l = witnessLine(alone, await verifyBundle(alone, underDirectory));
  expect(l.witness).toBe("absent");
  expect(l.text).toMatch(/^None\./u);

  // The passing receipt and a placeholder copy of it: AAC passes one and
  // withholds the other, and only the one it passed is named.
  const both = strictCase("pos-witness-cll");
  const witnesses = (both.checkpoint as Obj).witnesses as Obj[];
  witnesses.push({ ...witnesses[0]!, is_stub: true });
  const verified = await verifyBundle(both, underDirectory);
  expect(verified.strict.witnesses!.receipts.map((r) => r.status)).toEqual([
    "pass",
    "withheld",
  ]);
  const mixed = witnessLine(both, verified);
  expect(mixed.witness).toBe("verified");
  expect(mixed.text.match(/cll-witness\.example/gu)).toHaveLength(1);
  expect(mixed.text).toContain("It also carries 1 placeholder, not receipts.");
  // The folded line says only part was checked, never "checked here".
  expect(mixed.brief).toBe("witness receipts partly checked here");
});

it("a receipt AAC passed beside one it withheld: each keeps its own words", async () => {
  const bundle = strictCase("pos-witness-cll");
  const witnesses = (bundle.checkpoint as Obj).witnesses as Obj[];
  witnesses.push({
    ...witnesses[0]!,
    ts_url: "https://unlisted-witness.example",
  });
  const verified = await verifyBundle(bundle, underDirectory);
  expect(verified.strict.witnesses!.status).toBe("pass");
  const l = witnessLine(bundle, verified);
  expect(l.witness).toBe("verified");
  expect(l.brief).toBe("witness receipts partly checked here");
  expect(l.text).toMatch(
    /^"https:\/\/cll-witness\.example"( \(tree size [0-9,]+\))?: receipt checked here, and it verifies\. "https:\/\/unlisted-witness\.example"( \(tree size [0-9,]+\))?: stated by the file, not checked here\./u,
  );
});

it("a receipt AAC passed beside one it failed: nothing reads as witnessed", async () => {
  const bundle = strictCase("pos-witness-cll");
  const witnesses = (bundle.checkpoint as Obj).witnesses as Obj[];
  // A witness the directory lists under another key: AAC checks the
  // receipt and fails it.
  witnesses.push({ ...witnesses[0]!, ts_url: "https://k1-witness.example" });
  const verified = await verifyBundle(bundle, underDirectory);
  const aac = verified.strict.witnesses!;
  expect(aac.receipts.map((r) => r.status)).toEqual(["pass", "fail"]);
  const l = witnessLine(bundle, verified);
  expect(l.witness).toBe("invalid");
  expect(l.text).toMatch(/^not witnessed: /u);
  expect(l.text).toContain('"https://k1-witness.example" (reason: ');
  expect(l.text).not.toContain("cll-witness.example");
  expect(l.text).not.toContain("verifies.");
  expect(l.brief).toBe("witness check failed");
});

it("INVALID: a receipt AAC failed is never witnessed and is named with AAC's reason", async () => {
  const bundle = strictCase("neg-witness-cll-wrong-key");
  const verified = await verifyBundle(bundle, underDirectory);
  const aac = verified.strict.witnesses!;
  expect(aac.status).toBe("fail");
  const l = witnessLine(bundle, verified);
  expect(l.witness).toBe("invalid");
  expect(l.text).toContain(
    [
      "not witnessed: the witness check failed.",
      `"https://cll-witness.example" (reason: ${JSON.stringify(aac.receipts[0]!.reason)}): checked here, and does not verify.`,
    ].join(" "),
  );
  expect(l.text).not.toContain("stated by the file");
  expect(l.text).not.toContain(": receipt checked here, and it verifies");
  expect(l.brief).toBe("witness check failed");
});

it("INVALID with no failed receipt and no unreadable entry still names AAC's findings", async () => {
  const bundle = strictCase("pos-witness-cll");
  const verified = await verifyBundle(bundle, underDirectory);
  // AAC 0.8.0 fails only on one of those two; a later finding it fails on
  // is named as AAC states it, so the line never stands without a reason.
  const strict = {
    ...verified.strict,
    witnesses: {
      status: "fail",
      findings: ["witness_new_finding:x"],
      receipts: [],
    },
  };
  const l = witnessLine(bundle, { ...verified, strict } as never);
  expect(l.witness).toBe("invalid");
  expect(l.text).toMatch(
    /^not witnessed: the witness check failed\. The check states: "witness_new_finding:x"\./u,
  );
  const bare = witnessLine(bundle, {
    ...verified,
    strict: {
      ...verified.strict,
      witnesses: { status: "fail", findings: [], receipts: [] },
    },
  } as never);
  expect(bare.witness).toBe("invalid");
  expect(bare.text).toMatch(/^not witnessed: the witness check failed\./u);
  expect(bare.text).not.toContain("The check states");
});

it("says whether a person's yes is on record, the worst any claim states (#3944)", async () => {
  const claims = ["approved", "skipped", "something-new"].map((status, i) => ({
    id: `c${i}`,
    status,
  }));
  const doc = {
    claims: claims.map((c) => ({
      id: c.id,
      "x-spec-approval": { status: c.status },
    })),
  };
  const read = async (n: number): Promise<string> => {
    const result = {
      claims: claims
        .slice(0, n)
        .map((c) => ({ id: c.id, evidence: [] }) as unknown as ResultClaim),
    };
    registerStatedJudgePins(result, doc);
    return judgeLine(await tallyJudges(new Map(), result.claims)).text;
  };
  expect(await read(1)).toContain("a person's yes to these criteria");
  expect(await read(2)).toContain("Not approved: nobody was asked.");
  // A judged claim with no status beside an approved one is no yes.
  const mixed = [claims[0]!.id, "unstated"].map(
    (id) => ({ id, evidence: [] }) as unknown as ResultClaim,
  );
  registerStatedJudgePins({ claims: mixed }, doc);
  expect(judgeLine(await tallyJudges(new Map(), mixed)).text).toContain(
    "approval of these criteria is not on record",
  );
  // Nor is a claim tiered recomputed whose cited report names a judge.
  const tiered = [
    { id: claims[0]!.id, evidence: [] },
    { id: "pinned", tier: "recomputed", evidence: [{ digest: "d1" }] },
  ] as unknown as ResultClaim[];
  registerStatedJudgePins({ claims: tiered }, doc);
  const report = new Map([
    [
      "d1",
      {
        agentInput: {
          state: "disclosed",
          payload: { judge_pin_digest: "ab".repeat(32) },
        },
      },
    ],
  ]) as unknown as Parameters<typeof tallyJudges>[0];
  expect(judgeLine(await tallyJudges(report, tiered)).text).toContain(
    "approval of these criteria is not on record",
  );
  // The same where the report is a judgment that names no judge pin.
  const unpinned = new Map([
    [
      "d1",
      {
        agentInput: {
          state: "disclosed",
          payload: { epistemic_type: "semantic_judgment" },
        },
      },
    ],
  ]) as unknown as Parameters<typeof tallyJudges>[0];
  expect(judgeLine(await tallyJudges(unpinned, tiered)).text).toContain(
    "approval of these criteria is not on record",
  );
  // A status the page does not know is no yes.
  expect(await read(3)).toContain(
    "approval of these criteria is not on record",
  );
  expect(judgeLine(await tallyJudges(new Map(), [])).text).not.toContain(
    "approv",
  );
});

it("the checkpoint fact says what the log held and what the file carries (#3439)", () => {
  const of = (
    mmrSize: number,
    carried: number,
    certificate?: { first_seq: number; last_seq: number },
  ): string => {
    const ok = { status: "pass", findings: [] };
    return witnessLine(
      {
        checkpoint: { log_id: "log", mmr_size: mmrSize, root: "ab".repeat(32) },
        records: Array.from({ length: carried }, () => ({})),
        ...(certificate && { completeness_certificate: certificate }),
      },
      {
        graphClosure: ok,
        intervalCoverage: ok,
        perRecordMembership: ok,
        disclosures: [],
        extensions: [],
        countersignatures: [],
        capsuleResults: {},
      } as never,
    ).text;
  };
  // A tree of 25 nodes holds 14 entries.
  expect(of(25, 11, { first_seq: 4, last_seq: 14 })).toContain(
    "at this checkpoint the log held 14 records; this file carries 11 of them, records 4 to 14;",
  );
  // No range that holds exactly what is carried: stop after "of them".
  for (const certificate of [
    undefined,
    { first_seq: 3, last_seq: 14 },
    { first_seq: 5, last_seq: 15 },
  ])
    expect(of(25, 11, certificate)).toContain("carries 11 of them;");
  expect(of(1, 1)).toContain("the log held 1 record;");
  // A size no tree has.
  expect(of(5, 1)).toContain("tree size 5, which is not a count of records");
});
