import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import type { TestSpecification, Vitest } from "vitest/node";
import { pack } from "../scripts/refresh-shards.mjs";
import config from "../vitest.config.js";
import ShardSequencer from "./setup/shard-sequencer.js";
import lists from "./shards.json" with { type: "json" };

const root = fileURLToPath(new URL("..", import.meta.url));
const workflow = readFileSync(
  new URL("../../../../.github/workflows/viewer.yml", import.meta.url),
  "utf8",
);

describe("CI shards (test/shards.json)", () => {
  it("has the shards viewer.yml's ts job runs", () => {
    // A full run (push, or a change the selection cannot stand for) has the
    // five shards of shards.json; a selection (viewer-ts-select, at least
    // three) replaces both the list and the count.
    const shards = Object.keys(lists);
    expect(workflow).toContain(
      `outputs.matrix || '[${shards.join(", ")}]') }}`,
    );
    expect(workflow).toContain(
      `--shard=\${{ matrix.shard }}/\${{ needs.viewer-ts-select.outputs.shards || ${shards.length} }}`,
    );
  });

  it("puts every test file, listed or not, in exactly one shard", async () => {
    const listed = Object.values(lists).flat();
    expect(new Set(listed).size).toBe(listed.length);
    // What a run is configured to discover and to shard with.
    expect(config.test!.sequence!.sequencer).toBe(ShardSequencer);
    const files = globSync(config.test!.include!, { cwd: root });
    const specs = [...files, "test/not-listed-yet.test.ts"].map((file) => ({
      moduleId: join(root, file),
    })) as TestSpecification[];
    const selected: string[] = [];
    for (const index of Object.keys(lists).map(Number)) {
      const shard = { index, count: Object.keys(lists).length };
      const sequencer = new ShardSequencer({
        config: { root, shard },
      } as unknown as Vitest);
      const picked = await sequencer.shard(specs);
      selected.push(...picked.map((spec) => spec.moduleId));
    }
    expect(selected.sort()).toEqual(specs.map((s) => s.moduleId).sort());
  });

  it("packs the files that exist by their logged times", () => {
    const line = (file: string, s: number) =>
      `[progress x] done ${file} ${s}s worker-heap=1MiB`;
    const log = [
      line("test/a.test.ts", 100),
      line("test/b c.test.ts", 90),
      line("test/deleted.test.ts", 500),
    ].join("\n");
    const { lists: packed, load } = pack(
      ["test/a.test.ts", "test/b c.test.ts", "test/new.test.ts"],
      [log],
    );
    expect(Object.values(packed).flat().sort()).toEqual([
      "test/a.test.ts",
      "test/b c.test.ts",
    ]);
    expect(Math.max(...load)).toBe(100);
  });
});
