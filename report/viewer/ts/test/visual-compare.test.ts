// SPDX-License-Identifier: Apache-2.0
// The gate of the page screenshots (ci/visual/compare.mjs): a change to a page
// must be declared, a declaration must match a change, and one pixel is one
// change.

import { execFileSync } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { encodePng } from "../../js-tests/pngPixels.js";

const SCRIPT = resolve(process.cwd(), "..", "ci", "visual", "compare.mjs");

/** A white 20x20 page; with `moved`, one pixel of it black. */
function page(moved = false, height = 20): Buffer {
  const pixels = Buffer.alloc(20 * height * 4, 255);
  if (moved) pixels.fill(0, 4 * 21, 4 * 21 + 3);
  return encodePng({ width: 20, height, pixels });
}

describe("compare.mjs", () => {
  let root: string;
  let runs = 0;
  beforeAll(() => {
    root = mkdtempSync(join(tmpdir(), "cv-3086-"));
  });
  afterAll(() => rmSync(root, { recursive: true, force: true }));

  function run(
    base: Record<string, Buffer>,
    head: Record<string, Buffer>,
    declared?: string,
    flags: string[] = [],
  ): { status: number; output: string; out: string } {
    const dir = join(root, String(runs++));
    for (const [side, files] of [
      ["base", base],
      ["head", head],
    ] as const) {
      mkdirSync(join(dir, side), { recursive: true });
      for (const [key, image] of Object.entries(files))
        writeFileSync(join(dir, side, `${key}.png`), image);
    }
    const args = [
      SCRIPT,
      "--base",
      join(dir, "base"),
      "--head",
      join(dir, "head"),
      "--out",
      join(dir, "out"),
      ...flags,
    ];
    if (declared !== undefined) {
      writeFileSync(join(dir, "change.txt"), declared);
      args.push(join(dir, "change.txt"));
    }
    try {
      const output = execFileSync(process.execPath, args, {
        encoding: "utf8",
        stdio: "pipe",
      });
      return { status: 0, output, out: join(dir, "out") };
    } catch (error) {
      const e = error as { status: number; stdout: string; stderr: string };
      return {
        status: e.status,
        output: e.stdout + e.stderr,
        out: join(dir, "out"),
      };
    }
  }

  const same = { a: page(), b: page() };
  const moved = { a: page(true), b: page() };

  it("passes two equal drawings", () => {
    expect(run(same, same).status).toBe(0);
  });

  it("fails a one-pixel change that is not declared, and passes it declared", () => {
    const undeclared = run(same, moved);
    expect(undeclared.status).toBe(1);
    expect(undeclared.output).toContain("a: changed and not declared");
    const index = readFileSync(join(undeclared.out, "index.html"), "utf8");
    for (const side of ["before", "after", "diff"]) {
      expect(index).toContain(`a.${side}.png`);
      expect(existsSync(join(undeclared.out, `a.${side}.png`))).toBe(true);
    }
    expect(index).not.toContain("b.before.png");
    expect(run(same, moved, "# why\na\n").status).toBe(0);
  });

  it("fails a declared page that did not change", () => {
    const r = run(same, moved, "a\nb\n");
    expect(r.status).toBe(1);
    expect(r.output).toContain("b: declared but it did not change");
  });

  it("counts a size change, an added page and a removed page", () => {
    const r = run(same, { a: page(false, 21), c: page() });
    expect(r.status).toBe(1);
    expect(r.output).toContain("a: changed");
    expect(r.output).toContain("b: removed");
    expect(r.output).toContain("c: added");
  });

  it("fails when a side drew nothing", () => {
    expect(run(same, {}).status).not.toBe(0);
    expect(run({}, same).status).not.toBe(0);
  });

  it("nightly: fails an undeclared change, not a declared one that came back", () => {
    expect(run(same, moved, undefined, ["--nightly"]).status).toBe(1);
    expect(run(same, same, "a\n", ["--nightly"]).status).toBe(0);
  });
});

/** A git repository with one commit, and where its declarations go. */
function repo(at: string): { dir: string; changes: string; base: string } {
  const git = (...args: string[]): string =>
    execFileSync("git", args, { cwd: at, encoding: "utf8" }).trim();
  const changes = join(at, "report", "viewer", "ci", "visual", "changes");
  mkdirSync(changes, { recursive: true });
  git("init", "-q");
  git("config", "user.email", "t@example.com");
  git("config", "user.name", "t");
  writeFileSync(join(changes, "old.txt"), "a\n");
  git("add", ".");
  git("commit", "-qm", "base");
  return { dir: at, changes, base: git("rev-parse", "HEAD") };
}

