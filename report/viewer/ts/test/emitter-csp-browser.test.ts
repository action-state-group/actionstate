// SPDX-License-Identifier: BSD-3-Clause
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { deflateRawSync } from "node:zlib";
import { join, resolve } from "node:path";
import { build } from "esbuild";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { composedDigest } from "@action-state-group/agent-action-capsule";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { packifyEuPage } from "./helpers/eu-pack.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// These tests need a real CSP-enforcing browser. They use AAC_CHROMIUM_PATH,
// then Playwright's own Chromium, then a system Chrome/Chromium (present on
// GitHub-hosted Ubuntu runners), and skip when none is installed.
function browserPath(): string | undefined {
  const candidates = [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ];
  return candidates.find(
    (candidate) =>
      candidate !== undefined && candidate !== "" && existsSync(candidate),
  );
}

const executablePath = browserPath();
const hex = (value: string): string =>
  createHash("sha256").update(value, "utf8").digest("hex");
type Obj = Record<string, unknown>;
const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(import.meta.dirname, "testdata", name), "utf8"),
  ) as Obj;

interface Loaded {
  readonly page: Page;
  readonly violations: string[];
}

describe.skipIf(executablePath === undefined)(
  "emitted page under a CSP-enforcing browser",
  () => {
    let browser: Browser;
    let directory = "";
    let pageCount = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "aac-csp-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== "") {
        rmSync(directory, { recursive: true, force: true });
      }
    });

    async function load(html: string, width = 1280): Promise<Loaded> {
      const file = join(directory, `page-${pageCount++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        viewport: { width, height: 900 },
      });
      const page = await context.newPage();
      await page.addInitScript(() => {
        const seen: string[] = [];
        (globalThis as unknown as { __violations: string[] }).__violations =
          seen;
        document.addEventListener("securitypolicyviolation", (event) =>
          seen.push(event.effectiveDirective),
        );
      });
      await page.goto(`file://${file}`);
      await page.waitForFunction(() => document.readyState === "complete");
      await page.waitForTimeout(300);
      const violations = await page.evaluate(
        () =>
          (globalThis as unknown as { __violations: string[] }).__violations,
      );
      return { page, violations };
    }

    const flag = (page: Page, name: string): Promise<unknown> =>
      page.evaluate(
        (key) => (globalThis as unknown as Record<string, unknown>)[key],
        name,
      );

    const core = "window.coreRan = true;";
    const module = "window.moduleRan = true;";
    const bootstrap =
      'window.booted = window.__BUNDLE__ !== undefined; fetch("https://example.invalid/").then(() => { window.fetched = true; }, () => { window.fetchRefused = true; });';
    const page = (): string =>
      emitEvidenceGraphHtml({ note: "csp" }, core, {
        coreRuntimeSha256: hex(core),
        modules: [{ code: module, sha256: hex(module) }],
        bootstrap,
      });

    it("runs every hashed inline script and refuses the network", async () => {
      const { page: loaded, violations } = await load(page());
      expect(await flag(loaded, "coreRan")).toBe(true);
      expect(await flag(loaded, "moduleRan")).toBe(true);
      expect(await flag(loaded, "booted")).toBe(true);
      await loaded.waitForFunction(() => "fetchRefused" in globalThis);
      expect(await flag(loaded, "fetched")).toBeUndefined();
      expect(violations.filter((v) => v !== "connect-src")).toEqual([]);
    });

    it("refuses a script whose hash the page does not list", async () => {
      const html = page().replace(
        "</body>",
        "<script>window.injected = true;</script></body>",
      );
      const { page: loaded, violations } = await load(html);
      expect(await flag(loaded, "injected")).toBeUndefined();
      expect(violations).toContain("script-src-elem");
      expect(await flag(loaded, "coreRan")).toBe(true);
    });

    it("refuses the core runtime once its bytes are edited", async () => {
      const html = page().replace(core, "window.coreRan = 1;");
      const { page: loaded, violations } = await load(html);
      expect(await flag(loaded, "coreRan")).toBeUndefined();
      expect(violations).toContain("script-src-elem");
    });

    describe("a module that inserts a stylesheet at render time", () => {
      const pinned = "#probe{color:rgb(1, 2, 3)}";
      const unlisted = "#probe{color:rgb(4, 5, 6)}";
      const inserting = (css: string): string =>
        `const style = document.createElement("style"); style.textContent = ${JSON.stringify(css)}; document.head.appendChild(style); const probe = document.createElement("div"); probe.id = "probe"; document.body.appendChild(probe); window.moduleRan = true;`;
      const color = (loaded: Page): Promise<string> =>
        loaded.evaluate(
          () => getComputedStyle(document.getElementById("probe")!).color,
        );

      it("applies a stylesheet the module pinned, with no CSP violation", async () => {
        const code = inserting(pinned);
        const { page: loaded, violations } = await load(
          emitEvidenceGraphHtml({ note: "csp" }, core, {
            coreRuntimeSha256: hex(core),
            modules: [{ code, sha256: hex(code), styleSha256: [hex(pinned)] }],
            bootstrap: "window.booted = true;",
          }),
        );
        expect(await flag(loaded, "moduleRan")).toBe(true);
        expect(violations).toEqual([]);
        expect(await color(loaded)).toBe("rgb(1, 2, 3)");
      });

      it("blocks a stylesheet the module did not pin", async () => {
        const code = inserting(unlisted);
        const { page: loaded, violations } = await load(
          emitEvidenceGraphHtml({ note: "csp" }, core, {
            coreRuntimeSha256: hex(core),
            modules: [{ code, sha256: hex(code), styleSha256: [hex(pinned)] }],
            bootstrap: "window.booted = true;",
          }),
        );
        expect(await flag(loaded, "moduleRan")).toBe(true);
        expect(violations).toContain("style-src-elem");
        expect(await color(loaded)).not.toBe("rgb(4, 5, 6)");
      });
    });

    // The pages whose stylesheets the shipped runtime inserts: each opens one
    // of the stylesheets the CSP lists (capsule-viewer#82, #228).
    interface CorePage {
      readonly name: string;
      readonly bundle: Obj;
      readonly bootstrap?: string;
      readonly selector: string;
    }
    async function corePages(): Promise<CorePage[]> {
      const pages: CorePage[] = [];
      for (const [name, selector] of [
        ["outcome-report-bundle.json", ".oi"],
        ["compliance-bundle.json", ".cc"],
        [
          join("aac-vectors", "bundle", "composed", "vectors.json"),
          "[data-section=composition]",
        ],
      ] as const) {
        const input = name.endsWith("vectors.json")
          ? (
              fixture(name) as { cases: { id: string; container: Obj }[] }
            ).cases.find((c) => c.id === "agree")!.container
          : fixture(name);
        const sealed = (await sealEvidenceBundle(input)).bundle as Obj;
        // The EU page is drawn only from a producer's wording pack.
        const { bundle, options } = packifyEuPage(sealed, {} as Obj);
        pages.push({
          name,
          bundle,
          ...(options.wording === undefined
            ? {}
            : {
                bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
              }),
          selector,
        });
      }
      // The generic contract report's stylesheet: a Result opted into
      // contract-report/v1 with nothing else (capsule-viewer#228).
      const generic = fixture("result-root-bundle.json") as Obj;
      generic.extensions = {
        ...((generic.extensions as Obj | undefined) ?? {}),
        "contract-report/v1": {},
      };
      pages.push({
        name: "generic contract report",
        bundle: (await sealEvidenceBundle(generic)).bundle as Obj,
        selector: ".gr",
      });
      // The charts' stylesheet: the committed chart bundle, drawn with its
      // specs (capsule-viewer#82).
      const charts = join("charts", "book.bundle.json");
      pages.push({
        name: charts,
        bundle: fixture(charts),
        bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify({ audience: "*", charts: fixture(join("charts", "specs.json")), format: "html" })});`,
        selector: "figure.cv-chart",
      });
      // The month page's stylesheets: a case set of 21 days, with the
      // builder's case days (actionstate#3655).
      const month = fixture("outcome-report-bundle.json") as Obj;
      const conversations = conversationsOf(month);
      makeCaseSet(month, { from: "2026-12-01", to: "2026-12-21" });
      const sealedMonth = await sealEvidenceBundle(month);
      const caseDays = Object.fromEntries(
        conversations.map((c, i) => [
          sealedMonth.ids[caseBundleId(c)]!,
          `2026-12-${String((i % 20) + 1).padStart(2, "0")}`,
        ]),
      );
      const packed = packifyEuPage(
        sealedMonth.bundle as Obj,
        {
          caseDays,
        } as Obj,
      );
      pages.push({
        name: "month report",
        bundle: packed.bundle,
        bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(packed.options)});`,
        selector: ".cv-month",
      });
      return pages;
    }

    const listedIn = (text: string): string[] =>
      text
        .split("\n")
        .filter((line) => line.trim() !== "" && !line.startsWith("#"))
        .map((line) => line.split(" ")[0]!);

    /** Loads each page, expects no CSP violation, and returns the hashes of the stylesheets it inserted. */
    async function insertedStyles(
      pages: readonly (readonly [CorePage, string])[],
    ): Promise<Set<string>> {
      const inserted = new Set<string>();
      for (const [{ name, selector }, html] of pages) {
        const { page: loaded, violations } = await load(html);
        // Attached, not shown: a rule report holds it behind a fold.
        await loaded.waitForSelector(selector, { state: "attached" });
        expect(violations, name).toEqual([]);
        const styles = await loaded.evaluate(() =>
          Array.from(
            document.querySelectorAll("body style"),
            (style) => style.textContent ?? "",
          ),
        );
        for (const css of styles)
          inserted.add(
            `sha256-${createHash("sha256").update(css, "utf8").digest("base64")}`,
          );
      }
      return inserted;
    }

    // The runtime go/pageruntime ships was built at its own commit, so its
    // stylesheets can differ from the constants in ts/src today; the list
    // go/emitter embeds is written by that same build and committed with it
    // (capsule-viewer#946), so the pair stays whole. This emits the pages with Go (the go/emitter test
    // TestEmitPagesForBrowser), for the runtime and list of the working tree
    // (what CI stages). There is no test of the pair committed at HEAD: between a
    // style change and the runtime refresh it differs from the tree by design,
    // and main's pair is checked where it is committed, by
    // scripts/pageruntime.sh (the list equals the build of the recorded Commit).
    const goAvailable = spawnSync("go", ["version"]).status === 0;
    const workingTree = (path: string): string =>
      readFileSync(resolve(process.cwd(), "..", path), "utf8");
    const runtimePath = "go/pageruntime/evidence-graph.iife.js";
    const hashesPath = "go/emitter/runtime-style-hashes.txt";
    const source = workingTree;
    {
      it.skipIf(!goAvailable)(
        `a Go-emitted page keeps every stylesheet of the runtime in the working tree under its CSP`,
        async () => {
          const runtime = source(runtimePath);
          const hashes = source(hashesPath);
          expect(runtime, `${runtimePath} is readable`).toBeDefined();
          expect(hashes, `${hashesPath} is readable`).toBeDefined();
          if (runtime === undefined || hashes === undefined) return;
          const pages = await corePages();
          const goDir = mkdtempSync(join(directory, "go-pages-"));
          writeFileSync(join(goDir, "runtime.js"), runtime);
          writeFileSync(join(goDir, "style-hashes.txt"), hashes);
          pages.forEach((p, index) =>
            writeFileSync(
              join(goDir, `${index}.in.json`),
              JSON.stringify({
                bundle: p.bundle,
                bootstrap: p.bootstrap ?? "",
              }),
            ),
          );
          const ran = spawnSync(
            "go",
            [
              "test",
              "./emitter",
              "-run",
              "^TestEmitPagesForBrowser$",
              "-count=1",
            ],
            {
              cwd: resolve(process.cwd(), "..", "go"),
              encoding: "utf8",
              env: { ...process.env, CV_GO_PAGES_DIR: goDir },
            },
          );
          expect(ran.status, `${ran.stdout}${ran.stderr}`).toBe(0);
          const inserted = await insertedStyles(
            pages.map((p, index) => [
              p,
              readFileSync(join(goDir, `${index}.out.html`), "utf8"),
            ]),
          );
          // The page's CSP is the list, and no page opened with a violation, so
          // every stylesheet the runtime inserted is one the list names; and
          // every listed one is inserted by the runtime.
          const listed = listedIn(hashes);
          expect(
            [...inserted].filter((h) => !listed.includes(h)).sort(),
          ).toEqual([]);
          expect(listed.filter((h) => !inserted.has(h)).sort()).toEqual([]);
        },
      );
    }

    // A packed page (evidencebook#2102): the Go emitter writes the bundle as the
    // base64 of its raw deflate, the loader inflates it before the bootstrap
    // runs, and a block that cannot be read fails closed with no bootstrap.
    it.skipIf(!goAvailable)(
      "a Go-emitted packed page boots with the inflated bundle under its CSP and a damaged one fails closed",
      async () => {
        const runtime = source(runtimePath);
        const hashes = source(hashesPath);
        expect(runtime).toBeDefined();
        expect(hashes).toBeDefined();
        if (runtime === undefined || hashes === undefined) return;
        const goDir = mkdtempSync(join(directory, "go-packed-"));
        writeFileSync(join(goDir, "runtime.js"), "window.coreRan = true;");
        writeFileSync(join(goDir, "style-hashes.txt"), hashes);
        const note = "packed </script> \u00e9 note ".repeat(200);
        writeFileSync(
          join(goDir, "0.in.json"),
          JSON.stringify({
            bundle: { note },
            bootstrap:
              "window.booted = window.__BUNDLE__.note.length === " +
              String(note.length) +
              ' && window.__BUNDLE__.note.indexOf("</" + "script>") === 7;',
            pack: true,
          }),
        );
        const ran = spawnSync(
          "go",
          [
            "test",
            "./emitter",
            "-run",
            "^TestEmitPagesForBrowser$",
            "-count=1",
          ],
          {
            cwd: resolve(process.cwd(), "..", "go"),
            encoding: "utf8",
            env: { ...process.env, CV_GO_PAGES_DIR: goDir },
          },
        );
        expect(ran.status, `${ran.stdout}${ran.stderr}`).toBe(0);
        const html = readFileSync(join(goDir, "0.out.html"), "utf8");
        expect(html).toContain("application/x-aac-bundle-deflate");
        const { page: loaded, violations } = await load(html);
        await loaded.waitForFunction(() => "booted" in globalThis);
        expect(await flag(loaded, "coreRan")).toBe(true);
        expect(await flag(loaded, "booted")).toBe(true);
        expect(violations).toEqual([]);
        // The same page with a damaged block: nothing boots, the page says so.
        const damaged = html.replace(
          /(<script type="application\/x-aac-bundle-deflate">)[A-Za-z0-9+/]{8}/u,
          "$1@@@@@@@@",
        );
        expect(damaged).not.toBe(html);
        const { page: bad } = await load(damaged);
        await bad.waitForFunction(
          () => document.getElementById("app")?.textContent !== "",
        );
        expect(await flag(bad, "booted")).toBeUndefined();
        expect(await bad.locator("#app").textContent()).toContain(
          "cannot be read",
        );
        // A whole deflate stream followed by extra bytes is refused too: the
        // browser's DecompressionStream and the Go extractor agree on it.
        const trailing = html.replace(
          /(<script type="application\/x-aac-bundle-deflate">)[A-Za-z0-9+/=]+/u,
          `$1${Buffer.concat([deflateRawSync(Buffer.from('{"note":"x"}')), Buffer.from("junk")]).toString("base64")}`,
        );
        expect(trailing).not.toBe(html);
        const { page: extra } = await load(trailing);
        await extra.waitForFunction(
          () => document.getElementById("app")?.textContent !== "",
        );
        expect(await flag(extra, "booted")).toBeUndefined();
        expect(await extra.locator("#app").textContent()).toContain(
          "cannot be read",
        );
      },
    );

    describe("with the reference core runtime", () => {
      let runtime: string;

      beforeAll(async () => {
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
      });

      for (const [name, selector] of [
        ["outcome-report-bundle.json", ".oi"],
        ["compliance-bundle.json", ".cc"],
      ] as const) {
        it(`${name} renders with no CSP violation and no overflow at 390px`, async () => {
          const { bundle } = await sealEvidenceBundle(fixture(name));
          const html = emitEvidenceGraphHtml(bundle, runtime, {
            title: "Supplied title",
          });
          const { page: loaded, violations } = await load(html, 390);
          await loaded.waitForSelector(selector, { state: "attached" });
          // Measured with the folds open: a rule report holds its page in one.
          await loaded.evaluate(() =>
            document
              .querySelectorAll<HTMLDetailsElement>("[data-first-fold]")
              .forEach((fold) => (fold.open = true)),
          );
          expect(violations).toEqual([]);
          expect(await loaded.title()).toBe("Supplied title");
          const width = await loaded.evaluate(
            () => document.documentElement.scrollWidth,
          );
          expect(width).toBeLessThanOrEqual(390);
        });
      }

      // capsule-viewer#57: a composed/v1 section whose member and observer
      // ids are unbroken 64-hex strings, like the digests beside them, fits
      // the page at 390px, 1280px and in print, and each id is still whole
      // in the cell's text.
      it("a composed/v1 section with 64-hex ids fits at 390px, 1280px and in print", async () => {
        const vectors = fixture(
          join("aac-vectors", "bundle", "composed", "vectors.json"),
        ) as { cases: { id: string; container: Obj }[] };
        // Sorted, so each pair keeps the order the block's rules require.
        const [memberA, memberB] = [hex("member a"), hex("member b")].sort();
        const [observerA, observerB] = [
          hex("observer a"),
          hex("observer b"),
        ].sort();
        const ids: Record<string, string> = {
          "responder-a": memberA!,
          "responder-b": memberB!,
          "obs-a": observerA!,
          "obs-b": observerB!,
        };
        const rename = (value: unknown): unknown =>
          typeof value === "string"
            ? (ids[value] ?? value)
            : Array.isArray(value)
              ? value.map(rename)
              : value !== null && typeof value === "object"
                ? Object.fromEntries(
                    Object.entries(value).map(([k, v]) => [k, rename(v)]),
                  )
                : value;
        const agree = vectors.cases.find((c) => c.id === "agree")!.container;
        const extensions = agree.extensions as Obj;
        const composed = rename(extensions["composed/v1"]) as Obj;
        composed.composed_digest = await composedDigest(composed);
        const { bundle } = await sealEvidenceBundle({
          ...agree,
          extensions: { ...extensions, "composed/v1": composed },
        });
        const html = emitEvidenceGraphHtml(bundle, runtime);
        for (const [media, width] of [
          ["screen", 390],
          ["screen", 1280],
          ["print", 794],
        ] as const) {
          const { page: loaded, violations } = await load(html, width);
          await loaded.emulateMedia({ media });
          await loaded.waitForSelector(
            '[data-section="composition"] table[data-composition-members]',
          );
          expect(violations).toEqual([]);
          const fit = await loaded.evaluate(() => ({
            page: document.documentElement.scrollWidth,
            tables: Array.from(
              document.querySelectorAll('[data-section="composition"] table'),
              (t) => t.getBoundingClientRect().right,
            ),
            members: Array.from(
              document.querySelectorAll(
                "table[data-composition-members] tbody tr",
              ),
              (tr) => tr.querySelector("td")?.textContent,
            ),
          }));
          expect(fit.page, media).toBeLessThanOrEqual(width);
          for (const right of fit.tables)
            expect(right, media).toBeLessThanOrEqual(width);
          expect(fit.members).toEqual([ids["responder-a"], ids["responder-b"]]);
        }
      });
    });
  },
);
