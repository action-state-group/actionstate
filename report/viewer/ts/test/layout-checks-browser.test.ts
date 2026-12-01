// SPDX-License-Identifier: Apache-2.0
/**
 * Layout checks for every mode of every template, in PR CI (capsule-viewer#556
 * step 7): each mode (layout-modes.ts) is opened in headless Chromium, offline,
 * in a fixed non-UTC zone, at 393 and 1440 px (a page with a table also at
 * 320), and fails unless
 *
 * - V1: the mode's must-see fields are in the first phone screen (393x852);
 * - V3: the page never scrolls sideways, toggles closed or open;
 * - V4: with every toggle open it is at most 15 phone screens long;
 * - V8: every time carries a zone, UTC for a copy made to send, the reader's
 *   named local zone for a private one (D1).
 *
 * A mode that breaks a rule today is listed in KNOWN with the #556 step that
 * fixes it; any other violation fails, and so does a KNOWN entry a page no
 * longer has, so a template PR removes the entries it fixes. A listed field
 * that is not on the page is a violation of its own, so a check never passes
 * because it matched nothing. Skipped where there is no Chromium (the CI `ts`
 * job fails without one). receipt-page-checks-browser.test.ts keeps the
 * receipt-only rules (V2, V5, V6) and its own screen limits for the R1 kinds.
 */
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  FOLD_MARGIN,
  layoutViolations,
  measureLayout,
  specsOf,
  TABLE_WIDTH,
  TIME_PATTERN,
  VIEWPORTS,
  type Audience,
  type LayoutMeasure,
  type MustSee,
  type Viewport,
} from "./helpers/layout-checks.js";
import { MODES } from "./helpers/layout-modes.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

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

/**
 * Violations today's pages have, each with the #556 step that fixes it:
 * `<mode>|<width>|<violation>` (the text before its parenthesis) to its step.
 */
