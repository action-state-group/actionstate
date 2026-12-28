// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The core strip (core-strip.ts, capsule-viewer#81): on every page whose
// bundle carries an Evidence Result, the core draws coverage and the bucket
// counts at the head of its own region, each count beside its denominator,
// whichever module or layout draws the rest. Since #1282 (presentation
// contract 9.1) that region follows the banner; L0, before the banner,
// holds the module's one line. Content a module puts above the strip in its
// region, or a change to it, is discarded for the refusal; a page with no Result draws no strip,
// and a module that draws the Result's count marks there is refused too.
// Each negative case below is drawn by the rendering before #81 without a
// refusal and without a strip, so it fails there.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  PresentationRegistry,
  type PresentationHost,
  type PresentationManifest,
} from "../src/presentation-registry.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const testdata = resolve(process.cwd(), "test", "testdata");
const fixture = (name: string): Obj =>
  JSON.parse(readFileSync(resolve(testdata, name), "utf8")) as Obj;
// The Result document wherever the bundle carries it (as the root's
// disclosed member, or a book record's header).
function resultDoc(source: Obj): Obj {
  const seen: unknown[] = [source];
  while (seen.length > 0) {
    const at = seen.pop();
    if (typeof at !== "object" || at === null) continue;
    if ("aggregate" in at && "claims" in at) return at as Obj;
    seen.push(...Object.values(at));
  }
  throw new Error("no Result document");
}

async function render(
  source: Obj,
  registry?: PresentationRegistry,
): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(source);
  // In the document, so the frame's computed look is checked.
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    registry === undefined ? {} : { registry },
  );
  return root;
}

const L0 = (root: HTMLElement): HTMLElement =>
  root.querySelector<HTMLElement>('[data-region="L0"]')!;
// The region after the banner that holds the strip and the check counts.
const stripRegion = (root: HTMLElement): HTMLElement =>
  root.querySelector<HTMLElement>('[data-region="L0-strip"]')!;
// What a module reaches from its host: the page root is L0's parent.
const regionOf = (host: PresentationHost): HTMLElement =>
  host.L0.parentElement!.querySelector<HTMLElement>(
    '[data-region="L0-strip"]',
  )!;
const strip = (root: HTMLElement): HTMLElement | null =>
  root.querySelector<HTMLElement>("[data-core-strip]");
const refused = (root: HTMLElement): boolean =>
  root.querySelector('[data-refusal="presentation-failed"]') !== null;

// A module that matches any verified bundle, alone in its registry, and
// draws what `draw` writes.
function registryWith(
  draw: (host: PresentationHost) => void,
): PresentationRegistry {
  const manifest = {
    spec_version: "aac.presentation-manifest/v0",
    id: "org.example.strip-probe/v0",
    presentation_api: "aac.presentation-api/v0",
    runtime_min: "0.1.0",
    trust_class: "trusted-executable",
    requires: { bundle_kind: "evidence-bundle/v2" },
    audiences: ["*"],
    formats: ["html", "fragment", "embedded"],
    fallback: true,
    executable: { carrier: "module-slot", script_sha256: "0".repeat(64) },
  } as PresentationManifest;
  const registry = new PresentationRegistry();
  registry.register({
    manifest,
    canRender: () => true,
    buildModel: () => null,
    render: (_model, host) => {
      const own = document.createElement("p");
      own.dataset.testModule = "";
      own.textContent = "module content";
      host.L0.append(own);
      draw(host);
    },
  });
  return registry;
}

// A verified bundle whose root is no Result (report/v1 rows).
const rowsBundle = (): Obj => fixture("report-rows-bundle.json");

const RESULT_PAGES = [
  ["the generic Result page", "result-root-bundle.json"],
  ["a book-carried Result", "result-root-book-bundle.json"],
  ["the outcome card", "outcome-report-bundle.json"],
  ["the EU card", "compliance-bundle.json"],
] as const;

