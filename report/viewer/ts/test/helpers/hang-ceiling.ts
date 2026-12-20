// SPDX-License-Identifier: BSD-3-Clause
import {
  chromium,
  type Browser,
  type LaunchOptions,
  type Page,
} from "playwright-core";

/**
 * How long a test waits for something that may never come (a page to draw, a
 * redraw to land, a browser to start) before it fails. It is a hang ceiling,
 * not a work budget: these tests are CPU-bound, and on a machine two gates
 * share their wall time is 2 to 5 times their CPU time (capsule-viewer#433),
 * so a limit sized for a quiet machine fails a test that is only slow.
 *
 * It sits below the suite's own ceiling (vitest.config.ts) on purpose: vitest
 * does not cancel a test that times out, so a wait with no end of its own
 * keeps running, and keeps its page open, under the next tests.
 */
export const WAIT_CEILING_MS = 5 * 60_000;

/**
 * Polls until `done()` holds, and throws `message` at the ceiling, so a wait
 * that never ends fails here with its own message instead of at a later
 * assertion or never.
 */
export async function pollUntil(
  done: () => boolean,
  message: string,
  intervalMs = 10,
  ceilingMs = WAIT_CEILING_MS,
): Promise<void> {
  const deadline = Date.now() + ceilingMs;
  while (!done()) {
    if (Date.now() >= deadline) throw new Error(message);
    await new Promise((r) => setTimeout(r, intervalMs));
  }
}

/**
 * Chromium with the hang ceiling as the default wait of everything it opens.
 * Playwright's own default is 30 s for each action, wait and navigation (and
 * for the launch), which a loaded machine can pass with nothing wrong.
 */
export async function launchChromium(options: LaunchOptions): Promise<Browser> {
  const browser = await chromium.launch({
    timeout: WAIT_CEILING_MS,
    ...options,
  });
  const newContext = browser.newContext.bind(browser);
  const newPage = browser.newPage.bind(browser);
  browser.newContext = async (...args) => {
    const context = await newContext(...args);
    context.setDefaultTimeout(WAIT_CEILING_MS);
    context.setDefaultNavigationTimeout(WAIT_CEILING_MS);
    return context;
  };
  browser.newPage = async (...args) => {
    const page = await newPage(...args);
    page.setDefaultTimeout(WAIT_CEILING_MS);
    page.setDefaultNavigationTimeout(WAIT_CEILING_MS);
    return page;
  };
  // A browser's first page starts its renderer and GPU processes,
  // which took 56 to 125 s when the whole suite launched its browsers at once
  // (capsule-viewer#1469). Done here, in the caller's hook, that cold start is
  // paid under the hook's hang ceiling instead of inside the first test's own
  // limit.
  try {
    const warm = await browser.newPage();
    await warm.goto("about:blank");
    await warm.close();
  } catch (error) {
    // The caller never gets the handle, so its hook cannot close it.
    await browser.close();
    throw error;
  }
  return browser;
}

/**
 * Appended to a page's `renderEvidenceGraph(...)` bootstrap call: the page
 * sets `window.__RENDERED__` once the whole render, the core's sections
 * included, has resolved (capsule-viewer#1456).
 */
export const RENDERED_MARKER = ".then(() => { window.__RENDERED__ = true; })";

/**
 * How long a selector gets once its page has finished rendering. The page is
 * drawn by then, so a selector that is missing is not coming; a redraw a
 * click starts is synchronous work, so this is generous, not a work budget
 * (capsule-viewer#1450).
 */
export const DRAWN_SELECTOR_MS = 20_000;

/**
 * Waits for the page to finish rendering (or refuse), under the hang
 * ceiling. A refusal ends the wait too, so a page that refused says so at
 * once instead of letting a selector wait run out.
 */
export async function waitForRendered(page: Page): Promise<void> {
  await page.waitForFunction(
    () =>
      "__RENDERED__" in window ||
      document.querySelector("[data-refusal]") !== null,
    undefined,
    { polling: 50 },
  );
}

/**
 * Waits for a selector the page is expected to draw. The first wait is for
 * the render to finish, under the hang ceiling; the selector then gets
 * `DRAWN_SELECTOR_MS`, so one that is never drawn fails in seconds, naming
 * the page's refusal when it refused, rather than after the ceiling.
 */
export async function waitForDrawn(
  page: Page,
  selector: string,
  timeoutMs = DRAWN_SELECTOR_MS,
): Promise<void> {
  await waitForRendered(page);
  try {
    await page.waitForSelector(selector, { timeout: timeoutMs });
  } catch (error) {
    const refusal = await page.evaluate(
      () =>
        document.querySelector<HTMLElement>("[data-refusal]")?.dataset
          .refusal ?? null,
    );
    throw new Error(
      `the page finished rendering without drawing ${selector}` +
        (refusal === null ? "" : ` (it refused: ${refusal})`),
      { cause: error },
    );
  }
}
