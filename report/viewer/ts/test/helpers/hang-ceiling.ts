// SPDX-License-Identifier: BSD-3-Clause
import { chromium, type Browser, type LaunchOptions } from "playwright-core";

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
  return browser;
}
