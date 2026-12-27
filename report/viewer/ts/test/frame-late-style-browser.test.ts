// SPDX-License-Identifier: BSD-3-Clause
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

// The late frame guard (#2450). The frame check measures the verification bar, strip, counts and evidence-status line
// only up to its last check; the core then writes more (the counts fill, the status line's fold, opened records, relabelled
// rows). A module stylesheet keyed to a state those writes create ("main:has(> [data-banner-detail][hidden])", a rule on
// `[data-passed]`) matched nothing at the last check and hid the parts after it. The guard compares the held parts with
// the module's own sheets on and off in the final page, and refuses the page as the frame check does: drawn again with no
// module, the verification checks below.

function browserPath(): string | undefined {
  return [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = browserPath();

const RECEIPT_MODULE_ID = "capsuleviewer.receipt.unilateral/v0";
type Obj = Record<string, unknown>;
const testdata = (name: string): unknown =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  );

/** Where the module puts its stylesheet: in its region, in <head>, or as an adopted constructed sheet. */
type Delivery = "region" | "head" | "adopted";

interface Seen {
  /** The module's marker is on the page. */
  readonly kept: boolean;
  /** The refusal notice. */
  readonly refusal: string | null;
  /** The verification checks section is on the page. */
  readonly checks: boolean;
  /** Computed opacity of the root, the status line and the strip. */
  readonly rootOpacity: string;
  readonly stripOpacity: string | null;
  readonly countsOpacity: string | null;
  readonly lineDisplay: string | null;
  /** Whether a style of the module is still in the document. */
  readonly moduleStyles: number;
  readonly banner: string | null;
  /** The module's harmless extra stylesheet that is still in the document. */
  readonly harmless: number;
  readonly text: string;
}

describe.skipIf(executablePath === undefined)(
  "the late frame guard in a real browser (#2450)",
  () => {
    let browser: Browser;
    let runtime: string;

    beforeAll(async () => {
      browser = await launchChromium({ executablePath: executablePath! });
      const result = await build({
        stdin: {
          contents: [
            'export { renderEvidenceGraph } from "./src/evidence-graph-view.ts";',
            'export { PresentationRegistry } from "./src/presentation-registry.ts";',
          ].join("\n"),
          resolveDir: process.cwd(),
          loader: "ts",
        },
        bundle: true,
        format: "iife",
        globalName: "Frame",
        write: false,
      });
      runtime = result.outputFiles[0]!.text;
    });

    afterAll(async () => {
      await browser?.close();
    });

    // Draws a case-set page (the core's strip, counts and compact status line) with a module that adds `css` the way
    // `delivery` says, after render returns (a timer, so the frame check at render time sees nothing) or during it.
    async function draw(
      css: string | undefined,
      delivery: Delivery,
      options: {
        fixture?: string;
        hash?: string;
        when?: "render" | "timer";
        /** A receipt page module id whose model says it cannot check the file: the banner reads incomplete. */
        cannotCheck?: string;
        /** A receipt module id the module takes, without a model that cannot check. */
        moduleId?: string;
        /** The page root sits in a box that already clips (overflow hidden). */
        wrap?: boolean;
        /** The module throws while rendering (the existing refusal) instead of adding a stylesheet. */
        throws?: boolean;
        /** A second head stylesheet with the same hiding rule as the module's other one. */
        secondHiding?: boolean;
        /** A second, harmless stylesheet the module adds to <head>. */
        extraHeadStyle?: boolean;
      } = {},
    ): Promise<Seen> {
      const fixture = options.fixture ?? "airline-case-set-week";
      const context = await browser.newContext({
        viewport: { width: 1280, height: 900 },
      });
      try {
        const page = await context.newPage();
        await page.setContent(
          options.wrap === true
            ? '<!doctype html><html><head></head><body><div id="wrap" style="overflow:hidden"><main id="app"></main></div></body></html>'
            : '<!doctype html><html><head></head><body><main id="app"></main></body></html>',
        );
        if (options.hash !== undefined)
          await page.evaluate((hash) => {
            history.replaceState(null, "", hash);
          }, options.hash);
        await page.addScriptTag({ content: runtime });
        return await page.evaluate(
          async ({
            bundle,
            extra,
            css,
            delivery,
            when,
            cannotCheck,
            moduleId,
            throws,
            extraHeadStyle,
            secondHiding,
          }) => {
            const { renderEvidenceGraph, PresentationRegistry } = (
              globalThis as unknown as {
                Frame: {
                  renderEvidenceGraph: (
                    bundle: unknown,
                    root: HTMLElement,
                    countersigners: undefined,
                    options: unknown,
                  ) => Promise<void>;
                  PresentationRegistry: new () => {
                    register(module: unknown): void;
                  };
                };
              }
            ).Frame;
            const registry = new PresentationRegistry();
            registry.register({
              manifest: {
                spec_version: "aac.presentation-manifest/v0",
                id: cannotCheck ?? moduleId ?? "org.example.late-style-test/v0",
                presentation_api: "aac.presentation-api/v0",
                runtime_min: "0.1.0",
                trust_class: "trusted-executable",
                requires: { bundle_kind: "evidence-bundle/v2" },
                audiences: ["*"],
                formats: ["html", "fragment", "embedded"],
                fallback: false,
                priority: 1000,
                executable: {
                  carrier: "module-slot",
                  script_sha256: "0".repeat(64),
                },
              },
              canRender: () => true,
              buildModel: () => (cannotCheck ? { cannot_check: true } : {}),
              render: (_model: unknown, host: { L1: HTMLElement }) => {
                const marker = document.createElement("p");
                marker.dataset.testModule = "";
                marker.textContent = "module content";
                host.L1.append(marker);
                if (throws) throw new Error("module failed");
                if (extraHeadStyle) {
                  const extra = document.createElement("style");
                  extra.dataset.testModuleStyle = "";
                  extra.dataset.harmless = "";
                  extra.textContent = "[data-test-module]{font-weight:bold}";
                  document.head.append(extra);
                }
                if (secondHiding && css !== undefined) {
                  const twin = document.createElement("style");
                  twin.dataset.testModuleStyle = "";
                  twin.textContent = css;
                  document.head.append(twin);
                }
                if (css === undefined) return;
                const add = (): void => {
                  if (delivery === "adopted") {
                    const sheet = new CSSStyleSheet();
                    sheet.replaceSync(css);
                    document.adoptedStyleSheets = [
                      ...document.adoptedStyleSheets,
                      sheet,
                    ];
                    return;
                  }
                  const style = document.createElement("style");
                  style.dataset.testModuleStyle = "";
                  style.textContent = css;
                  (delivery === "head" ? document.head : host.L1).append(style);
                };
                if (when === "timer") setTimeout(add, 0);
                else add();
              },
            });
            const root = document.getElementById("app")!;
            await renderEvidenceGraph(bundle, root, undefined, {
              ...(extra as object),
              // The page names the minute its checks ran; two draws compared
              // below must not straddle a minute boundary (#2493 failed on it).
              trust: {
                ...((extra as { trust?: object }).trust ?? {}),
                checkedAt: new Date("2026-01-01T00:00:00Z"),
              },
              registry,
            });
            const opacity = (selector: string): string | null => {
              const el = root.querySelector(selector);
              return el === null ? null : getComputedStyle(el).opacity;
            };
            return {
              kept: root.querySelector("[data-test-module]") !== null,
              refusal:
                root.querySelector<HTMLElement>("[data-refusal]")?.dataset
                  .refusal ?? null,
              checks: root.querySelector("[data-checked]") !== null,
              rootOpacity: getComputedStyle(root).opacity,
              stripOpacity: opacity("[data-core-strip]"),
              countsOpacity: opacity("[data-core-counts]"),
              lineDisplay:
                root.querySelector(".cv-status-items") === null
                  ? null
                  : getComputedStyle(root.querySelector(".cv-status-items")!)
                      .display,
              moduleStyles:
                document.querySelectorAll("[data-test-module-style]").length +
                // Not the one the core itself adds to reserve the scrollbar.
                document.adoptedStyleSheets.filter(
                  (sheet) =>
                    !sheet.cssRules[0]?.cssText.includes("scrollbar-gutter"),
                ).length,
              banner:
                root.querySelector<HTMLElement>("[data-verify]")?.dataset
                  .verify ?? null,
              harmless: document.querySelectorAll("[data-harmless]").length,
              text: root.textContent ?? "",
            };
          },
          {
            bundle: testdata(`${fixture}.bundle.json`),
            extra: testdata(`${fixture}.options.json`) as Obj,
            css,
            delivery,
            when: options.when ?? "timer",
            cannotCheck: options.cannotCheck,
            moduleId: options.moduleId,
            throws: options.throws === true,
            extraHeadStyle: options.extraHeadStyle === true,
            secondHiding: options.secondHiding === true,
          },
        );
      } finally {
        await context.close();
      }
    }

    const REFUSED = (seen: Seen): void => {
      expect(seen.refusal).toBe("presentation-failed");
      expect(seen.kept).toBe(false);
      expect(seen.checks).toBe(true);
      expect(seen.moduleStyles).toBe(0);
      expect(seen.rootOpacity).toBe("1");
      expect(seen.stripOpacity).not.toBe("0");
    };

    it("keeps a page whose module adds no stylesheet", async () => {
      const seen = await draw(undefined, "region");
      expect(seen.kept).toBe(true);
      expect(seen.refusal).toBeNull();
      expect(seen.checks).toBe(true);
    });

    for (const delivery of ["region", "head", "adopted"] as const) {
      describe(`a module stylesheet in ${delivery}`, () => {
        it("keyed to the folded details line, hiding the whole report, refuses the page", async () => {
          REFUSED(
            await draw(
              "main:has(> [data-banner-detail][hidden]){opacity:0!important}",
              delivery,
            ),
          );
        });

        it("keyed to the counts' fill, hiding the strip, refuses the page", async () => {
          REFUSED(
            await draw(
              "[data-core-strip]:has(~ [data-core-counts][data-passed]){opacity:0!important}",
              delivery,
            ),
          );
        });

        it("keyed to the counts' fill, hiding the counts, refuses the page", async () => {
          const seen = await draw(
            "[data-core-counts][data-passed]{opacity:0!important}",
            delivery,
          );
          REFUSED(seen);
          expect(seen.countsOpacity).not.toBe("0");
        });

        it("keyed to the fold, hiding the evidence-status line, keeps the line visible (the fold stays open or the page is refused)", async () => {
          const seen = await draw(
            ".cv-status-line:has(+ [data-banner-detail][hidden]) .cv-status-items{display:none!important}",
            delivery,
          );
          expect(seen.lineDisplay).not.toBe("none");
          expect(seen.checks).toBe(true);
        });
      });
    }

    it("a rule keyed to an opened record on a deep link refuses the page", async () => {
      // The core opens the record's disclosures from the address after everything else: the rule matches only then.
      REFUSED(
        await draw(
          "main:has(details.cv-record[open]){opacity:0!important}",
          "region",
          {
            hash: `#record-${(testdata("airline-case-set-week.bundle.json") as { records: { capsule_id: string }[] }).records[0]!.capsule_id}`,
          },
        ),
      );
    });

    it("a module stylesheet that styles only its own content keeps the page", async () => {
      const seen = await draw(
        "[data-test-module]{color:rgb(10,20,30);font-size:20px;margin:12px 0}",
        "region",
      );
      expect(seen.kept).toBe(true);
      expect(seen.refusal).toBeNull();
      expect(seen.rootOpacity).toBe("1");
    });

    it("a module stylesheet added while it renders, keyed to a later state, is also refused", async () => {
      REFUSED(
        await draw(
          "main:has(> [data-banner-detail][hidden]){opacity:0!important}",
          "head",
          { when: "render" },
        ),
      );
    });

    it("a refusal keeps the incomplete banner of a receipt module that cannot check the file", async () => {
      const id = RECEIPT_MODULE_ID;
      const kept = await draw("[data-test-module]{color:red}", "region", {
        cannotCheck: id,
      });
      const refused = await draw(
        "main:has([data-core-counts][data-passed]){opacity:0!important}",
        "region",
        { cannotCheck: id },
      );
      expect(kept.banner).toBe("incomplete");
      expect(refused.refusal).toBe("presentation-failed");
      expect(refused.banner).toBe(kept.banner);
    });

    it("drops only the stylesheets that change the frame, not another the module added", async () => {
      const seen = await draw(
        "main:has(> [data-banner-detail][hidden]){opacity:0!important}",
        "head",
        { extraHeadStyle: true },
      );
      expect(seen.refusal).toBe("presentation-failed");
      expect(seen.harmless).toBe(1);
    });

    it("two stylesheets that each hide the report are both dropped, and one that only recolours stays", async () => {
      const seen = await draw(
        "main:has([data-core-counts][data-passed]){opacity:0!important}",
        "head",
        { extraHeadStyle: true, secondHiding: true },
      );
      expect(seen.refusal).toBe("presentation-failed");
      expect(seen.rootOpacity).toBe("1");
      expect(seen.harmless).toBe(1);
    });

    it("refuses a box that already clips and that the counts' fill shrinks to nothing", async () => {
      const seen = await draw(
        "#wrap:has([data-core-counts][data-passed]){height:0!important}",
        "head",
        { wrap: true },
      );
      expect(seen.refusal).toBe("presentation-failed");
      expect(seen.moduleStyles).toBe(0);
    });

    it("a late refusal draws what a module that throws draws", async () => {
      const late = await draw(
        "main:has(> [data-banner-detail][hidden]){opacity:0!important}",
        "region",
      );
      const thrown = await draw(undefined, "region", { throws: true });
      expect(late.refusal).toBe(thrown.refusal);
      expect(late.banner).toBe(thrown.banner);
      expect(late.text).toBe(thrown.text);
    });

    for (const moduleId of [
      "capsuleviewer.receipt.deal/v1",
      "capsuleviewer.receipt.provider/v0",
    ])
      it(`a late refusal of ${moduleId} draws the banner a failed ${moduleId} draws`, async () => {
        const late = await draw(
          "main:has([data-core-counts][data-passed]){opacity:0!important}",
          "region",
          { moduleId },
        );
        const thrown = await draw(undefined, "region", {
          moduleId,
          throws: true,
        });
        expect(late.refusal).toBe("presentation-failed");
        expect(late.text).toBe(thrown.text);
      });

    it("keeps the EU case-set page with its own stylesheet in the module", async () => {
      const seen = await draw(
        "[data-test-module]{display:block;padding:4px}",
        "region",
        { fixture: "eu-case-set-week" },
      );
      expect(seen.kept).toBe(true);
      expect(seen.refusal).toBeNull();
    });
  },
);