export const KNOWN: Record<string, string> = {
  // #556 step 3 (R2 receipt)
  "R2 payer|393|V1-missing:amount": "#556 step 3 (R2 receipt)",
  "R2 provider|393|V1-missing:outcome": "#556 step 3 (R2 receipt)",
  // #556 step 4 (H History)
  "H card-yours|393|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-settled|393|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours|1440|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-settled|1440|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-empty|393|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-empty|1440|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-final-terms|393|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-final-terms|1440|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-v1|393|V8-private-not-local-named:f Oct 28, 2026, 12:00 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-v1|1440|V8-private-not-local-named:f Oct 28, 2026, 12:00 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:· Nov 27, 2026, 03:13 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:· Nov 27, 2026, 03:13 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:· Nov 27, 2026, 03:14 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:· Nov 27, 2026, 03:14 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H card-yours-partial-stamps|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 D1: a script-free private copy prints UTC (the as-of bar of the step 4 template; first #556 comment)",
  "H muse-owner|1440|V8-private-not-local-named:Oct 20, 2026, 15:48 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:Oct 23, 2026, 10:16 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:Oct 23, 2026, 10:16 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:Oct 20, 2026, 15:48 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:of Nov 3, 2026, 18:09 UTC.":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:of Nov 3, 2026, 18:09 UTC.":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:d Oct 20, 2026, 15:40 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:p Oct 20, 2026, 15:48 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:d Oct 22, 2026, 09:00 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:p Oct 23, 2026, 10:15 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:· Oct 23, 2026, 11:00 UTC,":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:d Oct 25, 2026, 08:00 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:p Oct 25, 2026, 08:05 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:of Nov 3, 2026, 18:09 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:d Oct 20, 2026, 15:40 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:p Oct 20, 2026, 15:48 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:d Oct 22, 2026, 09:00 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:p Oct 23, 2026, 10:15 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:· Oct 23, 2026, 11:00 UTC,":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:d Oct 25, 2026, 08:00 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:p Oct 25, 2026, 08:05 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:of Nov 3, 2026, 18:09 UTC":
    "#556 step 4 (H History)",
  "H muse-empty|393|V1-missing:outcome": "#556 step 4 (H History)",
  "H muse-empty|393|V1-missing:count": "#556 step 4 (H History)",
  "H muse-empty|393|V8-private-not-local-named:of Nov 3, 2026, 18:09 UTC":
    "#556 step 4 (H History)",
  "H muse-empty|1440|V8-private-not-local-named:of Nov 3, 2026, 18:09 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:· Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:· Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:· Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:· Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-settled|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:· Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:· Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:· Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:· Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-settled|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-empty|393|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-empty|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-empty|1440|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-empty|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-final-terms|393|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-final-terms|393|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-final-terms|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-final-terms|1440|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-final-terms|1440|V8-private-not-local-named:· Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-final-terms|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:d Oct 27, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:d Aug 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:d Jul 28, 2026, 12:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:d Jul 28, 2026, 11:59 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:· Oct 1, 2026, 09:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:d Oct 27, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:d Aug 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:d Jul 28, 2026, 12:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:d Jul 28, 2026, 11:59 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:· Oct 1, 2026, 09:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-v1|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  // #556 step 6 (C report)
  // The 50-conversation report lists every conversation under its rules:
  // opening every toggle is more than 15 phone screens however the report
  // is laid out; the cut is the report's own paging, not the trust section.
  "C outcome report (50 conversations)|393|V4-screens:open":
    "#556 step 6 (C report)",
  // #691 item 5: opening every step of the ruled deal shows each step's sealed-words box and record line, as v14 does; the ruled
  // dispute's open page runs a little over 15 phone screens (15.3 measured).
  "R1 ruled dispute|393|V4-screens:open": "#691 item 5",
  "H card-yours-sample|393|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:\u00b7 Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:\u00b7 Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:\u00b7 Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|393|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:f Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Oct 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Oct 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Oct 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Oct 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:ed Oct 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:ed Oct 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Sep 25, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:\u00b7 Nov 20, 2026, 10:00 UTC,":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Sep 20, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Sep 15, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Sep 12, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:12 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Sep 10, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:ed Sep 5, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:ed Sep 2, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:\u00b7 Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:ed Jun 1, 2026, 10:00 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:d Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:t Nov 27, 2026, 03:13 UTC":
    "#556 step 4 (H History)",
  "H card-yours-sample-unsplit|1440|V8-private-not-local-named:e Nov 27, 2026, 03:15 UTC.":
    "#556 step 4 (H History)",
  // #681: the owner's v5 page, static golden
  "H owner-deals-run|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:· Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:· Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:· Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:· Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:t Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:t Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:· Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:· Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:Nov 30, 2026, 02:20 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:· Nov 30, 2026, 02:20 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:Nov 30, 2026, 02:20 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:· Nov 30, 2026, 02:20 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
};
// The owner page with a named counterparty (#713 step 8) is the run page with names and amounts: the same private-copy times in UTC (D1).
for (const k of Object.keys(KNOWN))
  if (k.startsWith("H owner-deals-run|"))
    for (const name of [
      "owner-deals-counterparty",
      "owner-deals-counterparty-long",
    ])
      KNOWN[k.replace("owner-deals-run", name)] = KNOWN[k]!;

