// Rebuilds test/shards.json, the test files of each CI shard, from the per-file
// times CI logged (test/setup/progress-reporter.ts, capsule-viewer#1260).
// Save the logs of some recent green CI runs (the run's "view log" output of the
// GitHub CLI), then:
//
//   node scripts/refresh-shards.mjs run1.log run2.log ...
import { globSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

// What a shard does besides its tests, in file-seconds: the step's wall time on
// the hosted runner times the about 3 files it runs at once. Shard 1 also runs
// format:check and typecheck (about 13 s), shard 2 the build and package check
// (about 8 s). Keep them in step with ci.yml's ts job.
const HEAD_START = [39, 24, 0, 0, 0];

const median = (values) => {
  const sorted = [...values].sort((a, b) => a - b);
  const mid = sorted.length >> 1;
  return sorted.length % 2 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2;
};

/** The shard lists for `files`, longest first onto the lightest shard. */
export function pack(files, logs) {
  const samples = new Map(files.map((file) => [file, []]));
  for (const log of logs) {
    const lines = log.matchAll(/\] done (test\/.+?) (\d+)s worker-heap=/g);
    // A file since deleted or renamed is not packed.
    for (const [, file, seconds] of lines) {
      samples.get(file)?.push(Number(seconds));
    }
  }
  const timed = files
    .filter((file) => samples.get(file).length > 0)
    // A file logged as 0s still costs something: without a floor they all
    // land on whichever shard is lightest last.
    .map((file) => [file, median(samples.get(file)) || 0.5])
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  const load = [...HEAD_START];
  const shards = load.map(() => []);
  for (const [file, seconds] of timed) {
    const lightest = load.indexOf(Math.min(...load));
    load[lightest] += seconds;
    shards[lightest].push(file);
  }
  return {
    lists: Object.fromEntries(shards.map((s, i) => [i + 1, s.sort()])),
    load,
  };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const logs = process.argv.slice(2).map((path) => readFileSync(path, "utf8"));
  const root = fileURLToPath(new URL("..", import.meta.url));
  const files = globSync("test/**/*.test.ts", { cwd: root }).sort();
  const { lists, load } = pack(files, logs);
  const listed = Object.values(lists).flat().length;
  if (listed === 0) throw new Error("no `done test/...` lines in the logs");
  writeFileSync(
    new URL("../test/shards.json", import.meta.url),
    `${JSON.stringify(lists, null, 2)}\n`,
  );
  console.log(
    `${listed} of ${files.length} test files timed; file-seconds per shard: ${load.join(", ")}`,
  );
}
