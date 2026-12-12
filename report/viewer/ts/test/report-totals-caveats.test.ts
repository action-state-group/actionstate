// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#541: what the EU AI Act Results' sealed totals count that a
// reader would not expect, said beside the totals. Every assertion fails on
// main, where the page says none of it.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import { openToggle } from "../src/report-levels.js";
import { DEFAULT_PACKS } from "../src/contract-report-wording.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

async function page(mutate?: (source: Obj) => void): Promise<HTMLElement> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  mutate?.(source);
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

const caveat = (root: HTMLElement, name: string): string | undefined =>
  root.querySelector(`[data-totals-caveat="${name}"]`)?.textContent ??
  undefined;

it("says how many counted evaluations are for obligations the producer marks as applying later, and that the totals count them (#541.1)", async () => {
  const root = await page();
  expect(caveat(root, "later")).toBe(
    "3 of the 9 rule checks in the sealed totals (3 Met, 0 Not met, 0 Not decided) are for obligations whose own applicability note says they apply from a later date. That note is the producer's, not checked here, and the sealed totals above count these rule checks.",
  );
  // The old line no longer calls every counted requirement "in force".
  expect(
    root.querySelector('[data-sealed-counts="all-terms"]')?.textContent,
  ).not.toMatch(/requirement in force/u);
});

it("draws no later note when no obligation is marked as applying later (#541.1)", async () => {
  const root = await page((source) => {
    const ext = source.extensions as Obj;
    const block = ext["eu-ai-act-compliance/v1"] as {
      obligations: { applicability: { status: string } }[];
    };
    for (const o of block.obligations) o.applicability.status = "in_force";
  });
  expect(caveat(root, "later")).toBeUndefined();
});

it("separates recomputed Met results from judged ones, in the singular for one, and says the same rule can read Met or did not apply (#541.3)", async () => {
  const root = await page();
  expect(caveat(root, "recomputed")).toBe(
    '1 of the 5 Met in the sealed totals is a recomputed rule result, not judged: it states in its own rationale what it checked. A requirement with no claim for a conversation reads "did not apply" there, and the Result gives no reason for it. So the same rule can read Met in one conversation and "did not apply" in another; which one is the producer\'s choice.',
  );
});

it("says beside the totals what the producer says about quality sampling, and that this page cannot check it ran (#541.4)", async () => {
  const root = await page();
  expect(caveat(root, "quality")).toBe(
    '6 of the rule checks in the sealed totals were judged by a model. This page cannot check that a sampling ran; the protocol is under "Quality of judged results" below. The producer\'s note on its quality sampling: "Not run in this mock build."',
  );
});

it("falls back to a line without the note when the protocol carries none (#541.4)", async () => {
  const root = await page((source) => {
    delete (
      ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
        .quality_protocol as Obj
    ).note;
  });
  expect(caveat(root, "quality")).toMatch(
    /^6 of the rule checks in the sealed totals were judged by a model\. Whether any were quality-sampled/u,
  );
});

it("says the report declares no quality sampling when it has no protocol (#541.4)", async () => {
  const root = await page((source) => {
    delete ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
      .quality_protocol;
  });
  expect(caveat(root, "quality")).toBe(
    "6 of the rule checks in the sealed totals were judged by a model. This report declares no quality sampling of them.",
  );
});

it("explains an unknown result against Not decided beside the coverage line (#541.2), and says no more than the zero when there is none", async () => {
  const none = await page();
  const line = none.querySelector("[data-unknown]")?.textContent;
  expect(line).toContain("0 rule checks with an unknown result");
  expect(line).not.toContain("the producer marked its evidence as unknown");
  // The explanation stays for a nonzero count, in each default pack.
  for (const grouping of ["lines", "groups", "generic"] as const) {
    const entries = DEFAULT_PACKS[grouping].entries;
    expect(entries["front.agg.unknown.other"]).toContain(
      "the producer marked its evidence as unknown; not the same as Not decided",
    );
    // Each grouping counts its own unit: rule checks on the Outcomes page.
    expect(entries["front.agg.unknown.none"]).toBe(
      grouping === "lines"
        ? "{n} rule checks with an unknown result"
        : "{n} rule checks with an unknown result",
    );
  }
});