describe("the strip opens its region, after the banner, on every Result page", () => {
  for (const [name, file] of RESULT_PAGES)
    it(`${name}: coverage first, then each bucket beside its denominator, no percentage`, async () => {
      const source = fixture(file);
      const aggregate = resultDoc(source).aggregate as Obj;
      const population = (aggregate.coverage as Obj)
        .evaluated_population as number;
      const root = await render(source);
      const s = strip(root)!;
      expect(s).not.toBeNull();
      // First in its region, then the check counts; L0 (the module's one
      // line) right after the header chrome, the banner after L0 and the
      // strip's region after the banner (#1282).
      expect(stripRegion(root).firstChild).toBe(s);
      expect(s.nextElementSibling?.hasAttribute("data-core-counts")).toBe(true);
      expect(
        L0(root).nextElementSibling!.classList.contains("cv-shell-bar"),
      ).toBe(true);
      expect(L0(root).previousElementSibling).toBeNull();
      // Coverage, then the buckets; the CORE identity line is drawn after the
      // banner, first in the rest of L0 (verification-display 6.2, #769).
      const kids = [...s.children].filter((c) => c.tagName !== "STYLE");
      expect(kids[0]!.className).toBe("agg-line");
      expect(kids[1]!.className).toBe("agg-buckets");
      expect(s.querySelector("[data-section='core-identity']")).toBeNull();
      const rest = root.querySelector<HTMLElement>('[data-region="L0-rest"]')!;
      expect(rest.firstElementChild!.className).toBe("core-id cv-core-id");
      expect(rest.previousElementSibling).toBe(stripRegion(root));
      // Every bucket the Result seals, each with its count of the
      // evaluated population.
      const tiles = [...s.querySelectorAll<HTMLElement>("[data-bucket]")];
      // Recomputed rows nothing could check have their own tile, split out of
      // "not decided" (#1383): the two add up to the sealed bucket.
      const shown = tiles.filter((t) => t.dataset.bucket !== "not_checked");
      expect(shown.map((t) => t.dataset.bucket)).toEqual(
        Object.keys(aggregate.buckets as Obj),
      );
      const unchecked = tiles.find((t) => t.dataset.bucket === "not_checked");
      const unit = "rule checks";
      for (const tile of shown) {
        const ids = (aggregate.buckets as Obj)[
          tile.dataset.bucket!
        ] as unknown[];
        const split =
          tile.dataset.bucket === "not_evaluable"
            ? Number(unchecked?.dataset.count ?? 0)
            : 0;
        expect(Number(tile.dataset.count) + split).toBe(ids.length);
        expect(tile.dataset.of).toBe(String(population));
        expect(tile.querySelector(".agg-of")!.textContent).toBe(
          `of ${population.toLocaleString("en-US")} ${unit}`,
        );
      }
      // Every not-met claim in force is counted (ER section 3: each in-force
      // claim is in exactly one bucket, by its verdict).
      const notMet = (resultDoc(source).claims as Obj[]).filter(
        (c) => c.verdict === "not_met",
      ).length;
      expect(
        s.querySelector<HTMLElement>('[data-bucket="not_met"]')!.dataset.count,
      ).toBe(String(notMet));
      expect(s.textContent).not.toMatch(/%/u);
      // One strip on the page, and nothing a module drew beside it.
      expect(
        root.querySelectorAll("[data-core-strip], .cv-strip"),
      ).toHaveLength(1);
      expect(refused(root)).toBe(false);
    });

  it("a module that draws nothing still leaves every not-met claim counted in the strip", async () => {
    const root = await render(
      fixture("outcome-report-bundle.json"),
      registryWith(() => {}),
    );
    const notMet = strip(root)!.querySelector<HTMLElement>(
      '[data-bucket="not_met"]',
    )!;
    expect(notMet.dataset.count).toBe("155");
    expect(refused(root)).toBe(false);
  });

  it("the strip is drawn again, first in its region, when a module is discarded", async () => {
    const root = await render(
      fixture("result-root-bundle.json"),
      registryWith((host) => {
        throw new Error(`refused ${host.depth}`);
      }),
    );
    expect(refused(root)).toBe(true);
    expect(stripRegion(root).firstChild).toBe(strip(root));
  });
});

describe("a page with no Result draws no strip", () => {
  for (const file of ["report-rows-bundle.json", "week-bundle.json"])
    it(`${file}: no strip`, async () => {
      const root = await render(fixture(file));
      expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
      expect(strip(root)).toBeNull();
    });
});

