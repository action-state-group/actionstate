// Block-by-block: for each block of a page, baseline vs mockup at one width: present, words (textContent digest),
// structure (nested element tree with attributes, digest), box (top, height) and the look (background, border, radius, heading font).
import { chromium } from "playwright-core";
import { createHash } from "node:crypto";
import { writeFileSync } from "node:fs";
const [base, mock, out, widthArg] = process.argv.slice(2);
const width = Number(widthArg || 1280);
const BLOCKS = [
  ["case-set notice", "body > .aac-banner"], ["title", "#app > header[data-presentation=header]"],
  ["aggregate strip", ".cv-strip"], ["check counts and not-met rows", ".cv-counts"], ["opening line", "[data-opening]"],
  ["seal bar", ".cv-shell-bar"], ["witness notice", ".cv-witness-notice"], ["core identity", ".cv-core-id"],
  ["tier note(s)", "[data-region=L0-rest] .tier-note"],
  ["outcomes card: case tiles", ".oi .case-tiles"], ["outcomes card: title", ".oi [data-section=title]"],
  ["outcomes card: what was checked", ".oi [data-section=meta]"], ["outcomes card: result lines", ".oi [data-section=lines]"],
  ["outcomes card: footnotes", ".oi .footnotes"],
  ["EU header card", ".cc .l0-card"], ["EU two reports", ".cc > .eu-reports"], ["EU four tiles", ".cc .eu-tiles"],
  ["EU obligation cards", ".cc .eu-cards"], ["EU judge checked by people", ".cc .eu-judge"],
  ["calendar card", ".cv-charts .cv-view"], ["calendar grid", "table.cv-cal"], ["day sections", ".cv-day-section"],
  ["rules / tests table", ".oi [data-section=rules], .cc section.summary, .cc [data-section=summary]"],
  ["findings", ".cc .findings"], ["human spot checks", "[data-section=human-checks]"],
  ["trust card", "[data-section=trust]"], ["how this page was checked", "details.cv-checked"],
  ["producer's note", ".pnote"], ["proofs", "[data-section=report-proofs], .cc section.rp"], ["legend", ".cv-legend[data-legend]"],
  ["closing line", ".trust-close"],
];
const browser = await chromium.launch({ args: ["--font-render-hinting=none"] });
const measure = async (file) => {
  const ctx = await browser.newContext({ viewport: { width, height: 900 }, offline: true, deviceScaleFactor: 1, reducedMotion: "reduce" });
  // One fixed clock for both pages: the closing line prints the time the page checked itself, which otherwise
  // differs between the two loads when they straddle a minute.
  await ctx.clock.setFixedTime(new Date("2026-12-04T12:00:00Z"));
  const page = await ctx.newPage();
  await page.goto("file://" + file);
  await page.waitForFunction(() => { const p = document.querySelector(".cv-pill[data-verify]"); return p && p.dataset.verify !== "checking" && document.querySelector("[data-region=L2]"); }, null, { timeout: 120000 });
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(300);
  const res = await page.evaluate((BLOCKS) => {
    const out = {};
    // The element tree with its parent-child shape and each element's attributes (the mockup label left out), so a
    // moved, added or re-parented element changes the signature, not only a changed tag sequence.
    const tags = (el) => el.classList?.contains("rpt-mockup-label") ? "" : `${el.tagName}[${[...el.attributes].filter((a) => a.name !== "style").map((a) => a.name + "=" + a.value).sort().join(" ")}](${[...el.children].map(tags).join(",")})`;
    for (const [name, sel] of BLOCKS) {
      const els = [...document.querySelectorAll(sel)];
      if (!els.length) continue;
      const el = els[0];
      const s = getComputedStyle(el);
      const r = el.getBoundingClientRect();
      const h = el.querySelector("h1,h2,h3,figcaption,strong,b") || el;
      const hs = getComputedStyle(h);
      const shown = els.filter((e) => e.getClientRects().length > 0).length;
      out[name] = {
        count: els.length, shown,
        text: els.map((e) => e.textContent).join("\u0001"), struct: els.map(tags).join("|"),
        top: Math.round(r.top + scrollY), height: Math.round(els.reduce((a, e) => a + e.getBoundingClientRect().height, 0)),
        bg: s.backgroundColor, border: `${s.borderTopWidth} ${s.borderTopStyle} ${s.borderTopColor}`, radius: s.borderTopLeftRadius, shadow: s.boxShadow === "none" ? "none" : "yes",
        font: `${hs.fontFamily.split(",")[0]} ${hs.fontSize} ${hs.fontWeight} ${hs.fontStyle}`, color: hs.color,
      };
    }
    out.__all = { text: document.getElementById("app").textContent, struct: tags(document.getElementById("app")), banner: document.querySelector("body > .aac-banner")?.textContent ?? "", height: document.documentElement.scrollHeight };
    return out;
  }, BLOCKS);
  await page.context().close();
  return res;
};
const d = (s) => createHash("sha256").update(s).digest("hex").slice(0, 12);
const a = await measure(base), b = await measure(mock);
const rows = [];
for (const [name] of BLOCKS) {
  if (!a[name] && !b[name]) continue;
  const x = a[name], y = b[name];
  rows.push({ name, inBase: !!x, inMock: !!y, sameWords: !!x && !!y && x.text === y.text, sameStructure: !!x && !!y && x.struct === y.struct, base: x && { ...x, text: d(x.text), struct: d(x.struct) }, mock: y && { ...y, text: d(y.text), struct: d(y.struct) } });
}
const all = { sameAppWords: a.__all.text === b.__all.text, sameAppStructure: a.__all.struct === b.__all.struct, sameBannerWords: a.__all.banner === b.__all.banner, baseHeight: a.__all.height, mockHeight: b.__all.height };
writeFileSync(out, JSON.stringify({ width, all, rows }, null, 1));
console.log(JSON.stringify(all));
await browser.close();
