// SPDX-License-Identifier: Apache-2.0
// The library's tap grammar on the drawn pages (capsule-viewer#713 step 2): every tappable element carries exactly one of a
// chevron (opens here), a pill (does something) or an arrow (goes elsewhere), and nothing that only informs carries one.
// Run in Chromium over the committed pages (the receipt in every mode and the History pages): the signal is a pseudo-element
// the DOM does not show, so the check reads computed styles, counts each shown signal once, follows a disclosure through
// closed, open and closed again (the chevron turns down while open) and proves it can fail on negative controls.
import { existsSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const here = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(here, "..", "..");
const RECEIPTS = readdirSync(join(ROOT, "tests", "goldens"))
  .filter((f) => /^receipt-deal-v1-.*\.html$/u.test(f))
  .map((f) => join(ROOT, "tests", "goldens", f));
const HISTORY = readdirSync(join(here, "goldens", "history-view"))
  .filter((f) => f.endsWith(".html"))
  .map((f) => join(here, "goldens", "history-view", f));

function chromePath(): string | undefined {
  return [
    process.env.CHROME_PATH,
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = chromePath();

// In-page helpers. A signal is a pseudo-element that is shown (display not none, visibility visible, a content string); each
// shown chevron (U+203A) or arrow (U+2192, U+2190) is one signal, counted on the target and on the child that carries a
// stamp's. A pill is a button style and counts once.
const HELPERS = `
  const TAP = "a[href], button, summary, [role=button]";
  const PILL = ".cv-rcpt-button, .cvh-button, .cvh-share-button";
  const INFORM = ".cv-rcpt-tag, .cv-rcpt-pill, .cv-rcpt-badge, .cv-rcpt-chip, .cv-rcpt-card, .cvh-tag, .cvh-badge, .cvh-tile, .cvh-pill, .cvh-sample-tag";
  const shown = (el, which) => {
    const cs = getComputedStyle(el, which);
    const c = cs.content;
    if (c === "none" || c === "normal" || c === '""') return "";
    if (cs.display === "none" || cs.visibility === "hidden") return "";
    return c;
  };
  const signals = (el) => {
    const found = [];
    for (const node of [el, ...el.querySelectorAll(".cv-rcpt-circle__name")])
      for (const which of ["::before", "::after"]) {
        const c = shown(node, which);
        if (/\\u203a/iu.test(c)) found.push({ kind: "chevron", node, which });
        else if (/[\\u2192\\u2190]/u.test(c)) found.push({ kind: "arrow", node, which });
      }
    // The shared Technical details section draws its chevron as a bordered element (.td-chev), turned a quarter by rotate(-45deg) to
    // rotate(45deg) when its details open, not as a pseudo-element.
    for (const chev of el.querySelectorAll(".td-chev"))
      if (getComputedStyle(chev).display !== "none") found.push({ kind: "chevron", node: chev, which: "" });
    if (el.matches(PILL)) found.push({ kind: "pill", node: el, which: "" });
    return found;
  };
  const label = (el) => el.tagName + "." + el.className + " " + el.textContent.trim().slice(0, 40);
  const problems = (root) => {
    const bad = [];
    root.querySelectorAll(TAP).forEach((el) => {
      if (el.closest("[hidden]")) return;
      if (el.tagName === "SUMMARY" && getComputedStyle(el).listStyleType !== "none") bad.push("native marker: " + label(el));
      const n = signals(el).length;
      if (n !== 1) bad.push(n + " signals: " + label(el));
    });
    root.querySelectorAll(INFORM).forEach((el) => {
      if (el.closest(TAP) && !el.matches(TAP)) return;
      if (signals(el).some((s) => s.kind !== "pill")) bad.push("chip with a signal: " + label(el));
    });
    return bad;
  };
  const turned = (s) => { if (s.which === "") { const m = /^matrix\\(([^)]*)\\)$/u.exec(getComputedStyle(s.node).transform); return m !== null && Number(m[1].split(",")[1]) > 0.5; } const t = getComputedStyle(s.node, s.which).transform; const m = /^matrix\\(([^)]*)\\)$/u.exec(t); if (m === null) return false; const [a, b] = m[1].split(",").map(Number); return Math.abs(a) < 1e-6 && Math.abs(b - 1) < 1e-6; };
`;

// Every page: closed, then each disclosure on its own opened (the chevron turns down) and closed again, then every stamp on its
// own opened (aria-expanded true, the chevron turned) and closed again.
const CHECK_PAGE = `(() => {
  ${HELPERS}
  const bad = [];
  // A transition would leave the computed transform mid-way; the check reads the end state.
  document.head.append(Object.assign(document.createElement("style"), { textContent: "*, *::before, *::after { transition: none !important; animation: none !important; }" }));
  const root = document.querySelector("[data-receipt-module], .cv-history");
  if (root === null) return { checked: 0, bad };
  bad.push(...problems(root));
  const checked = root.querySelectorAll(TAP).length;
  root.querySelectorAll("details").forEach((d) => {
    const summary = d.querySelector(":scope > summary");
    if (summary === null) return;
    const chevron = signals(summary).find((s) => s.kind === "chevron");
    if (chevron === undefined) return;
    d.open = false;
    if (turned(chevron)) bad.push("turned while closed: " + label(summary));
    d.open = true;
    if (!turned(chevron)) bad.push("not turned while open: " + label(summary));
    d.open = false;
    if (turned(chevron)) bad.push("still turned after closing: " + label(summary));
  });
  root.querySelectorAll("details").forEach((d) => { d.open = true; });
  bad.push(...problems(root));
  // The committed pages are the drawn markup without the page's script, so a stamp's click handler is absent: the check drives
  // aria-expanded itself (what the handler sets) and reads the chevron; the handler is held by the receipt tests.
  root.querySelectorAll("button[aria-expanded]").forEach((b) => {
    const chevron = signals(b).find((s) => s.kind === "chevron");
    if (chevron === undefined || !b.hasAttribute("aria-controls")) { bad.push("stamp without chevron or controlled panel: " + label(b)); return; }
    b.setAttribute("aria-expanded", "false");
    if (turned(chevron)) bad.push("stamp chevron turned while closed: " + label(b));
    b.setAttribute("aria-expanded", "true");
    if (!turned(chevron)) bad.push("stamp chevron not turned while open: " + label(b));
    b.setAttribute("aria-expanded", "false");
    if (turned(chevron)) bad.push("stamp chevron still turned after closing: " + label(b));
  });
  return { checked, bad };
})()`;

// Negative controls on a synthetic page with the same helpers: two chevrons on one target, a chevron that is not shown, a chip
// with a chevron and a native marker must each be rejected; one shown chevron must pass.
const CONTROLS = `(() => {
  ${HELPERS}
  const style = document.createElement("style");
  style.textContent = ".chev::after{content:'\\\\203A'} .two::before{content:'\\\\203A'} .two::after{content:'\\\\203A'} .hid::after{content:'\\\\203A';display:none} .bare{list-style:none} .nomark{list-style:disclosure-closed} .nomark::after{content:'\\\\203A'}";
  document.head.append(style);
  const run = (html) => { const host = document.createElement("div"); host.innerHTML = html; document.body.append(host); const out = problems(host); host.remove(); return out; };
  return {
    one: run('<details><summary class="chev bare">row</summary></details>'),
    two: run('<details><summary class="two bare">row</summary></details>'),
    hidden: run('<details><summary class="hid bare">row</summary></details>'),
    chip: run('<span class="cv-rcpt-chip chev">chip</span>'),
    marker: run('<details><summary class="nomark">row</summary></details>'),
  };
})()`;

describe.skipIf(executablePath === undefined)(
  "tap grammar (#713 step 2)",
  () => {
    let browser: Browser;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
    });

    it("the check rejects a double chevron, a hidden chevron, a chip with a signal and a native marker, and passes one chevron", async () => {
      const tab = await browser.newPage();
      try {
        await tab.setContent("<!doctype html><html><body></body></html>");
        const got = (await tab.evaluate(CONTROLS)) as Record<string, string[]>;
        expect(got["one"]).toEqual([]);
        expect(got["two"]?.join("|")).toMatch(/2 signals/u);
        expect(got["hidden"]?.join("|")).toMatch(/0 signals/u);
        expect(got["chip"]?.join("|")).toMatch(/chip with a signal/u);
        expect(got["marker"]?.join("|")).toMatch(/native marker/u);
      } finally {
        await tab.close();
      }
    });

    for (const [label, files] of [
      ["receipt", RECEIPTS],
      ["History", HISTORY],
    ] as const)
      it(`every ${label} page: exactly one shown signal on each tappable element, none on a chip, the chevron turns with the disclosure`, async () => {
        expect(files.length).toBeGreaterThan(0);
        let tappable = 0;
        for (const file of files) {
          const tab = await browser.newPage({
            viewport: { width: 1280, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(file).href);
            const got = (await tab.evaluate(CHECK_PAGE)) as {
              checked: number;
              bad: string[];
            };
            expect(got.bad, file).toEqual([]);
            tappable += got.checked;
          } finally {
            await tab.close();
          }
        }
        expect(tappable).toBeGreaterThan(0);
      }, 240000);
  },
);
