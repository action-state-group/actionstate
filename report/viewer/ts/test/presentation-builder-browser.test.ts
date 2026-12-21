// SPDX-License-Identifier: BSD-3-Clause
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { createHash } from "node:crypto";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { build } from "esbuild";
import { JSDOM } from "jsdom";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { buildFragmentViewerHtml } from "../src/presentation-builder.js";
import { buildPresentation } from "./helpers/eu-build.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { unclocked } from "./helpers/presentation-harness.js";

// The static packaging renders at build time; in node it needs a document.
const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

// A real CSP-enforcing browser, found as emitter-csp-browser.test.ts finds
// one; skipped when none is installed.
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

interface Opened {
  /** Every request the page made, the document load included. */
  readonly requests: string[];
  readonly document: string;
  readonly violations: string[];
  readonly verify: string | null;
  readonly page: string;
  /** `page` as HTML parsing reads it. */
  readonly parsed: string;
  readonly text: string;
  /** The computed color of `#probe`, when a module drew one. */
  readonly probeColor: string | null;
}

const hex = (value: string): string =>
  createHash("sha256").update(value, "utf8").digest("hex");

describe.skipIf(executablePath === undefined)(
  "offline file, fragment permalink and static page in a CSP-enforcing browser",
  () => {
    let browser: Browser;
    let directory = "";
    let runtime: string;
    let linkConversationsCode: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "aac-builder-"));
      browser = await launchChromium({ executablePath: executablePath! });
      const result = await build({
        entryPoints: [resolve(process.cwd(), "src", "browser.ts")],
        bundle: true,
        format: "iife",
        globalName: "EvidenceGraph",
        footer: {
          js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
        },
        write: false,
      });
      runtime = result.outputFiles[0]!.text;
      // The real linkConversations, bundled to run in the page.
      const links = await build({
        stdin: {
          contents:
            'export { linkConversations } from "./src/report-levels.ts";',
          resolveDir: process.cwd(),
          loader: "ts",
        },
        bundle: true,
        format: "iife",
        globalName: "CvLinks",
        write: false,
      });
      linkConversationsCode = links.outputFiles[0]!.text;
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== "") {
        rmSync(directory, { recursive: true, force: true });
      }
    });

    async function open(
      file: string,
      html: string,
      hash = "",
    ): Promise<Opened> {
      const path = join(directory, file);
      writeFileSync(path, html);
      const context = await browser.newContext();
      const page = await context.newPage();
      const requests: string[] = [];
      page.on("request", (request) => requests.push(request.url()));
      await page.addInitScript(() => {
        const seen: string[] = [];
        (globalThis as unknown as { __violations: string[] }).__violations =
          seen;
        document.addEventListener("securitypolicyviolation", (event) =>
          seen.push(event.effectiveDirective),
        );
      });
      const url = `${pathToFileURL(path).href}${hash}`;
      await page.goto(url);
      await page.waitForSelector('[data-page="verification"]', {
        // The section is folded, so it is drawn but not visible.
        state: "attached",
      });
      await page.waitForTimeout(200);
      // The scripted page as the static page is built to show it: every
      // body built, by the page's own toggles and its print hook, with each
      // toggle left open or closed as it was, and each conversation kept
      // once, in the records section, by the same linkConversations the
      // static build runs (capsule-viewer#67). The static page has nothing
      // pending and nothing left to link, so this changes nothing there.
      await page.evaluate(
        `${linkConversationsCode};(() => {
          const app = document.getElementById("app");
          const tried = new Set();
          // Each view's pane, and each choice's inside one, is built the
          // first time its radio is checked (capsule-viewer#801); each pick
          // is checked back as it was.
          const checked = [...app.querySelectorAll(".vs-pick input:checked")];
          const pick = (input) => {
            input.checked = true;
            input.dispatchEvent(new Event("change"));
          };
          for (;;) {
            CvLinks.linkConversations(app);
            // The print hook builds the cards it opens, then closes them.
            window.dispatchEvent(new Event("beforeprint"));
            window.dispatchEvent(new Event("afterprint"));
            const panes = [...app.querySelectorAll('[data-panel="pending"]')];
            for (const pane of panes) {
              if (tried.has(pane)) throw new Error("a view's pane did not build");
              tried.add(pane);
              const key = pane.dataset.viewPanel ?? pane.dataset.choicePane;
              // The views' row sits in the Conversations section (#2421), a choice's own row in its group.
              const row = pane.dataset.viewPanel !== undefined ? app.querySelector("[data-view-pick]") : pane.parentElement.querySelector(":scope > .vs-pick");
              const input = [...row.querySelectorAll("input")].find((i) => i.value === key);
              if (input === undefined) throw new Error("no pick for the pane " + key);
              pick(input);
            }
            const pending = [...app.querySelectorAll('details[data-body="pending"]')];
            if (pending.length === 0 && panes.length === 0) {
              for (const input of checked) pick(input);
              return;
            }
            for (const toggle of pending) {
              if (tried.has(toggle)) throw new Error("a toggle's body did not build");
              tried.add(toggle);
              const was = toggle.open;
              toggle.open = true;
              toggle.dispatchEvent(new Event("toggle"));
              toggle.open = was;
            }
          }
        })();`,
      );
      const shown = await page.evaluate(() => {
        const app = document.getElementById("app")!;
        // The markup as parsing reads it (a script-drawn table row gets the
        // implied tbody), so a static page and a drawn page compare.
        const holder = document.createElement("div");
        holder.innerHTML = app.innerHTML;
        // The view switcher in one form (capsule-viewer#801): radios on a
        // page with script, <details name> toggles on a static page, by
        // design, over the same panes in the same order.
        for (const pick of holder.querySelectorAll(
          ".vs-controls, .vs-choice > .vs-pick",
        ))
          pick.remove();
        for (const pane of holder.querySelectorAll("[data-list-hidden]"))
          pane.removeAttribute("data-list-hidden");
        for (const toggle of holder.querySelectorAll(
          "details[data-view-choice]",
        )) {
          toggle.querySelector(":scope > summary")?.remove();
          toggle.replaceWith(...toggle.childNodes);
        }
        for (const pane of holder.querySelectorAll(".vs-pane[hidden]"))
          pane.removeAttribute("hidden");
        // Technical details' time words differ by zone (R6, #1171).
        for (const time of holder.querySelectorAll("time[datetime][data-tz]"))
          time.textContent = "";
        // The depth control needs script: a static page draws none (capsule-viewer#1283).
        for (const control of holder.querySelectorAll("[data-depth-control]"))
          control.remove();
        for (const section of holder.querySelectorAll("#producer-findings"))
          section.removeAttribute("id");
        for (const sheet of holder.querySelectorAll('[data-region="L0-sheet"]'))
          sheet.replaceWith(...sheet.childNodes);
        const probe = document.getElementById("probe");
        return {
          probeColor: probe === null ? null : getComputedStyle(probe).color,
          parsed: holder.innerHTML,
          verify:
            app.querySelector("[data-verify]")?.getAttribute("data-verify") ??
            null,
          page: app.innerHTML,
          text: holder.textContent ?? "",
          violations: (globalThis as unknown as { __violations: string[] })
            .__violations,
        };
      });
      await context.close();
      return {
        requests,
        document: pathToFileURL(path).href,
        violations: shown.violations,
        verify: shown.verify,
        // Two renders run the checks at different times (#756).
        page: unclocked(shown.page),
        parsed: unclocked(shown.parsed),
        text: unclocked(shown.text),
        probeColor: shown.probeColor,
      };
    }

    it("a module stylesheet pinned through its manifest applies with no CSP violation through buildPresentation", async () => {
      const { bundle } = await sealEvidenceBundle(
        JSON.parse(
          readFileSync(
            resolve(import.meta.dirname, "testdata", "report-rows-bundle.json"),
            "utf8",
          ),
        ),
      );
      const css = "#probe{color:rgb(1, 2, 3)}";
      const code = `const style = document.createElement("style"); style.textContent = ${JSON.stringify(css)}; document.head.appendChild(style); const probe = document.createElement("div"); probe.id = "probe"; document.body.appendChild(probe);`;
      const built = await buildPresentation(bundle, {
        presentation: "auto",
        audience: "*",
        format: "html",
        runtime: { code: runtime },
        modules: [
          {
            code,
            sha256: hex(code),
            styleSha256: [hex(css)],
            manifest: {
              spec_version: "aac.presentation-manifest/v0",
              id: "org.example.styled/v0",
              presentation_api: "aac.presentation-api/v0",
              runtime_min: "0.1.0",
              trust_class: "trusted-executable",
              requires: { bundle_kind: "evidence-bundle/v2" },
              audiences: ["*"],
              formats: ["html"],
              fallback: false,
              priority: 1,
              executable: {
                carrier: "module-slot",
                script_sha256: hex(code),
                style_sha256: [hex(css)],
              },
            },
          },
        ],
      });
      if (built.format !== "html") throw new Error("html expected");
      const opened = await open("styled.html", built.html);
      expect(opened.violations).toEqual([]);
      expect(opened.verify).toBe("incomplete");
      expect(opened.probeColor).toBe("rgb(1, 2, 3)");
      expect(opened.requests).toEqual([opened.document]);
    });

    for (const name of ["report-rows-bundle.json", "result-root-bundle.json"])
      it(`${name}: the fragment URL opens with no request beyond its own document and shows what the offline file shows`, async () => {
        const { bundle } = await sealEvidenceBundle(
          JSON.parse(
            readFileSync(
              resolve(import.meta.dirname, "testdata", name),
              "utf8",
            ),
          ),
        );
        const offline = await buildPresentation(bundle, {
          presentation: "auto",
          audience: "counterparty",
          format: "html",
          runtime: { code: runtime },
        });
        const fragment = await buildPresentation(bundle, {
          presentation: "auto",
          audience: "counterparty",
          format: "fragment",
          runtime: { code: runtime },
        });
        if (offline.format !== "html" || fragment.format !== "fragment")
          throw new Error("unexpected format");
        const a = await open("offline.html", offline.html);
        const b = await open(
          "viewer.html",
          buildFragmentViewerHtml({ code: runtime }),
          `#${fragment.fragment}`,
        );
        for (const opened of [a, b]) {
          // The document load is the only request, and it carries no
          // fragment: the browser kept the permalink's data to itself.
          expect(opened.requests).toEqual([opened.document]);
          expect(opened.violations).toEqual([]);
          expect(opened.verify).toBe("incomplete");
        }
        expect(b.page).toBe(a.page);
      });

    for (const name of [
      "report-rows-bundle.json",
      "compliance-bundle.json",
      "outcome-report-bundle.json",
    ])
      it(`${name}: the static page runs no script, makes no request, breaks no CSP rule and shows what the offline file shows`, async () => {
        const { bundle } = await sealEvidenceBundle(
          JSON.parse(
            readFileSync(
              resolve(import.meta.dirname, "testdata", name),
              "utf8",
            ),
          ),
        );
        const settings = {
          presentation: "auto",
          audience: "*",
          runtime: { code: runtime },
        };
        const offline = await buildPresentation(bundle, {
          ...settings,
          format: "html",
        });
        const statik = await buildPresentation(bundle, {
          ...settings,
          format: "static",
        });
        if (offline.format !== "html" || statik.format !== "static")
          throw new Error("unexpected format");
        const a = await open("offline.html", offline.html);
        const b = await open("static.html", statik.html);
        for (const opened of [a, b]) {
          expect(opened.requests).toEqual([opened.document]);
          expect(opened.violations).toEqual([]);
          expect(opened.verify).toBe("incomplete");
        }
        expect(b.parsed).toBe(a.parsed);
        expect(b.text).toBe(a.text);
      });
  },
);