describe("the declarations a change adds (--since)", () => {
  it("counts a committed, a staged and an untracked file, never an old one", () => {
    const at = mkdtempSync(join(tmpdir(), "cv-3086-git-"));
    try {
      const { changes, base } = repo(at);
      const git = (...args: string[]): void => {
        execFileSync("git", args, { cwd: at });
      };
      writeFileSync(join(changes, "old.txt"), "a\nb\n");
      writeFileSync(join(changes, "committed.txt"), "c\n");
      git("add", ".");
      git("commit", "-qm", "change");
      writeFileSync(join(changes, "staged.txt"), "d\n");
      git("add", ".");
      writeFileSync(join(changes, "untracked.txt"), "e\n");
      const out = execFileSync(
        process.execPath,
        [
          "-e",
          `import(${JSON.stringify(SCRIPT)}).then((m) => console.log(m.declarationsSince(${JSON.stringify(base)}, ${JSON.stringify(at)}).map((f) => f.split("/").pop()).sort().join(" ")))`,
        ],
        { encoding: "utf8" },
      );
      expect(out.trim()).toBe("committed.txt staged.txt untracked.txt");
    } finally {
      rmSync(at, { recursive: true, force: true });
    }
  });
});

describe("draw.sh", () => {
  const DRAW = resolve(process.cwd(), "..", "ci", "visual", "draw.sh");

  /** A checkout whose run.sh draws one page where `harness` does, then exits `status`. */
  function checkout(at: string, harness: "old" | "new", status = 0): string {
    const viewer = join(at, "viewer");
    const into =
      harness === "old" ? "ts/test/goldens/visual" : "ts/test/visual/drawn";
    mkdirSync(join(viewer, "ci", "visual"), { recursive: true });
    mkdirSync(join(viewer, "ts", "test", "goldens", "visual"), {
      recursive: true,
    });
    writeFileSync(
      join(viewer, "ts", "test", "goldens", "visual", "stale.png"),
      page(),
    );
    writeFileSync(
      join(viewer, "ci", "visual", "run.sh"),
      `#!/bin/sh\nmkdir -p "${viewer}/${into}"\necho x > "${viewer}/${into}/a.png"\nexit ${status}\n`,
      { mode: 0o755 },
    );
    if (harness === "new")
      writeFileSync(join(viewer, "ci", "visual", "draw.sh"), "");
    return viewer;
  }

  it.each(["old", "new"] as const)(
    "takes the %s harness's drawing, and only an old one's folder is emptied",
    (harness) => {
      const at = mkdtempSync(join(tmpdir(), "cv-3086-draw-"));
      try {
        const viewer = checkout(at, harness);
        const out = join(at, "out");
        execFileSync("bash", [DRAW, viewer, out]);
        expect(existsSync(join(out, "a.png"))).toBe(true);
        expect(existsSync(join(out, "stale.png"))).toBe(false);
        expect(
          existsSync(join(viewer, "ts/test/goldens/visual/stale.png")),
        ).toBe(harness === "new");
      } finally {
        rmSync(at, { recursive: true, force: true });
      }
    },
  );

  it("keeps what was drawn and fails when the drawing failed", () => {
    const at = mkdtempSync(join(tmpdir(), "cv-3086-draw-"));
    try {
      const viewer = checkout(at, "new", 3);
      const out = join(at, "out");
      expect(() =>
        execFileSync("bash", [DRAW, viewer, out], { stdio: "pipe" }),
      ).toThrow();
      expect(existsSync(join(out, "a.png"))).toBe(true);
    } finally {
      rmSync(at, { recursive: true, force: true });
    }
  });
});

it("viewer result needs the draw job, so a failed drawing fails it", () => {
  const workflow = readFileSync(
    resolve(process.cwd(), "../../../.github/workflows/viewer.yml"),
    "utf8",
  );
  const result = workflow.slice(workflow.indexOf("\n  result:\n"));
  expect(/needs: \[([^\]]*)\]/u.exec(result)![1]!.split(", ")).toContain(
    "viewer-visual-draw",
  );
});
