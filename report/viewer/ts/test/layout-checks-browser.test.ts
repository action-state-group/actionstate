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
import { openFirstFold } from "./helpers/open-first-fold.js";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  FOLD_MARGIN,
  geometryViolations,
  measureGeometry,
  measureWidth,
  openAll,
  panelCount,
  showPanel,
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
import { ARD_RUN } from "./helpers/receipt-deal-v1-pages.js";
import { MODES } from "./helpers/layout-modes.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import {
  hostPage,
  LIGHT_DARK_HOST,
  RECEIPT_ANCHORS,
  SHELL_COLUMN_REPORTS,
  SCHEME_ONLY_HOST,
  euInformationalOnlyPage,
  visualPages,
  WIDTHS,
  type Scheme,
  type VisualPage,
  dealPage,
} from "./helpers/visual-pages.js";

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
  // Still no outcome on the provider's first screen; since #832 the word "settled" is found, in a trust row below it.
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
  "H muse-owner|1440|V8-private-not-local-named:: Oct 20, 2026, 15:48 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|1440|V8-private-not-local-named:: Oct 23, 2026, 10:16 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:: Oct 23, 2026, 10:16 UTC":
    "#556 step 4 (H History)",
  "H muse-owner|393|V8-private-not-local-named:: Oct 20, 2026, 15:48 UTC":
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
  // #693: with every toggle open the v15 section also shows every rung's detail and every record's rows at once, which a
  // reader opens one at a time; these two pages run 15.8 phone screens that way (the first just under 15 in a local
  // Chrome since the batch of #1299 shortened it).
  "R1 buyer keep copy, paid, with its offer|393|V4-screens:open": "#693",
  "R1 counterparty copy|393|V4-screens:open": "#693",
  // #943: the EU page draws the design's six blocks (header pins, two
  // reports, tiles, one card per decided obligation, the judge checked by
  // people, the calendar) above the tests each card drills into; with every
  // toggle open the two-session page runs about 18 phone screens (17.8
  // measured). Kept for the coordinator's and Sherlock2's design review.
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
  // #685: when the other side signed, inside a ruled deal's own opened line
  "H owner-deals-run|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-counterparty|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-counterparty|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-counterparty-long|393|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-counterparty-long|1440|V8-private-not-local-named:· Nov 30, 2026, 02:09 UTC,":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  // #681: the owner's v5 page, static golden
  "H owner-deals-run|393|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:d Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:d Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-run|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:d Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:d Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-v5|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:d Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:d Nov 30, 2026, 01:56 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-mixed|1440|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:Nov 30, 2026, 02:20 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:d Nov 30, 2026, 02:20 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|393|V8-private-not-local-named:f Nov 30, 2026, 02:30 UTC.":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:Nov 30, 2026, 02:30 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:Nov 30, 2026, 02:20 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:d Nov 30, 2026, 02:09 UTC":
    "#556 D1: a script-free private copy prints UTC (the static golden; the live page shows the reader's zone, named, #681)",
  "H owner-deals-buyer|1440|V8-private-not-local-named:d Nov 30, 2026, 02:20 UTC":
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
      const SOMETIMES = new Set([
        "R1 ruled dispute|393|V4-screens:open",
        // 15.6 screens in the hosted runner's taller Chrome, under 15 locally.
        "R1 buyer keep copy, paid, with its offer|393|V4-screens:open",
        // Shorter by the Checks row and fact line the strip now says once (hand run 0.36.0, F1): under 15 locally, and not yet
        // measured in the hosted runner's taller Chrome.
        "R1 counterparty copy|393|V4-screens:open",
      ]);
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

/**
 * Geometry violations the pages have today (capsule-viewer#879 item 4):
 * `<page>|<width>|<scheme>|<violation>` (the text before its parenthesis) to
 * the issue that fixes it. Page code is not changed here.
 */
export const GEOMETRY_KNOWN: Record<string, string> = {};

