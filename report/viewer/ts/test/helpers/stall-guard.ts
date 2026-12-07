// SPDX-License-Identifier: Apache-2.0
/**
 * A ceiling on a whole browser-driving test case that names the step it
 * stopped in (capsule-viewer#1118). Playwright's timeouts cover actions,
 * waits and screenshots, but not `evaluate`, a CDP `send` or a `close`, so a
 * wedged browser can leave one of those waiting until the suite's ceiling,
 * which neither cancels it nor says where it was.
 *
 * One stall condemns the browser: later cases fail at once without touching
 * it, and the abandoned case stops at its next `at()`.
 */
export interface StallGuard {
  /** Names the step about to run. Throws once the browser has stalled, so an abandoned case goes no further. */
  at(step: string): void;
  /** Runs one case under the ceiling. */
  run<T>(label: string, body: () => Promise<T>): Promise<T>;
  /**
   * Cleanup outside any case (the browser's close), under the ceiling too;
   * skipped once the browser has stalled. A case's own cleanup is one of its
   * steps (`at`), under the case's ceiling.
   */
  close(label: string, close: () => Promise<unknown>): Promise<void>;
}

export function stallGuard(ceilingMs: number): StallGuard {
  let step = "start";
  let stalled: string | undefined;

  async function bounded<T>(label: string, body: () => Promise<T>): Promise<T> {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const ceiling = new Promise<never>((_, reject) => {
      timer = setTimeout(() => {
        stalled = `${label}: step "${step}" did not return within ${ceilingMs / 1000} s`;
        reject(new Error(stalled));
      }, ceilingMs);
    });
    try {
      return await Promise.race([body(), ceiling]);
    } finally {
      clearTimeout(timer);
    }
  }

  const at = (next: string): void => {
    if (stalled !== undefined)
      throw new Error(`the browser stalled (${stalled})`);
    step = next;
  };

  return {
    at,
    async run(label, body) {
      if (stalled !== undefined)
        throw new Error(
          `${label}: not run, the browser stalled earlier (${stalled})`,
        );
      step = "start";
      return bounded(label, body);
    },
    async close(label, close) {
      if (stalled !== undefined) return;
      step = "close";
      await bounded(label, close);
    },
  };
}
