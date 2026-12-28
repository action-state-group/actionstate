// A minimal headless-Chromium driver over the DevTools protocol, using only
// what Node ships (child_process + the global WebSocket, Node >= 22). It
// exists so the kit's layout test can measure real layout -- jsdom has none --
// without adding a browser-automation dependency.
//
// Lifecycle: launch() owns the Chromium process and its temporary profile,
// and neither outlives its owner (actionstate#3708):
//  - close(), or a failed start, ends Chromium and removes the profile;
//  - SIGINT, SIGTERM, SIGHUP and a parent disconnect do the same before the
//    owner ends; a plain exit kills Chromium and leaves the profile;
//  - a SIGKILLed owner: the debugging pipe ends Chromium, and the next
//    launch() sweeps the profile (see sweep()).
// If launch fails part-way it kills the process and removes the profile before
// rethrowing; close() waits for the process to exit (SIGTERM, then SIGKILL,
// only if Browser.close has not ended it within the grace period) and only
// then removes the profile. A protocol call that gets no answer
// rejects after REQUEST_TIMEOUT_MS, and every pending call rejects at once if
// the browser exits or the socket closes, so a dead browser fails a test fast
// instead of hanging it.
//
// Startup: Chromium's stderr is kept (the last STDERR_TAIL_BYTES) and quoted
// in any startup error, so a CI failure says why the browser did not come up.
// A failed start is retried ONCE with a fresh profile; the first failure is
// printed (console.warn) and returned on the browser as `relaunchedAfter`, so
// a pass that needed the retry is visible, never silent.
import { execFileSync, spawn } from "node:child_process";
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

// CI runners can be slow to bring Chromium up on a cold image.
const STARTUP_TIMEOUT_MS = process.env.CI ? 60000 : 20000;
const STDERR_TAIL_BYTES = 4000;
const REQUEST_TIMEOUT_MS = 15000;
const EXIT_GRACE_MS = 5000;
// The longest close() can take: Browser.close unanswered (REQUEST_TIMEOUT_MS),
// then SIGTERM and SIGKILL (2 * EXIT_GRACE_MS), plus the profile removal's
// retries. A suite's afterAll that closes the browser passes this as its hook
// timeout: vitest's 10s default fails a teardown that is only slow, as when
// several Chromium suites shut down at once on a loaded machine.
export const CLOSE_TIMEOUT_MS = REQUEST_TIMEOUT_MS + 2 * EXIT_GRACE_MS + 5000;

const CANDIDATES = [
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  "/Applications/Chromium.app/Contents/MacOS/Chromium",
];

export function findChrome() {
  // An explicit CHROME_PATH is the only candidate when set: a wrong one means
  // "no Chromium", never a silent fallback to another browser.
  if (process.env.CHROME_PATH) return existsSync(process.env.CHROME_PATH) ? process.env.CHROME_PATH : null;
  return CANDIDATES.find((p) => existsSync(p)) || null;
}

function readPortFile(portFile) {
  if (!existsSync(portFile)) return null;
  const lines = readFileSync(portFile, "utf8").trim().split("\n");
  return lines.length === 2 ? lines : null;
}

const PROFILE_PREFIX = "cv-kit-chrome-";
const PID_FILE = "cv-kit-pid";
// Run by /bin/sh, which then becomes Chromium: the pid file is published
// (whole or absent) before Chromium exists, and no Chromium starts if it
// cannot be written.
const PUBLISH_PID = 'printf %s "$$" > "$0.tmp" && mv "$0.tmp" "$0" && exec "$@"';

// kill(pid, 0): anything but "no such process" counts as alive.
function alive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err.code !== "ESRCH";
  }
}

// Chromium is spawned as the leader of its own process group: its helpers,
// which outlive it for a moment and still write into the profile, go with it.
// (A pid of 0 or 1 would mean our own group or everyone's.)
function killGroup(pid) {
  if (!(pid > 1)) return;
  try {
    process.kill(-pid, "SIGKILL");
  } catch (err) {
    if (err.code !== "ESRCH" && err.code !== "EPERM") throw err;
  }
}
const groupGone = (pid) => !(pid > 1) || !alive(-pid);
// Only while our child has not exited: afterwards its number may be another's.
function killRun({ proc }) {
  if (proc.exitCode === null && proc.signalCode === null) killGroup(proc.pid);
}

async function within(ms, done) {
  const deadline = Date.now() + ms;
  while (!done()) {
    if (Date.now() > deadline) return false;
    await new Promise((r) => setTimeout(r, 25));
  }
  return true;
}

