// A CI log that says where a run is (capsule-viewer#1069): one line when a test
// file is queued (before its imports run) and one when it ends, and once a
// minute the files queued but not ended (a file whose worker died stays there:
// vitest sends no end for it). Each line carries the machine's available memory,
// to tell whether memory pressure goes with a lost runner.
import { readFileSync } from "node:fs";
import { freemem } from "node:os";
import type { Reporter, TestModule } from "vitest/node";

const HEARTBEAT_MS = 60_000;

function availableMiB(): number {
  try {
    const kib = /^MemAvailable:\s+(\d+)/m.exec(
      readFileSync("/proc/meminfo", "utf8"),
    )?.[1];
    if (kib !== undefined) return Math.round(Number(kib) / 1024);
  } catch {
    // Not Linux.
  }
  return Math.round(freemem() / 2 ** 20);
}

export default class ProgressReporter implements Reporter {
  private readonly inFlight = new Map<string, number>();
  private timer: NodeJS.Timeout | undefined;

  private line(text: string): void {
    process.stdout.write(
      `[progress ${new Date().toISOString().slice(11, 19)}Z mem-available=${availableMiB()}MiB] ${text}\n`,
    );
  }

  private notEnded(): string {
    const now = Date.now();
    const files = [...this.inFlight].map(
      ([file, since]) => `${file} (${Math.round((now - since) / 1000)}s)`,
    );
    return `queued, not ended: ${files.join(", ") || "none"}`;
  }

  onTestRunStart(): void {
    this.inFlight.clear();
    this.timer = setInterval(() => {
      this.line(this.notEnded());
    }, HEARTBEAT_MS);
    this.timer.unref();
  }

  onTestModuleQueued(module: TestModule): void {
    this.inFlight.set(module.relativeModuleId, Date.now());
    this.line(`queued ${module.relativeModuleId}`);
  }

  onTestModuleEnd(module: TestModule): void {
    const since = this.inFlight.get(module.relativeModuleId);
    this.inFlight.delete(module.relativeModuleId);
    const seconds =
      since === undefined ? "?" : Math.round((Date.now() - since) / 1000);
    const heap = module.diagnostic().heap;
    const heapMiB = heap === undefined ? "?" : Math.round(heap / 2 ** 20);
    this.line(
      `done ${module.relativeModuleId} ${seconds}s worker-heap=${heapMiB}MiB`,
    );
  }

  onTestRunEnd(): void {
    clearInterval(this.timer);
    if (this.inFlight.size > 0) this.line(`run ended; ${this.notEnded()}`);
  }
}
