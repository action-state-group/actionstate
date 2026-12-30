// The kit leaves no Chromium and no profile behind, however its process ends
// (actionstate#3708). Each case runs under its own TMPDIR.
import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmdirSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { afterEach, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { CLOSE_TIMEOUT_MS, findChrome, launch, sweep } from "./headlessChrome.js";

const chrome = findChrome();
if (!chrome && process.env.CI) throw new Error("no Chromium found; this suite must run in CI");

const KIT = pathToFileURL(fileURLToPath(new URL("./headlessChrome.js", import.meta.url))).href;
const WAIT_MS = 60000;

// Each case's folder is named for this worker: a kit swept by no launch(),
// so a later run of this suite sweeps what a killed worker left in it.
const PREFIX = "kit-test-";
let dir;
let children;
beforeAll(async () => {
  for (const name of readdirSync(tmpdir())) {
    const owner = name.startsWith(PREFIX) && /^([1-9][0-9]*)-/.exec(name.slice(PREFIX.length));
    if (!owner || alive(Number(owner[1]))) continue;
    const left = join(tmpdir(), name);
    try {
      await sweep(left);
      // Only once empty: a profile still there may belong to a live starter.
      rmdirSync(left);
    } catch {
      // Still holds a profile, or another run got there first.
    }
  }
}, 60000);
beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), `${PREFIX}${process.pid}-`));
  children = [];
});
afterEach(async () => {
  // SIGTERM lets a starter end its browser; waited for before the folder goes.
  await Promise.all(
    children.map(async (child) => {
      if (child.exitCode !== null || child.signalCode !== null) return;
      const ended = new Promise((resolve) => child.once("exit", resolve));
      child.kill("SIGTERM");
      const timer = setTimeout(() => child.kill("SIGKILL"), 15000);
      await ended;
      clearTimeout(timer);
    })
  );
  rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
});

const alive = (pid) => {
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err.code !== "ESRCH";
  }
};
async function until(what, done) {
  const deadline = Date.now() + WAIT_MS;
  while (!done()) {
    if (Date.now() > deadline) throw new Error("timed out waiting for " + what);
    await new Promise((r) => setTimeout(r, 25));
  }
}
const profiles = () => readdirSync(dir).filter((n) => n.startsWith("cv-kit-chrome-"));

// A process that holds a launched kit and reports its Chromium.
// It ends with this test worker: its stdin closes, however the worker went.
function starter(body, stdio = ["pipe", "pipe", "inherit"]) {
  const code = `import { launch } from ${JSON.stringify(KIT)}; process.stdin.on("end", () => process.kill(process.pid, "SIGTERM")).resume(); setInterval(() => {}, 1000); ${body}`;
  const child = spawn(process.execPath, ["--input-type=module", "-e", code, chrome], {
    env: { ...process.env, TMPDIR: dir },
    stdio,
  });
  children.push(child);
  child.ended = new Promise((resolve) => child.once("exit", (code, signal) => resolve(signal || code)));
  return child;
}
const HOLD = `const b = await launch(process.argv[1]); console.log(JSON.stringify({ pid: b.pid, profile: b.profile }));`;
function report(child) {
  return new Promise((resolve, reject) => {
    let out = "";
    child.stdout.on("data", (d) => {
      out += d;
      if (out.includes("\n")) resolve(JSON.parse(out));
    });
    child.once("exit", () => reject(new Error("the starter ended early")));
  });
}

// A profile as a dead kit would leave it.
function orphan(name, pidFile) {
  const dead = spawnSync(process.execPath, ["-e", ""]).pid;
  const profile = join(dir, `cv-kit-chrome-${dead}-${name}`);
  mkdirSync(profile);
  if (pidFile !== undefined) writeFileSync(join(profile, "cv-kit-pid"), pidFile);
  return profile;
}