it("lists each requirement's exceptions with links to the sessions before the table, so a failing row is found without opening cards (#541.5)", async () => {
  const root = await page();
  const box = root.querySelector('[data-section="exceptions"]')!;
  expect(box).not.toBeNull();
  expect(box.querySelector("h3")?.textContent).toBe(
    "Where requirements were Not met",
  );
  const items = [...box.querySelectorAll("li")];
  expect(items.length).toBeGreaterThan(0);
  for (const li of items)
    expect(li.querySelector("a")?.getAttribute("href")).toMatch(
      /^#(case|rule)-/u,
    );
  // Before the requirements table.
  expect(
    box.compareDocumentPosition(root.querySelector("table.sum")!) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

it("draws a session's full card once; a later requirement that lists it gets one linking line (#541.5)", async () => {
  const root = await page();
  const toggles = [
    ...root.querySelectorAll<HTMLDetailsElement>('[data-records="sessions"]'),
  ];
  expect(toggles.length).toBeGreaterThan(1);
  for (const toggle of toggles) openToggle(toggle);
  const cards = new Map<string, number>();
  for (const card of root.querySelectorAll<HTMLElement>("details.session"))
    cards.set(
      card.dataset.session!,
      (cards.get(card.dataset.session!) ?? 0) + 1,
    );
  expect(cards.size).toBeGreaterThan(0);
  for (const n of cards.values()) expect(n).toBe(1);
  // The same session is listed under more than one requirement: the later
  // ones are lines that link to the card.
  const refs = [...root.querySelectorAll<HTMLElement>("[data-session-ref]")];
  expect(refs.length).toBeGreaterThan(0);
  // The card, or a rule's row on it (#1281).
  for (const ref of refs)
    expect(caseOf(ref.querySelector("a")!.getAttribute("href")!)).toBe(
      ref.dataset.sessionRef,
    );
});

/** The case a link names: a card's address, or a rule row's (#1281). */
const caseOf = (href: string): string =>
  href.startsWith("#rule-")
    ? decodeURIComponent(href.slice(6).split("/")[0]!)
    : decodeURIComponent(href.slice("#case-".length));

it("a session link reveals its card again after the reader closed the requirement, with no hash change (#541.5)", async () => {
  const root = await page();
  document.body.append(root);
  const link = root.querySelector<HTMLAnchorElement>(
    '[data-section="exceptions"] a',
  )!;
  // The session's one card, in All obligations' conversation list
  // (capsule-viewer#801): the link opens it, again after it was closed.
  const card = root.querySelector<HTMLDetailsElement>(
    `[data-view-conversations] details[data-case="${link.dataset.case ?? caseOf(link.getAttribute("href")!)}"]`,
  )!;
  expect(card.open).toBe(false);
  link.click();
  expect(card.open).toBe(true);
  card.open = false;
  link.click();
  expect(card.open).toBe(true);
  root.remove();
});

// capsule-viewer#1143: a mock judge's verdicts are not "judged by a model".

const MOCK = "jev-1.13.0 (mock backend, no model read the conversation)";
const LIVE = "judge-model-1.2.3";
const ALL_MOCK =
  "6 of the rule checks in the sealed totals are placeholder verdicts from a mock judge, not a model's judgment.";
const SOME_MOCK =
  "6 of the rule checks in the sealed totals were judged, some by a mock judge whose verdicts are placeholders, not a model's judgment.";
const SPLIT =
  "6 of the rule checks in the sealed totals were judged: 5 by a model and 1 by a mock judge, whose verdicts are placeholders, not a model's judgment.";
const BY_MODEL =
  "6 of the rule checks in the sealed totals were judged by a model.";

const pinFor = async (
  model: string,
  version?: string,
): Promise<{ digest: string; pin: Obj }> => {
  const parts = {
    model_id: model,
    prompt_digest: "aa".repeat(32),
    axes_digest: "bb".repeat(32),
  };
  const digest = await jsonDigest({
    ...parts,
    model_version: version ?? null,
    sampling_params: null,
  });
  return {
    digest,
    pin: version === undefined ? parts : { ...parts, model_version: version },
  };
};

/** The judged claims of the fixture, each with the report it cites. */
function judgedClaims(source: Obj): { claim: Obj; report: Obj }[] {
  const disclosures = source.disclosures as Obj;
  const doc = (disclosures.result as Obj).agent_input as Obj;
  return (doc.claims as Obj[])
    .filter((claim) => claim.tier === "judged")
    .map((claim) => ({
      claim,
      report: (
        disclosures[
          ((claim.evidence as Obj[])[0] as Obj).digest as string
        ] as Obj
      ).agent_input as Obj,
    }));
}

/** Each judged claim's report states the pin `of(i)` gives. */
async function reportPins(
  of: (i: number) => { model: string; version?: string; bare?: boolean },
  mutate?: (source: Obj) => void,
): Promise<HTMLElement> {
  const pins = await Promise.all(
    Array.from({ length: 6 }, (_, i) => pinFor(of(i).model, of(i).version)),
  );
  return page((source) => {
    for (const [i, { report }] of judgedClaims(source).entries()) {
      report.judge_pin_digest = pins[i]!.digest;
      if (of(i).bare === true) delete report.judge_pin;
      else report.judge_pin = pins[i]!.pin;
    }
    mutate?.(source);
  });
}

it("says a mock judge's evaluations are placeholders, in each quality sampling branch (#1143)", async () => {
  const protocol = (source: Obj): Obj =>
    (source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj;
  const noted = await reportPins(() => ({ model: MOCK }));
  expect(caveat(noted, "quality")).toBe(
    `${ALL_MOCK} This page cannot check that a sampling ran; the protocol is under "Quality of judged results" below. The producer's note on its quality sampling: "Not run in this mock build."`,
  );
  const nonote = await reportPins(
    () => ({ model: MOCK }),
    (source) => {
      delete (protocol(source).quality_protocol as Obj).note;
    },
  );
  expect(caveat(nonote, "quality")).toContain(
    `${ALL_MOCK} Whether any were quality-sampled`,
  );
  const none = await reportPins(
    () => ({ model: MOCK }),
    (source) => {
      delete protocol(source).quality_protocol;
    },
  );
  expect(caveat(none, "quality")).toBe(
    `${ALL_MOCK} This report declares no quality sampling of them.`,
  );
});

it("gives the split when every counted pin names its judge, in each quality sampling branch (#1143)", async () => {
  const mixed = (i: number) => ({ model: i === 0 ? MOCK : LIVE });
  expect(caveat(await reportPins(mixed), "quality")).toContain(
    `${SPLIT} This page cannot check that a sampling ran`,
  );
  const nonote = await reportPins(mixed, (source) => {
    delete (
      ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
        .quality_protocol as Obj
    ).note;
  });
  expect(caveat(nonote, "quality")).toContain(
    `${SPLIT} Whether any were quality-sampled`,
  );
  const none = await reportPins(mixed, (source) => {
    delete ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
      .quality_protocol;
  });
  expect(caveat(none, "quality")).toBe(
    `${SPLIT} This report declares no quality sampling of them.`,
  );
});

it("gives no figures when some counted pin names no model (#1143)", async () => {
  // The other pins' reports carry no components: nothing is said of them.
  const unnamed = await reportPins((i) =>
    i === 0 ? { model: MOCK } : { model: LIVE, bare: true },
  );
  expect(caveat(unnamed, "quality")).toContain(SOME_MOCK);
});

it("keeps the line for a live judge, and for a version that merely says mock (#1143)", async () => {
  const live = await reportPins(() => ({ model: LIVE }));
  expect(caveat(live, "quality")).toContain(BY_MODEL);
  const version = await reportPins(() => ({
    model: LIVE,
    version: "mock-compatible",
  }));
  expect(caveat(version, "quality")).toContain(BY_MODEL);
});

it("reads a mock id that is only partly stated, or too long to display whole (#1143)", async () => {
  const partly = await reportPins((i) => ({ model: MOCK, bare: i > 0 }));
  expect(caveat(partly, "quality")).toContain(ALL_MOCK);
  const long = await reportPins(() => ({
    model: `${"m".repeat(150)} (mock backend, no model read the evidence)`,
  }));
  expect(caveat(long, "quality")).toContain(ALL_MOCK);
});

it("does not read a mock from components that do not recompute to the pin (#1143)", async () => {
  const root = await reportPins(
    () => ({ model: MOCK }),
    (source) => {
      for (const { report } of judgedClaims(source))
        report.judge_pin_digest = "cc".repeat(32);
    },
  );
  expect(caveat(root, "quality")).toContain(BY_MODEL);
});

it("reads the claim's x-judge-pin only where the report names no pin (#1143)", async () => {
  const mock = await pinFor(MOCK);
  const stated = (strip: boolean) => (source: Obj) => {
    for (const { claim, report } of judgedClaims(source)) {
      if (strip) delete report.judge_pin_digest;
      claim["x-judge-pin"] = { pin_digest: mock.digest, pin: mock.pin };
    }
  };
  expect(caveat(await page(stated(true)), "quality")).toContain(ALL_MOCK);
  const live = await reportPins(() => ({ model: LIVE }), stated(false));
  expect(caveat(live, "quality")).toContain(BY_MODEL);
});

it("ignores a mock pin on an evaluation the totals do not count (#1143)", async () => {
  // The first judged claim's requirement applies from a later date: its
  // claims leave the buckets' count, and only they name the mock.
  const probe = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const requirements = judgedClaims(probe).map((c) => c.claim.requirement_ref);
  const later = requirements.filter((r) => r === requirements[0]).length;
  const root = await reportPins(
    (i) => ({ model: requirements[i] === requirements[0] ? MOCK : LIVE }),
    (source) => {
      const doc = ((source.disclosures as Obj).result as Obj)
        .agent_input as Obj;
      const moved = new Set<unknown>();
      for (const claim of doc.claims as Obj[])
        if (claim.requirement_ref === requirements[0]) {
          claim.applies_from = "2099-01-01";
          moved.add(claim.id);
        }
      const buckets = (doc.aggregate as Obj).buckets as Record<
        string,
        unknown[]
      >;
      for (const [name, ids] of Object.entries(buckets))
        buckets[name] = ids.filter((id) => !moved.has(id));
    },
  );
  expect(caveat(root, "quality")).toContain(
    `${6 - later} of the rule checks in the sealed totals were judged by a model.`,
  );
});

it("the real eu-week case set, judged by the mock, never says a model judged it (#1143)", async () => {
  const read = (name: string): unknown =>
    JSON.parse(
      readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
    );
  const root = document.createElement("main");
  await renderEvidenceGraph(
    read("eu-case-set-week.bundle.json"),
    root,
    read("eu-case-set-week.options.json") as never,
  );
  expect(caveat(root, "quality")).toContain(
    "80 of the rule checks in the sealed totals are placeholder verdicts from a mock judge, not a model's judgment.",
  );
  expect(root.textContent).not.toContain("judged by a model");
});

it("ignores a mock pin on a calibration claim that sits in a bucket (#1143)", async () => {
  const root = await reportPins(
    (i) => ({ model: i === 0 ? MOCK : LIVE }),
    (source) => {
      judgedClaims(source)[0]!.claim.type = "calibration";
    },
  );
  expect(caveat(root, "quality")).toContain(
    "5 of the rule checks in the sealed totals were judged by a model.",
  );
});

it("says one mock evaluation in the singular (#1143)", async () => {
  const root = await reportPins(
    () => ({ model: MOCK }),
    (source) => {
      for (const { claim } of judgedClaims(source).slice(1))
        claim.tier = "recomputed";
    },
  );
  expect(caveat(root, "quality")).toContain(
    "1 of the rule checks in the sealed totals is a placeholder verdict from a mock judge, not a model's judgment.",
  );
});

// capsule-viewer#1150: a stand-in that is not a mock is not "judged by a model".

const ECHO = "jev-1.13.0 (EchoBackend backend, no model read the evidence)";
const ALL_STAND_IN =
  "6 of the rule checks in the sealed totals are placeholder verdicts from a stand-in judge (no model read the evidence), not a model's judgment.";
const SOME_STAND_IN =
  "6 of the rule checks in the sealed totals were judged, some by a stand-in judge whose verdicts are placeholders, not a model's judgment.";

const protocolCases: readonly [string, (source: Obj) => void, string][] = [
  ["a note", () => {}, "This page cannot check that a sampling ran"],
  [
    "no note",
    (source) => {
      delete (
        ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
          .quality_protocol as Obj
      ).note;
    },
    "Whether any were quality-sampled",
  ],
  [
    "no protocol",
    (source) => {
      delete ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj)
        .quality_protocol;
    },
    "This report declares no quality sampling of them.",
  ],
];

it.each(protocolCases)(
  "says a stand-in's evaluations are placeholders, all or some, with %s (#1150)",
  async (_name, mutate, next) => {
    const all = await reportPins(() => ({ model: ECHO }), mutate);
    expect(caveat(all, "quality")).toContain(`${ALL_STAND_IN} ${next}`);
    const some = await reportPins(
      (i) => ({ model: i === 0 ? ECHO : LIVE }),
      mutate,
    );
    expect(caveat(some, "quality")).toContain(`${SOME_STAND_IN} ${next}`);
  },
);

it("gives the no-figures form for a stand-in beside a pin that names no model (#1150)", async () => {
  const root = await reportPins((i) =>
    i === 0 ? { model: ECHO } : { model: LIVE, bare: true },
  );
  expect(caveat(root, "quality")).toContain(SOME_STAND_IN);
});

it.each(protocolCases)(
  "names both when a mock and a stand-in are counted, all or some, with %s (#1150)",
  async (_name, mutate, next) => {
    const all = await reportPins(
      (i) => ({ model: i === 0 ? MOCK : ECHO }),
      mutate,
    );
    expect(caveat(all, "quality")).toContain(
      `6 of the rule checks in the sealed totals are placeholder verdicts from a mock judge or a stand-in judge, not a model's judgment. ${next}`,
    );
    const some = await reportPins(
      (i) => ({ model: i === 0 ? MOCK : i === 1 ? ECHO : LIVE }),
      mutate,
    );
    expect(caveat(some, "quality")).toContain(
      `6 of the rule checks in the sealed totals were judged, some by a mock judge or a stand-in judge, whose verdicts are placeholders, not a model's judgment. ${next}`,
    );
  },
);

it("reads any pin saying no model read as a stand-in, and none from a pin that does not recompute (#1150)", async () => {
  const phrase = await reportPins(() => ({ model: "x, no model read it" }));
  expect(caveat(phrase, "quality")).toContain(ALL_STAND_IN);
  const wrong = await reportPins(
    () => ({ model: ECHO }),
    (source) => {
      for (const { report } of judgedClaims(source))
        report.judge_pin_digest = "cc".repeat(32);
    },
  );
  expect(caveat(wrong, "quality")).toContain(BY_MODEL);
});

it("a placeholder pin with no counted judged verdict puts no judge prefix on the headline (review P1 of #1310)", async () => {
  const root = await reportPins(
    () => ({ model: ECHO }),
    (source) => {
      for (const { claim } of judgedClaims(source)) claim.tier = "recomputed";
    },
  );
  const headline = root.querySelector("[data-headline]");
  expect(headline?.textContent ?? "").not.toBe("");
  expect(headline?.textContent ?? "").not.toMatch(/^(Mock|Stand-in)/u);
});

it("says one stand-in evaluation in the singular (#1150)", async () => {
  const root = await reportPins(
    () => ({ model: ECHO }),
    (source) => {
      for (const { claim } of judgedClaims(source).slice(1))
        claim.tier = "recomputed";
    },
  );
  expect(caveat(root, "quality")).toContain(
    "1 of the rule checks in the sealed totals is a placeholder verdict from a stand-in judge (no model read the evidence), not a model's judgment.",
  );
});

const notice = (root: HTMLElement): string | undefined =>
  root.querySelector('[data-section="mock-judge"]')?.textContent ?? undefined;

const STAND_IN_NOTICE =
  "erdicts are from a stand-in judge; no model read the evidence, so they are placeholders.";
const BOTH_NOTICE =
  "erdicts are from a mock judge or a stand-in judge; no model read the evidence, so they are placeholders.";
// The "some" forms scope the claim to the placeholders (Sherlock2): after a semicolon an unscoped clause reads as
// covering the live judges too.
const SOME_STAND_IN_NOTICE =
  "Some verdicts are placeholders from a stand-in judge; for those, no model read the evidence.";
const SOME_BOTH_NOTICE =
  "Some verdicts are placeholders from a mock judge or a stand-in judge; for those, no model read the evidence.";

// The fixture's judged claims are all that the report counts as judged.
it.each([
  [
    "all mock",
    () => MOCK,
    "Verdicts are from a mock judge and are placeholders.",
  ],
  [
    "five models and a mock",
    (i: number) => (i === 0 ? MOCK : LIVE),
    "Some verdicts are from a mock judge and are placeholders.",
  ],
  ["all stand-ins", () => ECHO, `V${STAND_IN_NOTICE}`],
  [
    "some stand-ins",
    (i: number) => (i === 0 ? ECHO : LIVE),
    SOME_STAND_IN_NOTICE,
  ],
  [
    "mock and stand-ins",
    (i: number) => (i === 0 ? MOCK : ECHO),
    `V${BOTH_NOTICE}`,
  ],
  [
    "mock, stand-in and models",
    (i: number) => (i === 0 ? MOCK : i === 1 ? ECHO : LIVE),
    SOME_BOTH_NOTICE,
  ],
] as const)(
  "says on the front whose verdicts are placeholders: %s (#1150)",
  async (_name, model, expected) => {
    const root = await reportPins((i) => ({ model: model(i) }));
    expect(notice(root)).toBe(expected);
  },
);

it("keeps Some when the other counted evaluations have no readable pin (#1150)", async () => {
  const stand = await pinFor(ECHO);
  const root = await page((source) => {
    for (const [i, { report }] of judgedClaims(source).entries()) {
      delete report.judge_pin_digest;
      delete report.judge_pin;
      if (i === 0) {
        report.judge_pin_digest = stand.digest;
        report.judge_pin = stand.pin;
      }
    }
  });
  expect(notice(root)).toBe(SOME_STAND_IN_NOTICE);
});

it("draws no front notice for a live judge (#1150)", async () => {
  expect(notice(await reportPins(() => ({ model: LIVE })))).toBeUndefined();
});

it("carries the same notices in all three packs (#1150)", () => {
  for (const key of ["mock", "standin", "both"])
    for (const tail of ["", ".some"])
      for (const grouping of ["lines", "generic"] as const)
        expect(DEFAULT_PACKS[grouping].entries[`front.${key}${tail}`]).toBe(
          DEFAULT_PACKS.groups.entries[`front.${key}${tail}`],
        );
});

it("names only the counted judges when a mock sits on a calibration claim (#1150)", async () => {
  const root = await reportPins(
    (i) => ({ model: i === 0 ? MOCK : ECHO }),
    (source) => {
      judgedClaims(source)[0]!.claim.type = "calibration";
    },
  );
  expect(notice(root)).toBe(`V${STAND_IN_NOTICE}`);
});

it("keeps Some beside models whose version merely says mock (#1150)", async () => {
  const root = await reportPins((i) =>
    i === 0 ? { model: MOCK } : { model: LIVE, version: "mock-compatible" },
  );
  expect(notice(root)).toBe(
    "Some verdicts are from a mock judge and are placeholders.",
  );
});

it.each(["outcome-report-bundle.json", "outcome-report-bundle.json#generic"])(
  "draws the Some notice first in the strip outside the EU report: %s (#1150)",
  async (name) => {
    const [file, generic] = name.split("#");
    const source = JSON.parse(
      readFileSync(resolve(process.cwd(), "test", "testdata", file!), "utf8"),
    ) as Obj;
    if (generic !== undefined) delete source.extensions;
    const disclosures = source.disclosures as Obj;
    const claims = ((disclosures.result as Obj).agent_input as Obj)
      .claims as Obj[];
    const echo = await pinFor(ECHO);
    const first = claims
      .map(
        (claim) =>
          (
            disclosures[
              ((claim.evidence as Obj[])[0] as Obj).digest as string
            ] as Obj | undefined
          )?.agent_input as Obj | undefined,
      )
      .find((report) => report?.judge_pin_digest !== undefined)!;
    first.judge_pin = echo.pin;
    first.judge_pin_digest = echo.digest;
    const { bundle } = await sealEvidenceBundle(source);
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root);
    expect(notice(root)).toBe(SOME_STAND_IN_NOTICE);
    const mark = root.querySelector('[data-section="mock-judge"]')!;
    expect(mark.previousElementSibling!.tagName).toBe("STYLE");
  },
);

it("still says Some when only an uncounted calibration verdict is a stand-in's (#1150)", async () => {
  const root = await reportPins(
    (i) => ({ model: i === 0 ? ECHO : LIVE }),
    (source) => {
      judgedClaims(source)[0]!.claim.type = "calibration";
    },
  );
  expect(notice(root)).toBe(SOME_STAND_IN_NOTICE);
  expect(caveat(root, "quality")).toContain(
    "5 of the rule checks in the sealed totals were judged by a model.",
  );
});

it("says only Some when mock is only in a pin's version, as the totals still credit a model (#1150)", async () => {
  const root = await reportPins(() => ({
    model: LIVE,
    version: "mock-compatible",
  }));
  expect(notice(root)).toBe(
    "Some verdicts are from a mock judge and are placeholders.",
  );
  expect(caveat(root, "quality")).toContain(BY_MODEL);
});
