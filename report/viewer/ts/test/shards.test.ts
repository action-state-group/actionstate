import { globSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { pack } from "../scripts/refresh-shards.mjs";
import { shardOf } from "./setup/shard-sequencer.js";
import lists from "./shards.json" with { type: "json" };

const root = fileURLToPath(new URL("..", import.meta.url));
const workflow = readFileSync(
  new URL("../../.github/workflows/ci.yml", import.meta.url),
  "utf8",
);

describe("CI shards (test/shards.json)", () => {
  it("has the shards ci.yml's ts job runs", () => {
    const shards = Object.keys(lists);
    expect(workflow).toContain(`shard: [${shards.join(", ")}]`);
    expect(workflow).toContain(`}}/${shards.length}\n`);
  });

  it("puts every test file, listed or not, in exactly one shard", () => {
    const listed = Object.values(lists).flat();
    expect(new Set(listed).size).toBe(listed.length);
    const files = globSync("test/**/*.test.ts", { cwd: root });
    for (const file of [...files, "test/not-listed-yet.test.ts"]) {
      expect(Object.keys(lists), file).toContain(String(shardOf(file)));
    }
  });

  it("packs the files that exist by their logged times", () => {
    const line = (file: string, s: number) =>
      `[progress x] done ${file} ${s}s `;
    const log = [
      line("test/a.test.ts", 100),
      line("test/b.test.ts", 90),
      line("test/deleted.test.ts", 500),
    ].join("\n");
    const { lists: packed, load } = pack(
      ["test/a.test.ts", "test/b.test.ts", "test/new.test.ts"],
      [log],
    );
    expect(Object.values(packed).flat().sort()).toEqual([
      "test/a.test.ts",
      "test/b.test.ts",
    ]);
    expect(Math.max(...load)).toBe(100);
  });
});
