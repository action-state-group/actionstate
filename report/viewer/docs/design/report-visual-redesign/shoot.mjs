// capsule-viewer#963: screenshots at 393, 1280 and 1440 px and the checks the design note reports, in ci/visual/env's
// pinned image (Playwright 1.64.0 Chromium, ci/visual/fonts.conf). node shoot.mjs <pages-dir> <out-dir> name...
import { chromium } from "playwright-core";
import { mkdirSync, writeFileSync } from "node:fs";
const [dir, outDir, ...names] = process.argv.slice(2);
mkdirSync(outDir, { recursive: true });
const browser = await chromium.launch({ args: ["--use-mock-keychain", "--password-store=basic", "--font-render-hinting=none"] });
const report = {};
const twoFrames = (page) => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
const ready = async (page) => {
  await page.waitForFunction(() => {
    const pill = document.querySelector(".cv-pill[data-verify]");
    return pill && pill.dataset.verify !== "checking" && document.querySelector("table.cv-cal") && document.querySelector("[data-region=L2]");
  }, null, { timeout: 120000 });
  await page.evaluate(() => document.fonts.ready);
  await twoFrames(page);
};
// Painted contrast of every visible text run (WCAG 2.2, 1.4.3): text colour composited on the first opaque background
// behind it; a gradient is checked against each of its colour stops (the worst counts).
const contrast = () => {
  const parse = (c) => { const m = c.match(/rgba?\(([^)]+)\)/); if (!m) return null; const v = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: v[0], g: v[1], b: v[2], a: v.length > 3 ? v[3] : 1 }; };
  const over = (f, b) => ({ r: f.r * f.a + b.r * (1 - f.a), g: f.g * f.a + b.g * (1 - f.a), b: f.b * f.a + b.b * (1 - f.a), a: 1 });
  const lum = (c) => { const ch = [c.r, c.g, c.b].map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2]; };
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
  const bgsOf = (el) => {
    let layers = [];
    for (let e = el; e; e = e.parentElement) {
      const s = getComputedStyle(e);
      const stops = (s.backgroundImage.match(/rgba?\([^)]+\)/g) || []).map(parse);
      const c = parse(s.backgroundColor);
      if (stops.length) { layers.push({ stops }); }
      if (c && c.a > 0) { layers.push({ stops: [c] }); if (c.a >= 1) break; }
    }
    let bases = [{ r: 255, g: 255, b: 255, a: 1 }];
    for (const layer of layers.reverse()) bases = bases.flatMap((b) => layer.stops.map((st) => over(st, b)));
    return bases;
  };
  const fails = []; let checked = 0;
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  const seen = new Set();
  for (let n; (n = walker.nextNode()); ) {
    if (!n.textContent.trim()) continue;
    const el = n.parentElement; if (!el || seen.has(el)) continue; seen.add(el);
    if (el.closest("script,style,noscript,[hidden]")) continue;
    const s = getComputedStyle(el);
    const rect = el.getBoundingClientRect();
    if (s.visibility !== "visible" || rect.width === 0 || rect.height === 0 || el.checkVisibility && !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
    if (s.clip === "rect(0px, 0px, 0px, 0px)" || (rect.width <= 1 && rect.height <= 1)) continue;
    const fg = parse(s.color); if (!fg) continue;
    const size = parseFloat(s.fontSize), bold = Number(s.fontWeight) >= 700;
    const need = size >= 24 || (bold && size >= 18.66) ? 3 : 4.5;
    const worst = Math.min(...bgsOf(el).map((b) => ratio(over(fg, b), b)));
    checked++;
    if (worst < need) {
      const path = []; for (let e = el; e && e !== document.body && path.length < 4; e = e.parentElement) path.unshift(e.tagName.toLowerCase() + (e.classList.length ? "." + [...e.classList].slice(0, 2).join(".") : ""));
      fails.push({ path: path.join(" > "), text: n.textContent.trim().slice(0, 50), ratio: Math.round(worst * 100) / 100, need, color: s.color });
    }
  }
  // Generated content (::before and ::after: toggle glyphs, the mockup's Week column words) is text the walker above
  // does not see; it is measured the same way, against the element's own backgrounds.
  for (const el of document.body.querySelectorAll("*")) {
    if (el.closest("script,style,noscript,[hidden]")) continue;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0 || (el.checkVisibility && !el.checkVisibility({ opacityProperty: true, visibilityProperty: true }))) continue;
    for (const pseudo of ["::before", "::after"]) {
      const ps = getComputedStyle(el, pseudo);
      const raw = ps.content;
      if (!raw || raw === "none" || raw === "normal") continue;
      const text = (raw.match(/"((?:[^"\\]|\\.)*)"/g) || []).map((q) => q.slice(1, -1)).join("").replace(/\\A/g, " ").trim();
      if (!text || ps.display === "none" || ps.visibility !== "visible") continue;
      const fg = parse(ps.color); if (!fg) continue;
      const size = parseFloat(ps.fontSize), bold = Number(ps.fontWeight) >= 700;
      const need = size >= 24 || (bold && size >= 18.66) ? 3 : 4.5;
      const own = parse(ps.backgroundColor);
      const bases = own && own.a >= 1 ? [own] : bgsOf(el);
      const worst = Math.min(...bases.map((b) => ratio(over(fg, b), b)));
      checked++;
      if (worst < need) fails.push({ path: el.tagName.toLowerCase() + (el.classList.length ? "." + [...el.classList].slice(0, 2).join(".") : "") + pseudo, text: text.slice(0, 50), ratio: Math.round(worst * 100) / 100, need, color: ps.color });
    }
  }
  return { checked, fails };
};
// Non-text contrast (WCAG 2.2, 1.4.11): each segment of a day tile's bar, its fill composited at its opacity, against
// the tile it sits on, at 3:1.
const barContrast = () => {
  const parse = (c) => { const m = c.match(/rgba?\(([^)]+)\)/); if (!m) return null; const v = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: v[0], g: v[1], b: v[2], a: v.length > 3 ? v[3] : 1 }; };
  const over = (f, b, a) => ({ r: f.r * a + b.r * (1 - a), g: f.g * a + b.g * (1 - a), b: f.b * a + b.b * (1 - a) });
  const lum = (c) => { const ch = [c.r, c.g, c.b].map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2]; };
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
  const fails = []; let checked = 0;
  for (const seg of document.querySelectorAll("table.cv-cal .cv-bar [class^=cv-bar-]")) {
    const r = seg.getBoundingClientRect(); if (r.width === 0 || r.height === 0) continue;
    const td = seg.closest("td"); const tile = parse(getComputedStyle(td).backgroundColor);
    const bg = tile && tile.a > 0 ? tile : { r: 255, g: 255, b: 255 };
    const s = getComputedStyle(seg); const f = parse(s.fill); if (!f) continue;
    const a = f.a * Number(s.fillOpacity) * Number(s.opacity);
    const x = ratio(over(f, bg, a), bg); checked++;
    if (x < 3) fails.push({ day: td.dataset.day, seg: seg.getAttribute("class"), ratio: Math.round(x * 100) / 100 });
  }
  return { checked, fails };
};
for (const name of names) {
  const r = (report[name] = { widths: {} });
  for (const width of [393, 1280, 1440]) {
    const url = "file://" + dir + "/" + name + ".html";
    const requests = [], errors = [], csp = [];
    // Each load is its own context, so every load's requests, errors and CSP violations are recorded; only the page's
    // own document may load (any other URL, file: included, is a request off the page).
    const open = async () => {
      const ctx = await browser.newContext({ viewport: { width, height: 900 }, offline: true, deviceScaleFactor: 1, reducedMotion: "reduce", locale: "en-US", timezoneId: "America/Chicago" });
      ctx.on("request", (q) => { if (q.url() !== url && !/^(data|about|blob):/.test(q.url())) requests.push(q.url()); });
      await ctx.addInitScript(() => {
        window.__csp = [];
        document.addEventListener("securitypolicyviolation", (e) => window.__csp.push(e.violatedDirective + " " + (e.blockedURI || "") + " " + (e.sample || "").slice(0, 40)));
      });
      const page = await ctx.newPage();
      page.on("pageerror", (e) => errors.push(String(e)));
      page.on("console", (m) => { if (m.type() === "error") errors.push(m.text().slice(0, 200)); });
      await page.goto(url);
      await ready(page);
      return { ctx, page, done: async () => { csp.push(...(await page.evaluate(() => window.__csp))); await ctx.close(); } };
    };
    const stateOf = () => ({
      verify: document.querySelector(".cv-pill[data-verify]").dataset.verify,
      verdict: document.querySelector(".cv-pill[data-verify]").dataset.verdict,
      reportRoot: !!document.querySelector('.oi[data-page="outcome-report"][data-level="L1"], .cc .eu-cards, .cc[data-level], .cc .l0-card'),
      calendars: document.querySelectorAll("table.cv-cal").length,
      refusal: [...document.querySelectorAll("[data-refusal],[data-presentation-refused],.cv-refusal")].map((e) => e.outerHTML.slice(0, 120)),
      overflowX: document.documentElement.scrollWidth - window.innerWidth,
      height: document.documentElement.scrollHeight,
      daySectionsShown: [...document.querySelectorAll(".cv-day-section")].filter((e) => e.getClientRects().length > 0).length,
      daySections: document.querySelectorAll(".cv-day-section").length,
    });
    let { page, done } = await open();
    const state = await page.evaluate(stateOf);
    const bars = await page.evaluate(barContrast);
    const c0 = await page.evaluate(contrast);
    await page.screenshot({ path: `${outDir}/${name}-${width}.png`, fullPage: true });
    // Mouse, from a page with no fragment: click a linked day tile away from its date number (the cell's lower part).
    const cell = page.locator("table.cv-cal td[data-linked]").first();
    const day = await cell.getAttribute("data-day");
    const href = await cell.locator("a.cv-day-link").getAttribute("href");
    await cell.scrollIntoViewIfNeeded();
    const box = await cell.boundingBox();
    await page.mouse.click(box.x + box.width / 2, box.y + box.height - 8);
    await twoFrames(page);
    const atDay = (h) => {
      const sec = document.getElementById(h.slice(1));
      const head = sec && sec.querySelector("h3");
      const b = head && head.getBoundingClientRect();
      return { hash: location.hash, sectionShown: !!sec && sec.getClientRects().length > 0, headingInView: !!b && b.height > 0 && b.top >= 0 && b.bottom <= innerHeight };
    };
    const mouse = { day, href, ...(await page.evaluate(atDay, href)) };
    // The open day, in its expanded state: its own screenshot and contrast.
    const sec = page.locator(`[data-day-section="${day}"]`);
    let c1 = { checked: 0, fails: [] };
    let dayOverflowX = null;
    if (await sec.isVisible()) {
      await sec.screenshot({ path: `${outDir}/${name}-${width}-day.png` });
      // Every fold in the open day opened too ("Show evidence" and the record lists), then measured.
      await sec.evaluate((s) => s.querySelectorAll("details").forEach((d) => { d.open = true; }));
      await twoFrames(page);
      c1 = await page.evaluate(contrast);
      dayOverflowX = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    }
    await done();
    // Keyboard, from a fresh load with no fragment: Tab until focus is on a day link (or the focus order cycles), Enter.
    ({ page, done } = await open());
    // The keyboard load is checked as fully as the first: verified, report root drawn, no refusal.
    const { verify: kVerify, verdict: kVerdict, reportRoot: kRoot, refusal: kRefusal, calendars: kCals } = await page.evaluate(stateOf);
    let tabs = 0, onDay = null, first = null, cycled = false;
    for (; tabs < 6000; tabs++) {
      await page.keyboard.press("Tab");
      const f = await page.evaluate(() => { const a = document.activeElement; if (!a || a === document.body) return { id: "body" }; const all = [...document.querySelectorAll("*")]; return { id: a.tagName + ":" + all.indexOf(a), day: a.matches("table.cv-cal a.cv-day-link") ? a.getAttribute("href") : null }; });
      if (f.day) { onDay = f.day; break; }
      if (first === null) first = f.id; else if (f.id === first) { cycled = true; break; }
    }
    let ring = null;
    if (onDay) ring = await page.evaluate(() => { const td = document.activeElement.closest("td"); const s = getComputedStyle(td); return { shown: s.outlineStyle !== "none" && parseFloat(s.outlineWidth) > 0, style: `${s.outlineStyle} ${s.outlineWidth} ${s.outlineColor} offset ${s.outlineOffset}` }; });
    if (onDay) { await page.keyboard.press("Enter"); await twoFrames(page); }
    const keyboard = { load: { verify: kVerify, verdict: kVerdict, reportRoot: kRoot, refusal: kRefusal, calendars: kCals }, tabs: tabs + 1, cycled, href: onDay, ring, ...(onDay ? await page.evaluate(atDay, onDay) : {}) };
    await done();
    const fails = [...c0.fails, ...c1.fails];
    r.widths[width] = { ...state, bars, dayOverflowX, requests, errors, csp, mouse, keyboard, contrast: { checked: c0.checked + c1.checked, failCount: fails.length, fails } };
  }
}
writeFileSync(`${outDir}/checks.json`, JSON.stringify(report, null, 1));
await browser.close();