const key = (v: string): string => v.replace(/ \([\s\S]*$/u, "");

describe.skipIf(executablePath === undefined)(
  "every mode keeps its phone and laptop layout (#556 V1 V3 V4 V8)",
  () => {
    let browser: Browser;
    let directory = "";
    let count = 0;
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-layout-checks-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    /** Opens `html` as a file page at the viewport, offline, in America/Chicago, the draw settled. */
    async function open(html: string, v: Viewport): Promise<Page> {
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        viewport: { width: v.width, height: v.height },
        deviceScaleFactor: 1,
        locale: "en-US",
        // Not UTC, so a private page that prints UTC and a sent page that
        // prints the reader's zone are told apart (D1).
        timezoneId: "America/Chicago",
      });
      await context.setOffline(true);
      const page = await context.newPage();
      await page.goto(`file://${file}`);
      await page.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      return page;
    }

    async function measure(
      html: string,
      v: Viewport,
      mustSee: Record<string, MustSee>,
    ): Promise<LayoutMeasure> {
      const page = await open(html, v);
      try {
        return await page.evaluate(measureLayout, [
          specsOf(mustSee),
          TIME_PATTERN,
          FOLD_MARGIN,
        ] as const);
      } finally {
        await page.context().close();
      }
    }

    it("covers the four templates and every mode with a fixture", () => {
      const templates = new Set(MODES.map((m) => m.template));
      expect([...templates].sort()).toEqual(["C", "H", "R1", "R2"]);
      expect(new Set(MODES.map((m) => m.name)).size).toBe(MODES.length);
      expect(VIEWPORTS.map((v) => v.width)).toEqual([393, 1440]);
      expect(TABLE_WIDTH.width).toBe(320);
    });

    const seen = new Set<string>();
    /** Times the checks looked at, by template: a template with none checked nothing for V8. */
    const timesChecked: Record<string, number> = {};
    for (const mode of MODES) {
      it(mode.name, async () => {
        const html = await mode.html();
        const found: [Viewport, string[]][] = [];
        const phone = await measure(html, VIEWPORTS[0], mode.mustSee);
        timesChecked[mode.template] =
          (timesChecked[mode.template] ?? 0) + phone.times.length;
        found.push([
          VIEWPORTS[0],
          layoutViolations(phone, VIEWPORTS[0], mode.audience),
        ]);
        const laptop = await measure(html, VIEWPORTS[1], mode.mustSee);
        found.push([
          VIEWPORTS[1],
          layoutViolations(laptop, VIEWPORTS[1], mode.audience),
        ]);
        // Tables also at 320: a table is the layout that breaks first.
        if (phone.hasTable) {
          const narrow = await measure(html, TABLE_WIDTH, mode.mustSee);
          found.push([
            TABLE_WIDTH,
            layoutViolations(narrow, TABLE_WIDTH, mode.audience),
          ]);
        }
        const unexpected: string[] = [];
        for (const [v, violations] of found) {
          if (process.env.LAYOUT_CHECKS_CALIBRATE !== undefined)
            console.log(
              `KEYS ${mode.name}|${v.name} ${violations.map(key).join(" ; ")}`,
            );
          for (const violation of violations) {
            const id = `${mode.name}|${v.name}|${key(violation)}`;
            if (KNOWN[id] !== undefined) seen.add(id);
            else unexpected.push(`${v.name}px ${violation}`);
          }
        }
        expect(unexpected, mode.name).toEqual([]);
      });
    }

    it("V8 looked at a time on every template that prints one", () => {
      for (const t of ["R1", "R2", "H"])
        expect(timesChecked[t] ?? 0, `${t} times checked`).toBeGreaterThan(0);
    });

    it("lists no KNOWN violation a page no longer has", () => {
      // The ruled dispute's open page is just under 15 screens in a local Chrome and just over (15.1) in the hosted runner's taller one
      // (#713 step 6), so its entry may or may not be seen: it is not stale for being absent.
      const SOMETIMES = new Set(["R1 ruled dispute|393|V4-screens:open"]);
      const stale = Object.keys(KNOWN).filter(
        (id) => !seen.has(id) && !SOMETIMES.has(id),
      );
      expect(stale, "remove a fixed page's KNOWN entry").toEqual([]);
    });

    describe("each rule fails on a page that breaks it, and passes its twin", () => {
      const page = (body: string, extra = ""): string =>
        `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><style>body{margin:0;font:16px sans-serif}${extra}</style></head><body>${body}</body></html>`;
      const phone = VIEWPORTS[0];
      const run = async (
        html: string,
        audience: Audience,
        mustSee: Record<string, MustSee> = {},
      ): Promise<string[]> =>
        layoutViolations(
          await measure(html, phone, mustSee),
          phone,
          audience,
        ).map(key);

      it("V3 sideways scroll, in a closed toggle too", async () => {
        const wide = '<div style="width:2000px;height:4px"></div>';
        expect(await run(page(wide), "either")).toContain(
          "V3-sideways-scroll:closed",
        );
        expect(
          await run(
            page(`<details><summary>x</summary>${wide}</details>`),
            "either",
          ),
        ).toContain("V3-sideways-scroll:open");
        expect(await run(page("<p>ok</p>"), "either")).toEqual([]);
      });
      it("V4 more than 15 phone screens with the toggles open", async () => {
        const tall = (n: number) =>
          page(
            `<details><summary>x</summary><div style="height:${n}px"></div></details>`,
          );
        expect(await run(tall(16 * 852), "either")).toContain(
          "V4-screens:open",
        );
        expect(await run(tall(14 * 852), "either")).toEqual([]);
      });
      it("V1 a must-see field missing or below the first screen", async () => {
        const want = {
          amount: { text: /\b\d+ msat\b/u },
          title: { selector: "h1" },
        };
        expect(await run(page("<h1>t</h1>"), "either", want)).toContain(
          "V1-missing:amount",
        );
        const below = page(
          '<h1>t</h1><div style="height:2000px"></div><p>5 msat</p>',
        );
        expect(await run(below, "either", want)).toContain(
          "V1-offscreen:amount",
        );
        expect(
          await run(page("<h1>t</h1><p>5 msat</p>"), "either", want),
        ).toEqual([]);
        expect(await run(page("<p>5 msat</p>"), "either", want)).toContain(
          "V1-missing:title",
        );
        // On the edge of the fold is not on the first screen: fonts move it.
        const edge = page(
          '<h1>t</h1><div style="height:780px"></div><p>5 msat</p>',
        );
        expect(await run(edge, "either", want)).toContain(
          "V1-offscreen:amount",
        );
      });
      it("V8 a bare time, a private page in UTC, a sent page in a local zone", async () => {
        const bare = page("<p>at 2026-11-28 10:00</p>");
        expect(await run(bare, "either")).toContain(
          "V8-bare-time:at 2026-11-28 10:00",
        );
        const utc = page("<p>at 2026-11-28 16:00 UTC</p>");
        const local = page("<p>at 2026-11-28 10:00 CST</p>");
        expect(await run(utc, "private")).toContain(
          "V8-private-not-local-named:at 2026-11-28 16:00 UTC",
        );
        expect(await run(local, "private")).toEqual([]);
        expect(await run(local, "sent")).toContain(
          "V8-sent-not-utc:at 2026-11-28 10:00 CST",
        );
        expect(await run(utc, "sent")).toEqual([]);
        expect(await run(local, "either")).toEqual([]);
      });
      it("V8 a private page names the reader's zone, not another one", async () => {
        const pst = page("<p>at 2026-11-28 10:00 PST</p>");
        expect(await run(pst, "private")).toContain(
          "V8-private-not-local-named:at 2026-11-28 10:00 PST",
        );
        const spelled = page(
          "<p>at Nov 28, 10:00 AM Central Standard Time</p>",
        );
        expect(await run(spelled, "private")).toEqual([]);
        const pm = page("<p>at 2026-11-28 10:00 PM CST</p>");
        expect(await run(pm, "private")).toEqual([]);
      });
      it("V8 reads a time in inline code, and skips a raw record block", async () => {
        const inline = page("<p><code>10:00</code></p>");
        expect(await run(inline, "either")).toContain("V8-bare-time:10:00");
        const raw = page("<pre>2026-11-28T16:00:00.1Z and 9:00</pre><p>ok</p>");
        expect(await run(raw, "private")).toEqual([]);
      });
      it("V8 tells the same clock on two dates apart, and reads an offset as its zone", async () => {
        const dates = page("<p>Nov 27, 10:00 PST and Nov 28, 10:00 PST</p>");
        expect(await run(dates, "private")).toEqual([
          "V8-private-not-local-named:Nov 27, 10:00 PST",
          "V8-private-not-local-named:PST and Nov 28, 10:00 PST",
        ]);
        const offset = page("<p>at 2026-11-28T16:00:00+00:00</p>");
        expect(await run(offset, "sent")).toEqual([]);
        expect(await run(offset, "private")).toEqual([
          "V8-private-not-local-named:at 2026-11-28T16:00:00+00:00 +00:00",
        ]);
      });
      it("V8 names each bad time, so one entry never covers another", async () => {
        const two = page("<p>10:00 PST and 11:00 EST</p>");
        const found = await run(two, "private");
        expect(found).toEqual([
          "V8-private-not-local-named:10:00 PST",
          "V8-private-not-local-named:10:00 PST and 11:00 EST",
        ]);
      });
      it("a KNOWN entry covers only its own violation", () => {
        const known = new Set(["mode|393|V4-screens:open"]);
        const hit = [
          "V4-screens:open (16.0 > 15)",
          "V3-sideways-scroll:open (x)",
        ].map((v) => `mode|393|${key(v)}`);
        expect(hit.filter((id) => !known.has(id))).toEqual([
          "mode|393|V3-sideways-scroll:open",
        ]);
      });
    });
  },
);
