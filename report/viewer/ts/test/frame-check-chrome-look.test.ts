// SPDX-License-Identifier: BSD-3-Clause
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// The frame check's chrome look on the shell's own page (capsule-viewer#894).
// The root's chrome class turns <body> the page colour
// (`body:has(> #app.cv-shell-chrome)`). When the shell's reduced-motion rule
// gave every element a 0.01 ms transition, the class started a transition on
// <body>'s background, a computed style read gave the transition's start, and
// the look the check recorded before the module rendered was the plain body:
// once the transition ended, the valid page was refused. The rule now starts
// no such transition (0s, no delay), so a chrome page is kept with reduced
// motion on, as with it off, each page keeps its body background, and a module
// that restyles <body> is still refused on the shell's own stylesheet.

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

// The shell's own stylesheet, as every emitted page carries it.
const SHELL_CSS = (() => {
  const shell = readFileSync(
    resolve(process.cwd(), "src", "emitter-shell.html"),
    "utf8",
  );
  const css = /<style>([\s\S]*?)<\/style>/.exec(shell)?.[1];
  if (css === undefined) throw new Error("no <style> in emitter-shell.html");
  return css;
})();

describe.skipIf(executablePath === undefined)(
  "the frame check on a chrome page in the shell",
  () => {
    let browser: Browser;
    let runtime: string;
    let bundle: unknown;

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
      bundle = (
        await sealEvidenceBundle({
          root: "deal",
          records: [{ capsule_id: "deal" }],
          disclosures: { deal: { agent_input: { step: "open" } } },
        })
      ).bundle;
    });

    afterAll(async () => {
      await browser?.close();
    });

    // Renders the bundle on the shell's page with a module that, on a chrome
    // page, asks for the compliance chrome and, before it returns, waits (up
    // to a second) for <body> to show the page colour, as a module that loads
    // its data first might. Reports whether <body> showed it then, whether the
    // module's content was kept, and <body>'s background once rendered.
    // `restyle` then has the module add a stylesheet that changes only
    // <body>'s background: during render, gone on the next frame (so only the
    // check right after render can see it), or on the next timer (so only the
    // check after the page settles can).
    async function render(
      reducedMotion: "reduce" | "no-preference",
      chrome: boolean,
      restyle?: "render" | "timer",
    ): Promise<{
      kept: boolean;
      body: string;
      settledInRender: boolean;
      restyledOnPage?: boolean;
    }> {
      const context = await browser.newContext({ reducedMotion });
      try {
        const page = await context.newPage();
        await page.setContent(
          `<!doctype html><html><head><style>${SHELL_CSS}</style></head>` +
            '<body><div id="app"></div></body></html>',
        );
        await page.addScriptTag({ content: runtime });
        return await page.evaluate(
          async ({ bundle, chrome, restyle }) => {
            const { renderEvidenceGraph, PresentationRegistry } = (
              globalThis as unknown as {
                Frame: {
                  renderEvidenceGraph: (
                    bundle: unknown,
                    root: HTMLElement,
                    depth: undefined,
                    options: { registry: unknown },
                  ) => Promise<void>;
                  PresentationRegistry: new () => {
                    register(module: unknown): void;
                  };
                };
              }
            ).Frame;
            // The report page is white since capsule-viewer#942 (the design
            // target's page); the chrome rule still sets it.
            const PAGE = "rgb(255, 255, 255)";
            let settledInRender = false;
            let restyledOnPage = false;
            const registry = new PresentationRegistry();
            registry.register({
              manifest: {
                spec_version: "aac.presentation-manifest/v0",
                id: "org.example.chrome-look-test/v0",
                presentation_api: "aac.presentation-api/v0",
                runtime_min: "0.1.0",
                trust_class: "trusted-executable",
                requires: { bundle_kind: "evidence-bundle/v2" },
                audiences: ["*"],
                formats: ["html", "fragment", "embedded"],
                fallback: false,
                priority: 1,
                executable: {
                  carrier: "module-slot",
                  script_sha256: "0".repeat(64),
                },
              },
              canRender: () => true,
              buildModel: () => ({}),
              render: async (
                _model: unknown,
                host: { L1: HTMLElement; setChromeClass(name: string): void },
              ) => {
                const marker = document.createElement("p");
                marker.dataset.testModule = "";
                host.L1.append(marker);
                if (!chrome) return;
                host.setChromeClass("cc");
                const body = (): string =>
                  getComputedStyle(document.body).backgroundColor;
                for (
                  let waited = 0;
                  waited < 1000 && body() !== PAGE;
                  waited += 10
                )
                  await new Promise((done) => setTimeout(done, 10));
                settledInRender = body() === PAGE;
                if (restyle === undefined) return;
                const style = document.createElement("style");
                style.textContent = "body{background-color:#123456}";
                if (restyle === "render") {
                  host.L1.append(style);
                  requestAnimationFrame(() => style.remove());
                } else
                  setTimeout(() => {
                    // Drawn while the module is still on the page, so only
                    // the check after the page settles can catch it.
                    restyledOnPage = marker.isConnected;
                    host.L1.append(style);
                  }, 0);
              },
            });
            const root = document.getElementById("app")!;
            await renderEvidenceGraph(bundle, root, undefined, { registry });
            return {
              kept: root.querySelector("[data-test-module]") !== null,
              body: getComputedStyle(document.body).backgroundColor,
              settledInRender,
              ...(restyle === "timer" ? { restyledOnPage } : {}),
            };
          },
          { bundle, chrome, restyle },
        );
      } finally {
        await context.close();
      }
    }

    for (const reducedMotion of ["reduce", "no-preference"] as const) {
      it(`keeps a valid chrome page, its body the page colour, with reduced motion ${reducedMotion}`, async () => {
        expect(await render(reducedMotion, true)).toEqual({
          kept: true,
          body: "rgb(255, 255, 255)",
          settledInRender: true,
        });
      });

      it(`keeps a plain page, its body white, with reduced motion ${reducedMotion}`, async () => {
        expect(await render(reducedMotion, false)).toEqual({
          kept: true,
          body: "rgb(255, 255, 255)",
          settledInRender: false,
        });
      });

      for (const restyle of ["render", "timer"] as const)
        it(`refuses a chrome page whose module restyles the body on the ${restyle}, with reduced motion ${reducedMotion}`, async () => {
          const drawn = await render(reducedMotion, true, restyle);
          expect(drawn.settledInRender).toBe(true);
          if (restyle === "timer") expect(drawn.restyledOnPage).toBe(true);
          expect(drawn.kept).toBe(false);
        });
    }
  },
);