// Only for a profile whose Chromium is gone. The pid file goes last, so a
// removal that is itself cut off is still recognised by the next sweep.
function removeProfile(profile) {
  const opts = { recursive: true, force: true, maxRetries: 5, retryDelay: 100 };
  let names;
  try {
    names = readdirSync(profile);
  } catch (err) {
    if (err.code === "ENOENT") return;
    throw err;
  }
  for (const name of names) if (name !== PID_FILE) rmSync(join(profile, name), opts);
  // A helper can still be flushing a file for a moment: retried by opts.
  rmSync(join(profile, PID_FILE), { force: true });
  rmSync(profile, opts);
}

async function reclaim(profile, beforeRmdir) {
  const pidFile = join(profile, PID_FILE);
  for (let attempt = 0; attempt < 2; attempt++) {
    let text;
    try {
      text = readFileSync(pidFile, "utf8");
    } catch (err) {
      if (err.code !== "ENOENT") return;
      // No Chromium was started. rmdir, never recursive: a pid published
      // meanwhile makes it fail, and the folder is looked at again.
      rmSync(pidFile + ".tmp", { force: true });
      beforeRmdir?.(profile);
      try {
        rmdirSync(profile);
        return;
      } catch {
        continue;
      }
    }
    if (!/^[1-9][0-9]*$/.test(text)) return;
    const pid = Number(text);
    if (alive(pid)) {
      let command;
      try {
        command = execFileSync("ps", ["-ww", "-p", text, "-o", "command="], { encoding: "utf8" });
      } catch {
        if (alive(pid)) return;
        command = "";
      }
      // Signal only the process that names this very profile. ps joins the
      // arguments with spaces, so the flag the kit passes next is matched too.
      if ((command.trimEnd() + " ").includes("--user-data-dir=" + profile + " --no-first-run ")) {
        killGroup(pid);
        if (!(await within(EXIT_GRACE_MS, () => !alive(pid)))) return;
      }
    }
    // Waited for, never signalled here: without its leader the group cannot
    // be shown to be ours.
    if (!(await within(EXIT_GRACE_MS, () => groupGone(pid)))) return;
    removeProfile(profile);
    return;
  }
}

// Removes the profiles (and ends a Chromium still up) of kits that died. A
// profile whose owner is alive is never touched, and nothing is matched by
// name or pattern beyond the kit's own profile folders. Whatever is in doubt
// is left for a later start. beforeRmdir is for tests.
export async function sweep(dir = tmpdir(), { beforeRmdir } = {}) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    // A link is not a profile: following one could empty a live folder.
    if (!entry.isDirectory()) continue;
    const { name } = entry;
    const owner = name.startsWith(PROFILE_PREFIX) && /^([1-9][0-9]*)-/.exec(name.slice(PROFILE_PREFIX.length));
    if (!owner || alive(Number(owner[1]))) continue;
    try {
      await reclaim(join(dir, name), beforeRmdir);
    } catch {
      // Another sweeper's removal, or an unreadable folder: leave it.
    }
  }
}

// The Chromiums this process has started and not yet closed.
const running = new Set();
const SIGNALS = ["SIGINT", "SIGTERM", "SIGHUP"];
let stopping = false;

async function stopAll() {
  stopping = true;
  await Promise.all(
    [...running].map(async (run) => {
      killRun(run);
      // Awaited, not spun on: the exit event needs the event loop.
      let timer;
      const bound = new Promise((r) => (timer = setTimeout(r, EXIT_GRACE_MS, false)));
      const gone = await Promise.race([run.exited.then(() => true), bound]);
      clearTimeout(timer);
      if (gone && (await within(EXIT_GRACE_MS, () => groupGone(run.proc.pid)))) removeProfile(run.profile);
    })
  );
}

async function onSignal(signal) {
  try {
    await stopAll();
  } finally {
    process.removeListener(signal, onSignal);
    // End as the signal would have, unless someone else owns it.
    if (process.listenerCount(signal) === 0) process.kill(process.pid, signal);
  }
}

const onDisconnect = () => void stopAll();
const onExit = () => {
  for (const run of running) killRun(run);
};

let armed = false;

// Called before the profile and the process exist (#3966): a signal that
// arrives while they are made would otherwise end the owner by default, with
// the profile left. A handler runs only between turns, when the run is listed.
function arm() {
  if (armed) return;
  armed = true;
  for (const signal of SIGNALS) process.on(signal, onSignal);
  process.on("disconnect", onDisconnect);
  process.on("exit", onExit);
}

function disarm() {
  // While stopping, the handlers stay: onSignal removes its own.
  if (running.size > 0 || stopping) return;
  armed = false;
  for (const signal of SIGNALS) process.removeListener(signal, onSignal);
  process.removeListener("disconnect", onDisconnect);
  process.removeListener("exit", onExit);
}

function untrack(run) {
  if (running.delete(run)) disarm();
}