describe("a module or layout that writes above the strip, or changes it, is discarded for the refusal", () => {
  const CASES: readonly [string, (host: PresentationHost) => void][] = [
    [
      "a headline put before the strip",
      (host) => {
        const h = document.createElement("h1");
        h.textContent = "98% resolved";
        regionOf(host).prepend(h);
      },
    ],
    [
      "a bare text node put before the strip",
      (host) => regionOf(host).prepend("All good. "),
    ],
    [
      "a KPI tile put between the banner and the strip's region",
      (host) => {
        const tile = document.createElement("div");
        tile.textContent = "98%";
        regionOf(host).before(tile);
      },
    ],
    [
      "a bare text node put between the banner and the strip's region",
      (host) => regionOf(host).before("All good. "),
    ],
    [
      "a KPI tile put between L0 and the banner",
      (host) => {
        const tile = document.createElement("div");
        tile.textContent = "98%";
        host.L0.after(tile);
      },
    ],
    [
      "a count in the strip rewritten",
      (host) => {
        regionOf(host).querySelector('[data-bucket="not_met"] b')!.textContent =
          "0";
      },
    ],
    [
      "a bucket removed from the strip",
      (host) =>
        regionOf(host).querySelector('[data-bucket="not_met"]')!.remove(),
    ],
    [
      "the strip moved below the check counts",
      (host) =>
        regionOf(host)
          .querySelector("[data-core-counts]")!
          .after(regionOf(host).querySelector("[data-core-strip]")!),
    ],
    [
      "the strip hidden",
      (host) => {
        (
          regionOf(host).querySelector("[data-core-strip]") as HTMLElement
        ).hidden = true;
      },
    ],
    [
      "the strip hidden by an important style on its region",
      (host) => {
        regionOf(host).style.setProperty("display", "none", "important");
      },
    ],
    [
      "the module's own line hidden by an important style on L0",
      (host) => {
        host.L0.style.setProperty("display", "none", "important");
      },
    ],
    [
      "a module stylesheet that greys a count out",
      (host) => {
        const style = document.createElement("style");
        style.textContent = '[data-bucket="not_met"] b{color:transparent}';
        host.L1.append(style);
      },
    ],
    [
      "a second check-counts section drawn in L1 (#605)",
      (host) => {
        const fake = document.createElement("section");
        fake.className = "cv-counts";
        fake.setAttribute("data-core-counts", "");
        fake.textContent = "9 passed · 0 failed · 0 not checked";
        host.L1.append(fake);
      },
    ],
    [
      "an unscoped module rule that hides list items other than the module's own (#605)",
      (host) => {
        const style = document.createElement("style");
        style.textContent = "li:not(.active){display:none}";
        host.L1.append(style);
      },
    ],
    [
      "an unscoped module rule that hides links (#605)",
      (host) => {
        const style = document.createElement("style");
        style.textContent = "a{visibility:hidden}";
        host.L1.append(style);
      },
    ],
    [
      "the check counts' links list hidden by a module stylesheet (#605)",
      (host) => {
        const style = document.createElement("style");
        style.textContent = ".cv-counts ul{display:none}";
        host.L1.append(style);
      },
    ],
    [
      "the check counts' line hidden by a module stylesheet (#605)",
      (host) => {
        const style = document.createElement("style");
        style.textContent = ".counts-line{display:none}";
        host.L1.append(style);
      },
    ],
    [
      "the core's identity line reworded",
      (host) => {
        host.L0.parentElement!.querySelector(
          "[data-core-kicker]",
        )!.textContent = "CORE · something else";
      },
    ],
    [
      "the core's identity line removed",
      (host) =>
        host
          .L0!.parentElement!.querySelector('[data-section="core-identity"]')!
          .remove(),
    ],
    [
      "the module's one line wrapped with a second element before the banner",
      (host) => {
        const wrap = document.createElement("div");
        wrap.setAttribute("data-opening", "");
        wrap.append(document.createElement("p"), document.createElement("p"));
        host.L0.prepend(wrap);
      },
    ],
    [
      "a table inside the module's one line",
      (host) => {
        const wrap = document.createElement("div");
        wrap.setAttribute("data-opening", "");
        const line = document.createElement("p");
        line.append(document.createElement("table"));
        wrap.append(line);
        host.L0.prepend(wrap);
      },
    ],
    [
      "a block made of a span inside the module's one line",
      (host) => {
        const wrap = document.createElement("div");
        wrap.setAttribute("data-opening", "");
        const line = document.createElement("p");
        const span = document.createElement("span");
        span.style.display = "block";
        line.append(span);
        wrap.append(line);
        host.L0.prepend(wrap);
      },
    ],
    [
      "a card (a div) in place of the module's one line",
      (host) => {
        const wrap = document.createElement("div");
        wrap.setAttribute("data-opening", "");
        const card = document.createElement("div");
        card.append(document.createElement("p"), document.createElement("p"));
        wrap.append(card);
        host.L0.prepend(wrap);
      },
    ],
    [
      "the rest of L0 made transparent, with the core's identity line in it",
      (host) => {
        (
          host.L1.parentElement!.querySelector(
            '[data-region="L0-rest"]',
          ) as HTMLElement
        ).style.opacity = "0";
      },
    ],
    [
      "a bare text node in the module's opening wrapper",
      (host) => {
        const wrap = document.createElement("div");
        wrap.setAttribute("data-opening", "");
        wrap.append(document.createElement("p"), "All good.");
        host.L0.prepend(wrap);
      },
    ],
    [
      "a second strip drawn in L1",
      (host) => {
        const fake = document.createElement("section");
        fake.className = "cv-strip";
        fake.textContent = "0 Not met";
        host.L1.append(fake);
      },
    ],
  ];
  for (const [name, draw] of CASES)
    it(name, async () => {
      const root = await render(
        fixture("result-root-bundle.json"),
        registryWith(draw),
      );
      expect(refused(root)).toBe(true);
      expect(root.querySelector("[data-test-module]")).toBeNull();
      // The core's strip is drawn again, first in its region, as sealed.
      const s = strip(root)!;
      expect(stripRegion(root).firstChild).toBe(s);
      expect(
        s.querySelector<HTMLElement>('[data-bucket="not_met"]')!.dataset.count,
      ).toBe("1");
      expect(
        root.querySelectorAll("[data-core-strip], .cv-strip"),
      ).toHaveLength(1);
    });

  it("a module that marks no one line has nothing of its own before the banner", async () => {
    const root = await render(
      fixture("result-root-bundle.json"),
      registryWith((host) => {
        const card = document.createElement("div");
        card.append(document.createElement("table"));
        host.L0.append(card);
      }),
    );
    expect(refused(root)).toBe(false);
    const kids = [...L0(root).children].filter((c) => c.tagName !== "STYLE");
    expect(kids).toHaveLength(0);
    const rest = root.querySelector<HTMLElement>('[data-region="L0-rest"]')!;
    expect(rest.querySelector("[data-test-module]")).not.toBeNull();
    expect(rest.querySelector("table")).not.toBeNull();
    expect(rest.firstElementChild!.className).toBe("core-id cv-core-id");
  });

  it("a module that writes after the strip renders, and marks its one line, keeps it before the banner", async () => {
    const root = await render(
      fixture("result-root-bundle.json"),
      registryWith((host) => {
        const wrap = document.createElement("div");
        wrap.setAttribute("data-opening", "");
        const line = document.createElement("p");
        line.dataset.testLine = "";
        line.append("One line ", document.createElement("b"));
        wrap.append(line);
        // The marked line is the module's first node in L0.
        host.L0.prepend(wrap);
      }),
    );
    expect(refused(root)).toBe(false);
    // L0 holds the module's one line and nothing else; the strip and the
    // check counts follow the banner; the module's other node is after them.
    const kids = [...L0(root).childNodes].filter(
      (n) => !(n.nodeType === 1 && (n as Element).tagName === "STYLE"),
    );
    expect(kids).toHaveLength(1);
    expect((kids[0] as HTMLElement).hasAttribute("data-opening")).toBe(true);
    expect(stripRegion(root).firstChild).toBe(strip(root));
    expect(
      strip(root)!.nextElementSibling!.hasAttribute("data-core-counts"),
    ).toBe(true);
    expect(
      root.querySelector('[data-region="L0-rest"] [data-test-module]'),
    ).not.toBeNull();
  });
});

