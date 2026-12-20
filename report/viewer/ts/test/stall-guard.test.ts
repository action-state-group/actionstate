// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { stallGuard } from "./helpers/stall-guard.js";

const never = (): Promise<never> => new Promise(() => {});

describe("the visual suite's stall guard (#1118)", () => {
  it("fails a case whose step never returns, naming the case and the step, then asks nothing more of the browser", async () => {
    const guard = stallGuard(50);
    let closes = 0;
    const close = async (): Promise<void> => {
      closes += 1;
      await never();
    };
    await expect(
      guard.run("report-outcomes at 1280 px", async () => {
        try {
          guard.at("screenshot");
          await never();
        } finally {
          guard.at("context close");
          await close();
        }
      }),
    ).rejects.toThrow(
      'report-outcomes at 1280 px: step "screenshot" did not return within 0.05 s',
    );
    let ran = false;
    await expect(
      guard.run("the next case", async () => {
        ran = true;
      }),
    ).rejects.toThrow(
      'the next case: not run, the browser stalled earlier (report-outcomes at 1280 px: step "screenshot"',
    );
    await guard.close("teardown", close);
    expect(ran).toBe(false);
    expect(closes).toBe(0);
  });

  it("stops an abandoned case at its next step when the stuck call returns late", async () => {
    const guard = stallGuard(50);
    let release = (): void => {};
    const stuck = new Promise<void>((r) => (release = r));
    let compared = false;
    let body: Promise<void> | undefined;
    await expect(
      guard.run("late", () => {
        body = (async () => {
          guard.at("screenshot");
          await stuck;
          guard.at("compare");
          compared = true;
        })();
        return body;
      }),
    ).rejects.toThrow('step "screenshot"');
    release();
    await expect(body).rejects.toThrow("the browser stalled");
    expect(compared).toBe(false);
  });

  it("holds a case's hung cleanup to the case's one ceiling, naming that step", async () => {
    const guard = stallGuard(50);
    await expect(
      guard.run("cleanup", async () => {
        guard.at("context close");
        await never();
      }),
    ).rejects.toThrow('cleanup: step "context close" did not return');
    await expect(guard.run("next", async () => {})).rejects.toThrow(
      'stalled earlier (cleanup: step "context close"',
    );
  });

  it("bounds a close that never returns after cases that passed", async () => {
    const guard = stallGuard(50);
    await expect(guard.run("passes", async () => 1)).resolves.toBe(1);
    await expect(guard.close("browser teardown", never)).rejects.toThrow(
      'browser teardown: step "close" did not return within 0.05 s',
    );
  });
});