export async function launch(chromePath) {
  await sweep();
  let first;
  try {
    return await launchOnce(chromePath);
  } catch (err) {
    if (stopping) throw err;
    first = err;
  }
  console.warn("headless Chromium failed to start; relaunching once with a fresh profile.\nFirst attempt: " + first.message);
  try {
    const browser = await launchOnce(chromePath);
    browser.relaunchedAfter = first.message;
    return browser;
  } catch (second) {
    throw new Error("headless Chromium failed to start twice.\nFirst attempt: " + first.message + "\nSecond attempt: " + second.message);
  }
}

async function launchOnce(chromePath) {
  if (stopping) throw new Error("not starting a browser: this process is being stopped");
  arm();
  // The owner's pid is in the name from the folder's first moment.
  let profile;
  try {
    profile = mkdtempSync(join(tmpdir(), PROFILE_PREFIX + process.pid + "-"));
  } catch (err) {
    disarm();
    throw err;
  }
  const args = [
    "--headless=new",
    "--remote-debugging-port=0",
    // Not used to drive the browser: it closes when this process is gone,
    // however it went, and Chromium then quits.
    "--remote-debugging-pipe",
    "--user-data-dir=" + profile,
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-gpu",
    // /dev/shm is small in containers and on some runners; use /tmp instead.
    "--disable-dev-shm-usage",
    "--hide-scrollbars",
    // Keep the OS keychain out of the throwaway profile: a mock keychain on macOS
    // (no "Keychain Not Found" dialog), the basic password store on Linux.
    "--use-mock-keychain",
    "--password-store=basic",
    "about:blank",
  ];
  // GitHub's Ubuntu runners refuse Chromium's user-namespace sandbox.
  if (process.env.CI) args.unshift("--no-sandbox");

  let proc;
  try {
    proc = spawn("/bin/sh", ["-c", PUBLISH_PID, join(profile, PID_FILE), chromePath, ...args], {
      stdio: ["ignore", "ignore", "pipe", "pipe", "pipe"],
      detached: true,
    });
  } catch (err) {
    removeProfile(profile);
    disarm();
    throw new Error("could not start " + chromePath + ": " + err.message);
  }
  proc.stdio[3].on("error", () => {});
  proc.stdio[4].on("error", () => {});
  // Read continuously (an unread pipe would block Chromium), keep only the tail.
  let stderrTail = "";
  proc.stderr.setEncoding("utf8");
  proc.stderr.on("data", (chunk) => {
    stderrTail = (stderrTail + chunk).slice(-STDERR_TAIL_BYTES);
  });
  const withStderr = (message) =>
    message + (stderrTail.trim() ? "\n--- Chromium stderr (tail) ---\n" + stderrTail.trimEnd() : "\n(Chromium wrote nothing to stderr)");
  let gone = null; // why the browser is no longer usable, once it is not
  const exited = new Promise((resolve) => proc.once("exit", resolve));
  const run = { proc, profile, exited };
  running.add(run);
  proc.once("error", (err) => (gone = gone || "could not start " + chromePath + ": " + err.message));
  proc.once("exit", (code, signal) => (gone = gone || "browser " + chromePath + " exited (code " + code + ", signal " + signal + ")"));

  let ws = null;
  const pending = new Map();
  const listeners = [];
  function failPending(reason) {
    for (const { reject, timer } of pending.values()) {
      clearTimeout(timer);
      reject(new Error(reason));
    }
    pending.clear();
  }
  proc.once("exit", () => failPending(gone));

  async function shutdown() {
    if (ws && ws.readyState === WebSocket.OPEN) {
      try {
        await send("Browser.close");
      } catch {
        // falls through to the kill below
      }
    }
    if (ws) ws.close();
    // Let Browser.close finish the shutdown it started; escalate only if the
    // process is still alive after the grace period. Always wait for the exit:
    // Chromium writes into its profile until it is gone, and removing the
    // directory under it fails with ENOTEMPTY.
    const term = setTimeout(() => proc.kill(), EXIT_GRACE_MS);
    const kill = setTimeout(() => proc.kill("SIGKILL"), 2 * EXIT_GRACE_MS);
    if (proc.exitCode === null && proc.signalCode === null) await exited;
    clearTimeout(term);
    clearTimeout(kill);
    // A helper still there keeps its profile: a later sweep's.
    if (await within(EXIT_GRACE_MS, () => groupGone(proc.pid))) removeProfile(profile);
    untrack(run);
  }

  let nextId = 1;
  function send(method, params = {}, sessionId) {
    if (gone) return Promise.reject(new Error(gone));
    const id = nextId++;
    const payload = { id, method, params };
    if (sessionId) payload.sessionId = sessionId;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        pending.delete(id);
        reject(new Error(method + ": no answer within " + REQUEST_TIMEOUT_MS + "ms"));
      }, REQUEST_TIMEOUT_MS);
      pending.set(id, { resolve, reject, timer });
      ws.send(JSON.stringify(payload));
    });
  }

  try {
    const portFile = join(profile, "DevToolsActivePort");
    const deadline = Date.now() + STARTUP_TIMEOUT_MS;
    let lines = null;
    while (!(lines = readPortFile(portFile))) {
      if (gone) throw new Error(gone);
      if (Date.now() > deadline) throw new Error("browser did not open a debugging port within " + STARTUP_TIMEOUT_MS + "ms");
      await new Promise((r) => setTimeout(r, 50));
    }
    ws = new WebSocket("ws://127.0.0.1:" + lines[0] + lines[1]);
    await new Promise((resolve, reject) => {
      ws.addEventListener("open", resolve, { once: true });
      ws.addEventListener("error", () => reject(new Error("could not connect to the browser")), { once: true });
    });
  } catch (err) {
    await shutdown();
    throw new Error(withStderr(err.message));
  }

  ws.addEventListener("close", () => {
    gone = gone || "browser connection closed";
    failPending(gone);
  });
  ws.addEventListener("message", (event) => {
    const msg = JSON.parse(event.data);
    if (msg.id && pending.has(msg.id)) {
      const { resolve, reject, timer } = pending.get(msg.id);
      clearTimeout(timer);
      pending.delete(msg.id);
      if (msg.error) reject(new Error(msg.error.message));
      else resolve(msg.result);
    } else if (msg.method) {
      listeners.slice().forEach((fn) => fn(msg));
    }
  });

  async function newPage() {
    const { targetId } = await send("Target.createTarget", { url: "about:blank" });
    const { sessionId } = await send("Target.attachToTarget", { targetId, flatten: true });
    const call = (method, params) => send(method, params, sessionId);
    await call("Page.enable");
    return {
      call,
      // Calls fn with every protocol event for this page; returns the unsubscribe.
      onEvent(fn) {
        const own = (msg) => {
          if (msg.sessionId === sessionId) fn(msg);
        };
        listeners.push(own);
        return () => listeners.splice(listeners.indexOf(own), 1);
      },
      // colorScheme ("light" or "dark") emulates the reader's OS preference;
      // left out, the browser's own (the override is cleared).
      async open(url, { width, media = "screen", scripts = true, colorScheme = "" }) {
        await call("Emulation.setDeviceMetricsOverride", { width, height: 900, deviceScaleFactor: 1, mobile: false });
        await call("Emulation.setEmulatedMedia", { media, features: [{ name: "prefers-color-scheme", value: colorScheme }] });
        await call("Emulation.setScriptExecutionDisabled", { value: !scripts });
        let onEvent;
        const loaded = new Promise((resolve) => {
          onEvent = (msg) => {
            if (msg.sessionId === sessionId && msg.method === "Page.loadEventFired") resolve();
          };
          listeners.push(onEvent);
        });
        try {
          const nav = await call("Page.navigate", { url });
          if (nav.errorText) throw new Error("navigation to " + url + " failed: " + nav.errorText);
          let timer;
          const timeout = new Promise((_, reject) => {
            timer = setTimeout(() => reject(new Error("load of " + url + " did not finish")), REQUEST_TIMEOUT_MS);
          });
          await Promise.race([loaded, timeout]).finally(() => clearTimeout(timer));
        } finally {
          listeners.splice(listeners.indexOf(onEvent), 1);
        }
      },
      // Evaluated by the protocol, not by the page: it works with the page's
      // own scripting disabled.
      async evaluate(expression) {
        const res = await call("Runtime.evaluate", { expression, returnByValue: true });
        if (res.exceptionDetails) throw new Error("evaluate failed: " + JSON.stringify(res.exceptionDetails));
        return res.result.value;
      },
      // The whole page as a PNG (a Buffer), at the width open() set and the
      // page's full height: what a reader scrolling the page would see.
      async screenshot() {
        const size = await this.evaluate("({ w: document.documentElement.clientWidth, h: Math.ceil(document.documentElement.scrollHeight) })");
        const res = await call("Page.captureScreenshot", {
          format: "png",
          captureBeyondViewport: true,
          clip: { x: 0, y: 0, width: size.w, height: size.h, scale: 1 },
        });
        return Buffer.from(res.data, "base64");
      },
      async click(x, y) {
        for (const type of ["mousePressed", "mouseReleased"]) {
          await call("Input.dispatchMouseEvent", { type, x, y, button: "left", clickCount: 1 });
        }
      },
    };
  }

  return { newPage, close: shutdown, pid: proc.pid, profile };
}