it("a section that writes above the strip is discarded for the refusal too", async () => {
  const { bundle } = await sealEvidenceBundle(
    fixture("result-root-bundle.json"),
  );
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, {
    sections: registryWith((host) => {
      const h = document.createElement("h1");
      h.textContent = "98% resolved";
      regionOf(host).prepend(h);
    }),
  });
  expect(refused(root)).toBe(true);
  expect(root.querySelector("[data-test-module]")).toBeNull();
  expect(stripRegion(root).firstChild).toBe(strip(root));
});

describe("on a page with no Result, a module that draws the Result's counts is refused", () => {
  const CASES: readonly [string, (host: PresentationHost) => void][] = [
    [
      "a forged strip",
      (host) => {
        const fake = document.createElement("section");
        fake.setAttribute("data-core-strip", "");
        fake.textContent = "12 Met";
        host.L0.prepend(fake);
      },
    ],
    [
      "a forged check-counts section (#605)",
      (host) => {
        const fake = document.createElement("section");
        fake.setAttribute("data-core-counts", "");
        fake.textContent = "9 passed · 0 failed · 0 not checked";
        host.L0.prepend(fake);
      },
    ],
    [
      "a bucket tally",
      (host) => {
        const tile = document.createElement("div");
        tile.dataset.bucket = "not_met";
        tile.textContent = "3 not met";
        host.L1.append(tile);
      },
    ],
    [
      "a bucket count",
      (host) => {
        const heading = document.createElement("h3");
        heading.dataset.bucketCount = "3";
        heading.textContent = "not met: 3";
        host.L1.append(heading);
      },
    ],
    [
      "a count-mismatch marker",
      (host) => {
        const marker = document.createElement("span");
        marker.dataset.countMismatch = "buckets.not_met";
        marker.textContent = "count mismatch: the claims give 3";
        host.L1.append(marker);
      },
    ],
  ];
  for (const [name, draw] of CASES)
    it(name, async () => {
      const root = await render(rowsBundle(), registryWith(draw));
      expect(refused(root)).toBe(true);
      expect(root.querySelector("[data-test-module]")).toBeNull();
      expect(strip(root)).toBeNull();
    });

  // A composed layout reaches the page as a section, after the page's
  // module, into the same regions (renderVerifiedContext); an agent-written
  // layout is drawn the same way once #82's renderer lands.
  it("a composed layout (a section) that draws a bucket tally there", async () => {
    const { bundle } = await sealEvidenceBundle(rowsBundle());
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root, undefined, {
      sections: registryWith((host) => {
        const tile = document.createElement("div");
        tile.dataset.bucket = "not_met";
        tile.textContent = "3 not met";
        host.L0.append(tile);
      }),
    });
    expect(refused(root)).toBe(true);
    expect(root.querySelector("[data-test-module]")).toBeNull();
    expect(strip(root)).toBeNull();
  });

  it("a module that draws no counts there renders", async () => {
    const root = await render(
      rowsBundle(),
      registryWith(() => {}),
    );
    expect(refused(root)).toBe(false);
    expect(root.querySelector("[data-test-module]")).not.toBeNull();
  });
});