describe.skipIf(executablePath === undefined)(
  "the page kinds keep one edge, one background and readable dark text (#879 V3 V9 V10 V11)",
  () => {
    let browser: Browser;
    let directory = "";
    let count = 0;
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-geometry-"));
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    /** Shows a report page's view (capsule-viewer#801): the calendar is By day / week's. */
    const showView = (tab: Page, view: string): Promise<void> =>
      tab
        .locator(`[data-viewset] [data-view-pick] input[value="${view}"]`)
        .check();

    /** Opens a page at a width and scheme, offline, its module drawn and its scheme checked. */
    async function open(
      page: VisualPage,
      width: number,
      scheme: Scheme,
    ): Promise<Page> {
      const file = join(directory, `geometry-${count++}.html`);
      writeFileSync(file, await page.html(scheme));
      const context = await browser.newContext({
        viewport: { width, height: 900 },
        deviceScaleFactor: 1,
        colorScheme: scheme,
        locale: "en-US",
        timezoneId: "America/Chicago",
      });
      await context.setOffline(true);
      const tab = await context.newPage();
      // The geometry is the page's own, so a rule report's fold is opened.
      await tab.addInitScript(openFirstFold);
      await tab.goto(`file://${file}`);
      await tab.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      await tab.evaluate(() => document.fonts.ready.then(() => undefined));
      await tab
        .locator(page.region)
        .first()
        .waitFor({ state: "visible", timeout: 30000 });
      if (page.probe === "history")
        expect(
          await tab.evaluate(
            (r) => getComputedStyle(document.querySelector(r)!).colorScheme,
            page.region,
          ),
          `${page.id} ${scheme}: the History view follows the reader's scheme`,
        ).toBe(scheme === "dark" ? "dark" : "normal");
      if (page.probe === "receipt")
        expect(
          await tab.evaluate(
            (r) => getComputedStyle(document.querySelector(r)!).color,
            page.region,
          ),
          `${page.id} ${scheme}: the receipt switched with its host`,
        ).toBe(scheme === "dark" ? "rgb(238, 241, 243)" : "rgb(32, 39, 46)");
      return tab;
    }

    /**
     * Every rule on an open page: V9 and V10 on a receipt and V11 in dark as
     * it opens, then V3 closed, then with every toggle open and every lazy
     * body built V3 again and V11 again (text only an open toggle shows).
     */
    async function violations(
      tab: Page,
      page: VisualPage,
      scheme: Scheme,
    ): Promise<string[]> {
      const geometry = await tab.evaluate(measureGeometry, [
        RECEIPT_ANCHORS[page.id] ?? null,
        scheme === "dark",
      ] as const);
      if (scheme === "dark")
        // V11 looked at some text: measured, or reported as unmeasured.
        expect(
          geometry.texts +
            geometry.unmeasured.filter((u) => u.startsWith("V11")).length,
          `${page.id}: V11 looked at text`,
        ).toBeGreaterThan(0);
      const out = geometryViolations(geometry);
      const closed = await tab.evaluate(measureWidth);
      for (let i = 0; i < 20; i++) {
        const left = await tab.evaluate(openAll);
        if (left.closed === 0 && left.pending === 0) break;
        await tab.evaluate(
          () => new Promise((r) => requestAnimationFrame(() => r(undefined))),
        );
      }
      expect(
        await tab.evaluate(openAll),
        `${page.id}: every toggle open and every body built`,
      ).toEqual({ closed: 0, pending: 0 });
      const opened = await tab.evaluate(measureWidth);
      if (scheme === "dark") {
        const shown = geometryViolations(
          await tab.evaluate(measureGeometry, [null, true] as const),
        );
        // The same key found closed and open is one violation.
        const have = new Set(out.map(key));
        for (const v of shown) if (!have.has(key(v))) out.push(v);
      }
      const widths: [string, typeof closed][] = [
        ["closed", closed],
        ["open", opened],
      ];
      // The seal hints and half pages, one at a time (#2311).
      const panels = await tab.evaluate(panelCount);
      for (let i = 0; i < panels; i++) {
        const panel = await tab.evaluate(showPanel, [i, false] as [
          number,
          boolean,
        ]);
        expect(panel.shown, `${page.id}: ${panel.name} opened`).toBe(true);
        if (panel.overflow > 0)
          out.push(`V3-sideways-scroll:${panel.name} (${panel.overflow}px)`);
        widths.push([panel.name, await tab.evaluate(measureWidth)]);
        if (scheme === "dark") {
          const have = new Set(out.map(key));
          for (const v of geometryViolations(
            await tab.evaluate(measureGeometry, [null, true] as const),
          ))
            if (!have.has(key(v))) out.push(v);
        }
        await tab.evaluate(showPanel, [i, true] as [number, boolean]);
      }
      for (const [which, w] of widths)
        if (w.sw !== w.iw)
          out.push(
            `V3-sideways-scroll:${which} (scrollWidth ${w.sw} != ${w.iw}; ${w.wide.join(", ")})`,
          );
      return out;
    }

    const seen = new Set<string>();
    for (const page of visualPages())
      for (const width of page.widths)
        for (const scheme of page.schemes)
          it(`${page.id} at ${width} px, ${scheme}`, async () => {
            const tab = await open(page, width, scheme);
            try {
              const unexpected: string[] = [];
              for (const v of await violations(tab, page, scheme)) {
                const id = `${page.id}|${width}|${scheme}|${key(v)}`;
                if (process.env.LAYOUT_CHECKS_CALIBRATE !== undefined)
                  console.log(`GEOMETRY ${id}`);
                if (GEOMETRY_KNOWN[id] !== undefined) seen.add(id);
                else unexpected.push(v);
              }
              expect(unexpected, `${page.id} ${width} ${scheme}`).toEqual([]);
            } finally {
              await tab.context().close();
            }
          }, 120000);

    // capsule-viewer#942: a report page is one column, the design target's
    // .wrap (1080 px with its 28 px gutters inside). Every block of the
    // frame, the core's and the module's, boxed or bare, starts at the
    // column's left edge and ends at its right one; a tile is as tall as
    // its own count (the out-of-scope note sits under its tile, not in it).
    for (const page of visualPages().filter(
      (p) => p.template === "report" && !SHELL_COLUMN_REPORTS.includes(p.id),
    ))
      for (const width of page.widths)
        it(`${page.id} at ${width} px: one column, one left edge, tiles sized to their counts (#942)`, async () => {
          const tab = await open(page, width, "light");
          try {
            const seen = await tab.evaluate(() => {
              const app = document.getElementById("app")!;
              const box = app.getBoundingClientRect();
              const pad = parseFloat(getComputedStyle(app).paddingLeft);
              // A rule report's column is the design's card (#3307): the first
              // screen and the folds span the card, and the opened record, the
              // shell bar included, spans its own gutter inside it.
              const card = app.querySelector<HTMLElement>(".cv-first-card");
              const cardBox = card?.getBoundingClientRect();
              const record =
                card?.querySelector<HTMLElement>(".cv-first-body") ?? app;
              const recordBox = record.getBoundingClientRect();
              const inset = getComputedStyle(record);
              const left = recordBox.left + parseFloat(inset.paddingLeft);
              const right = recordBox.right - parseFloat(inset.paddingRight);
              const blocks = [
                ...record.children,
                ...record.querySelectorAll(
                  ":scope > [data-region] > *, :scope > [data-region] > [data-region] > *",
                ),
                ...record.querySelectorAll(
                  ":scope > [data-region] > section.oi > *, :scope > [data-region] > section.cc > *, :scope > [data-region] > section.gr > *",
                ),
              ];
              const shown = (e: Element): boolean =>
                e.getClientRects().length > 0 &&
                !e.hasAttribute("data-region") &&
                !(e as HTMLElement).hidden &&
                e.tagName !== "STYLE";
              const outside = (
                all: readonly Element[],
                from: number,
                to: number,
              ): string[] =>
                all
                  .filter(shown)
                  .map((e) => {
                    const r = e.getBoundingClientRect();
                    return Math.abs(r.left - from) > 1 ||
                      Math.abs(r.right - to) > 1
                      ? `${e.tagName.toLowerCase()}.${(e as HTMLElement).className} ${Math.round(r.left)}..${Math.round(r.right)}`
                      : "";
                  })
                  .filter((x) => x !== "");
              const off = [
                ...outside(blocks, left, right),
                ...outside(
                  [
                    ...(card?.querySelectorAll(
                      ":scope > :not(.cv-first-receipt)",
                    ) ?? []),
                  ],
                  cardBox?.left ?? 0,
                  cardBox?.right ?? 0,
                ),
              ];
              const tiles = [
                ...document.querySelectorAll<HTMLElement>(".agg-bucket"),
              ].map((t) => ({
                h: t.getBoundingClientRect().height,
                top: Math.round(t.getBoundingClientRect().top),
                note: t.querySelector("[data-contract-fact]") !== null,
              }));
              // Tiles side by side, in the row the out-of-scope tile is in.
              const last = tiles[tiles.length - 1];
              const row = tiles.filter((t) => t.top === last?.top);
              return {
                gutter: pad,
                card: cardBox?.width,
                width: box.width,
                off,
                notes: tiles.filter((t) => t.note).length,
                tallest: Math.max(...row.map((t) => t.h)),
                shortest: Math.min(...row.map((t) => t.h)),
              };
            });
            // A case-set page narrows its gutter to 12 px up to 640 px, as
            // the B-lite design does (capsule-viewer#963, core-strip.ts).
            expect(seen.gutter).toBe(
              seen.card !== undefined
                ? 0
                : page.caseSet === true && width <= 640
                  ? 12
                  : 28,
            );
            // Every fold is open here, so the card has the record's width; with
            // the record closed it is the design's.
            if (seen.card !== undefined) {
              expect(seen.card).toBe(Math.min(width, 1080));
              const closed = await tab.evaluate(() => {
                document.querySelector<HTMLDetailsElement>(
                  '[data-first-fold="full"]',
                )!.open = false;
                return document
                  .querySelector(".cv-first-card")!
                  .getBoundingClientRect().width;
              });
              expect(closed).toBe(width > 760 ? 760 : width);
            }
            expect(seen.width).toBe(Math.min(width, 1080));
            expect(seen.off, `${page.id} ${width}`).toEqual([]);
            expect(
              seen.notes,
              "the out-of-scope note is outside its tile",
            ).toBe(0);
            // A caption that wraps adds a line, never a note's paragraph.
            expect(seen.tallest - seen.shortest).toBeLessThan(30);
          } finally {
            await tab.context().close();
          }
        }, 120000);

    // capsule-viewer#1059: the longer pill of an informational-only EU
    // session ("only informational requirements applied") wraps in its own
    // cell; it never squeezes the session's name into a column of words.
    for (const width of [393, 1280] as const)
      it(`report-eu-informational-only at ${width} px: the session label stays on one line beside its pill (#1059)`, async () => {
        const tab = await open(euInformationalOnlyPage(), width, "light");
        try {
          const heads = await tab.evaluate(() =>
            [...document.querySelectorAll<HTMLElement>("[data-session]")].map(
              (card) => {
                const cid = card.querySelector<HTMLElement>(".conv-h .cid")!;
                const pill = card.querySelector<HTMLElement>(".conv-h .pill")!;
                const box = cid.getBoundingClientRect();
                const edge = pill.getBoundingClientRect();
                const glyph = card.querySelector(
                  ".conv-h > [data-trust-glyph]",
                );
                return {
                  // From the icon to the name: the name follows it (#3447).
                  gap:
                    glyph === null
                      ? null
                      : box.left - glyph.getBoundingClientRect().right,
                  label: cid.textContent,
                  pill: pill.textContent,
                  labelHeight: box.height,
                  lineHeight: parseFloat(getComputedStyle(cid).fontSize) * 1.8,
                  pillRight: edge.right,
                  innerWidth: window.innerWidth,
                  pillVisible: edge.width > 0 && edge.height > 0,
                };
              },
            ),
          );
          expect(heads.length).toBeGreaterThan(0);
          for (const h of heads) {
            expect(h.pill).toBe("only informational requirements applied");
            expect(h.pillVisible, h.label ?? "").toBe(true);
            // One line: a wrapped label is two or more lines tall.
            expect(h.labelHeight, h.label ?? "").toBeLessThanOrEqual(
              h.lineHeight,
            );
            expect(h.pillRight).toBeLessThanOrEqual(h.innerWidth);
            if (width === 393) {
              expect(h.gap, h.label ?? "").not.toBeNull();
              expect(h.gap, h.label ?? "").toBeLessThanOrEqual(16);
            }
          }
        } finally {
          await tab.context().close();
        }
      }, 120000);

    // capsule-viewer#942 (Ethan: "calendar 怎么有两个，而且每天的都不能
    // click"): the quickstart airline week draws one calendar, the
    // producer's, and the Outcomes module adds no Day by day beside it; a
    // whole day tile opens that day's section, by mouse and by Enter, and
    // the section lists the day's conversations, each opening its card. A
    // day with no case links nowhere.
    for (const width of [393, 1280] as const)
      it(`report-airline-week at ${width} px: one calendar, a whole day tile opens that day's conversations`, async () => {
        const page = visualPages().find((p) => p.id === "report-airline-week")!;
        const tab = await open(page, width, "light");
        try {
          await showView(tab, "day");
          expect(await tab.locator("table.cv-cal").count()).toBe(1);
          expect(await tab.locator('[data-section="calendar"]').count()).toBe(
            0,
          );
          // The grid fits its box: no sideways scroll inside it (the
          // tester's hand look at f0a615b5 found 6 px at 1280), and its first
          // tile starts at the box's text edge, as the target's grid does.
          const fit = await tab.locator("table.cv-cal").evaluate((table) => {
            const wrap = table.parentElement!;
            const view = table.closest(".cv-view")!;
            const cell = table.querySelector("td.cv-day")!;
            const pad = parseFloat(getComputedStyle(view).paddingLeft);
            return {
              scroll: wrap.scrollWidth - wrap.clientWidth,
              edge: Math.round(
                cell.getBoundingClientRect().left -
                  view.getBoundingClientRect().left -
                  view.clientLeft -
                  pad,
              ),
            };
          });
          expect(fit.scroll).toBe(0);
          expect(Math.abs(fit.edge)).toBeLessThanOrEqual(1);
          // Each tile's count is one line, so a row's counts sit level; a
          // "No cases" or "Not run" line never wraps where it shows; and no
          // date on the page (the Period, the dating note) breaks at its
          // hyphens (the tester's hand look at 1fc5d3cd, at 393).
          const lines = await tab.evaluate(() => {
            // One line: its text's line boxes all share one top.
            // (Text inside a visually hidden element, 1 px and clipped,
            // still reports its own line boxes, so only text whose element
            // shows counts.)
            const visibleLines = (e: Element) => {
              const bottoms = new Set<number>();
              const walk = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
              for (let t = walk.nextNode(); t !== null; t = walk.nextNode()) {
                const box = t.parentElement!.getBoundingClientRect();
                if (box.width <= 1 || box.height <= 1) continue;
                const range = document.createRange();
                range.selectNodeContents(t);
                for (const q of range.getClientRects())
                  if (q.width > 0) bottoms.add(Math.round(q.bottom));
              }
              return bottoms.size;
            };
            const split: string[] = [];
            const scan = (root: Element) => {
              const walk = document.createTreeWalker(
                root,
                NodeFilter.SHOW_TEXT,
              );
              for (let t = walk.nextNode(); t !== null; t = walk.nextNode()) {
                const text = t.textContent ?? "";
                for (const m of text.matchAll(/\d{4}-\d{2}-\d{2}/gu)) {
                  const range = document.createRange();
                  range.setStart(t, m.index);
                  range.setEnd(t, m.index + m[0].length);
                  const tops = new Set(
                    [...range.getClientRects()].map((q) => Math.round(q.top)),
                  );
                  if (tops.size > 1) split.push(m[0]);
                }
              }
            };
            for (const e of document.querySelectorAll(
              ".oi .meta, table.cv-cal ~ [data-dating], [data-dating]",
            ))
              scan(e);
            return {
              // A count shows, on exactly one line.
              counts: [...document.querySelectorAll("td.cv-day .cv-act")].every(
                (e) => visibleLines(e) === 1,
              ),
              // A "Not run" note is one line. "No cases" shows at every
              // width (Sherlock2, capsule-viewer#969 item 3) and may take two
              // lines in a phone's narrow tile.
              notes: [
                ...document.querySelectorAll(
                  "td.cv-day:not([data-no-cases]) > .cv-nr",
                ),
              ].every((e) => visibleLines(e) <= 1),
              noCases: [
                ...document.querySelectorAll(
                  "td.cv-day[data-no-cases] > .cv-nr",
                ),
              ].every((e) => {
                const n = visibleLines(e);
                return n >= 1 && n <= 2;
              }),
              split,
            };
          });
          expect(lines).toEqual({
            counts: true,
            notes: true,
            noCases: true,
            split: [],
          });
          const linked = tab.locator("td.cv-day[data-linked]");
          expect(await linked.count()).toBeGreaterThan(0);
          expect(
            await tab
              .locator("td.cv-day:not([data-linked]) a.cv-day-link")
              .count(),
          ).toBe(0);
          expect(
            await tab.locator("td.cv-day[data-no-cases][data-linked]").count(),
          ).toBe(0);
          // A click on the tile's empty corner, not on its number.
          const tile = linked.first();
          const day = (await tile.getAttribute("data-day"))!;
          await tile.scrollIntoViewIfNeeded();
          const r = (await tile.boundingBox())!;
          // Inside the 10px rounded corner, which takes no click.
          await tab.mouse.click(r.x + r.width - 12, r.y + r.height - 12);
          await tab.waitForFunction((d) => location.hash.endsWith(d), day, {
            timeout: 10000,
          });
          const section = tab.locator(`[data-day-section="${day}"]`);
          expect(await section.isVisible()).toBe(true);
          const ids = await section
            .locator(".cv-day-cases a")
            .evaluateAll((as) =>
              as.map((a) => (a as HTMLElement).dataset.case),
            );
          expect(ids.length).toBeGreaterThan(0);
          // By keyboard: the next linked tile, focused, Enter.
          const next = linked.nth(1);
          const nextDay = (await next.getAttribute("data-day"))!;
          await next.locator("a.cv-day-link").focus();
          await tab.keyboard.press("Enter");
          await tab.waitForFunction((d) => location.hash.endsWith(d), nextDay, {
            timeout: 10000,
          });
          // A case in the day's list opens its card, and opens it again
          // after the reader closed it, with the fragment unchanged (so no
          // hashchange can do it in the click's place).
          const link = section.locator(".cv-day-cases a").first();
          for (let i = 0; i < 2; i++) {
            if (i === 1)
              expect(
                await tab.evaluate((id) => {
                  const card = document.getElementById(`case-${id}`)!;
                  let closed = 0;
                  for (
                    let d = card.parentElement!.closest("details");
                    d !== null;
                    d = d.parentElement!.closest("details")
                  ) {
                    d.open = false;
                    closed++;
                  }
                  return closed > 0 && !card.checkVisibility();
                }, ids[0]!),
              ).toBe(true);
            // The card is All rules' (capsule-viewer#801): following its
            // link showed that view, so the reader goes back to the day.
            if (i === 1) await showView(tab, "day");
            await link.click();
            expect(
              await tab.evaluate((id) => {
                const card = document.getElementById(`case-${id}`);
                return card !== null && card.checkVisibility();
              }, ids[0]!),
            ).toBe(true);
          }
        } finally {
          await tab.context().close();
        }
      }, 120000);

    // capsule-viewer#969 item 3: an empty day says "No cases" at every width,
    // a phone's included (Sherlock2: "the empty day says \"No cases\" at
    // every width"). Below 600 px it used to sit in a 1 px clipped box, so
    // the tile showed only its date. The unit words beside a count stay
    // hidden on a phone (#947). Both airline weeks are checked: the case-set
    // week adds a Week column, so its tiles are narrower.
    for (const id of [
      "report-airline-week",
      "report-airline-week-case-set",
    ] as const)
      for (const width of [393, 1280] as const)
        it(`${id} at ${width} px: an empty day's "No cases" shows inside its tile`, async () => {
          const page = visualPages().find((p) => p.id === id)!;
          const tab = await open(page, width, "light");
          try {
            await showView(tab, "day");
            const seen = await tab.evaluate(() => {
              const empty = [
                ...document.querySelectorAll("td.cv-day[data-no-cases]"),
              ];
              const labels = empty.map((td) => {
                const nr = td.querySelector(":scope > .cv-nr");
                if (nr === null) return "no label";
                const text = (nr.textContent ?? "").trim();
                const tile = td.getBoundingClientRect();
                const range = document.createRange();
                range.selectNodeContents(nr);
                const lines = [...range.getClientRects()].filter(
                  (q) => q.width > 1 && q.height > 1,
                );
                if (text === "" || lines.length === 0)
                  return `not shown: ${text}`;
                const out = lines.some(
                  (q) =>
                    q.left < tile.left - 0.5 ||
                    q.right > tile.right + 0.5 ||
                    q.top < tile.top - 0.5 ||
                    q.bottom > tile.bottom + 0.5,
                );
                return out ? `outside its tile: ${text}` : "ok";
              });
              const units = [
                ...document.querySelectorAll(".cv-cal .cv-act .cv-u"),
              ].map((e) => e.getBoundingClientRect().width);
              // The label wraps inside its column and does not widen it: an
              // empty day's row keeps its day tiles equal (the case-set
              // week sets each column to 12.5% on a phone; its Week tile
              // differs at 1280 px by design, so only day tiles count).
              const rowSpread = empty.map((td) => {
                const w = [
                  ...td.parentElement!.querySelectorAll(":scope > td.cv-day"),
                ].map((c) => c.getBoundingClientRect().width);
                return Math.max(...w) - Math.min(...w);
              });
              return {
                empty: empty.length,
                labels,
                rowSpread: Math.max(0, ...rowSpread),
                units: units.length,
                widestUnit: Math.max(0, ...units),
              };
            });
            expect(seen.empty).toBeGreaterThan(0);
            expect(seen.rowSpread).toBeLessThanOrEqual(0.5);
            expect(
              seen.labels.every((l) => l === "ok"),
              seen.labels.join("; "),
            ).toBe(true);
            expect(seen.units).toBeGreaterThan(0);
            if (width === 393) expect(seen.widestUnit).toBeLessThanOrEqual(1);
            else expect(seen.widestUnit).toBeGreaterThan(1);
          } finally {
            await tab.context().close();
          }
        }, 120000);

    it("lists no GEOMETRY_KNOWN violation a page no longer has", () => {
      const stale = Object.keys(GEOMETRY_KNOWN).filter((id) => !seen.has(id));
      expect(stale, "remove a fixed page's GEOMETRY_KNOWN entry").toEqual([]);
    });

    // V9 compares the header with the first card only. On the v0 receipts
    // every plain line of L0 (the title, the checked line, the lines beside
    // the tiles, the private banner) takes the tile's inset, so each starts
    // where the tile's text does (#895). A line's start is its content edge:
    // a pill or badge a line begins with (the verified pill, PRIVATE) is a
    // box that starts there and keeps its own padding, as the tile does.
    for (const id of [
      "receipt-seller",
      "receipt-provider",
      "receipt-unilateral",
    ])
      for (const width of WIDTHS)
        it(`${id} at ${width} px: every plain L0 line starts at the tile text's edge (#895)`, async () => {
          const page = visualPages().find((p) => p.id === id)!;
          const tab = await open(page, width, "light");
          try {
            const edges = await tab.evaluate(() => {
              const level = '[data-receipt-module] [data-level="L0"]';
              // The tile's text: its first visible text node.
              const walker = document.createTreeWalker(
                document.querySelector(`${level} .cv-metric`)!,
                NodeFilter.SHOW_TEXT,
              );
              let tile: number | null = null;
              for (
                let n = walker.nextNode();
                n !== null && tile === null;
                n = walker.nextNode()
              ) {
                if ((n.textContent ?? "").trim() === "") continue;
                const range = document.createRange();
                range.selectNodeContents(n);
                const r = range.getClientRects()[0];
                if (r !== undefined && r.width > 0) tile = r.left;
              }
              // A line's content edge: where its text starts, whatever inline
              // box (the verified pill) its first word sits in.
              const lines = Array.from(
                document.querySelectorAll(
                  `${level} > :is(h2, p), ${level} > :is([data-headline], .cv-provider-receipt) > p`,
                ),
              ).filter((e) => e.getBoundingClientRect().height > 0);
              return {
                tile,
                lines: lines.map((e) => {
                  const s = getComputedStyle(e);
                  return {
                    line: `${e.tagName.toLowerCase()} ${(e.textContent ?? "").trim().slice(0, 30)}`,
                    at:
                      e.getBoundingClientRect().left +
                      parseFloat(s.borderLeftWidth) +
                      parseFloat(s.paddingLeft),
                  };
                }),
              };
            });
            expect(edges.tile).not.toBeNull();
            expect(edges.lines.length).toBeGreaterThan(2);
            for (const l of edges.lines)
              expect(
                Math.abs(l.at! - edges.tile!),
                `${id} ${width}: ${l.line} at ${l.at} vs tile text at ${edges.tile}`,
              ).toBeLessThan(0.5);
          } finally {
            await tab.context().close();
          }
        }, 120000);

    // A host that declares `color-scheme: light dark` and sets none of the
    // shell's tokens: the shell's own colours follow the scheme as one set,
    // so no text turns light on a page that stays white and none stays dark
    // on a verification panel that turned dark (#899). Every rule runs, with
    // every toggle open.
    for (const page of visualPages().filter((p) => p.template === "receipt"))
      for (const width of WIDTHS)
        it(`${page.id} at ${width} px, dark, in a host that only declares its scheme (#899)`, async () => {
          const host: VisualPage = {
            ...page,
            html: (scheme) => page.html(scheme, SCHEME_ONLY_HOST),
          };
          const tab = await open(host, width, "dark");
          try {
            expect(await violations(tab, host, "dark")).toEqual([]);
          } finally {
            await tab.context().close();
          }
        }, 120000);

    // A record's page and its disclosed conversation (record-content.ts) in
    // a dark host: the chat's turns and the verification page's panels
    // follow the scheme with the text they hold (#899). The report around
    // the records declares no dark look of its own, so only the records'
    // bodies are measured.
    for (const [name, theme] of [
      ["a host that sets the shell's colours", LIGHT_DARK_HOST],
      ["a host that only declares its scheme", SCHEME_ONLY_HOST],
    ] as const)
      it(`a record's page and its conversation read 4.5:1 in dark, in ${name} (#899)`, async () => {
        const source = JSON.parse(
          readFileSync(
            join(process.cwd(), "test", "testdata", "result-root-bundle.json"),
            "utf8",
          ),
        ) as Record<string, unknown>;
        const disclosures = source.disclosures as Record<
          string,
          Record<string, Record<string, unknown>>
        >;
        Object.assign(disclosures["case-1"]!.agent_input!, {
          agent_interaction: {
            messages: [
              { role: "assistant", content: "Hi! How can I help you today?" },
              { role: "user", content: "Please cancel EHGLP3." },
              {
                role: "assistant",
                content: "Let me check it.",
                tool_calls: [
                  {
                    name: "get_reservation_details",
                    arguments: { reservation_id: "EHGLP3" },
                  },
                ],
              },
              { role: "tool", content: '{"reservation_id":"EHGLP3"}' },
            ],
          },
        });
        const { bundle } = await sealEvidenceBundle(source);
        const page: VisualPage = {
          id: "record-conversation",
          template: "report",
          fixture:
            "ts/test/testdata/result-root-bundle.json with a conversation",
          host: "emitEvidenceGraphHtml page, no module",
          // L0 holds only the module's line, and this page has no module.
          region: '[data-region="L0-strip"]',
          schemes: ["dark"],
          widths: [393],
          gaps: [],
          probe: "none",
          html: () => hostPage(bundle, theme),
        };
        const tab = await open(page, 393, "dark");
        try {
          for (let i = 0; i < 20; i++) {
            const left = await tab.evaluate(openAll);
            if (left.closed === 0 && left.pending === 0) break;
            await tab.evaluate(
              () =>
                new Promise((r) => requestAnimationFrame(() => r(undefined))),
            );
          }
          expect(await tab.locator(".cv-content li.turn").count()).toBe(4);
          const m = await tab.evaluate(measureGeometry, [
            null,
            true,
            ".cv-record-body",
          ] as const);
          expect(m.texts).toBeGreaterThan(0);
          expect(m.unmeasured).toEqual([]);
          expect(m.lowContrast).toEqual([]);
        } finally {
          await tab.context().close();
        }
      }, 120000);

    it("measures the seal hints and the half page, and finds a defect in them (#2311)", async () => {
      // No visual page draws a half page, so a run that carries both halves stands in.
      const run = ARD_RUN.find((f) => f.name === "ard-run/kestrel-ruled")!;
      const twoCopies: VisualPage = {
        ...visualPages().find((p) => p.id === "receipt-deal")!,
        id: "receipt-two-copies",
        html: () =>
          dealPage(
            run.bundle() as Record<string, unknown>,
            run.report() as Record<string, unknown>,
          ),
      };
      const found = new Set<string>();
      for (const [kind, page] of [
        ["hint", visualPages().find((p) => p.id === "receipt-deal")!],
        ["half", twoCopies],
      ] as const) {
        const tab = await open(page, 393, "light");
        try {
          await tab.evaluate(openAll);
          for (let i = 0; i < (await tab.evaluate(panelCount)); i++) {
            const panel = await tab.evaluate(showPanel, [i, false] as [
              number,
              boolean,
            ]);
            await tab.evaluate(showPanel, [i, true] as [number, boolean]);
            if (panel.name.includes("half") !== (kind === "half")) continue;
            const sideways = async () =>
              (await violations(tab, page, "light")).filter((v) =>
                v.startsWith(`V3-sideways-scroll:${panel.name}`),
              );
            // The panel as drawn holds; with the defect below it does not.
            expect(await sideways(), `${page.id}: ${panel.name}`).toEqual([]);
            // Through the CSSOM: the page's policy takes no added stylesheet.
            await tab.evaluate((id) => {
              for (const el of document.getElementById(id)!.children)
                (el as HTMLElement).style.minWidth = "700px";
            }, panel.name);
            expect(await sideways(), `${page.id}: ${panel.name}`).not.toEqual(
              [],
            );
            found.add(kind);
            break;
          }
        } finally {
          await tab.context().close();
        }
      }
      expect([...found]).toEqual(["hint", "half"]);
    }, 120000);

    it("a receipt prints light in a dark host: the shell, the receipt and the record pages (#899)", async () => {
      const page = visualPages().find((p) => p.id === "receipt-provider")!;
      const tab = await open(page, 393, "dark");
      try {
        await tab.evaluate(openAll);
        await tab.emulateMedia({ media: "print" });
        expect(
          await tab.evaluate(() => {
            const of = (s: string, p: string) =>
              getComputedStyle(document.querySelector(s)!).getPropertyValue(p);
            return {
              scheme: of(":root", "color-scheme"),
              receipt: of("[data-receipt-module]", "color"),
              panel: of(
                ".cv-l3 .l3-card:not(.l3-ladder):not(.l3-foot)",
                "background-color",
              ),
            };
          }),
        ).toEqual({
          scheme: "light",
          receipt: "rgb(32, 39, 46)",
          panel: "rgb(255, 255, 255)",
        });
      } finally {
        await tab.context().close();
      }
    }, 120000);

    describe("each rule passes a real page and fails it with one defect injected", () => {
      /** The rules found on a page at 393 with one CSSOM change, read back to prove it applied. */
      const injected = async (
        id: string,
        scheme: Scheme,
        selector: string | null,
        property = "",
        value = "",
      ): Promise<string[]> => {
        const page = visualPages().find((p) => p.id === id)!;
        const tab = await open(page, 393, scheme);
        try {
          if (selector !== null) {
            const applied = await tab.evaluate(
              ([s, p, v]) => {
                const e = document.querySelector<HTMLElement>(s);
                if (e === null) return "no element";
                e.style.setProperty(p, v);
                return e.style.getPropertyValue(p);
              },
              [selector, property, value] as const,
            );
            expect(applied, `${selector} ${property}`).toBe(value);
          }
          return (await violations(tab, page, scheme)).map(key);
        } finally {
          await tab.context().close();
        }
      };
      // receipt-deal light passes V3, V9 and V10; the History pages in dark pass V11.
      const anchors = RECEIPT_ANCHORS["receipt-deal"]!;
      const history = visualPages().find((p) => p.id === "history-owner")!;

      it("the two pages the defects go into pass first", async () => {
        expect(await injected("receipt-deal", "light", null)).toEqual([]);
        expect(await injected("history-owner", "dark", null)).toEqual([]);
        expect(await injected("history-card", "dark", null)).toEqual([]);
      });
      it("V3: an element wider than the screen", async () => {
        expect(
          await injected(
            "receipt-deal",
            "light",
            anchors.header,
            "min-width",
            "2000px",
          ),
        ).toContain("V3-sideways-scroll:closed");
      });
      it("V9: the header text moved 1 px right of the card text", async () => {
        expect(
          await injected(
            "receipt-deal",
            "light",
            anchors.header,
            "margin-left",
            "1px",
          ),
        ).toContain("V9-left-edge:header vs card");
      });
      it("V10: a cream band behind the header (#873)", async () => {
        expect(
          await injected(
            "receipt-deal",
            "light",
            anchors.header,
            "background-color",
            "rgb(250, 249, 246)",
          ),
        ).toContain("V10-background:header on rgb(250, 249, 246)");
      });
      it("V10: a band behind two cards of the same classes is two violations, each named by its place", async () => {
        // The bilateral Joins section is a section.cv-section like each
        // party's. A band painted behind the L0 level is behind both, and
        // each is reported under its own place in the module, so an entry
        // for one card never covers the other (#896 was such a band behind
        // the party sections only).
        const found = await injected(
          "receipt-bilateral",
          "light",
          '[data-receipt-module] [data-level="L0"]',
          "background-color",
          "rgb(237, 241, 244)",
        );
        expect(found).toEqual(
          expect.arrayContaining([
            "V10-background:card div:1>section:1.cv-section on rgb(237, 241, 244)",
            "V10-background:card div:1>div:1>div:1>section:1.cv-section on rgb(237, 241, 244)",
          ]),
        );
      });
      it("V10: a gradient behind the header fails as unmeasured, not as missing", async () => {
        const found = await injected(
          "receipt-deal",
          "light",
          anchors.header,
          "background-image",
          "linear-gradient(rgb(250, 249, 246), rgb(255, 255, 255))",
        );
        expect(
          found.some((v) => v.startsWith("V10-V11-unmeasured:V10 header:")),
          found.join("\n"),
        ).toBe(true);
        expect(found).not.toContain("V10-background:no header block");
      });
      it("V11: text on a gradient in dark fails as unmeasured", async () => {
        const found = await injected(
          "history-owner",
          "dark",
          history.region,
          "background-image",
          "linear-gradient(rgb(238, 241, 243), rgb(255, 255, 255))",
        );
        expect(
          found.some((v) => v.startsWith("V10-V11-unmeasured:V11 text:")),
          found.join("\n"),
        ).toBe(true);
      });
      it("V11: the JSON block's scroll cue is measured at its worst, and any other image on that block is not (#1156)", async () => {
        const tab = await browser.newPage();
        try {
          const measure = async (image: string, bg: string, color: string) => {
            await tab.setContent(
              `<body style="background:${bg}"><div data-content-module="as-recorded"><pre style="color:${color};background-color:${bg};background-image:${image};background-attachment:local,scroll">{}</pre></div></body>`,
            );
            return geometryViolations(
              await tab.evaluate(measureGeometry, [null, true] as const),
            ).map(key);
          };
          const cue = (bg: string): string =>
            `linear-gradient(${bg},${bg}),linear-gradient(transparent,rgba(0,0,0,.28))`;
          const dark = "rgb(44, 53, 62)";
          const light = "rgb(245, 245, 247)";
          expect(await measure(cue(light), light, "#1d1d1f")).toEqual([]);
          // dim on the dark block itself, though not on the shade
          expect(await measure(cue(dark), dark, "#91959a")).toEqual([
            "V11-contrast:rgb(145, 149, 154) on rgb(44, 53, 62)",
          ]);
          // dim on the shade, though not on the light block itself
          expect(await measure(cue(light), light, "#6e6e73")).toHaveLength(1);
          expect(
            await measure("linear-gradient(red,red)", dark, "#fff"),
          ).toEqual([expect.stringContaining("V10-V11-unmeasured:V11 text:")]);
        } finally {
          await tab.close();
        }
      });
      it("V11: dim text on the dark page", async () => {
        expect(
          await injected(
            "history-owner",
            "dark",
            history.region,
            "color",
            "rgb(61, 73, 84)",
          ),
        ).toContain("V11-contrast:rgb(61, 73, 84) on rgb(32, 39, 46)");
      });
      it("V11: dim text that only an open toggle shows", async () => {
        // The History card's Technical details heading: no box until its
        // toggle opens.
        expect(
          await injected(
            "history-card",
            "dark",
            '[data-history="technical"]:not([open]) h3.td-h',
            "color",
            "rgb(61, 73, 84)",
          ),
        ).toContain("V11-contrast:rgb(61, 73, 84) on rgb(32, 39, 46)");
      });
    });
  },
);
