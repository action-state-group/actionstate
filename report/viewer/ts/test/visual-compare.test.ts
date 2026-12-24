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
