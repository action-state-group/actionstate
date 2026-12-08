// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// capsule-viewer#97: a host's contract pack draws the report from the sealed
// Result and the pack alone. Each alias-era fixture, its block removed and a
// test pack passed, shows the same evidence and verdicts.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { presentationFromPack } from "../src/contract-pack-text.js";
import { DEFAULT_PACKS } from "../src/contract-report-wording.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const read = (path: string): string =>
  readFileSync(resolve(process.cwd(), "test", "testdata", path), "utf8");

function pack(name: string, change: Obj = {}) {
  const source = JSON.parse(read(`contract-packs/${name}.en.json`)) as Obj;
  const text = JSON.stringify({
    ...source,
    entries: { ...(source.entries as Obj), ...change },
  });
  return {
    pack: text,
    sha256: createHash("sha256").update(text).digest("hex"),
  };
}

function words(entries: Obj) {
  const text = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/words@1",
    locale: "en",
    entries,
  });
  return {
    pack: text,
    sha256: createHash("sha256").update(text).digest("hex"),
  };
}

const BLOCKS = [
  "outcome-report/v1",
  "eu-ai-act-compliance/v1",
  "eu-ai-act-obligations-report/v2",
];

const CASES = [
  {
    name: "eu-v1",
    file: "compliance-bundle.json",
    key: "eu-ai-act-compliance/v1",
  },
  {
    name: "eu-v2",
    file: "eu-case-set-week.bundle.json",
    key: "eu-ai-act-obligations-report/v2",
  },
  {
    name: "outcomes",
    file: "outcome-report-bundle.json",
    key: "outcome-report/v1",
  },
];

/** The fixture opted into contract-report/v1, with its earlier block kept, removed or changed. */
async function sealed(file: string, edit?: (extensions: Obj) => void) {
  const source = JSON.parse(read(file)) as Obj;
  const extensions: Obj = {
    ...(source.extensions as Obj),
    "contract-report/v1": {},
  };
  edit?.(extensions);
  source.extensions = extensions;
  // The week fixture is sealed as it is; the others are sealed here.
  return source.bundle_kind === undefined
    ? (await sealEvidenceBundle(source)).bundle
    : source;
}

const without = (extensions: Obj): void => {
  for (const key of BLOCKS) delete extensions[key];
};

async function draw(bundle: unknown, wording?: ReturnType<typeof pack>) {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    wording === undefined ? {} : { wording },
  );
  for (let closed = true; closed; ) {
    closed = false;
    for (const d of root.querySelectorAll("details:not([open])")) {
      (d as HTMLDetailsElement).open = true;
      d.dispatchEvent(new Event("toggle"));
      closed = true;
    }
  }
  return root;
}

/** The evidence and verdicts a page shows, apart from its words. */
function facts(root: HTMLElement) {
  const values = (attribute: string): string[] =>
    [...root.querySelectorAll(`[${attribute}]`)]
      .map((e) => e.getAttribute(attribute)!)
      .sort();
  return {
    verdicts: values("data-verdict"),
    met: values("data-met"),
    notMet: values("data-not-met"),
    records: values("data-record"),
    findings: values("data-finding"),
  };
}

const NOTE = "WHAT-CHANGED-MARKER";
const BADGE = "edited-badge-marker";

