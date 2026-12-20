// SPDX-License-Identifier: BSD-3-Clause
// The CI progress log (capsule-viewer#1069): what a stalled run still prints,
// and that vitest.config.ts loads it in GitHub Actions.
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { TestModule } from "vitest/node";
import { pollUntil } from "./helpers/hang-ceiling.js";
import ProgressReporter from "./setup/progress-reporter.js";

// The last test runs this file again with this set, so that its import never ends.
if (process.env["CV_PROGRESS_STALL"] === "1") await new Promise(() => {});

const testModule = (id: string) =>
  ({
    relativeModuleId: id,
    diagnostic: () => ({ heap: undefined }),
  }) as unknown as TestModule;

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("the progress reporter", () => {
  it("names a file that never ends, each minute and when the run ends", () => {
    vi.useFakeTimers();
    const out: string[] = [];
    vi.spyOn(process.stdout, "write").mockImplementation((text) => {
      out.push(String(text));
      return true;
    });
    const reporter = new ProgressReporter();
    reporter.onTestRunStart();
    reporter.onTestModuleQueued(testModule("stuck.test.ts"));
    reporter.onTestModuleQueued(testModule("ok.test.ts"));
    reporter.onTestModuleEnd(testModule("ok.test.ts"));
    vi.advanceTimersByTime(60_000);
    reporter.onTestRunEnd();
    vi.advanceTimersByTime(60_000);

    expect(out.map((line) => line.replace(/^\[[^\]]*\] /, ""))).toEqual([
      "queued stuck.test.ts\n",
      "queued ok.test.ts\n",
      "done ok.test.ts 0s worker-heap=?MiB\n",
      "queued, not ended: stuck.test.ts (60s)\n",
      "run ended; queued, not ended: stuck.test.ts (60s)\n",
    ]);
  });

  it("in GitHub Actions names a file while its import is still running", async () => {
    // A process group of its own, so the kill also takes the stalled worker.
    const child = spawn(
      process.execPath,
      [
        "node_modules/vitest/vitest.mjs",
        "run",
        "test/progress-reporter.test.ts",
      ],
      {
        cwd: fileURLToPath(new URL("..", import.meta.url)),
        env: { ...process.env, GITHUB_ACTIONS: "true", CV_PROGRESS_STALL: "1" },
        stdio: ["ignore", "pipe", "pipe"],
        detached: true,
      },
    );
    let out = "";
    let closed = false;
    const collect = (chunk: Buffer) => (out += chunk.toString());
    child.stdout.on("data", collect);
    child.stderr.on("data", collect);
    child.on("error", (error) => (out += String(error)));
    const close = new Promise<void>((resolve) =>
      child.on("close", () => {
        closed = true;
        resolve();
      }),
    );
    // The first heartbeat comes a minute into the run.
    const heartbeat =
      /\] queued, not ended: test\/progress-reporter\.test\.ts \(\d+s\)\n/;
    try {
      await pollUntil(() => closed || heartbeat.test(out), "no heartbeat");
      expect(out).toMatch(/\] queued test\/progress-reporter\.test\.ts\n/);
      expect(out).toMatch(heartbeat);
      expect(out).not.toMatch(/\] done /);
    } finally {
      // A child that already exited has no process group left to kill.
      if (!closed) process.kill(-child.pid!, "SIGKILL");
      await close;
    }
  });
});
