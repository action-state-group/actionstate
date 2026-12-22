// SPDX-License-Identifier: Apache-2.0
import { execFileSync } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import {
  builtCommitSha,
  builtIsRelease,
  pinnedCommitSha,
  releaseStated,
} from "../scripts/built-commit.mjs";

let repo: string | undefined;

afterEach(() => {
  if (repo === undefined) return;
  // A guarded rm: an empty or unset path must never resolve to "rm -rf /".
  execFileSync("bash", ["-c", 'rm -rf "${CVFIX_REPO:?}"'], {
    env: { ...process.env, CVFIX_REPO: repo },
  });
  repo = undefined;
});

function git(cwd: string, args: string[]): void {
  execFileSync("git", args, { cwd, stdio: "ignore" });
}

/** A fresh repo, so the real working tree is never dirtied, with one tracked, committed file. */
function freshRepo(): string {
  // Recorded in the module-level `repo` before any git call, so afterEach
  // can still clean this up if init/config/add/commit below throws.
  const dir = mkdtempSync(join(tmpdir(), "cv-build-iife-"));
  repo = dir;
  git(dir, ["init", "--quiet"]);
  git(dir, ["config", "user.email", "test@example.com"]);
  git(dir, ["config", "user.name", "Test"]);
  writeFileSync(join(dir, "tracked.txt"), "committed\n");
  git(dir, ["add", "tracked.txt"]);
  // Signing is irrelevant to this scratch repo and must not depend on the
  // ambient git config (a machine with commit.gpgsign=true would otherwise
  // fail this commit for reasons that have nothing to do with the test).
  // core.hooksPath=/dev/null keeps an ambient hooksPath from rejecting this
  // commit for reasons that have nothing to do with the test either.
  git(dir, [
    "-c",
    "core.hooksPath=/dev/null",
    "commit",
    "--quiet",
    "--no-gpg-sign",
    "-m",
    "initial",
  ]);
  return dir;
}

describe("builtCommitSha", () => {
  it("still supplies the commit when an untracked file is present", () => {
    repo = freshRepo();
    const headSha = execFileSync("git", ["rev-parse", "HEAD"], {
      cwd: repo,
      encoding: "utf8",
    }).trim();

    writeFileSync(join(repo, "stray.log"), "not tracked\n");

    expect(builtCommitSha(repo)).toBe(headSha);
  });

  it("supplies no commit when a tracked file has uncommitted changes", () => {
    repo = freshRepo();

    writeFileSync(join(repo, "tracked.txt"), "modified\n");

    expect(builtCommitSha(repo)).toBe("");
  });
});

describe("builtIsRelease", () => {
  const head = (cwd: string): string =>
    execFileSync("git", ["rev-parse", "HEAD"], {
      cwd,
      encoding: "utf8",
    }).trim();

  it("is a release only when ts/v<version> points at the commit", () => {
    repo = freshRepo();
    const sha = head(repo);
    expect(builtIsRelease(repo, sha, "0.1.0")).toBe(false);
    git(repo, ["tag", "go/v0.1.0"]);
    git(repo, ["tag", "ts/v0.0.9"]);
    expect(builtIsRelease(repo, sha, "0.1.0")).toBe(false);
    git(repo, ["tag", "ts/v0.1.0"]);
    expect(builtIsRelease(repo, sha, "0.1.0")).toBe(true);
  });

  it("is not a release a commit after the tag, or with no stated commit", () => {
    repo = freshRepo();
    git(repo, ["tag", "ts/v0.1.0"]);
    writeFileSync(join(repo, "tracked.txt"), "next\n");
    git(repo, [
      "-c",
      "core.hooksPath=/dev/null",
      "commit",
      "-q",
      "--no-gpg-sign",
      "-am",
      "next",
    ]);
    expect(builtIsRelease(repo, head(repo), "0.1.0")).toBe(false);
    expect(builtIsRelease(repo, "", "0.1.0")).toBe(false);
  });

  it("pins only a full commit sha", () => {
    const sha = "a".repeat(40);
    expect(pinnedCommitSha(sha)).toBe(sha);
    for (const bad of ["", "abc123", "A".repeat(40), `${sha}0`])
      expect(() => pinnedCommitSha(bad)).toThrow(/40-hex/u);
  });

  it("decides a release from the tag for a commit the repository no longer holds", () => {
    repo = freshRepo();
    const gone = "b".repeat(40);
    expect(builtIsRelease(repo, gone, "0.1.0")).toBe(false);
    git(repo, ["tag", "ts/v0.1.0"]);
    expect(builtIsRelease(repo, gone, "0.1.0")).toBe(false);
  });
});

describe("releaseStated", () => {
  it("states no release unless the release flow sets the version", () => {
    expect(releaseStated(undefined, "0.1.0")).toBe("");
    expect(releaseStated("", "0.1.0")).toBe("");
    expect(releaseStated("0.1.0", "0.1.0")).toBe("0.1.0");
  });

  it("refuses a value that is not package.json's version", () => {
    for (const bad of ["0.1.1", "v0.1.0", "0.1.0 ", "0.1"])
      expect(() => releaseStated(bad, "0.1.0")).toThrow(
        /CAPSULE_VIEWER_RELEASE/u,
      );
  });
});