describe("the pack path equals the alias path, minus what is dropped", () => {
  for (const { name, file, key } of CASES)
    it(`${name}: block removed, test pack passed`, async () => {
      const alias = await draw(await sealed(file));
      const bare = await sealed(file, without);
      const wording = pack(name);
      const packed = await draw(bare, wording);
      expect(packed.querySelector('[data-wording="refused"]')).toBeNull();
      expect(packed.querySelector('i[data-source="producer"]')).toBeNull();
      const before = facts(alias);
      const after = facts(packed);
      expect(Object.values(before).flat().length).toBeGreaterThan(0);
      // Art. 26 of the v1 fixture draws as in force (its claim has no
      // applies_from), so its card and findings can only be added.
      if (name === "eu-v1") {
        for (const [k, v] of Object.entries(before))
          for (const item of v)
            expect(after[k as keyof typeof after]).toContain(item);
      } else expect(after).toEqual(before);
    });

  for (const { name, file, key } of CASES)
    it(`${name}: both blocks and the pack draw no text of the block`, async () => {
      const marked = await sealed(file, (extensions) => {
        const block = structuredClone(extensions[key]) as Obj;
        if (key === "outcome-report/v1") {
          block.percentages = true;
          block.producer_note = { lines: [NOTE] };
          block.edited_criteria = [
            { criterion: "task_resolution.right_change", badge: BADGE },
          ];
        } else
          for (const o of block.obligations as Obj[]) {
            o.plain = NOTE;
            o.method = NOTE;
          }
        extensions[key] = block;
      });
      const alias = await draw(marked);
      expect(alias.textContent).toContain(NOTE);
      if (key === "outcome-report/v1") {
        expect(alias.textContent).toContain(BADGE);
        expect(alias.textContent).toContain("%");
      }
      const packed = await draw(marked, pack(name));
      expect(packed.textContent).not.toContain(NOTE);
      expect(packed.textContent).not.toContain(BADGE);
      if (key === "outcome-report/v1")
        expect(
          [...packed.querySelectorAll("b, td, span")].filter((e) =>
            /^\d+(\.\d+)?%$/u.test(e.textContent ?? ""),
          ),
        ).toEqual([]);
    });

  it("our eu-deployer pack, words only, keeps an alias-era bundle's obligation texts", async () => {
    const text = readFileSync(
      resolve(
        process.cwd(),
        "src",
        "wording",
        "contract-report-eu-deployer.en.json",
      ),
      "utf8",
    );
    const root = await draw(await sealed("compliance-bundle.json"), {
      pack: text,
      sha256: createHash("sha256").update(text).digest("hex"),
    });
    expect(root.querySelector('[data-wording="refused"]')).toBeNull();
    expect(root.querySelector('i[data-source="producer"]')).not.toBeNull();
    expect(root.textContent).toContain("Two rows, never blended");
  });

  it("a pack cannot reword the sealed state's badge", async () => {
    const root = await draw(
      await sealed("compliance-bundle.json", without),
      pack("eu-v1", { "groups.eu.applies.in-force": "Not in force" }),
    );
    expect(root.querySelector('[data-wording="refused"]')).not.toBeNull();
    expect(root.textContent).not.toContain("Not in force");
  });

  for (const [how, optIn] of [
    ["no opt-in", undefined],
    ["a malformed opt-in", { unexpected: true }],
  ] as const)
    it(`a contract pack of another layout leaves an earlier card with ${how} drawing`, async () => {
      const source = JSON.parse(read("outcome-report-bundle.json")) as Obj;
      if (optIn !== undefined)
        source.extensions = {
          ...(source.extensions as Obj),
          "contract-report/v1": optIn,
        };
      const { bundle } = await sealEvidenceBundle(source);
      const root = await draw(bundle, pack("eu-v1"));
      expect(root.querySelector('[data-wording="refused"]')).not.toBeNull();
      expect(root.querySelector('tr[data-line="resolved"]')).not.toBeNull();
    });

  it("another contract's pack over a bundle with the earlier block draws neither's text, and says so", async () => {
    const root = await draw(
      await sealed("compliance-bundle.json", (source) => {
        source.extensions = {
          ...(source.extensions as Obj),
          "contract-report/v1": {},
        };
      }),
      pack("eu-v1", { "report.contract_ref": "another@1" }),
    );
    expect(
      root.querySelector('[data-contract-text="other-contract"]')?.textContent,
    ).toContain("every result is still shown");
    expect(root.textContent).not.toContain("Two rows, never blended");
    expect(root.querySelectorAll('[data-wording="pack"]')).toHaveLength(0);
  });

  it("the findings card says its texts are the pack's, not the producer's block", async () => {
    const root = await draw(
      await sealed("compliance-bundle.json", without),
      pack("eu-v1"),
    );
    const label = root.querySelector(
      '[data-section="findings"] .plabel',
    )?.textContent;
    expect(label).toBe(
      "Finding texts from this page's wording pack · not evidence",
    );
  });

  it("moved words are marked as the pack's", async () => {
    const root = await draw(
      await sealed("compliance-bundle.json", without),
      pack("eu-v1"),
    );
    expect(
      [...root.querySelectorAll('[data-wording="pack"]')].some((e) =>
        e.textContent!.includes("Two rows, never blended"),
      ),
    ).toBe(true);
    expect(root.textContent).toContain(
      DEFAULT_PACKS.groups.entries["groups.summary.basis.pack"],
    );
  });

  it("a pack for another contract version is not drawn as this one's, and the page says so", async () => {
    const root = await draw(
      await sealed("compliance-bundle.json", without),
      pack("eu-v1", { "report.contract_ref": "eu-ai-act-obligations@9.9.9" }),
    );
    expect(
      root.querySelector('[data-contract-text="other-contract"]')!.textContent,
    ).toContain("eu-ai-act-obligations@9.9.9");
    expect(root.textContent).not.toContain(
      "No manipulative or deceptive techniques",
    );
    expect(root.textContent).toContain("art5");
  });

  it("a pack with no obligation text says so and keeps every requirement", async () => {
    const root = await draw(
      await sealed("compliance-bundle.json", without),
      words({ "layout.grouping": "groups" }),
    );
    expect(root.querySelector('[data-contract-text="no-text"]')).not.toBeNull();
    expect(root.textContent).toContain("art5.no_manipulation_or_deception");
  });

  it("applicability is the sealed claims': in force on the as-of date, later after it", async () => {
    const dated = async (appliesFrom: (asOf: string) => string) => {
      const source = JSON.parse(read("compliance-bundle.json")) as Obj;
      source.extensions = { "contract-report/v1": {} };
      const doc = ((source.disclosures as Obj).result as Obj)
        .agent_input as Obj;
      const asOf = (doc.generated_at as string).slice(0, 10);
      const date = appliesFrom(asOf);
      const claims = doc.claims as Obj[];
      const art5 = claims.filter((c) =>
        (c.requirement_ref as string).startsWith("art5."),
      );
      for (const claim of art5) claim.applies_from = date;
      if (date > asOf) {
        // A later claim is in no bucket and outside the population (ER 4.3).
        const ids = new Set(art5.map((c) => c.id));
        const aggregate = doc.aggregate as Obj;
        const coverage = aggregate.coverage as Obj;
        const buckets = aggregate.buckets as Record<string, string[]>;
        let moved = 0;
        for (const k of Object.keys(buckets)) {
          const kept = buckets[k]!.filter((id) => !ids.has(id));
          moved += buckets[k]!.length - kept.length;
          buckets[k] = kept;
        }
        coverage.evaluated_population =
          (coverage.evaluated_population as number) - moved;
        coverage.unknown_count = claims.filter(
          (c) => !ids.has(c.id) && c.sufficiency === "UNKNOWN",
        ).length;
        coverage.not_yet_in_force = ids.size;
      }
      const root = await draw(
        (await sealEvidenceBundle(source)).bundle,
        pack("eu-v1"),
      );
      // The obligation cards are built when their view is first shown.
      for (const input of root.querySelectorAll("input")) {
        input.checked = true;
        input.dispatchEvent(new Event("change", { bubbles: true }));
      }
      return {
        date,
        text: root.textContent!,
        notYet: root
          .querySelector("[data-not-yet-in-force]")
          ?.getAttribute("data-not-yet-in-force"),
        findings: root.querySelectorAll('[data-finding="F-01"]').length,
        met: root.querySelector('tr.ob[data-obligation="art5"]')?.textContent,
        card: root.querySelector('[data-obligation="art5"] [data-applies]'),
      };
    };
    const today = await dated((asOf) => asOf);
    expect(today.card?.getAttribute("data-applies")).toBe("in_force");
    expect(today.card?.textContent).toBe("In force");
    expect(today.findings).toBeGreaterThan(0);
    const next = await dated((asOf) =>
      new Date(Date.parse(asOf) + 86_400_000).toISOString().slice(0, 10),
    );
    expect(next.card).toBeNull();
    expect(next.findings).toBe(0);
    expect(Number(today.notYet ?? 0)).toBe(0);
    expect(Number(next.notYet)).toBeGreaterThan(0);
    expect(next.met).not.toEqual(today.met);
    expect(next.text).toContain(next.date);
  });
});

// The cards and the calendar draw the obligations whose status is in force
// (compliance-view.ts); the status is the sealed claims'.
it("an obligation is later only when every claim of it is, and a fallback is never the pack's", () => {
  const claim = (requirementRef: string, later: boolean) => ({
    contractRef: "c@1",
    requirementRef,
    later,
  });
  const { presentation } = presentationFromPack(
    {
      grouping: "groups",
      entries: {
        "report.contract_ref": "c@1",
        "report.quality_note": "not stated",
      },
    },
    {
      claims: [
        claim("a.x", true),
        claim("a.y", true),
        claim("b.x", true),
        claim("b.y", false),
      ],
    } as unknown as Parameters<typeof presentationFromPack>[1],
  );
  expect(presentation.obligations.map((o) => o.applicability.status)).toEqual([
    "future",
    "in_force",
  ]);
  expect(presentation.packTexts?.has("not stated")).toBe(false);
});