describe.skipIf(!chrome)("the kit's Chromium never outlives it", () => {
  for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) {
    it(`${signal}: ends the browser, removes the profile, and ends by the signal`, async () => {
      const child = starter(HOLD);
      const { pid, profile } = await report(child);
      child.kill(signal);
      expect(await child.ended).toBe(signal);
      await until("the browser to end", () => !alive(pid));
      expect(existsSync(profile)).toBe(false);
    }, WAIT_MS);
  }

  it("a parent disconnect ends the browser and removes the profile", async () => {
    const child = starter(HOLD, ["pipe", "pipe", "inherit", "ipc"]);
    const { pid, profile } = await report(child);
    child.disconnect();
    await until("the browser to end", () => !alive(pid));
    await until("the profile to go", () => !existsSync(profile));
  }, WAIT_MS);

  it("SIGKILL: the browser ends by itself and the next sweep removes the profile", async () => {
    const child = starter(HOLD);
    const { pid, profile } = await report(child);
    child.kill("SIGKILL");
    await child.ended;
    // The whole process group, not its leader alone: a sweep keeps the profile of
    // a group still up after its grace, for a later one (actionstate#4357).
    await until("the browser's processes to end", () => !alive(-pid));
    expect(existsSync(profile)).toBe(true);
    await Promise.all([sweep(dir), sweep(dir)]);
    expect(profiles()).toEqual([]);
  }, WAIT_MS);

  for (const signal of ["SIGKILL", "SIGTERM"]) {
    it(`${signal} during startup leaves nothing after the next sweep, and nothing relaunches`, async () => {
      const child = starter(`launch(process.argv[1]).catch(() => {}); console.log("started");`);
      // Chromium is starting and has not opened its port for the kit yet.
      const pidFile = () => join(dir, profiles()[0] ?? "none", "cv-kit-pid");
      await until("the pid file", () => existsSync(pidFile()));
      const pid = Number(readFileSync(pidFile(), "utf8"));
      child.kill(signal);
      expect(await child.ended).toBe(signal);
      // SIGTERM cleans by itself; after SIGKILL one next-start sweep does.
      if (signal === "SIGKILL") await sweep(dir);
      await until("the browser to end", () => !alive(pid));
      await new Promise((r) => setTimeout(r, 500));
      expect(profiles()).toEqual([]);
    }, WAIT_MS);
  }

  // The window a loaded machine opens by chance (#3966), forced: the signal
  // comes from inside spawn(), before launch() has listed the browser.
  it("SIGTERM while the browser is being spawned leaves nothing", async () => {
    const code = `import cp from "node:child_process";
      import { syncBuiltinESMExports } from "node:module";
      const spawn = cp.spawn;
      cp.spawn = (...args) => {
        const proc = spawn(...args);
        process.kill(process.pid, "SIGTERM");
        Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 300);
        return proc;
      };
      syncBuiltinESMExports();
      const { launch } = await import(${JSON.stringify(KIT)});
      setInterval(() => {}, 1000);
      launch(process.argv[1]).catch(() => {});`;
    const child = spawn(process.execPath, ["--input-type=module", "-e", code, chrome], {
      env: { ...process.env, TMPDIR: dir },
      stdio: "inherit",
    });
    children.push(child);
    const ended = await new Promise((resolve) => child.once("exit", (c, signal) => resolve(signal || c)));
    expect(ended).toBe("SIGTERM");
    expect(profiles()).toEqual([]);
  }, WAIT_MS);

  it("a profile folder that cannot be made leaves no handler behind", async () => {
    const code = `import fs from "node:fs";
      import { syncBuiltinESMExports } from "node:module";
      fs.mkdtempSync = () => { throw Object.assign(new Error("EACCES: forced"), { code: "EACCES" }); };
      syncBuiltinESMExports();
      const { launch } = await import(${JSON.stringify(KIT)});
      const counts = () => ["SIGINT", "SIGTERM", "SIGHUP", "disconnect", "exit"].map((e) => process.listenerCount(e));
      const before = counts();
      const message = await launch(process.argv[1]).then(() => "", (e) => e.message);
      process.stdout.write(JSON.stringify({ message, before, after: counts() }) + "\\n");`;
    const run = spawnSync(process.execPath, ["--input-type=module", "-e", code, chrome], {
      env: { ...process.env, TMPDIR: dir },
      encoding: "utf8",
      timeout: WAIT_MS,
    });
    const { message, before, after } = JSON.parse(run.stdout);
    expect(message).toContain("EACCES");
    expect(after).toEqual(before);
    expect(profiles()).toEqual([]);
  }, WAIT_MS);

  it("a path that is not a browser fails naming it and leaves nothing", async () => {
    const child = starter(`await launch("/nonexistent/chrome").catch((e) => console.log(JSON.stringify(e.message)));`);
    expect(await report(child)).toContain("/nonexistent/chrome");
    expect(profiles()).toEqual([]);
  }, WAIT_MS);

  it("a spawn that throws leaves no profile", async () => {
    const child = starter(`await launch("/bad\\0path").catch((e) => console.log(JSON.stringify(e.message)));`);
    expect(await report(child)).toContain("could not start");
    expect(profiles()).toEqual([]);
  }, WAIT_MS);

  it("a sweep leaves a live kit working", async () => {
    const browser = await launch(chrome);
    try {
      await sweep();
      const page = await browser.newPage();
      expect(await page.evaluate("1 + 1")).toBe(2);
      expect(existsSync(browser.profile)).toBe(true);
    } finally {
      await browser.close();
    }
    expect(existsSync(browser.profile)).toBe(false);
  }, CLOSE_TIMEOUT_MS + WAIT_MS);
});

describe("what a sweep does with a dead kit's profile", () => {
  it("never signals a process that does not name the profile", async () => {
    const other = spawn(process.execPath, ["-e", "setInterval(() => {}, 1000)"]);
    children.push(other);
    orphan("reused", String(other.pid));
    await sweep(dir);
    expect(alive(other.pid)).toBe(true);
    expect(profiles()).toEqual([]);
  });

  it("does not follow a link into another folder", async () => {
    const kept = join(dir, "kept");
    mkdirSync(kept);
    writeFileSync(join(kept, "file"), "x");
    symlinkSync(kept, join(dir, `cv-kit-chrome-${spawnSync(process.execPath, ["-e", ""]).pid}-link`));
    await sweep(dir);
    expect(existsSync(join(kept, "file"))).toBe(true);
  });

  it("removes one where no browser was started", async () => {
    orphan("empty");
    writeFileSync(join(orphan("cut-off"), "cv-kit-pid.tmp"), "12");
    await sweep(dir);
    expect(profiles()).toEqual([]);
  });

  it("keeps one in doubt", async () => {
    orphan("malformed", "not a pid");
    mkdirSync(join(orphan("unreadable"), "cv-kit-pid"));
    await sweep(dir);
    expect(profiles()).toHaveLength(2);
  });

  it("looks again when a pid is published just before the removal", async () => {
    const profile = orphan("late");
    await sweep(dir, { beforeRmdir: () => writeFileSync(join(profile, "cv-kit-pid"), "not a pid") });
    expect(existsSync(profile)).toBe(true);
  });

  it("leaves a live owner's folder and folders of the old naming", async () => {
    mkdirSync(join(dir, `cv-kit-chrome-${process.pid}-live`));
    mkdirSync(join(dir, "cv-kit-chrome-AbC123"));
    await sweep(dir);
    expect(profiles()).toHaveLength(2);
  });
});
