// `vitest run --shard=i/N` splits the test files by recorded time instead of a
// hash of their path (capsule-viewer#1260): shard i runs the files
// test/shards.json lists for it. A file the lists do not name (a new test) goes
// to one shard by a hash of its path, so every file runs in exactly one shard
// without anyone refreshing the lists. scripts/refresh-shards.mjs rebuilds them.
import { createHash } from "node:crypto";
import { relative, sep } from "node:path";
import { BaseSequencer, type TestSpecification } from "vitest/node";
import lists from "../shards.json" with { type: "json" };

const SHARDS: Record<string, string[]> = lists;

/** The 1-based shard of a test file named relative to ts/. */
export function shardOf(file: string): number {
  for (const [shard, files] of Object.entries(SHARDS)) {
    if (files.includes(file)) return Number(shard);
  }
  const hash = createHash("sha1").update(file).digest().readUInt32BE(0);
  return (hash % Object.keys(SHARDS).length) + 1;
}

export default class ShardSequencer extends BaseSequencer {
  override async shard(
    files: TestSpecification[],
  ): Promise<TestSpecification[]> {
    const { config } = this.ctx;
    const { index, count } = config.shard!;
    // Another shard count than the lists were built for: vitest's own split.
    if (count !== Object.keys(SHARDS).length) return super.shard(files);
    return files.filter((spec) => {
      const file = relative(config.root, spec.moduleId).split(sep).join("/");
      return shardOf(file) === index;
    });
  }
}