describe("calibration claims are cited on their own line, not counted as evaluations", () => {
  // result-root-bundle.json holds three requirement claims; this adds one
  // weekly calibration claim the way capsulectl seals it: counted in the
  // sealed population and in its verdict bucket.
  function withCalibration(population: number): Obj {
    const source = fixture("result-root-bundle.json");
    const doc = resultDoc(source);
    const claims = doc.claims as Obj[];
    claims.push({
      ...structuredClone(claims[2]!),
      id: "claim-4",
      type: "calibration",
      requirement_ref: "calibration-week",
    });
    const aggregate = doc.aggregate as Obj;
    (aggregate.coverage as Obj).evaluated_population = population;
    ((aggregate.buckets as Obj).not_evaluable as string[]).push("claim-4");
    return source;
  }

  it("draws the requirement figures, a calibration line, and no mismatch marker when the sealed total is the strip plus the calibration claims", async () => {
    const root = await render(withCalibration(4));
    const s = strip(root)!;
    const line = s.querySelector<HTMLElement>(".agg-line")!;
    expect(line.textContent).toContain("3 rule checks of 3 requirements");
    expect(line.dataset.evaluated).toBe("3");
    // The undecided row was recomputed, so it is in its own tile (#1383); the
    // calibration claim is in neither.
    const bucket = (name: string): DOMStringMap =>
      s.querySelector<HTMLElement>(`[data-bucket="${name}"]`)!.dataset;
    expect(bucket("not_checked").count).toBe("1");
    expect(bucket("not_evaluable").count).toBe("0");
    expect(bucket("not_evaluable").of).toBe("3");
    expect(s.querySelector(".agg-calibration")!.textContent).toBe(
      "1 calibration check of the judge, not counted as rule checks",
    );
    expect(s.querySelector("[data-count-mismatch]")).toBeNull();
    expect(refused(root)).toBe(false);
  });

  it("marks no gap on the other tile when an unchecked row failed verification (#1383)", async () => {
    const source = fixture("result-root-bundle.json");
    const claim = (resultDoc(source).claims as Obj[])[2]!;
    // A Close the claim's evidence does not list fails verification.
    claim.type = "close";
    claim.close = {
      close_state: "AGREED",
      close_ref: { digest: "a".repeat(64) },
    };
    const s = strip(await render(source))!;
    const bucket = (name: string): HTMLElement =>
      s.querySelector<HTMLElement>(`[data-bucket="${name}"]`)!;
    expect(bucket("not_checked").dataset.count).toBe("1");
    expect(bucket("not_evaluable").dataset.count).toBe("0");
    expect(
      bucket("not_evaluable").querySelector("[data-count-mismatch]"),
    ).toBeNull();
    expect(
      bucket("not_checked").querySelector<HTMLElement>("[data-count-mismatch]")!
        .dataset.recomputed,
    ).toBe("0");
  });

  it("still marks a real gap: a sealed total that is not the strip plus the calibration claims", async () => {
    const root = await render(withCalibration(9));
    const marker = strip(root)!.querySelector<HTMLElement>(
      '[data-count-mismatch="evaluated_population"]',
    )!;
    expect(marker.dataset.stated).toBe("8");
    expect(marker.dataset.recomputed).toBe("3");
    expect(marker.textContent).toBe("count mismatch: the claims give 3");
  });

  it("marks a sealed aggregate that left the calibration claim out of the population", async () => {
    const root = await render(withCalibration(3));
    const marker = strip(root)!.querySelector<HTMLElement>(
      '[data-count-mismatch="evaluated_population"]',
    )!;
    expect(marker.dataset.stated).toBe("2");
    expect(marker.dataset.recomputed).toBe("3");
  });

  it("takes a calibration claim with an unknown sufficiency out of unknown_count", async () => {
    const source = withCalibration(4);
    const doc = resultDoc(source);
    const claim = (doc.claims as Obj[])[3]!;
    claim.sufficiency = "UNKNOWN";
    ((doc.aggregate as Obj).coverage as Obj).unknown_count = 1;
    const root = await render(source);
    const line = strip(root)!.querySelector<HTMLElement>(".agg-line")!;
    expect(line.dataset.unknown).toBe("0");
    expect(strip(root)!.querySelector("[data-count-mismatch]")).toBeNull();
  });

  it.each([
    [2, "of 1 rule check"],
    [4, "of 3 rule checks"],
  ])(
    "counts the cards of %i sealed claims as %j (#3657)",
    async (population, of) => {
      const root = await render(withCalibration(population));
      const cards = [...strip(root)!.querySelectorAll(".agg-buckets > *")];
      expect(cards.length).toBeGreaterThan(0);
      for (const card of cards) {
        expect(card.textContent).toContain(of);
        if (of.endsWith("check"))
          expect(card.textContent).not.toContain(`${of}s`);
      }
    },
  );

  it("draws no negative figure when the sealed population is below the calibration claims", async () => {
    const source = withCalibration(4);
    const doc = resultDoc(source);
    ((doc.aggregate as Obj).coverage as Obj).evaluated_population = 0;
    const root = await render(source);
    const line = strip(root)!.querySelector<HTMLElement>(".agg-line")!;
    expect(line.dataset.evaluated).toBe("0");
    expect(line.textContent).not.toMatch(/-\d/u);
    expect(
      strip(root)!.querySelector(
        '[data-count-mismatch="evaluated_population"]',
      ),
    ).not.toBeNull();
  });

  it("marks a sealed population below its calibration claims even when the fallback figure equals the claims'", async () => {
    // One requirement claim and two calibration claims in force, a sealed
    // population of 1: sealed minus calibration is -1, the claims give 1.
    const source = fixture("result-root-bundle.json");
    const doc = resultDoc(source);
    const first = (doc.claims as Obj[])[0]!;
    const calibration = (id: string): Obj => ({
      ...structuredClone(first),
      id,
      type: "calibration",
      requirement_ref: id,
    });
    doc.claims = [first, calibration("claim-4"), calibration("claim-5")];
    const aggregate = doc.aggregate as Obj;
    (aggregate.coverage as Obj).evaluated_population = 1;
    aggregate.buckets = {
      met: ["claim-1", "claim-4", "claim-5"],
      not_met: [],
      not_evaluable: [],
    };
    const root = await render(source);
    expect(
      strip(root)!.querySelector(
        '[data-count-mismatch="evaluated_population"]',
      ),
    ).not.toBeNull();
  });

  it("draws no calibration line when no claim is a calibration claim", async () => {
    const root = await render(fixture("result-root-bundle.json"));
    expect(strip(root)!.querySelector(".agg-calibration")).toBeNull();
  });
});

