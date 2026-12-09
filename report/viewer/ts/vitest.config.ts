// Without this file vitest would load the repository root's vitest.config.js,
// which belongs to the viewer's js-tests.
import { defineConfig } from "vitest/config";
import ShardSequencer from "./test/setup/shard-sequencer.js";

// Many tests here are CPU-bound jsdom work: sealing and verifying real
// bundles, rendering month-scale reports and opening every toggle, building
// the static page of the 451-record outcome report (about 200,000 elements).
// Their wall time is their CPU time multiplied by however loaded the machine
// is: two gates on one Mac made it 2 to 5 times longer (capsule-viewer#433),
// and a wall-clock limit sized for a quiet machine then fails with nothing
// wrong in what is tested. So the limits are hang ceilings, not work budgets:
// a test or hook that never finishes still fails, and the work a page costs
// is held by the tests' deterministic budgets (page bytes, for one).
//
// Every record in a bundle also draws its own page (record-page.ts), so the
// 450-record report is about 150,000 DOM elements in jsdom and each
// presentation-builder-outcome-*.test.ts, which builds it in four packagings,
// needs more heap than a runner's default (about 4 GB). The cap is a ceiling, not a
// reservation.
const HANG_CEILING_MS = 20 * 60_000;

// The pixel goldens of the nine page kinds (test/visual/*.visual.ts,
// capsule-viewer#879) run only inside the pinned render environment, where
// ci/visual/run.sh sets CV_VISUAL_INSIDE; there they are the only files run.
// Everywhere else the default run leaves them out.
const VISUAL = process.env["CV_VISUAL_INSIDE"] === "1";

// In GitHub Actions, name each file as it is queued and ends, beside vitest's own
// two reporters there (test/setup/progress-reporter.ts, capsule-viewer#1069).
const CI_PROGRESS = process.env["GITHUB_ACTIONS"] === "true";

// A case that runs no assertion fails (capsule-viewer#1272), so a loop or `if`
// over elements the page does not have cannot pass for a check. A golden
// redraw (UPDATE_GOLDENS=1) writes files and asserts nothing, so it is the one run without it.
const REQUIRE_ASSERTIONS = process.env["UPDATE_GOLDENS"] !== "1";

const SHUFFLE = process.argv.some((arg) =>
  arg.startsWith("--sequence.shuffle"),
);

export default defineConfig({
  test: {
    expect: { requireAssertions: REQUIRE_ASSERTIONS },
    include: VISUAL ? ["test/visual/**/*.visual.ts"] : ["test/**/*.test.ts"],
    // Empties document.body after every test, so no test pays for the pages
    // earlier tests in its file left behind (test/setup/dom-reset.ts).
    setupFiles: ["test/setup/dom-reset.ts"],
    // One browser, one page at a time: a screenshot never shares the CPU with another file's.
    ...(VISUAL ? { fileParallelism: false } : {}),
    // --shard splits by recorded time (test/shards.json). A configured
    // sequencer replaces vitest's random one, so a shuffled run keeps its own.
    ...(SHUFFLE ? {} : { sequence: { sequencer: ShardSequencer } }),
    testTimeout: HANG_CEILING_MS,
    hookTimeout: HANG_CEILING_MS,
    execArgv: ["--max-old-space-size=8192"],
    ...(CI_PROGRESS
      ? {
          reporters: [
            "default",
            "github-actions",
            "./test/setup/progress-reporter.ts",
          ],
          logHeapUsage: true,
        }
      : {}),
  },
});
