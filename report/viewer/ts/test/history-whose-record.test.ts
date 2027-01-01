// SPDX-License-Identifier: Apache-2.0
// The History card's "An outside record shows every payment settled" is drawn only on a business holder's card
// (SH §18.3), and no shipped producer declares one: a deal book has no place for a settlement check report
// (actionstate#3176), so no card made here can carry that line until it does (actionstate#4576). A card made
// elsewhere that claims a settlement with no report is not verified as one: its counts read NOT_CHECKED.
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const repo = resolve(
  dirname(fileURLToPath(import.meta.url)),
  "..",
  "..",
  "..",
  "..",
);

function goSources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const path = join(dir, e.name);
    if (e.isDirectory()) return goSources(path);
    return e.name.endsWith(".go") && !e.name.endsWith("_test.go") ? [path] : [];
  });
}

describe("the History card's outside-record line (#4576)", () => {
  it("has no producer until a settlement check report can stand behind it (#3176)", () => {
    const callers = ["internal/plugin", "report/go", "deal/go", "plugin/go"]
      .flatMap((dir) => goSources(join(repo, dir)))
      .filter((path) =>
        readFileSync(path, "utf8").includes("DeclaredBusiness("),
      )
      .map((path) => relative(repo, path));
    expect(callers).toEqual([
      "internal/plugin/standardhistory/standardhistory.go",
    ]);
  });
});