// capsule-viewer#303: a Result whose own coverage_report says every source is
// backfill-only opens its strip with "imported", in the rehearsal form and on
// the record alike (the strip does not tell them apart); one contemporaneous
// source, a missing report, or counts that do not add up draw nothing.
describe("the lines under the tiles say what was decided and what could not be checked (#2995 B)", () => {
  const notes = (s: HTMLElement): string[] =>
    [...s.querySelectorAll(".agg-buckets ~ .agg-note")].map(
      (n) => n.textContent ?? "",
    );
  const count = (s: HTMLElement, bucket: string): number =>
    Number(
      s.querySelector<HTMLElement>(`[data-bucket="${bucket}"]`)!.dataset.count,
    );
  const UNCHECKED =
    "Could not be checked: code works these rules out from the records, and could not from these records. No judge was asked.";

  it("counts Met and Not met over the sealed population, and explains the unchecked tile", async () => {
    const s = strip(await render(fixture("result-root-bundle.json")))!;
    const n = count(s, "met") + count(s, "not_met");
    expect(notes(s)).toContain(UNCHECKED);
    const rest = 3 - n;
    expect(notes(s)).toContain(
      `${n} of 3 rule checks have a result of Met or Not met.` +
        (rest > 0
          ? ` The other ${rest} are counted in the other tiles above.`
          : ""),
    );
  });

  it("says where the rest are when out of scope is in the total", async () => {
    const source = fixture("eu-case-set-week.bundle.json");
    const s = strip(await render(source))!;
    expect(count(s, "out_of_scope")).toBeGreaterThan(0);
    const total = Number(
      s.querySelector<HTMLElement>(".agg-line")!.dataset.evaluated,
    );
    const n = count(s, "met") + count(s, "not_met");
    const num = (v: number): string => v.toLocaleString("en-US");
    expect(notes(s)).toContain(
      `${num(n)} of ${num(total)} rule checks have a result of Met or Not met. The other ${num(total - n)} are counted in the other tiles above.`,
    );
  });

  it("says where the rest are when nothing is out of scope", async () => {
    const s = strip(await render(fixture("outcome-report-bundle.json")))!;
    expect(s.querySelector('[data-bucket="out_of_scope"]')).toBeNull();
    expect(notes(s)).toContain(
      "319 of 450 rule checks have a result of Met or Not met. The other 131 are counted in the other tiles above.",
    );
  });

  const DECIDED = /rule checks have a result of Met or Not met/u;

  it.each([4, 2, 0])(
    "says nothing of what was decided where the sealed total %i disagrees with the claims",
    async (population) => {
      const source = fixture("result-root-bundle.json");
      (
        resultDoc(source).aggregate as Obj & { coverage: Obj }
      ).coverage.evaluated_population = population;
      const s = strip(await render(source))!;
      expect(notes(s).filter((n) => DECIDED.test(n))).toEqual([]);
    },
  );

  it("keeps the as-of line beside the tiles, before these lines", async () => {
    const s = strip(await render(fixture("eu-case-set-week.bundle.json")))!;
    const after = s.querySelector(".agg-buckets")!.nextElementSibling!;
    expect(after.matches("[data-as-of], .agg-fact")).toBe(true);
    expect(notes(s).at(-1)).toMatch(DECIDED);
  });

  it("says nothing of unchecked rules where a pack renames their tile", async () => {
    const pack = JSON.stringify({
      wording_pack_version: "aac.wording-pack/v0",
      id: "test/renamed-tile@1",
      locale: "en",
      entries: {
        "layout.grouping": "lines",
        "front.agg.bucket.not_checked": "No reading",
      },
    });
    const source = fixture("outcome-report-bundle.json");
    const claims = resultDoc(source).claims as Obj[];
    claims.find((c) => c.verdict === "not_evaluable")!.tier = "recomputed";
    const { bundle } = await sealEvidenceBundle(source);
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root, undefined, {
      wording: {
        pack,
        sha256: createHash("sha256").update(pack).digest("hex"),
      },
    });
    const s = strip(root)!;
    expect(
      s.querySelector('[data-bucket="not_checked"]')!.textContent,
    ).toContain("No reading");
    expect(notes(s)).not.toContain(UNCHECKED);
  });

  it("says nothing of unchecked rules when there are none", async () => {
    const source = fixture("result-root-bundle.json");
    for (const claim of resultDoc(source).claims as Obj[])
      if (claim.tier === "recomputed") claim.tier = "judged";
    const s = strip(await render(source))!;
    expect(s.querySelector('[data-bucket="not_checked"]')).toBeNull();
    expect(notes(s)).not.toContain(UNCHECKED);
  });
});

