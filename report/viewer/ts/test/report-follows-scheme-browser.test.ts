// SPDX-License-Identifier: Apache-2.0
/**
 * A standalone report page follows the reader's colour scheme (capsule-viewer#1275, the
 * second half of #1259), as the History pages do (#878), and so does a receipt (#2306). Nothing here sets `colorScheme` on a node: the page is opened under a
 * browser colour scheme, with and without a host that declares one, and the real colours
 * of its body, its text and its summary row's seal status are read.
 */
import { openFirstFold } from "./helpers/open-first-fold.js";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { chromium, type Browser, type Page } from "playwright-core";
import { dealPage, hostPage, visualPages } from "./helpers/visual-pages.js";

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

/** Relative luminance of an `rgb(...)` / `rgba(...)` string. */
function luminance(rgb: string): number {
  const m = /rgba?\((\d+), (\d+), (\d+)/u.exec(rgb);
  if (m === null) throw new Error(`not a colour: ${rgb}`);
  const [r, g, b] = [m[1], m[2], m[3]].map((v) => {
    const c = Number(v) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}

/** The plain verification pages the shell emits: a bundle with no module. */
const PLAIN = [
  ["a deal bundle", "deal-v1/keep-copy.bundle.json"],
  ["a mesh bundle", "receipt/mesh-provider-selected.bundle.json"],
] as const;
const plain = (path: string): Promise<string> =>
  hostPage(
    JSON.parse(
      readFileSync(
        resolve(process.cwd(), "..", "tests", "testdata", path),
        "utf8",
      ),
    ) as Record<string, unknown>,
    "",
  );

const measure = `(() => {
  const cv = document.createElement("canvas"); cv.width = cv.height = 1;
  const cx = cv.getContext("2d", { willReadFrequently: true });
  const rgba = (c) => { cx.clearRect(0,0,1,1); cx.fillStyle = "#000"; cx.fillStyle = c; cx.fillRect(0,0,1,1);
    const d = cx.getImageData(0,0,1,1).data; return [d[0],d[1],d[2],d[3]/255]; };
  const over = (t, b) => [0,1,2].map((i) => t[i]*t[3] + b[i]*(1-t[3])).concat(1);
  const lum = (c) => { const [r,g,b] = [0,1,2].map((i) => { const v = c[i]/255; return v <= 0.03928 ? v/12.92 : ((v+0.055)/1.055)**2.4; }); return 0.2126*r+0.7152*g+0.0722*b; };
  const canvas = matchMedia("print").matches || !getComputedStyle(document.documentElement).colorScheme.includes("dark") || !matchMedia("(prefers-color-scheme: dark)").matches ? [255,255,255,1] : [18,18,18,1];
  const bgOf = (el) => { const stack = []; for (let e = el; e; e = e.parentElement ?? e.getRootNode().host) { const s = getComputedStyle(e); const c = rgba(s.backgroundColor); if (c[3] > 0) stack.push(c); if (c[3] === 1) break; }
    let b = canvas; for (const c of stack.reverse()) b = over(c, b); return b; };
  const opacityOf = (el) => { let o = 1; for (let e = el; e; e = e.parentElement) o *= Number(getComputedStyle(e).opacity); return o; };
  const fails = []; let n = 0;
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let t = walk.nextNode(); t; t = walk.nextNode()) {
    const el = t.parentElement;
    if (!t.textContent.trim() || !el || ["SCRIPT","STYLE","NOSCRIPT","TITLE"].includes(el.tagName)) continue;
    const range = document.createRange(); range.selectNodeContents(t);
    const r = range.getBoundingClientRect();
    if (r.width < 2 || r.height < 2 || !el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) continue;
    if (el.closest("[disabled], svg")) continue;
    const bg = bgOf(el); const fg = rgba(getComputedStyle(el).color); fg[3] *= opacityOf(el);
    const f = over(fg, bg); const [x,y] = [lum(f), lum(bg)]; const k = (Math.max(x,y)+0.05)/(Math.min(x,y)+0.05); n++;
    if (k < 4.5) fails.push({ k: Math.round(k*100)/100, fg: f.slice(0,3).map(Math.round).join(","), bg: bg.slice(0,3).map(Math.round).join(","), tag: el.tagName.toLowerCase() + (el.className && typeof el.className === "string" ? "." + el.className.split(" ")[0] : ""), text: t.textContent.trim().slice(0,30) });
  }
  return { n, fails };
})()`;

/** Opens every fold: the technical details and each record. */
const openAll = `(async () => { for (let pass = 0; pass < 4; pass++) {
  for (const d of document.querySelectorAll("details:not([open])")) d.open = true;
  for (const b of document.querySelectorAll('button[aria-expanded="false"]')) b.click();
  await new Promise((r) => setTimeout(r, 300)); } })()`;

/**
 * The text colours that read under 4.5:1 on light paper before #2306 (the
 * technical details' and record pages' greys); a light page is unchanged.
 */
const KNOWN_LIGHT_GREYS = [
  "142,142,147",
  "107,116,130",
  "138,106,47",
  "181,70,47",
];

/** The kinds of report page: a case-set page, and the two without the notice. */
const IDS = [
  "report-airline-week-case-set",
  "report-eu",
  "report-outcomes",
  "report-generic",
  "report-rows",
  "report-evaluation-summary",
] as const;

describe.skipIf(executablePath === undefined)(
  "a report page follows the reader's colour scheme (#1275)",
  () => {
    let browser: Browser;
    let directory = "";
    let count = 0;
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-follow-"));
      browser = await chromium.launch({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    /** Opens a page under a browser scheme, with the host's own stylesheet after the shell's. */
    async function open(
      id: string,
      width: number,
      system: "light" | "dark",
      host = "",
    ): Promise<Page> {
      const page = visualPages().find((p) => p.id === id);
      if (page === undefined) throw new Error(`no page ${id}`);
      const html = (await page.html("light")).replace(
        "</head>",
        `<style>${host}</style></head>`,
      );
      const file = join(directory, `follow-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        // the host's stylesheet is not one the page's CSP hashes
        bypassCSP: host !== "",
        viewport: { width, height: 900 },
        colorScheme: system,
        locale: "en-US",
        timezoneId: "America/Chicago",
      });
      await context.setOffline(true);
      const tab = await context.newPage();
      await tab.addInitScript(openFirstFold);
      await tab.goto(`file://${file}`);
      await tab.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      await tab
        .locator(page.region)
        .first()
        .waitFor({ state: "visible", timeout: 30000 });
      return tab;
    }

    /** The colours a reader sees: the body's background and text, and the first summary row's seal status. */
    const look = (tab: Page) =>
      tab.evaluate(() => {
        const body = getComputedStyle(document.body);
        const seal = document.querySelector("[data-record-status]");
        return {
          scheme: getComputedStyle(document.documentElement).colorScheme,
          background: body.backgroundColor,
          text: body.color,
          seal: seal === null ? null : getComputedStyle(seal).color,
        };
      });

    for (const id of IDS)
      for (const width of [393, 1280]) {
        it(`${id} at ${width} px: system dark paints a dark page with light text`, async () => {
          const tab = await open(id, width, "dark");
          try {
            const seen = await look(tab);
            expect(seen.scheme, "html follows the system scheme").toContain(
              "dark",
            );
            expect(luminance(seen.background)).toBeLessThan(0.05);
            expect(luminance(seen.text)).toBeGreaterThan(0.6);
            if (seen.seal !== null)
              expect(luminance(seen.seal), "the seal status").toBeGreaterThan(
                0.3,
              );
          } finally {
            await tab.context().close();
          }
        });

        it(`${id} at ${width} px: system light stays a light page`, async () => {
          const tab = await open(id, width, "light");
          try {
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeGreaterThan(0.8);
            expect(luminance(seen.text)).toBeLessThan(0.1);
          } finally {
            await tab.context().close();
          }
        });

        it(`${id} at ${width} px: a host that declares light wins over a dark system`, async () => {
          const tab = await open(
            id,
            width,
            "dark",
            ":root{color-scheme:light}",
          );
          try {
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeGreaterThan(0.8);
            expect(luminance(seen.text)).toBeLessThan(0.1);
          } finally {
            await tab.context().close();
          }
        });

        it(`${id} at ${width} px: a host that declares dark wins over a light system`, async () => {
          const tab = await open(
            id,
            width,
            "light",
            ":root{color-scheme:dark}",
          );
          try {
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeLessThan(0.05);
            expect(luminance(seen.text)).toBeGreaterThan(0.6);
          } finally {
            await tab.context().close();
          }
        });
      }

    // A host may declare its scheme on the root, on the body or on #app: print stays on white paper in each.
    for (const host of [
      "html:root{color-scheme:dark}",
      "body{color-scheme:dark}",
      "#app{color-scheme:dark}",
    ])
      for (const id of IDS)
        it(`${id}: print stays on white paper under a dark system and a host that declares dark (${host})`, async () => {
          const tab = await open(id, 1280, "dark", host);
          try {
            await tab.emulateMedia({ media: "print", colorScheme: "dark" });
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeGreaterThan(0.8);
            expect(luminance(seen.text)).toBeLessThan(0.1);
            // the first block a reader sees, not only the body
            const block = await tab.evaluate(() => {
              const el = document.querySelector("#app section, #app div");
              return el === null ? "" : getComputedStyle(el).color;
            });
            expect(luminance(block)).toBeLessThan(0.3);
          } finally {
            await tab.context().close();
          }
        });

    it("a receipt keeps the Technical details section's light colours under a host that declares dark", async () => {
      const tab = await open(
        "receipt-deal",
        1280,
        "dark",
        "html{color-scheme:dark}",
      );
      try {
        const heading = await tab.evaluate(() => {
          const probe = document.createElement("div");
          probe.className = "td";
          probe.innerHTML = '<h3 class="td-h">x</h3>';
          document.body.append(probe);
          return getComputedStyle(probe.querySelector("h3")!).color;
        });
        expect(heading).toBe("rgb(142, 142, 147)");
      } finally {
        await tab.context().close();
      }
    });

    for (const [name, path] of PLAIN)
      for (const width of [393, 1280]) {
        for (const [mode, system, host] of [
          ["system dark", "dark", ""],
          ["system light", "light", ""],
          [
            "a host declaring light over a dark system",
            "dark",
            "html{color-scheme:light}",
          ],
          ["print under a dark system", "dark", ""],
        ] as const)
          it(`the verification page of ${name} at ${width} px, ${mode}: draws and reads, closed and with every record open`, async () => {
            const file = join(directory, `plain-${count++}.html`);
            writeFileSync(
              file,
              (await plain(path)).replace(
                "</head>",
                `<style>${host}</style></head>`,
              ),
            );
            const context = await browser.newContext({
              bypassCSP: host !== "",
              viewport: { width, height: 900 },
              colorScheme: system,
              locale: "en-US",
              timezoneId: "America/Chicago",
            });
            try {
              await context.setOffline(true);
              const tab = await context.newPage();
              const print = mode.startsWith("print");
              if (print)
                await tab.emulateMedia({ media: "print", colorScheme: "dark" });
              await tab.goto(`file://${file}`);
              await tab.evaluate(
                () =>
                  (globalThis as unknown as { __drawn?: Promise<void> })
                    .__drawn,
              );
              const dark = system === "dark" && host === "" && !print;
              for (const state of ["closed", "open"]) {
                if (state === "open") await tab.evaluate(openAll);
                // assertFrameIntact passed: the page was not refused
                expect(
                  await tab
                    .locator('[data-refusal="presentation-failed"]')
                    .count(),
                ).toBe(0);
                const seen = await look(tab);
                if (dark) expect(luminance(seen.background)).toBeLessThan(0.05);
                else expect(luminance(seen.background)).toBeGreaterThan(0.8);
                const read = (await tab.evaluate(measure)) as {
                  n: number;
                  fails: { fg: string; text: string }[];
                };
                expect(read.n, state).toBeGreaterThan(10);
                expect(
                  dark
                    ? read.fails
                    : read.fails.filter(
                        (f) => !KNOWN_LIGHT_GREYS.includes(f.fg),
                      ),
                  state,
                ).toEqual([]);
              }
              expect(
                await tab.locator("details.cv-record[open]").count(),
                "a record page is open",
              ).toBeGreaterThan(0);
            } finally {
              await context.close();
            }
          });
      }

    for (const width of [393, 1280])
      for (const system of ["light", "dark"] as const) {
        it(`with scripts off at ${width} px, system ${system}, the page says a copy can be made, and Technical details opens on the command (#1888)`, async () => {
          const file = join(directory, `noscript-${count++}.html`);
          writeFileSync(file, await plain(PLAIN[0][1]));
          const context = await browser.newContext({
            javaScriptEnabled: false,
            viewport: { width, height: 900 },
            colorScheme: system,
          });
          try {
            await context.setOffline(true);
            const tab = await context.newPage();
            await tab.goto(`file://${file}`);
            // CSS locators: Playwright's text locators skip <noscript>
            const line = tab.locator("noscript > p");
            expect(await line.isVisible()).toBe(true);
            expect(await line.innerText()).toContain(
              "A copy that needs no scripts can be made from the file this page was made from.",
            );
            const command = tab.locator("noscript details code");
            expect(await command.isVisible(), "folded at first").toBe(false);
            const summary = tab.locator("noscript summary");
            expect(await summary.innerText()).toBe("Technical details");
            await summary.click();
            expect(await command.isVisible()).toBe(true);
            expect(await command.innerText()).toBe(
              "render-report --format static",
            );
          } finally {
            await context.close();
          }
        });
      }

    const failed = (name: string) =>
      JSON.parse(
        readFileSync(
          resolve(
            process.cwd(),
            "..",
            "tests",
            "testdata",
            "deal-v1",
            "failures",
            name,
          ),
          "utf8",
        ),
      ) as Record<string, unknown>;
    const RESULT_BOX = [
      [
        "a deal receipt",
        () =>
          visualPages()
            .find((p) => p.id === "receipt-deal")!
            .html("light"),
        "rgb(238, 243, 246)",
      ],
      [
        "a tampered receipt",
        () =>
          dealPage(
            failed("tampered.bundle.json"),
            failed("tampered.verify.json"),
          ),
        "rgb(255, 241, 235)",
      ],
    ] as const;
    for (const [name, html, paper] of RESULT_BOX)
      for (const width of [393, 1280]) {
        it(`${name} at ${width} px: the Technical details result box follows the scheme, and stays as it was on light paper`, async () => {
          const file = join(directory, `box-${count++}.html`);
          writeFileSync(file, await html());
          const context = await browser.newContext({
            viewport: { width, height: 900 },
            colorScheme: "dark",
            locale: "en-US",
            timezoneId: "America/Chicago",
          });
          try {
            await context.setOffline(true);
            const tab = await context.newPage();
            await tab.goto(`file://${file}`);
            await tab.evaluate(
              () =>
                (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
            );
            const box = () =>
              tab
                .locator(".cv-over-result")
                .first()
                .evaluate((e) => getComputedStyle(e).backgroundColor);
            const unread = async () =>
              ((await tab.evaluate(measure)) as { fails: unknown[] }).fails;
            expect(await unread(), "closed").toEqual([]);
            await tab.evaluate(openAll);
            expect(await unread(), "open").toEqual([]);
            expect(luminance(await box())).toBeLessThan(0.1);
            await tab.emulateMedia({ media: "print" });
            expect(await box()).toBe(paper);
            await tab.emulateMedia({ media: "screen", colorScheme: "light" });
            expect(await box()).toBe(paper);
          } finally {
            await context.close();
          }
        });
      }

    for (const width of [393, 1280]) {
      it(`a receipt at ${width} px: system dark paints a dark page with light text (#2306)`, async () => {
        const tab = await open("receipt-deal", width, "dark");
        try {
          const seen = await look(tab);
          expect(
            await tab.locator('[data-refusal="presentation-failed"]').count(),
          ).toBe(0);
          expect(seen.scheme).toContain("dark");
          expect(luminance(seen.background)).toBeLessThan(0.05);
          expect(luminance(seen.text)).toBeGreaterThan(0.6);
        } finally {
          await tab.context().close();
        }
      });

      it(`a receipt at ${width} px: a host that declares light wins over a dark system`, async () => {
        const tab = await open(
          "receipt-deal",
          width,
          "dark",
          "html{color-scheme:light}",
        );
        try {
          const seen = await look(tab);
          expect(luminance(seen.background)).toBeGreaterThan(0.8);
          expect(luminance(seen.text)).toBeLessThan(0.1);
        } finally {
          await tab.context().close();
        }
      });
    }

    it("a receipt printed under a dark system is light", async () => {
      const tab = await open("receipt-deal", 1280, "dark");
      try {
        await tab.emulateMedia({ media: "print", colorScheme: "dark" });
        const seen = await look(tab);
        expect(seen.scheme).toBe("light");
        expect(luminance(seen.background)).toBeGreaterThan(0.8);
        expect(luminance(seen.text)).toBeLessThan(0.1);
      } finally {
        await tab.context().close();
      }
    });
  },
);
