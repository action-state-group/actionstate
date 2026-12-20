import { chromium } from "playwright-core";
const browser = await chromium.launch({ args: ["--font-render-hinting=none"] });
for (const width of [393, 1280, 1440]) {
  const page = await (await browser.newContext({ viewport: { width, height: 900 }, offline: true, deviceScaleFactor: 1, reducedMotion: "reduce" })).newPage();
  await page.goto("file:///w/pages/target/outcomes-report-sample.html");
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(500);
  await page.screenshot({ path: `/w/shots/target/outcomes-target-${width}.png`, fullPage: true });
  await page.context().close();
}
await browser.close();