describe("the strip says imported for a backfill-only Result", () => {
  const source = (backfilled: number, live: number, total: number): Obj => ({
    backfilled_count: backfilled,
    contemporaneous_count: live,
    duplicates_collapsed: 0,
    record_count: total,
  });
  const withReport = async (
    sources: Obj[][] | undefined,
    file = "result-root-bundle.json",
  ): Promise<HTMLElement> => {
    const doc = fixture(file);
    if (sources !== undefined)
      resultDoc(doc).coverage_report = {
        contract_ref: "ec:example:2026-09-21@1",
        requirements: sources.map((list, i) => ({
          requirement_ref: `req-${i}`,
          claim_ids: [],
          gaps: [],
          sources: list,
        })),
      };
    return render(doc);
  };
  const imported = (root: HTMLElement): HTMLElement | null =>
    strip(root)!.querySelector<HTMLElement>("[data-imported]");

  it("says it when every source is backfilled", async () => {
    const root = await withReport([[source(3, 0, 3)], [source(2, 0, 2)]]);
    const note = imported(root)!;
    expect(note).not.toBeNull();
    expect(note.textContent).toBe(
      "Imported: the records behind this result were all backfilled after the fact; none was recorded at the time. Other records may exist that this result does not cover.",
    );
    // The first thing in the strip.
    const kids = [...strip(root)!.children].filter(
      (c) => c.tagName !== "STYLE",
    );
    expect(kids[0]).toBe(note);
  });

  it("reads the report from a book-carried Result too", async () => {
    const root = await withReport(
      [[source(3, 0, 3)]],
      "result-root-book-bundle.json",
    );
    expect(imported(root)).not.toBeNull();
  });

  it("counts a declared source with no records as no objection", async () => {
    const root = await withReport([[source(3, 0, 3), source(0, 0, 0)]]);
    expect(imported(root)).not.toBeNull();
  });

  for (const [name, sources] of [
    ["one source has a contemporaneous record", [[source(2, 1, 3)]]],
    [
      "one of two sources is contemporaneous",
      [[source(3, 0, 3)], [source(0, 3, 3)]],
    ],
    ["the counts do not add up", [[source(2, 0, 3)]]],
    ["a source holds no records", [[source(0, 0, 0)]]],
    ["no source is listed", [[]]],
    ["the report is missing", undefined],
  ] as const)
    it(`says nothing when ${name}`, async () => {
      const root = await withReport(
        sources === undefined ? undefined : (sources as unknown as Obj[][]),
      );
      expect(imported(root)).toBeNull();
    });
});

// ER 4.3's reader paragraph (capsule-viewer#1022): both dates, each labelled,
// never one in place of the other.
describe("the as-of line", () => {
  const asOfLine = async (
    stated: string | undefined,
  ): Promise<string | undefined> => {
    const source = fixture("compliance-bundle.json");
    const doc = resultDoc(source);
    if (stated !== undefined) doc.applicability_as_of = stated;
    const root = await render(source);
    return root.querySelector<HTMLElement>("[data-copied-facts]")?.textContent;
  };

  it("shows the producer's date as stated, with the generated date beside it, also with no dated claim", async () => {
    const line = await asOfLine("2026-01-15");
    expect(line).toContain(
      "In force as of Jan 15, 2026, as stated by the producer.",
    );
    expect(line).toMatch(/Result generated [A-Z][a-z]{2} \d{1,2}, \d{4}\./);
    expect(line).not.toContain("Result generated Jan 15, 2026");
  });

  it("is not drawn for an undated Result with no applicability_as_of", async () => {
    expect(await asOfLine(undefined)).toBeUndefined();
  });
});
